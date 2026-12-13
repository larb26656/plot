package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/larb26656/plot/backend/internal/modules/notes/adapter/sqlite"
	"github.com/larb26656/plot/backend/internal/modules/notes/domain"
	"github.com/larb26656/plot/backend/internal/modules/notes/service"
	"github.com/larb26656/plot/backend/internal/platform/apperr"

	"github.com/larb26656/plot/backend/internal/testkit"
	"github.com/stretchr/testify/require"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

func TestCreateStoresNote(t *testing.T) {
	// Arrange
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	svc := newNotesService(t, fixedClock{t: now})

	// Act
	note, err := svc.Create(context.Background(), service.NoteInput{Title: " First note ", Body: " hello "})

	// Assert
	require.NoError(t, err)
	require.NotEmpty(t, note.ID)
	require.Equal(t, "First note", note.Title)
	require.Equal(t, "hello", note.Body)
	require.Equal(t, now, note.CreatedAt)
	require.Equal(t, now, note.UpdatedAt)
}

func TestCreateRejectsBlankTitle(t *testing.T) {
	// Arrange
	svc := newNotesService(t, fixedClock{t: time.Now()})

	// Act
	_, err := svc.Create(context.Background(), service.NoteInput{Title: "   "})

	// Assert
	var failure *apperr.AppError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, domain.ErrInvalidNote.Code, failure.Code)
}

func TestCreateRejectsLongTitle(t *testing.T) {
	// Arrange
	svc := newNotesService(t, fixedClock{t: time.Now()})

	// Act
	_, err := svc.Create(context.Background(), service.NoteInput{Title: string(make([]byte, 201))})

	// Assert
	var failure *apperr.AppError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, domain.ErrInvalidNote.Code, failure.Code)
}

func TestUpdateRewritesExistingNote(t *testing.T) {
	// Arrange
	start := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	svc := newNotesService(t, fixedClock{t: start})
	note, err := svc.Create(context.Background(), service.NoteInput{Title: "Old title"})
	require.NoError(t, err)

	// Act
	later := start.Add(time.Hour)
	svc.WithClock(fixedClock{t: later})
	updated, err := svc.Update(context.Background(), note.ID, service.NoteInput{Title: "New title", Body: "body"})

	// Assert
	require.NoError(t, err)
	require.Equal(t, note.ID, updated.ID)
	require.Equal(t, "New title", updated.Title)
	require.Equal(t, "body", updated.Body)
	require.Equal(t, start, updated.CreatedAt)
	require.Equal(t, later, updated.UpdatedAt)
}

func TestUpdateMissingNoteFails(t *testing.T) {
	// Arrange
	svc := newNotesService(t, fixedClock{t: time.Now()})

	// Act
	_, err := svc.Update(context.Background(), randomNoteID(t), service.NoteInput{Title: "New title"})

	// Assert
	var failure *apperr.AppError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, domain.ErrNoteNotFound.Code, failure.Code)
}

func TestListOrdersNewestFirst(t *testing.T) {
	// Arrange
	base := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	svc := newNotesService(t, fixedClock{t: base})
	first, err := svc.Create(context.Background(), service.NoteInput{Title: "First"})
	require.NoError(t, err)
	svc.WithClock(fixedClock{t: base.Add(time.Hour)})
	second, err := svc.Create(context.Background(), service.NoteInput{Title: "Second"})
	require.NoError(t, err)

	// Act
	notes, err := svc.List(context.Background())

	// Assert
	require.NoError(t, err)
	require.Len(t, notes, 2)
	require.Equal(t, second.ID, notes[0].ID)
	require.Equal(t, first.ID, notes[1].ID)
}

func TestGetReturnsStoredNote(t *testing.T) {
	// Arrange
	svc := newNotesService(t, fixedClock{t: time.Now()})
	created, err := svc.Create(context.Background(), service.NoteInput{Title: "Kept", Body: "text"})
	require.NoError(t, err)

	// Act
	note, err := svc.Get(context.Background(), created.ID)

	// Assert
	require.NoError(t, err)
	require.Equal(t, created.ID, note.ID)
	require.Equal(t, "Kept", note.Title)
	require.Equal(t, "text", note.Body)
}

func TestDeleteRemovesNote(t *testing.T) {
	// Arrange
	svc := newNotesService(t, fixedClock{t: time.Now()})
	created, err := svc.Create(context.Background(), service.NoteInput{Title: "Doomed"})
	require.NoError(t, err)

	// Act
	err = svc.Delete(context.Background(), created.ID)

	// Assert
	require.NoError(t, err)
	_, err = svc.Get(context.Background(), created.ID)
	var failure *apperr.AppError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, domain.ErrNoteNotFound.Code, failure.Code)
}

func newNotesService(t *testing.T, clock fixedClock) *service.Service {
	t.Helper()
	pool := testkit.NewDatabase(t)
	return service.New(sqlite.NewRepository(pool)).WithClock(clock)
}

func randomNoteID(t *testing.T) uuid.UUID {
	t.Helper()
	return uuid.New()
}
