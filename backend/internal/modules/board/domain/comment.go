package domain

import (
	"time"

	"github.com/google/uuid"
)

// Comment is an immutable note attached to one Task. Comments are never
// edited or deleted in v1.
type Comment struct {
	ID        uuid.UUID
	TaskID    uuid.UUID
	Author    ActorKind
	Body      string
	CreatedAt time.Time
}

// NewComment creates a Comment for taskID at now.
func NewComment(taskID uuid.UUID, author ActorKind, body string, now time.Time) *Comment {
	return &Comment{
		ID:        uuid.New(),
		TaskID:    taskID,
		Author:    author,
		Body:      body,
		CreatedAt: now.UTC(),
	}
}
