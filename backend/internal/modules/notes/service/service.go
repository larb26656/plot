package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/larb26656/plot/backend/internal/modules/notes/domain"
	"github.com/larb26656/plot/backend/internal/modules/notes/repository"
)

// Clock supplies the current time for Note timestamps.
type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now().UTC() }

// Service handles Note validation and persistence.
type Service struct {
	repo  repository.Repository
	clock Clock
}

func New(repo repository.Repository) *Service {
	return &Service{repo: repo, clock: realClock{}}
}

// WithClock overrides the clock (tests).
func (s *Service) WithClock(clock Clock) *Service {
	s.clock = clock
	return s
}

// List returns every Note, newest first.
func (s *Service) List(ctx context.Context) ([]domain.Note, error) {
	notes, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	return notes, nil
}

// Get returns one Note by ID.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*domain.Note, error) {
	return s.repo.Get(ctx, id)
}

// Create validates and stores a new Note.
func (s *Service) Create(ctx context.Context, in NoteInput) (*domain.Note, error) {
	title, body, err := validate(in)
	if err != nil {
		return nil, err
	}
	note := domain.NewNote(title, body, s.clock.Now())
	if err := s.repo.Create(ctx, note); err != nil {
		return nil, err
	}
	return note, nil
}

// Update validates and replaces the title and body of an existing Note.
func (s *Service) Update(ctx context.Context, id uuid.UUID, in NoteInput) (*domain.Note, error) {
	title, body, err := validate(in)
	if err != nil {
		return nil, err
	}
	note, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	note.Update(title, body, s.clock.Now())
	if err := s.repo.Update(ctx, note); err != nil {
		return nil, err
	}
	return note, nil
}

// Delete removes a Note. Missing Notes stay missing.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	return s.repo.Delete(ctx, id)
}

func validate(in NoteInput) (title string, body string, err error) {
	title = strings.TrimSpace(in.Title)
	if title == "" {
		return "", "", domain.ErrInvalidNote.New("title is required")
	}
	if len(title) > 200 {
		return "", "", domain.ErrInvalidNote.New("title must be at most 200 characters")
	}
	return title, strings.TrimSpace(in.Body), nil
}
