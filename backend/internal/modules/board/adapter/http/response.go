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

// taskSummaryResponse is the slim task shape used inside detail payloads.
type taskSummaryResponse struct {
	Identifier  string `json:"identifier"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Status      string `json:"status"`
	Target      string `json:"target"`
	Ready       bool   `json:"ready_for_agent"`
}

// taskDetailResponse is the task detail payload: the task itself plus its
// ancestor chain (root → parent) and child tasks.
type taskDetailResponse struct {
	Task      taskResponse          `json:"task"`
	Ancestors []taskSummaryResponse `json:"ancestors"`
	Children  []taskSummaryResponse `json:"children"`
}

func toTaskDetailResponse(view *service.TaskView) taskDetailResponse {
	return taskDetailResponse{
		Task:      toTaskResponse(*view),
		Ancestors: toTaskSummaries(view.Ancestors),
		Children:  toTaskSummaries(view.Children),
	}
}

func toTaskSummaries(tasks []domain.Task) []taskSummaryResponse {
	out := make([]taskSummaryResponse, 0, len(tasks))
	for _, task := range tasks {
		out = append(out, taskSummaryResponse{
			Identifier:  task.Identifier,
			Title:       task.Title,
			Description: task.Description,
			Status:      string(task.Status),
			Target:      string(task.ExecutionTarget),
			Ready:       task.ReadyForAgent,
		})
	}
	return out
}

type commentResponse struct {
	ID        string    `json:"id"`
	TaskID    string    `json:"task_id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

func toCommentResponse(comment *domain.Comment) commentResponse {
	return commentResponse{
		ID:        comment.ID.String(),
		TaskID:    comment.TaskID.String(),
		Author:    string(comment.Author),
		Body:      comment.Body,
		CreatedAt: comment.CreatedAt,
	}
}

type commentListResponse struct {
	Comments []commentResponse `json:"comments"`
}

// activityEventResponse is one merged timeline entry: comment or audit.
// The fields outside the entry's type are empty.
type activityEventResponse struct {
	Type      string    `json:"type"`
	ID        string    `json:"id"`
	Author    string    `json:"author,omitempty"`
	Body      string    `json:"body,omitempty"`
	Actor     string    `json:"actor,omitempty"`
	Via       string    `json:"via,omitempty"`
	Action    string    `json:"action,omitempty"`
	Detail    string    `json:"detail,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type activityResponse struct {
	Events []activityEventResponse `json:"events"`
}

func toActivityResponse(items []service.ActivityItem) []activityEventResponse {
	out := make([]activityEventResponse, 0, len(items))
	for _, item := range items {
		switch {
		case item.Comment != nil:
			out = append(out, activityEventResponse{
				Type:      "comment",
				ID:        item.Comment.ID.String(),
				Author:    string(item.Comment.Author),
				Body:      item.Comment.Body,
				CreatedAt: item.Comment.CreatedAt,
			})
		case item.Audit != nil:
			out = append(out, activityEventResponse{
				Type:      "audit",
				ID:        item.Audit.ID.String(),
				Actor:     string(item.Audit.Actor),
				Via:       string(item.Audit.Via),
				Action:    item.Audit.Action,
				Detail:    item.Audit.Detail,
				CreatedAt: item.Audit.CreatedAt,
			})
		}
	}
	return out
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
