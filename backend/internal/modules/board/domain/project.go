package domain

import (
	"time"

	"github.com/google/uuid"
)

// Project groups tasks under an immutable code that prefixes every task identifier.
type Project struct {
	ID        uuid.UUID
	Code      string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewProject creates a Project at now.
func NewProject(code, name string, now time.Time) *Project {
	return &Project{
		ID:        uuid.New(),
		Code:      code,
		Name:      name,
		CreatedAt: now.UTC(),
		UpdatedAt: now.UTC(),
	}
}
