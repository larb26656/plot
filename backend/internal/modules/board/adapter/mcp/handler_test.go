package mcp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	boardmcp "github.com/larb26656/plot/backend/internal/modules/board/adapter/mcp"
	boardsqlite "github.com/larb26656/plot/backend/internal/modules/board/adapter/sqlite"
	boarddomain "github.com/larb26656/plot/backend/internal/modules/board/domain"
	boardsvc "github.com/larb26656/plot/backend/internal/modules/board/service"
	httpx "github.com/larb26656/plot/backend/internal/platform/http"
	"github.com/larb26656/plot/backend/internal/platform/http/middleware"
	"github.com/larb26656/plot/backend/internal/platform/pubsub"
	"github.com/larb26656/plot/backend/internal/testkit"
	mcptest "github.com/larb26656/plot/backend/internal/testkit/mcp"
)

const (
	testJWTSecret = "jwt-test-secret"
	testAPIKey    = "mcp-test-key"
)

func newBoardServiceWithPool(t *testing.T) (*boardsvc.Service, *pubsub.Bus[boarddomain.Event]) {
	t.Helper()
	pool := testkit.NewDatabase(t)
	repo := boardsqlite.NewRepository(pool)
	bus := pubsub.NewBus[boarddomain.Event]()
	return boardsvc.New(repo, repo, repo, pool, bus), bus
}

func newBoardMCPHandler(t *testing.T) (http.Handler, *boardsvc.Service, *pubsub.Bus[boarddomain.Event]) {
	t.Helper()
	svc, bus := newBoardServiceWithPool(t)
	r := httpx.NewRouter()
	r.Any("/", middleware.Authenticate(testJWTSecret, testAPIKey), gin.WrapH(boardmcp.NewHandler(svc)))
	return r, svc, bus
}

// newBoardMCPSession connects a real MCP client session over Streamable HTTP
// with the API-key bearer token.
func newBoardMCPSession(t *testing.T) (*mcp.ClientSession, *boardsvc.Service, *pubsub.Bus[boarddomain.Event]) {
	t.Helper()
	handler, svc, bus := newBoardMCPHandler(t)
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)
	return mcptest.ConnectURL(t, httpServer.URL, testAPIKey), svc, bus
}

func seedProject(t *testing.T, svc *boardsvc.Service, code string) {
	t.Helper()
	_, err := svc.CreateProject(context.Background(), boardsvc.CreateProjectInput{Code: code, Name: code + " project"})
	require.NoError(t, err)
}

func callTool[T any](t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any) T {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      name,
		Arguments: arguments,
	})
	require.NoError(t, err)
	require.False(t, result.IsError, "tool %s failed: %v", name, result.Content)
	return mcptest.DecodeOutput[T](t, result)
}

func callFailingTool(t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any) string {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      name,
		Arguments: arguments,
	})
	if err != nil {
		return err.Error()
	}
	return mcptest.ErrorText(t, result)
}

func TestMCPExposesOnlyBoardTools(t *testing.T) {
	// Arrange
	session, _, _ := newBoardMCPSession(t)

	// Act
	names := mcptest.ToolNames(t, session)

	// Assert: no delete tool; audit events are not exposed.
	require.ElementsMatch(t, []string{
		"list_projects", "list_tasks", "get_task",
		"create_task", "update_task", "add_comment",
	}, names)
}

func TestMCPSessionRequiresBearer(t *testing.T) {
	// Arrange
	handler, _, _ := newBoardMCPHandler(t)
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)

	// Act
	recorder := httptest.NewRecorder()
	httpServer.Config.Handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/", nil))

	// Assert
	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}

func TestMCPCreateTaskAppliesSpecDefaults(t *testing.T) {
	// Arrange
	session, svc, _ := newBoardMCPSession(t)
	seedProject(t, svc, "PLOT")

	// Act
	agentTask := callTool[taskOut](t, session, "create_task", map[string]any{
		"project": "PLOT",
		"title":   "Agent work",
		"target":  "AGENT",
	})
	humanTask := callTool[taskOut](t, session, "create_task", map[string]any{
		"project": "PLOT",
		"title":   "Human work",
	})

	// Assert
	require.Equal(t, "PLOT-1", agentTask.Identifier)
	require.Equal(t, "BACKLOG", agentTask.Status)
	require.Equal(t, "AGENT", agentTask.Target)
	require.Equal(t, "PLOT-2", humanTask.Identifier)
	require.Equal(t, "BACKLOG", humanTask.Status)
	require.Equal(t, "HUMAN", humanTask.Target)
}

func TestMCPGetTaskReturnsAncestorsChildrenAndComments(t *testing.T) {
	// Arrange
	session, svc, _ := newBoardMCPSession(t)
	seedProject(t, svc, "PLOT")
	root := callTool[taskOut](t, session, "create_task", map[string]any{
		"project":     "PLOT",
		"title":       "Ship the release",
		"description": "Root requirement context",
	})
	mid := callTool[taskOut](t, session, "create_task", map[string]any{
		"project": "PLOT",
		"title":   "Implement the feature",
		"parent":  root.Identifier,
	})
	leaf := callTool[taskOut](t, session, "create_task", map[string]any{
		"project": "PLOT",
		"title":   "Write the tests",
		"parent":  mid.Identifier,
	})
	first := callTool[commentOut](t, session, "add_comment", map[string]any{
		"task": leaf.Identifier,
		"body": "Started",
	})

	// Act
	detail := callTool[taskDetailOut](t, session, "get_task", map[string]any{"task": leaf.Identifier})
	midDetail := callTool[taskDetailOut](t, session, "get_task", map[string]any{"task": mid.Identifier})

	// Assert: ancestor chain root → leaf includes descriptions.
	require.Len(t, detail.Ancestors, 2)
	require.Equal(t, root.Identifier, detail.Ancestors[0].Identifier)
	require.Equal(t, "Root requirement context", detail.Ancestors[0].Description)
	require.Equal(t, mid.Identifier, detail.Ancestors[1].Identifier)
	require.Equal(t, mid.Identifier, detail.Task.Parent)
	require.Empty(t, detail.Children)
	require.Len(t, detail.Comments, 1)
	require.Equal(t, "AGENT", detail.Comments[0].Author)
	require.Equal(t, "Started", detail.Comments[0].Body)
	require.Equal(t, first.ID, detail.Comments[0].ID)
	require.Len(t, midDetail.Children, 1)
	require.Equal(t, leaf.Identifier, midDetail.Children[0].Identifier)
}

func TestMCPListTasksAppliesFiltersAndSearch(t *testing.T) {
	// Arrange
	session, svc, _ := newBoardMCPSession(t)
	seedProject(t, svc, "PLOT")
	callTool[taskOut](t, session, "create_task", map[string]any{
		"project":     "PLOT",
		"title":       "Polish the board",
		"target":      "AGENT",
		"description": "kanban polish",
	})
	callTool[taskOut](t, session, "create_task", map[string]any{
		"project": "PLOT",
		"title":   "Write release notes",
	})
	// A human approves the agent task for work through the Web UI surface.
	_, err := svc.PatchTask(context.Background(), boardsvc.Mutation{}, "PLOT-1", boardsvc.PatchTaskInput{
		ReadyForAgent: boolPtr(true),
	})
	require.NoError(t, err)

	// Act
	byQuery := callTool[tasksOut](t, session, "list_tasks", map[string]any{"project": "PLOT", "q": "polish"})
	byTarget := callTool[tasksOut](t, session, "list_tasks", map[string]any{"project": "PLOT", "target": "AGENT"})
	byStatus := callTool[tasksOut](t, session, "list_tasks", map[string]any{"project": "PLOT", "status": "BACKLOG"})
	byReady := callTool[tasksOut](t, session, "list_tasks", map[string]any{"project": "PLOT", "ready": true})

	// Assert
	require.Len(t, byQuery.Tasks, 1)
	require.Equal(t, "PLOT-1", byQuery.Tasks[0].Identifier)
	require.Len(t, byTarget.Tasks, 1)
	require.Equal(t, "PLOT-1", byTarget.Tasks[0].Identifier)
	require.Len(t, byStatus.Tasks, 2)
	require.Len(t, byReady.Tasks, 1)
	require.Equal(t, "PLOT-1", byReady.Tasks[0].Identifier)
}

func TestMCPUpdateTaskMovesStatusUntilNeedsReview(t *testing.T) {
	// Arrange
	session, svc, _ := newBoardMCPSession(t)
	seedProject(t, svc, "PLOT")
	seed := callTool[taskOut](t, session, "create_task", map[string]any{
		"project": "PLOT", "title": "In flight", "target": "AGENT",
	})

	// Act
	moved := callTool[taskOut](t, session, "update_task", map[string]any{
		"task": seed.Identifier, "status": "NEEDS_REVIEW",
	})
	done := callFailingTool(t, session, "update_task", map[string]any{
		"task": seed.Identifier, "status": "DONE",
	})
	wontfix := callFailingTool(t, session, "update_task", map[string]any{
		"task": seed.Identifier, "status": "WONTFIX",
	})

	// Assert
	require.Equal(t, "NEEDS_REVIEW", moved.Status)
	require.Contains(t, done, "DONE")
	require.Contains(t, wontfix, "WONTFIX")
}

func TestMCPMutationsRejectHumanOnlyAttempts(t *testing.T) {
	// Arrange
	session, svc, _ := newBoardMCPSession(t)
	seedProject(t, svc, "PLOT")
	created := callTool[taskOut](t, session, "create_task", map[string]any{
		"project": "PLOT", "title": "Agent work", "target": "AGENT",
	})

	// Act
	readyOnCreate := callFailingTool(t, session, "create_task", map[string]any{
		"project": "PLOT", "title": "Sneaky", "ready_for_agent": true,
	})
	readyOnUpdate := callFailingTool(t, session, "update_task", map[string]any{
		"task": created.Identifier, "ready_for_agent": true,
	})

	// Assert
	require.Contains(t, readyOnCreate, "ready_for_agent")
	require.Contains(t, readyOnUpdate, "ready_for_agent")
}

func TestMCPAddCommentAuthorsAsAgent(t *testing.T) {
	// Arrange
	session, svc, _ := newBoardMCPSession(t)
	seedProject(t, svc, "PLOT")
	task := callTool[taskOut](t, session, "create_task", map[string]any{
		"project": "PLOT", "title": "Needs context",
	})

	// Act
	comment := callTool[commentOut](t, session, "add_comment", map[string]any{
		"task": task.Identifier, "body": "Question about scope",
	})
	detail := callTool[taskDetailOut](t, session, "get_task", map[string]any{"task": task.Identifier})

	// Assert
	require.Equal(t, "AGENT", comment.Author)
	require.Len(t, detail.Comments, 1)
	require.Equal(t, "Question about scope", detail.Comments[0].Body)
}

func TestMCPUnknownTaskReferenceFails(t *testing.T) {
	// Arrange
	session, _, _ := newBoardMCPSession(t)

	// Act
	notFound := callFailingTool(t, session, "get_task", map[string]any{"task": "PLOT-99"})

	// Assert
	require.Contains(t, notFound, "Task not found")
}

type toolSchema struct {
	Properties map[string]json.RawMessage `json:"properties"`
	Required   []string                   `json:"required"`
}

type statusSchema struct {
	Enum []string `json:"enum"`
}

// TestMCPToolSchemasOmitHumanOnlyFields is the spec contract: the forbidden
// fields never appear in any MCP input schema, so agents cannot set
// ready_for_agent or move a task to DONE/WONTFIX.
func TestMCPToolSchemasOmitHumanOnlyFields(t *testing.T) {
	// Arrange
	session, _, _ := newBoardMCPSession(t)

	// Act
	create := mcptest.RequireTool(t, session, "create_task")
	update := mcptest.RequireTool(t, session, "update_task")

	// Assert
	var createSchema, updateSchema toolSchema
	require.NoError(t, json.Unmarshal(mustMarshal(t, create.InputSchema), &createSchema))
	require.NoError(t, json.Unmarshal(mustMarshal(t, update.InputSchema), &updateSchema))

	for _, field := range []string{"ready_for_agent"} {
		require.NotContains(t, createSchema.Properties, field)
		require.NotContains(t, updateSchema.Properties, field)
	}

	var status statusSchema
	require.NoError(t, json.Unmarshal(updateSchema.Properties["status"], &status))
	require.NotContains(t, status.Enum, "DONE")
	require.NotContains(t, status.Enum, "WONTFIX")
	require.ElementsMatch(t, []string{"BACKLOG", "TODO", "IN_PROGRESS", "NEEDS_REVIEW", "NEEDS_INFO"}, status.Enum)
	require.ElementsMatch(t, []string{"project", "title"}, createSchema.Required)
	require.ElementsMatch(t, []string{"task"}, updateSchema.Required)
}

func mustMarshal(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	require.NoError(t, err)
	return raw
}

type taskOut struct {
	ID          string `json:"id"`
	Identifier  string `json:"identifier"`
	Parent      string `json:"parent,omitempty"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Target      string `json:"target"`
}

type tasksOut struct {
	Tasks []taskOut `json:"tasks"`
}

type commentOut struct {
	ID     string `json:"id"`
	Author string `json:"author"`
	Body   string `json:"body"`
}

type taskDetailOut struct {
	Task      taskOut      `json:"task"`
	Ancestors []taskOut    `json:"ancestors"`
	Children  []taskOut    `json:"children"`
	Comments  []commentOut `json:"comments"`
}

func boolPtr(v bool) *bool { return &v }

func TestMCPMutationBroadcastsAgentEvent(t *testing.T) {
	// Arrange
	session, svc, bus := newBoardMCPSession(t)
	seedProject(t, svc, "PLOT")
	sub := bus.Subscribe()
	defer sub.Close()

	// Act — an agent mutates a task through MCP.
	callTool[taskOut](t, session, "create_task", map[string]any{
		"project": "PLOT",
		"title":   "Agent work",
		"target":  "AGENT",
	})

	// Assert — the broadcast carries the agent identity and the fields the
	// frontend hook keys invalidation on.
	select {
	case event := <-sub.Events():
		require.Equal(t, boarddomain.AuditActionTaskCreated, event.Kind)
		require.Equal(t, "PLOT", event.ProjectCode)
		require.Equal(t, "PLOT-1", event.TaskIdentifier)
		require.Equal(t, boarddomain.ActorAgent, event.Actor)
		require.Equal(t, boarddomain.ViaMCP, event.Via)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the MCP mutation broadcast")
	}
}
