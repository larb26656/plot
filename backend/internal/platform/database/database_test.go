package database

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewPoolPersistsDataAndEnablesForeignKeys(t *testing.T) {
	// Arrange
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "nested", "plot.db")

	db, err := NewPool(ctx, path)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `CREATE TABLE parent (id INTEGER PRIMARY KEY); CREATE TABLE child (parent_id INTEGER REFERENCES parent(id))`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO child(parent_id) VALUES (1)`)
	require.Error(t, err, "foreign keys must be enforced by the production DSN")
	_, err = db.ExecContext(ctx, `INSERT INTO parent(id) VALUES (1)`)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO child(parent_id) VALUES (1)`)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	db, err = NewPool(ctx, path)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	var count int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM child`).Scan(&count))
	require.Equal(t, 1, count)
}

func TestWithinTransactionCommitsAndRollsBack(t *testing.T) {
	// Arrange
	ctx := context.Background()
	db, err := NewPool(ctx, filepath.Join(t.TempDir(), "plot.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	_, err = db.ExecContext(ctx, `CREATE TABLE values_table (value INTEGER)`)
	require.NoError(t, err)

	require.NoError(t, db.WithinTransaction(ctx, func(ctx context.Context) error {
		_, err := db.ExecContext(ctx, `INSERT INTO values_table VALUES (1)`)
		return err
	}))

	rollback := db.WithinTransaction(ctx, func(ctx context.Context) error {
		if _, err := db.ExecContext(ctx, `INSERT INTO values_table VALUES (2)`); err != nil {
			return err
		}
		return context.Canceled
	})
	require.ErrorIs(t, rollback, context.Canceled)

	var count int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM values_table`).Scan(&count))
	require.Equal(t, 1, count)
}

func TestWithinTransactionJoinsOuterAndDefersCommit(t *testing.T) {
	// Arrange
	ctx := context.Background()
	db, err := NewPool(ctx, filepath.Join(t.TempDir(), "plot.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	_, err = db.ExecContext(ctx, `CREATE TABLE values_table (value INTEGER)`)
	require.NoError(t, err)

	require.NoError(t, db.WithinTransaction(ctx, func(ctx context.Context) error {
		if _, err := db.ExecContext(ctx, `INSERT INTO values_table VALUES (1)`); err != nil {
			return err
		}
		return db.WithinTransaction(ctx, func(ctx context.Context) error {
			_, err := db.ExecContext(ctx, `INSERT INTO values_table VALUES (2)`)
			return err
		})
	}))

	var count int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM values_table`).Scan(&count))
	require.Equal(t, 2, count)

	err = db.WithinTransaction(ctx, func(ctx context.Context) error {
		if _, err := db.ExecContext(ctx, `INSERT INTO values_table VALUES (3)`); err != nil {
			return err
		}
		inner := db.WithinTransaction(ctx, func(ctx context.Context) error {
			if _, err := db.ExecContext(ctx, `INSERT INTO values_table VALUES (4)`); err != nil {
				return err
			}
			return context.Canceled
		})
		require.ErrorIs(t, inner, context.Canceled)
		return inner
	})
	require.ErrorIs(t, err, context.Canceled)

	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM values_table`).Scan(&count))
	require.Equal(t, 2, count)
}

func TestAfterCommitRunsOnlyAfterOutermostCommit(t *testing.T) {
	// Arrange
	ctx := context.Background()
	db, err := NewPool(ctx, filepath.Join(t.TempDir(), "plot.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	_, err = db.ExecContext(ctx, `CREATE TABLE values_table (value INTEGER)`)
	require.NoError(t, err)

	require.ErrorIs(t, AfterCommit(ctx, func(context.Context) error { return nil }), ErrNoTransaction)

	var ran []int
	require.NoError(t, db.WithinTransaction(ctx, func(ctx context.Context) error {
		require.NoError(t, AfterCommit(ctx, func(context.Context) error {
			ran = append(ran, 1)
			return nil
		}))
		return db.WithinTransaction(ctx, func(ctx context.Context) error {
			require.NoError(t, AfterCommit(ctx, func(context.Context) error {
				ran = append(ran, 2)
				return nil
			}))
			_, err := db.ExecContext(ctx, `INSERT INTO values_table VALUES (1)`)
			return err
		})
	}))
	require.Equal(t, []int{1, 2}, ran)

	ran = nil
	err = db.WithinTransaction(ctx, func(ctx context.Context) error {
		require.NoError(t, AfterCommit(ctx, func(context.Context) error {
			ran = append(ran, 1)
			return nil
		}))
		_, _ = db.ExecContext(ctx, `INSERT INTO values_table VALUES (2)`)
		return context.Canceled
	})
	require.ErrorIs(t, err, context.Canceled)
	require.Empty(t, ran)
}

func TestAfterCommitHookFailureIsLoggedAndIgnored(t *testing.T) {
	// Arrange
	ctx := context.Background()
	db, err := NewPool(ctx, filepath.Join(t.TempDir(), "plot.db"))
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()

	var secondRan bool
	require.NoError(t, db.WithinTransaction(ctx, func(ctx context.Context) error {
		require.NoError(t, AfterCommit(ctx, func(context.Context) error {
			return context.Canceled
		}))
		require.NoError(t, AfterCommit(ctx, func(context.Context) error {
			secondRan = true
			return nil
		}))
		return nil
	}))
	require.True(t, secondRan)
}
