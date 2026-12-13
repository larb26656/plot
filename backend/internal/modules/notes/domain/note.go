package domain

import (
	"time"

	"github.com/google/uuid"
)

// Note is one saved Note with a title and an optional Markdown body.
type Note struct {
	ID        uuid.UUID
	Title     string
	Body      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewNote creates a Note at now.
func NewNote(title, body string, now time.Time) *Note {
	return &Note{
		ID:        uuid.New(),
		Title:     title,
		Body:      body,
		CreatedAt: now.UTC(),
		UpdatedAt: now.UTC(),
	}
}

// Update replaces the title and body and stamps UpdatedAt at now.
func (n *Note) Update(title, body string, now time.Time) {
	n.Title = title
	n.Body = body
	n.UpdatedAt = now.UTC()
}
