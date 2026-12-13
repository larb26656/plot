package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/larb26656/plot/backend/internal/modules/notes/domain"
	"github.com/larb26656/plot/backend/internal/platform/database"
)

// Repository stores Notes in SQLite.
type Repository struct {
	q database.Executor
}

func NewRepository(db database.Executor) *Repository { return &Repository{q: db} }

func (r *Repository) Create(ctx context.Context, note *domain.Note) error {
	_, err := r.q.ExecContext(ctx,
		`INSERT INTO notes (id, title, body, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		note.ID.String(), note.Title, note.Body, note.CreatedAt.UTC().UnixNano(), note.UpdatedAt.UTC().UnixNano())
	if err != nil {
		return fmt.Errorf("create note: %w", err)
	}
	return nil
}

func (r *Repository) Get(ctx context.Context, id uuid.UUID) (*domain.Note, error) {
	row := r.q.QueryRowContext(ctx,
		`SELECT id, title, body, created_at, updated_at FROM notes WHERE id = ?`,
		id.String())
	note, err := scanNote(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNoteNotFound.Wrap(err, "Note not found")
	}
	if err != nil {
		return nil, err
	}
	return note, nil
}

func (r *Repository) List(ctx context.Context) ([]domain.Note, error) {
	rows, err := r.q.QueryContext(ctx,
		`SELECT id, title, body, created_at, updated_at FROM notes ORDER BY updated_at DESC, id`)
	if err != nil {
		return nil, fmt.Errorf("list notes: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var notes []domain.Note
	for rows.Next() {
		note, err := scanNote(rows.Scan)
		if err != nil {
			return nil, err
		}
		notes = append(notes, *note)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list notes: %w", err)
	}
	return notes, nil
}

func (r *Repository) Update(ctx context.Context, note *domain.Note) error {
	res, err := r.q.ExecContext(ctx,
		`UPDATE notes SET title = ?, body = ?, updated_at = ? WHERE id = ?`,
		note.Title, note.Body, note.UpdatedAt.UTC().UnixNano(), note.ID.String())
	if err != nil {
		return fmt.Errorf("update note: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update note rows: %w", err)
	}
	if n == 0 {
		return domain.ErrNoteNotFound.New("Note not found")
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := r.q.ExecContext(ctx, `DELETE FROM notes WHERE id = ?`, id.String())
	if err != nil {
		return fmt.Errorf("delete note: %w", err)
	}
	return nil
}

func scanNote(scan func(dest ...any) error) (*domain.Note, error) {
	var (
		rawID, title, body string
		createdAt, updated int64
	)
	if err := scan(&rawID, &title, &body, &createdAt, &updated); err != nil {
		return nil, err
	}
	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, fmt.Errorf("parse note id: %w", err)
	}
	return &domain.Note{
		ID:        id,
		Title:     title,
		Body:      body,
		CreatedAt: unixTime(createdAt),
		UpdatedAt: unixTime(updated),
	}, nil
}

func unixTime(ns int64) time.Time { return time.Unix(0, ns).UTC() }
