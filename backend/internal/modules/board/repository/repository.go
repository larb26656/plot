package repository

import (
	"context"

	"github.com/google/uuid"

	"github.com/larb26656/plot/backend/internal/modules/board/domain"
)

// TaskFilter narrows TaskList results.
type TaskFilter struct {
	// ProjectID restricts tasks to one project.
	ProjectID *uuid.UUID
	// ParentID restricts tasks to one parent.
	ParentID *uuid.UUID
	// Status restricts tasks to one status.
	Status *domain.Status
	// ExecutionTarget restricts tasks to HUMAN or AGENT.
	ExecutionTarget *domain.ExecutionTarget
	// ReadyForAgent filters by agent readiness.
	ReadyForAgent *bool
	// Blocked filters by whether the task still has unresolved blockers
	// (blockers that are not DONE or WONTFIX).
	Blocked *bool
	// Query matches identifier, title, and description case-insensitively.
	Query string
}

// ProjectRepository persists Projects.
type ProjectRepository interface {
	CreateProject(ctx context.Context, project *domain.Project) error
	GetProject(ctx context.Context, id uuid.UUID) (*domain.Project, error)
	GetProjectByCode(ctx context.Context, code string) (*domain.Project, error)
	ListProjects(ctx context.Context) ([]domain.Project, error)
}

// ActivityRepository persists Comments and AuditEvents.
type ActivityRepository interface {
	CreateComment(ctx context.Context, comment *domain.Comment) error
	ListComments(ctx context.Context, taskID uuid.UUID) ([]domain.Comment, error)
	CreateAuditEvent(ctx context.Context, event *domain.AuditEvent) error
	ListAuditEvents(ctx context.Context, taskID uuid.UUID) ([]domain.AuditEvent, error)
}

// TaskRepository persists Tasks and their blocker relations.
type TaskRepository interface {
	// NextSeq returns the next per-project monotonic sequence number
	// (gaps are allowed; sequences are never reused).
	NextSeq(ctx context.Context, projectID uuid.UUID) (int, error)
	CreateTask(ctx context.Context, task *domain.Task) error
	GetTask(ctx context.Context, id uuid.UUID) (*domain.Task, error)
	GetTaskByIdentifier(ctx context.Context, identifier string) (*domain.Task, error)
	UpdateTask(ctx context.Context, task *domain.Task) error
	ListTasks(ctx context.Context, filter TaskFilter) ([]domain.Task, error)
	// SubtreeDepth returns the nesting height of the task's subtree (1 for a leaf).
	SubtreeDepth(ctx context.Context, taskID uuid.UUID) (int, error)
	// ReplaceBlockers swaps the task's blocker set for blockerIDs.
	ReplaceBlockers(ctx context.Context, taskID uuid.UUID, blockerIDs []uuid.UUID) error
	// ListBlockers returns the tasks blocking the given task.
	ListBlockers(ctx context.Context, taskID uuid.UUID) ([]domain.Task, error)
}
