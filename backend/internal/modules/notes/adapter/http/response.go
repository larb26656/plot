package http

import (
	"time"

	"github.com/google/uuid"

	"github.com/larb26656/plot/backend/internal/modules/notes/domain"
)

type noteResponse struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toNoteResponse(note *domain.Note) noteResponse {
	return noteResponse{
		ID:        note.ID,
		Title:     note.Title,
		Body:      note.Body,
		CreatedAt: note.CreatedAt,
		UpdatedAt: note.UpdatedAt,
	}
}

type noteListResponse struct {
	Notes []noteResponse `json:"notes"`
}
