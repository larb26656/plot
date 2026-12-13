package repository

import (
	"context"

	"github.com/google/uuid"

	"github.com/larb26656/plot/backend/internal/modules/notes/domain"
)

// Repository persists Notes.
type Repository interface {
	Create(ctx context.Context, note *domain.Note) error
	Get(ctx context.Context, id uuid.UUID) (*domain.Note, error)
	List(ctx context.Context) ([]domain.Note, error)
	Update(ctx context.Context, note *domain.Note) error
	Delete(ctx context.Context, id uuid.UUID) error
}
