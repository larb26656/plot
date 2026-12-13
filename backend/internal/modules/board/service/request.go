package service

// CreateProjectInput is the writable payload for creating a Project.
type CreateProjectInput struct {
	Code string
	Name string
}

// CreateTaskInput is the writable payload for creating a Task.
type CreateTaskInput struct {
	ProjectCode     string
	ParentRef       string
	Title           string
	Description     string
	ExecutionTarget string
	BlockedBy       []string
}

// PatchTaskInput carries the optional Task fields a caller wants to change.
// Identifier and sequence are never writable.
type PatchTaskInput struct {
	Title           *string
	Description     *string
	Status          *string
	ExecutionTarget *string
	ParentRef       *string
	ReadyForAgent   *bool
	BlockedBy       []string
}

// TaskQuery describes the filter set accepted when listing Tasks.
type TaskQuery struct {
	ProjectRef string
	ParentRef  string
	Status     string
	Target     string
	Ready      *bool
	Blocked    *bool
	Query      string
}
