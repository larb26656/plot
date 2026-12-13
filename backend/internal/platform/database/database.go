package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

const (
	busyTimeoutMS = 5000
	maxOpenConns  = 1
)

// ErrNoTransaction is returned when AfterCommit is called without an ambient transaction.
var ErrNoTransaction = errors.New("database: no active transaction")

// Executor runs SQL against the ambient transaction when one is present on ctx,
// otherwise against the pool connection.
type Executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Transactor runs application work atomically without exposing driver types.
//
//go:generate go run go.uber.org/mock/mockgen@v0.6.0 -destination=mocks/mock_transactor.go -package=mocks . Transactor
type Transactor interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error
}

type txKey struct{}

type txState struct {
	tx    *sql.Tx
	hooks []func(context.Context) error
}

// AfterCommit registers fn to run after the outermost transaction commits.
// It returns ErrNoTransaction when ctx has no ambient transaction.
func AfterCommit(ctx context.Context, fn func(context.Context) error) error {
	state, ok := ctx.Value(txKey{}).(*txState)
	if !ok || state == nil {
		return ErrNoTransaction
	}
	state.hooks = append(state.hooks, fn)
	return nil
}

// Pool owns the single SQLite connection used by this backend instance.
type Pool struct {
	*sql.DB
}

// NewPool opens a persistent SQLite database at path. SQLite serializes writes;
// a single connection also queues in-process reads and writes behind transactions.
func NewPool(ctx context.Context, path string) (*Pool, error) {
	if path == "" {
		return nil, fmt.Errorf("database path must not be empty")
	}
	if path != ":memory:" {
		absPath, err := filepath.Abs(path)
		if err != nil {
			return nil, fmt.Errorf("resolve database path: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
		path = absPath
	}

	dsn := sqliteDSN(path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open SQLite database: %w", err)
	}
	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxOpenConns)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect SQLite database: %w", err)
	}
	return &Pool{DB: db}, nil
}

func sqliteDSN(path string) string {
	if path == ":memory:" {
		return fmt.Sprintf("file::memory:?_pragma=busy_timeout(%d)&_pragma=foreign_keys(1)&_txlock=immediate", busyTimeoutMS)
	}
	return (&url.URL{
		Scheme:   "file",
		Path:     path,
		RawQuery: fmt.Sprintf("_pragma=busy_timeout(%d)&_pragma=foreign_keys(1)&_txlock=immediate", busyTimeoutMS),
	}).String()
}

func (p *Pool) querier(ctx context.Context) Executor {
	if state, ok := ctx.Value(txKey{}).(*txState); ok && state != nil {
		return state.tx
	}
	return p.DB
}

// ExecContext implements Executor.
func (p *Pool) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return p.querier(ctx).ExecContext(ctx, query, args...)
}

// QueryContext implements Executor.
func (p *Pool) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return p.querier(ctx).QueryContext(ctx, query, args...)
}

// QueryRowContext implements Executor.
func (p *Pool) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return p.querier(ctx).QueryRowContext(ctx, query, args...)
}

// WithinTransaction runs fn inside a database transaction. When ctx already
// carries a transaction, fn joins that transaction and does not begin a new one.
// AfterCommit hooks run only after the outermost successful commit, using the
// parent context (no ambient transaction). Hook failures are logged and ignored.
func (p *Pool) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(txKey{}).(*txState); ok {
		return fn(ctx)
	}

	tx, err := p.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	state := &txState{tx: tx}
	txCtx := context.WithValue(ctx, txKey{}, state)
	defer tx.Rollback() //nolint:errcheck

	if err := fn(txCtx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	for _, hook := range state.hooks {
		if err := hook(ctx); err != nil {
			slog.Error("after-commit hook failed", "error", err)
		}
	}
	return nil
}
