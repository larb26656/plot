package http

import (
	"strconv"

	"github.com/larb26656/plot/backend/internal/modules/board/service"
)

type createProjectRequest struct {
	Code string `json:"code" binding:"required"`
	Name string `json:"name" binding:"required"`
}

type createTaskRequest struct {
	ParentRef       string   `json:"parent"`
	Title           string   `json:"title" binding:"required"`
	Description     string   `json:"description"`
	ExecutionTarget string   `json:"target"`
	BlockedBy       []string `json:"blocked_by"`
}

// patchTaskRequest carries optional fields; absent fields keep their value.
type patchTaskRequest struct {
	Title           *string   `json:"title"`
	Description     *string   `json:"description"`
	Status          *string   `json:"status"`
	ExecutionTarget *string   `json:"target"`
	ParentRef       *string   `json:"parent"`
	ReadyForAgent   *bool     `json:"ready_for_agent"`
	BlockedBy       *[]string `json:"blocked_by"`
}

// createCommentRequest is the payload for adding an immutable Markdown comment.
type createCommentRequest struct {
	Body string `json:"body" binding:"required"`
}

type taskListQuery struct {
	Project string `form:"project"`
	Parent  string `form:"parent"`
	Status  string `form:"status"`
	Target  string `form:"target"`
	Ready   string `form:"ready"`
	Blocked string `form:"blocked"`
	Query   string `form:"q"`
}

func toTaskQuery(q taskListQuery) (service.TaskQuery, error) {
	out := service.TaskQuery{
		ProjectRef: q.Project,
		ParentRef:  q.Parent,
		Status:     q.Status,
		Target:     q.Target,
		Query:      q.Query,
	}
	if q.Ready != "" {
		ready, err := strconv.ParseBool(q.Ready)
		if err != nil {
			return out, errInvalidFilterValue("ready")
		}
		out.Ready = &ready
	}
	if q.Blocked != "" {
		blocked, err := strconv.ParseBool(q.Blocked)
		if err != nil {
			return out, errInvalidFilterValue("blocked")
		}
		out.Blocked = &blocked
	}
	return out, nil
}
