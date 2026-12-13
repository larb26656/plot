package domain

import (
	"time"
)

// EventKindProjectCreated is broadcast when a new Project is created. It is
// not an audit action because Projects carry no audit events in v1.
const EventKindProjectCreated = "project_created"

// Event is one board mutation broadcast to realtime listeners (SSE).
//
// Kind reuses the audit action names — the service's audit choke point is
// also the broadcast choke point, so every mutation emits exactly the kinds
// the frontend hooks on. Task fields are empty for project-level events.
type Event struct {
	// ProjectID and ProjectCode identify the affected project. The code
	// lets the frontend invalidate keys that are built from the URL code
	// without consulting a cache.
	ProjectID   string `json:"project_id"`
	ProjectCode string `json:"project_code"`
	// TaskID and TaskIdentifier identify the affected task; empty for
	// project-level events. The identifier matches the detail page URL.
	TaskID         string `json:"task_id,omitempty"`
	TaskIdentifier string `json:"task_identifier,omitempty"`
	// Kind is an audit action name or EventKindProjectCreated.
	Kind string `json:"kind"`
	// Actor and Via mirror the audit event's caller identity.
	Actor ActorKind `json:"actor"`
	Via   Via       `json:"via"`
	// At is when the mutation happened.
	At time.Time `json:"at"`
}

// NewEvent builds the broadcast for one mutation. task may be nil for
// project-level events.
func NewEvent(project *Project, task *Task, kind string, actor ActorKind, via Via, now time.Time) Event {
	event := Event{
		ProjectID:   project.ID.String(),
		ProjectCode: project.Code,
		Kind:        kind,
		Actor:       actor,
		Via:         via,
		At:          now,
	}
	if task != nil {
		event.TaskID = task.ID.String()
		event.TaskIdentifier = task.Identifier
	}
	return event
}
