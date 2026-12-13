package domain

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ActorKind says whether an action was performed by a human or an agent,
// derived from the credential (JWT = human, API key = agent).
type ActorKind string

const (
	ActorHuman ActorKind = "HUMAN"
	ActorAgent ActorKind = "AGENT"
)

// ParseActorKind validates a raw actor kind string.
func ParseActorKind(raw string) (ActorKind, error) {
	switch actor := ActorKind(strings.ToUpper(strings.TrimSpace(raw))); actor {
	case ActorHuman, ActorAgent:
		return actor, nil
	default:
		return "", fmt.Errorf("unknown actor kind %q", raw)
	}
}

// Via names the surface a mutation came through.
type Via string

const (
	ViaWebUI Via = "WEB_UI"
	ViaMCP   Via = "MCP"
)

// ParseVia validates a raw via string.
func ParseVia(raw string) (Via, error) {
	switch via := Via(strings.ToUpper(strings.TrimSpace(raw))); via {
	case ViaWebUI, ViaMCP:
		return via, nil
	default:
		return "", fmt.Errorf("unknown via %q", raw)
	}
}

// Audit action names stored in audit_events.action.
const (
	AuditActionTaskCreated    = "task_created"
	AuditActionStatusChange   = "status_change"
	AuditActionReadyApproved  = "ready_approved"
	AuditActionReadyRevoked   = "ready_revoked"
	AuditActionTargetChange   = "target_change"
	AuditActionParentChange   = "parent_change"
	AuditActionBlockedChange  = "blocked_change"
	AuditActionTaskUpdated    = "task_updated"
	AuditActionComment        = "comment"
	AuditActionProjectCreated = "project_created"
)

// Comment is an immutable Markdown note attached to a Task.
type Comment struct {
	ID        uuid.UUID
	TaskID    uuid.UUID
	Author    ActorKind
	Body      string
	CreatedAt time.Time
}

// NewComment creates a Comment at now.
func NewComment(taskID uuid.UUID, author ActorKind, body string, now time.Time) *Comment {
	return &Comment{
		ID:        uuid.New(),
		TaskID:    taskID,
		Author:    author,
		Body:      body,
		CreatedAt: now.UTC(),
	}
}

// AuditEvent records one mutation: who did it, through which surface,
// and what changed (old→new when it applies).
type AuditEvent struct {
	ID        uuid.UUID
	TaskID    uuid.UUID
	Actor     ActorKind
	Via       Via
	Action    string
	Detail    string
	CreatedAt time.Time
}

// NewAuditEvent creates a Task-scoped AuditEvent at now.
func NewAuditEvent(taskID uuid.UUID, actor ActorKind, via Via, action, detail string, now time.Time) *AuditEvent {
	return &AuditEvent{
		ID:        uuid.New(),
		TaskID:    taskID,
		Actor:     actor,
		Via:       via,
		Action:    action,
		Detail:    detail,
		CreatedAt: now.UTC(),
	}
}
