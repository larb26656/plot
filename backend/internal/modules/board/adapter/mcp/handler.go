// Package mcp exposes the board to AI agents as MCP tools over
// Streamable HTTP. Tools call the board service directly — no REST
// round-trip — and always act as the AGENT caller via MCP.
package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/larb26656/plot/backend/internal/modules/board/domain"
	"github.com/larb26656/plot/backend/internal/modules/board/service"
)

// Handler exposes board MCP tools over Streamable HTTP.
type Handler struct {
	http.Handler
}

// NewServer builds a shared MCP server for board tools.
func NewServer() *mcp.Server {
	return mcp.NewServer(&mcp.Implementation{Name: "plot", Version: "v1.0.0"}, nil)
}

// NewStreamableHandler wraps an MCP server as a stateless Streamable HTTP
// handler that answers every request with plain JSON.
func NewStreamableHandler(server *mcp.Server) *Handler {
	return &Handler{
		Handler: mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
			return server
		}, &mcp.StreamableHTTPOptions{
			JSONResponse: true,
			Stateless:    true,
		}),
	}
}

// NewHandler builds a Streamable HTTP MCP handler with the board tools.
func NewHandler(svc *service.Service) *Handler {
	server := NewServer()
	RegisterTools(server, svc)
	return NewStreamableHandler(server)
}

// RegisterTools adds the board tools to server. Mutations made through these
// tools are attributed to the AGENT actor via MCP.
func RegisterTools(server *mcp.Server, svc *service.Service) {
	tools := &boardTools{svc: svc}

	// list_projects takes no parameters.
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_projects",
		Description: "List every project on the board.",
		InputSchema: &jsonschema.Schema{Type: "object", AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}}},
	}, tools.listProjects)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_tasks",
		Description: "List tasks matching optional filters. All filters combine; q is a case-insensitive substring match on identifier, title, and description.",
		InputSchema: &jsonschema.Schema{
			Type:                 "object",
			AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
			Properties: map[string]*jsonschema.Schema{
				"project": {Type: "string", Description: "Project code or id"},
				"parent":  {Type: "string", Description: "Parent task identifier or UUID"},
				"status": {Type: "string", Description: "Task status", Enum: []any{
					"BACKLOG", "TODO", "IN_PROGRESS", "NEEDS_REVIEW",
					"DONE", "NEEDS_INFO", "WONTFIX",
				}},
				"target":  {Type: "string", Description: "Execution target", Enum: []any{"HUMAN", "AGENT"}},
				"ready":   {Type: "boolean", Description: "Filter by ready_for_agent"},
				"blocked": {Type: "boolean", Description: "Filter by unresolved blockers"},
				"q":       {Type: "string", Description: "Case-insensitive search text"},
			},
		},
	}, tools.listTasks)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_task",
		Description: "Read one task by identifier or UUID with its full ancestor chain (root first), child tasks, and comments.",
		InputSchema: &jsonschema.Schema{
			Type:                 "object",
			AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
			Required:             []string{"task"},
			Properties: map[string]*jsonschema.Schema{
				"task": {Type: "string", Description: "Task identifier (e.g. PLOT-4) or UUID"},
			},
		},
	}, tools.getTask)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_task",
		Description: "Create a task in a project. New tasks start as BACKLOG for HUMAN by default; agent work sets target AGENT. Human-only gates (ready_for_agent, DONE, WONTFIX) are not settable here.",
		InputSchema: &jsonschema.Schema{
			Type:                 "object",
			AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
			Required:             []string{"project", "title"},
			Properties: map[string]*jsonschema.Schema{
				"project":     {Type: "string", Description: "Project code or id"},
				"title":       {Type: "string", Description: "Task title (at most 200 characters)"},
				"description": {Type: "string", Description: "GitHub Flavored Markdown body, including checklists"},
				"parent":      {Type: "string", Description: "Parent task identifier or UUID; omit for a top-level task"},
				"target":      {Type: "string", Description: "Execution target, default HUMAN", Enum: []any{"HUMAN", "AGENT"}},
				"blocked_by":  {Type: "array", Description: "Task identifiers or UUIDs that must resolve first", Items: &jsonschema.Schema{Type: "string"}},
			},
		},
	}, tools.createTask)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_task",
		Description: "Update an existing task by identifier or UUID. Status may move freely except DONE and WONTFIX, which only a human can set in the Web UI; ready_for_agent is likewise human-only and not settable.",
		InputSchema: &jsonschema.Schema{
			Type:                 "object",
			AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
			Required:             []string{"task"},
			Properties: map[string]*jsonschema.Schema{
				"task":        {Type: "string", Description: "Task identifier (e.g. PLOT-4) or UUID"},
				"title":       {Type: "string", Description: "New title (at most 200 characters)"},
				"description": {Type: "string", Description: "Replacement GitHub Flavored Markdown body"},
				"status": {Type: "string", Description: "New status (DONE and WONTFIX are human-only)", Enum: []any{
					"BACKLOG", "TODO", "IN_PROGRESS", "NEEDS_REVIEW", "NEEDS_INFO",
				}},
				"target":     {Type: "string", Description: "New execution target", Enum: []any{"HUMAN", "AGENT"}},
				"parent":     {Type: "string", Description: "New parent identifier or UUID; empty string detaches to top-level"},
				"blocked_by": {Type: "array", Description: "Replacement blocker identifiers or UUIDs; empty array clears blockers", Items: &jsonschema.Schema{Type: "string"}},
			},
		},
	}, tools.updateTask)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "add_comment",
		Description: "Append an immutable markdown comment to a task as the AGENT author.",
		InputSchema: &jsonschema.Schema{
			Type:                 "object",
			AdditionalProperties: &jsonschema.Schema{Not: &jsonschema.Schema{}},
			Required:             []string{"task", "body"},
			Properties: map[string]*jsonschema.Schema{
				"task": {Type: "string", Description: "Task identifier (e.g. PLOT-4) or UUID"},
				"body": {Type: "string", Description: "Markdown comment body"},
			},
		},
	}, tools.addComment)
}

var humanOnlyParam = domain.ErrInvalidTask.New("ready_for_agent can only be set by a human through the Web UI")

// boardTools wires the MCP tool handlers to the concrete board service.
type boardTools struct {
	svc *service.Service
}

// agentCaller attributes every MCP mutation to the AGENT via MCP.
func agentCaller() service.Mutation {
	return service.Mutation{Actor: domain.ActorAgent, Via: domain.ViaMCP}
}

// rejectHumanOnlyParams fails calls that try to sneak human-only fields past
// the tool schema (unknown properties are dropped by plain decoding).
func rejectHumanOnlyParams(req *mcp.CallToolRequest) error {
	var arguments map[string]any
	if len(req.Params.Arguments) > 0 {
		if err := json.Unmarshal(req.Params.Arguments, &arguments); err != nil {
			return domain.ErrInvalidTask.New("arguments must be a JSON object")
		}
	}
	if _, present := arguments["ready_for_agent"]; present {
		return humanOnlyParam
	}
	return nil
}

type projectOutput struct {
	ID        string    `json:"id" jsonschema:"Stable project id"`
	Code      string    `json:"code" jsonschema:"Immutable project code"`
	Name      string    `json:"name" jsonschema:"Project name"`
	CreatedAt time.Time `json:"created_at" jsonschema:"Creation time"`
	UpdatedAt time.Time `json:"updated_at" jsonschema:"Last update time"`
}

type projectsOutput struct {
	Projects []projectOutput `json:"projects" jsonschema:"Every project"`
}

type blockerOutput struct {
	Identifier string `json:"identifier" jsonschema:"Blocking task identifier"`
	Status     string `json:"status" jsonschema:"Blocking task status"`
}

type taskOutput struct {
	ID          string          `json:"id" jsonschema:"Stable task id"`
	Identifier  string          `json:"identifier" jsonschema:"Readable task identifier such as PLOT-4"`
	Parent      string          `json:"parent,omitempty" jsonschema:"Parent task identifier when nested"`
	Seq         int             `json:"seq" jsonschema:"Per-project sequence number"`
	Title       string          `json:"title" jsonschema:"Task title"`
	Description string          `json:"description" jsonschema:"GitHub Flavored Markdown body including checklists"`
	Status      string          `json:"status" jsonschema:"Task status"`
	Target      string          `json:"target" jsonschema:"Execution target: HUMAN or AGENT"`
	BlockedBy   []blockerOutput `json:"blocked_by" jsonschema:"Tasks blocking this one"`
	Blocked     bool            `json:"blocked" jsonschema:"True when a blocker is not DONE or WONTFIX"`
	CreatedAt   time.Time       `json:"created_at" jsonschema:"Creation time"`
	UpdatedAt   time.Time       `json:"updated_at" jsonschema:"Last update time"`
}

type tasksOutput struct {
	Tasks []taskOutput `json:"tasks" jsonschema:"Matching tasks"`
}

type commentOutput struct {
	ID        string    `json:"id" jsonschema:"Stable comment id"`
	Author    string    `json:"author" jsonschema:"Comment author: HUMAN or AGENT"`
	Body      string    `json:"body" jsonschema:"Markdown comment body"`
	CreatedAt time.Time `json:"created_at" jsonschema:"Creation time"`
}

type taskDetailOutput struct {
	Task      taskOutput      `json:"task" jsonschema:"The requested task"`
	Ancestors []taskOutput    `json:"ancestors" jsonschema:"Ancestor chain from root to immediate parent"`
	Children  []taskOutput    `json:"children" jsonschema:"Direct child tasks"`
	Comments  []commentOutput `json:"comments" jsonschema:"Task comments, oldest first"`
}

func (t *boardTools) listProjects(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, projectsOutput, error) {
	projects, err := t.svc.ListProjects(ctx)
	if err != nil {
		return nil, projectsOutput{}, err
	}
	out := projectsOutput{Projects: []projectOutput{}}
	for _, project := range projects {
		out.Projects = append(out.Projects, projectOutput{
			ID:        project.ID.String(),
			Code:      project.Code,
			Name:      project.Name,
			CreatedAt: project.CreatedAt,
			UpdatedAt: project.UpdatedAt,
		})
	}
	return nil, out, nil
}

type listTasksInput struct {
	Project string `json:"project,omitempty" jsonschema:"Project code or id"`
	Parent  string `json:"parent,omitempty" jsonschema:"Parent task identifier or UUID"`
	Status  string `json:"status,omitempty" jsonschema:"Task status"`
	Target  string `json:"target,omitempty" jsonschema:"Execution target"`
	Ready   *bool  `json:"ready,omitempty" jsonschema:"Filter by ready_for_agent"`
	Blocked *bool  `json:"blocked,omitempty" jsonschema:"Filter by unresolved blockers"`
	Query   string `json:"q,omitempty" jsonschema:"Case-insensitive search text"`
}

func (t *boardTools) listTasks(ctx context.Context, _ *mcp.CallToolRequest, in listTasksInput) (*mcp.CallToolResult, tasksOutput, error) {
	views, err := t.svc.ListTasks(ctx, service.TaskQuery{
		ProjectRef: in.Project,
		ParentRef:  in.Parent,
		Status:     in.Status,
		Target:     in.Target,
		Ready:      in.Ready,
		Blocked:    in.Blocked,
		Query:      in.Query,
	})
	if err != nil {
		return nil, tasksOutput{}, err
	}
	out := tasksOutput{Tasks: []taskOutput{}}
	for _, view := range views {
		out.Tasks = append(out.Tasks, toTaskOutput(view))
	}
	return nil, out, nil
}

type getTaskInput struct {
	Task string `json:"task" jsonschema:"Task identifier or UUID"`
}

func (t *boardTools) getTask(ctx context.Context, _ *mcp.CallToolRequest, in getTaskInput) (*mcp.CallToolResult, taskDetailOutput, error) {
	view, err := t.svc.GetTask(ctx, in.Task)
	if err != nil {
		return nil, taskDetailOutput{}, err
	}

	// Ancestor chain: walk parent identifiers up, then present root first.
	ancestors := []taskOutput{}
	current := view
	for current.ParentIdentifier != "" {
		parent, err := t.svc.GetTask(ctx, current.ParentIdentifier)
		if err != nil {
			return nil, taskDetailOutput{}, err
		}
		ancestors = append(ancestors, toTaskOutput(*parent))
		current = parent
	}
	for i, j := 0, len(ancestors)-1; i < j; i, j = i+1, j-1 {
		ancestors[i], ancestors[j] = ancestors[j], ancestors[i]
	}

	children, err := t.svc.ListTasks(ctx, service.TaskQuery{ParentRef: view.Task.Identifier})
	if err != nil {
		return nil, taskDetailOutput{}, err
	}
	childOutputs := []taskOutput{}
	for _, child := range children {
		childOutputs = append(childOutputs, toTaskOutput(child))
	}

	comments, err := t.svc.ListComments(ctx, view.Task.Identifier)
	if err != nil {
		return nil, taskDetailOutput{}, err
	}
	commentOutputs := []commentOutput{}
	for _, comment := range comments {
		commentOutputs = append(commentOutputs, commentOutput{
			ID:        comment.ID.String(),
			Author:    string(comment.Author),
			Body:      comment.Body,
			CreatedAt: comment.CreatedAt,
		})
	}

	return nil, taskDetailOutput{
		Task:      toTaskOutput(*view),
		Ancestors: ancestors,
		Children:  childOutputs,
		Comments:  commentOutputs,
	}, nil
}

type createTaskInput struct {
	Project     string   `json:"project" jsonschema:"Project code or id"`
	Title       string   `json:"title" jsonschema:"Task title"`
	Description string   `json:"description,omitempty" jsonschema:"Markdown body"`
	Parent      string   `json:"parent,omitempty" jsonschema:"Parent task identifier or UUID"`
	Target      string   `json:"target,omitempty" jsonschema:"Execution target, default HUMAN"`
	BlockedBy   []string `json:"blocked_by,omitempty" jsonschema:"Blocking task references"`
}

func (t *boardTools) createTask(ctx context.Context, req *mcp.CallToolRequest, in createTaskInput) (*mcp.CallToolResult, taskOutput, error) {
	if err := rejectHumanOnlyParams(req); err != nil {
		return nil, taskOutput{}, err
	}
	view, err := t.svc.CreateTask(ctx, agentCaller(), service.CreateTaskInput{
		ProjectCode:     in.Project,
		ParentRef:       in.Parent,
		Title:           in.Title,
		Description:     in.Description,
		ExecutionTarget: in.Target,
		BlockedBy:       in.BlockedBy,
	})
	if err != nil {
		return nil, taskOutput{}, err
	}
	return nil, toTaskOutput(*view), nil
}

type updateTaskInput struct {
	Task        string   `json:"task" jsonschema:"Task identifier or UUID"`
	Title       *string  `json:"title,omitempty" jsonschema:"New title"`
	Description *string  `json:"description,omitempty" jsonschema:"Replacement markdown body"`
	Status      *string  `json:"status,omitempty" jsonschema:"New status (DONE/WONTFIX are human-only)"`
	Target      *string  `json:"target,omitempty" jsonschema:"New execution target"`
	Parent      *string  `json:"parent,omitempty" jsonschema:"New parent; empty string detaches"`
	BlockedBy   []string `json:"blocked_by,omitempty" jsonschema:"Replacement blockers; empty clears"`
}

func (t *boardTools) updateTask(ctx context.Context, req *mcp.CallToolRequest, in updateTaskInput) (*mcp.CallToolResult, taskOutput, error) {
	if err := rejectHumanOnlyParams(req); err != nil {
		return nil, taskOutput{}, err
	}
	if in.Status != nil {
		if status, err := domain.ParseStatus(*in.Status); err == nil && status.Closed() {
			return nil, taskOutput{}, domain.ErrInvalidTask.New(
				"status " + *in.Status + " can only be set by a human through the Web UI")
		}
	}
	inPatch := service.PatchTaskInput{BlockedBy: in.BlockedBy}
	if in.Title != nil {
		inPatch.Title = in.Title
	}
	if in.Description != nil {
		inPatch.Description = in.Description
	}
	if in.Status != nil {
		inPatch.Status = in.Status
	}
	if in.Target != nil {
		inPatch.ExecutionTarget = in.Target
	}
	if in.Parent != nil {
		inPatch.ParentRef = in.Parent
	}
	view, err := t.svc.PatchTask(ctx, agentCaller(), in.Task, inPatch)
	if err != nil {
		return nil, taskOutput{}, err
	}
	return nil, toTaskOutput(*view), nil
}

type addCommentInput struct {
	Task string `json:"task" jsonschema:"Task identifier or UUID"`
	Body string `json:"body" jsonschema:"Markdown comment body"`
}

func (t *boardTools) addComment(ctx context.Context, _ *mcp.CallToolRequest, in addCommentInput) (*mcp.CallToolResult, commentOutput, error) {
	comment, err := t.svc.AddComment(ctx, agentCaller(), in.Task, in.Body)
	if err != nil {
		return nil, commentOutput{}, err
	}
	return nil, commentOutput{
		ID:        comment.ID.String(),
		Author:    string(comment.Author),
		Body:      comment.Body,
		CreatedAt: comment.CreatedAt,
	}, nil
}

func toTaskOutput(view service.TaskView) taskOutput {
	task := view.Task
	out := make([]blockerOutput, 0, len(view.Blockers))
	blocked := false
	for _, blocker := range view.Blockers {
		out = append(out, blockerOutput{
			Identifier: blocker.Identifier,
			Status:     string(blocker.Status),
		})
		if !blocker.Status.Closed() {
			blocked = true
		}
	}
	parent := ""
	if view.ParentIdentifier != "" {
		parent = view.ParentIdentifier
	}
	return taskOutput{
		ID:          task.ID.String(),
		Identifier:  task.Identifier,
		Parent:      parent,
		Seq:         task.Seq,
		Title:       task.Title,
		Description: task.Description,
		Status:      string(task.Status),
		Target:      string(task.ExecutionTarget),
		BlockedBy:   out,
		Blocked:     blocked,
		CreatedAt:   task.CreatedAt,
		UpdatedAt:   task.UpdatedAt,
	}
}
