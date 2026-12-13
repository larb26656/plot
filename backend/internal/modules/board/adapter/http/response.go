package http

import (
	"time"

	"github.com/larb26656/plot/backend/internal/modules/board/domain"
	"github.com/larb26656/plot/backend/internal/modules/board/service"
)

type projectResponse struct {
	ID        string    `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toProjectResponse(project *domain.Project) projectResponse {
	return projectResponse{
		ID:        project.ID.String(),
		Code:      project.Code,
		Name:      project.Name,
		CreatedAt: project.CreatedAt,
		UpdatedAt: project.UpdatedAt,
	}
}

type projectListResponse struct {
	Projects []projectResponse `json:"projects"`
}

type taskBlockerResponse struct {
	Identifier string `json:"identifier"`
	Status     string `json:"status"`
}

type taskResponse struct {
	ID            string                `json:"id"`
	Project       string                `json:"project"`
	Identifier    string                `json:"identifier"`
	Parent        *string               `json:"parent,omitempty"`
	Seq           int                   `json:"seq"`
	Title         string                `json:"title"`
	Description   string                `json:"description"`
	Status        string                `json:"status"`
	Target        string                `json:"target"`
	ReadyForAgent bool                  `json:"ready_for_agent"`
	BlockedBy     []taskBlockerResponse `json:"blocked_by"`
	Blocked       bool                  `json:"blocked"`
	CreatedAt     time.Time             `json:"created_at"`
	UpdatedAt     time.Time             `json:"updated_at"`
}

type taskListResponse struct {
	Tasks []taskResponse `json:"tasks"`
}

func toTaskResponse(view service.TaskView) taskResponse {
	task := view.Task
	out := make([]taskBlockerResponse, 0, len(view.Blockers))
	blocked := false
	for _, blocker := range view.Blockers {
		out = append(out, taskBlockerResponse{
			Identifier: blocker.Identifier,
			Status:     string(blocker.Status),
		})
		if !blocker.Status.Closed() {
			blocked = true
		}
	}
	return taskResponse{
		ID:            task.ID.String(),
		Project:       task.ProjectID.String(),
		Identifier:    task.Identifier,
		Parent:        ptrOrNil(view.ParentIdentifier),
		Seq:           task.Seq,
		Title:         task.Title,
		Description:   task.Description,
		Status:        string(task.Status),
		Target:        string(task.ExecutionTarget),
		ReadyForAgent: task.ReadyForAgent,
		BlockedBy:     out,
		Blocked:       blocked,
		CreatedAt:     task.CreatedAt,
		UpdatedAt:     task.UpdatedAt,
	}
}

func ptrOrNil(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func errInvalidFilterValue(name string) error {
	return domain.ErrInvalidTask.New("filter " + name + " must be true or false")
}
