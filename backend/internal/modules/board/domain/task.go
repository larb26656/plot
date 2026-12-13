package domain

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Status is one of the seven task states.
type Status string

const (
	StatusBacklog     Status = "BACKLOG"
	StatusTodo        Status = "TODO"
	StatusInProgress  Status = "IN_PROGRESS"
	StatusNeedsReview Status = "NEEDS_REVIEW"
	StatusDone        Status = "DONE"
	StatusNeedsInfo   Status = "NEEDS_INFO"
	StatusWontfix     Status = "WONTFIX"
)

// Statuses lists every valid Status value in board column order.
func Statuses() []Status {
	return []Status{
		StatusBacklog, StatusTodo, StatusInProgress, StatusNeedsReview,
		StatusDone, StatusNeedsInfo, StatusWontfix,
	}
}

// ParseStatus validates a raw status string.
func ParseStatus(raw string) (Status, error) {
	status := Status(strings.ToUpper(strings.TrimSpace(raw)))
	for _, valid := range Statuses() {
		if status == valid {
			return status, nil
		}
	}
	return "", fmt.Errorf("unknown status %q", raw)
}

// Closed reports whether the status closes a task: DONE or WONTFIX tasks
// stop blocking other tasks.
func (s Status) Closed() bool { return s == StatusDone || s == StatusWontfix }

// ExecutionTarget decides who executes a task: HUMAN or AGENT.
type ExecutionTarget string

const (
	TargetHuman ExecutionTarget = "HUMAN"
	TargetAgent ExecutionTarget = "AGENT"
)

// ParseExecutionTarget validates a raw execution target string.
func ParseExecutionTarget(raw string) (ExecutionTarget, error) {
	switch target := ExecutionTarget(strings.ToUpper(strings.TrimSpace(raw))); target {
	case TargetHuman, TargetAgent:
		return target, nil
	default:
		return "", fmt.Errorf("unknown execution target %q", raw)
	}
}

// Task is one unit of work inside a Project, referenced by a stable identifier.
type Task struct {
	ID              uuid.UUID
	ProjectID       uuid.UUID
	ParentID        *uuid.UUID
	Seq             int
	Identifier      string
	Title           string
	Description     string
	Status          Status
	ExecutionTarget ExecutionTarget
	ReadyForAgent   bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// NewTask creates a top-level Task with the spec defaults
// (BACKLOG / HUMAN / ready=false) at now.
func NewTask(projectID uuid.UUID, seq int, identifier, title, description string, target ExecutionTarget, now time.Time) *Task {
	return &Task{
		ID:              uuid.New(),
		ProjectID:       projectID,
		Seq:             seq,
		Identifier:      identifier,
		Title:           title,
		Description:     description,
		Status:          StatusBacklog,
		ExecutionTarget: target,
		ReadyForAgent:   false,
		CreatedAt:       now.UTC(),
		UpdatedAt:       now.UTC(),
	}
}

// SetStatus changes the status and stamps UpdatedAt at now.
func (t *Task) SetStatus(status Status, now time.Time) {
	t.Status = status
	t.UpdatedAt = now.UTC()
}

// SetReadyForAgent approves the task for agents; only AGENT tasks can be ready.
func (t *Task) SetReadyForAgent(ready bool, now time.Time) error {
	if ready && t.ExecutionTarget != TargetAgent {
		return ErrInvalidTask.New("only AGENT tasks can be ready for agent")
	}
	t.ReadyForAgent = ready
	t.UpdatedAt = now.UTC()
	return nil
}

// SetExecutionTarget changes the target and stamps UpdatedAt at now.
// A task that becomes HUMAN loses its agent readiness.
func (t *Task) SetExecutionTarget(target ExecutionTarget, now time.Time) {
	t.ExecutionTarget = target
	if target == TargetHuman {
		t.ReadyForAgent = false
	}
	t.UpdatedAt = now.UTC()
}

// SetParent points the task at a new parent; nil makes it top-level.
// The caller verifies cycles and depth before calling this.
func (t *Task) SetParent(parentID *uuid.UUID, now time.Time) {
	t.ParentID = parentID
	t.UpdatedAt = now.UTC()
}

// Rename replaces the title (and optionally the description) and stamps UpdatedAt.
func (t *Task) Rename(title, description string, now time.Time) {
	t.Title = title
	t.Description = description
	t.UpdatedAt = now.UTC()
}

// MaxDepth is the deepest allowed nesting level (top-level = 1).
const MaxDepth = 3

// ValidateParentChain enforces the nesting invariants for a parent change:
// the new parent must not be the task itself and must belong to the same
// project (taskID nil when creating a task, which has no descendants yet).
// chainDepth is the nesting level of the new parent (0 when top-level).
// subtreeDepth is the nesting height of the task's own subtree (1 when a leaf).
func ValidateParentChain(taskProject uuid.UUID, taskID *uuid.UUID, newParent *Task, chainDepth, subtreeDepth int) error {
	if newParent == nil {
		return nil
	}
	if taskID != nil && newParent.ID == *taskID {
		return ErrTaskCycle.New("a task cannot be its own parent")
	}
	if newParent.ProjectID != taskProject {
		return ErrInvalidTask.New("parent must belong to the same project")
	}
	if chainDepth+subtreeDepth > MaxDepth {
		return ErrTaskDepth.New("nesting deeper than 3 levels is not allowed")
	}
	return nil
}
