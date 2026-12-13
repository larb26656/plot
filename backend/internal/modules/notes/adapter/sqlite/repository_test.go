package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/larb26656/plot/backend/internal/modules/notes/domain"
	"github.com/larb26656/plot/backend/internal/platform/apperr"
	"github.com/larb26656/plot/backend/internal/testkit"
	"github.com/stretchr/testify/require"
)

func TestCreateAndGetRoundTrip(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	note := domain.NewNote("Title", "Body", now)
	require.NoError(t, repo.Create(context.Background(), note))

	// Act
	loaded, err := repo.Get(context.Background(), note.ID)

	// Assert
	require.NoError(t, err)
	require.Equal(t, note.ID, loaded.ID)
	require.Equal(t, "Title", loaded.Title)
	require.Equal(t, "Body", loaded.Body)
	require.Equal(t, now, loaded.CreatedAt)
	require.Equal(t, now, loaded.UpdatedAt)
}

func TestGetMissingNoteFails(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))

	// Act
	_, err := repo.Get(context.Background(), uuid.New())

	// Assert
	var failure *apperr.AppError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, domain.ErrNoteNotFound.Code, failure.Code)
}

func TestUpdateChangesStoredNote(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))
	start := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	note := domain.NewNote("Old", "", start)
	require.NoError(t, repo.Create(context.Background(), note))

	// Act
	note.Update("New", "body", start.Add(time.Hour))
	err := repo.Update(context.Background(), note)

	// Assert
	require.NoError(t, err)
	loaded, err := repo.Get(context.Background(), note.ID)
	require.NoError(t, err)
	require.Equal(t, "New", loaded.Title)
	require.Equal(t, "body", loaded.Body)
	require.Equal(t, start, loaded.CreatedAt)
	require.Equal(t, start.Add(time.Hour), loaded.UpdatedAt)
}

func TestUpdateMissingNoteFails(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))
	note := domain.NewNote("Ghost", "", time.Now())

	// Act
	err := repo.Update(context.Background(), note)

	// Assert
	var failure *apperr.AppError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, domain.ErrNoteNotFound.Code, failure.Code)
}

func TestDeleteRemovesNote(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))
	note := domain.NewNote("Doomed", "", time.Now())
	require.NoError(t, repo.Create(context.Background(), note))

	// Act
	err := repo.Delete(context.Background(), note.ID)

	// Assert
	require.NoError(t, err)
	_, err = repo.Get(context.Background(), note.ID)
	var failure *apperr.AppError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, domain.ErrNoteNotFound.Code, failure.Code)
}

func TestDeleteMissingNoteSucceeds(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))

	// Act
	err := repo.Delete(context.Background(), uuid.New())

	// Assert
	require.NoError(t, err)
}
