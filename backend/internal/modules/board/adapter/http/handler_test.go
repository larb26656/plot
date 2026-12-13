// Module-level HTTP integration for the board handler contract.
package http_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	boardhttp "github.com/larb26656/plot/backend/internal/modules/board/adapter/http"
	boardsqlite "github.com/larb26656/plot/backend/internal/modules/board/adapter/sqlite"
	boardsvc "github.com/larb26656/plot/backend/internal/modules/board/service"
	httpx "github.com/larb26656/plot/backend/internal/platform/http"
	"github.com/larb26656/plot/backend/internal/testkit"
)

func TestCreateAndListProjects(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)

	// Act
	created := testkit.DecodeSuccess[projectData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{
		"code": " plot ",
		"name": "Plot",
	}, http.StatusCreated))
	list := testkit.DecodeSuccess[projectListData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/projects", nil, http.StatusOK))

	// Assert
	require.Equal(t, "PLOT", created.Code)
	require.Equal(t, "Plot", created.Name)
	require.Len(t, list.Projects, 1)
	require.Equal(t, "PLOT", list.Projects[0].Code)
}

func TestCreateProjectRejectsDuplicateCode(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "First"}, http.StatusCreated)

	// Act
	response := testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Second"}, http.StatusConflict)

	// Assert
	failure := testkit.DecodeFailure(t, response)
	require.Equal(t, "PROJECT_CODE_TAKEN", failure.Code)
}

func TestCreateTaskAppliesDefaultsAndIdentifier(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"}, http.StatusCreated)

	// Act
	task := testkit.DecodeSuccess[taskData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{
		"title": "First task",
	}, http.StatusCreated))

	// Assert
	require.Equal(t, "PLOT-1", task.Identifier)
	require.Equal(t, "BACKLOG", task.Status)
	require.Equal(t, "HUMAN", task.Target)
	require.False(t, task.ReadyForAgent)
	require.Empty(t, task.Parent)
}

func TestCreateTaskWithParentAndTarget(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"}, http.StatusCreated)
	parent := testkit.DecodeSuccess[taskData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "Top"}, http.StatusCreated))

	// Act
	child := testkit.DecodeSuccess[taskData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{
		"title": "Child", "parent": "PLOT-1", "target": "AGENT",
	}, http.StatusCreated))

	// Assert
	require.Equal(t, "PLOT-2", child.Identifier)
	require.NotNil(t, child.Parent)
	require.Equal(t, parent.Identifier, *child.Parent)
	require.Equal(t, "AGENT", child.Target)
}

func TestGetTaskAcceptsIdentifierAndUUID(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"}, http.StatusCreated)
	created := testkit.DecodeSuccess[taskData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "Kept"}, http.StatusCreated))

	// Act
	byIdentifier := testkit.DecodeSuccess[taskData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/tasks/PLOT-1", nil, http.StatusOK))
	byUUID := testkit.DecodeSuccess[taskData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/tasks/"+created.ID, nil, http.StatusOK))

	// Assert
	require.Equal(t, created.Identifier, byIdentifier.Identifier)
	require.Equal(t, created.ID, byUUID.ID)
}

func TestGetMissingTaskReturnsNotFound(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)

	// Act
	response := testkit.Request(t, router, http.MethodGet, "/api/v1/tasks/NOPE-9", nil, http.StatusNotFound)

	// Assert
	failure := testkit.DecodeFailure(t, response)
	require.Equal(t, "TASK_NOT_FOUND", failure.Code)
}

func TestPatchTaskChangesFields(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"}, http.StatusCreated)
	created := testkit.DecodeSuccess[taskData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{
		"title": "Old", "description": "before",
	}, http.StatusCreated))

	// Act
	updated := testkit.DecodeSuccess[taskData](t, testkit.Request(t, router, http.MethodPatch, "/api/v1/tasks/PLOT-1", map[string]any{
		"title": "New", "status": "IN_PROGRESS", "target": "AGENT",
	}, http.StatusOK))

	// Assert
	require.Equal(t, created.ID, updated.ID)
	require.Equal(t, "PLOT-1", updated.Identifier)
	require.Equal(t, "New", updated.Title)
	require.Equal(t, "IN_PROGRESS", updated.Status)
	require.Equal(t, "AGENT", updated.Target)
}

func TestPatchIgnoresIdentifierChange(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"}, http.StatusCreated)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "First"}, http.StatusCreated)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "Second"}, http.StatusCreated)

	// Act: try to hijack another task's identifier — unknown fields are ignored
	updated := testkit.DecodeSuccess[taskData](t, testkit.Request(t, router, http.MethodPatch, "/api/v1/tasks/PLOT-1", map[string]any{
		"identifier": "PLOT-2", "seq": 99,
	}, http.StatusOK))

	// Assert
	require.Equal(t, "PLOT-1", updated.Identifier)
	require.Equal(t, 1, updated.Seq)
}

func TestPatchRejectsReadyOnHumanTask(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"}, http.StatusCreated)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "Human work"}, http.StatusCreated)

	// Act
	response := testkit.Request(t, router, http.MethodPatch, "/api/v1/tasks/PLOT-1", map[string]any{"ready_for_agent": true}, http.StatusBadRequest)

	// Assert
	failure := testkit.DecodeFailure(t, response)
	require.Equal(t, "INVALID_TASK", failure.Code)
}

func TestPatchAllowsReadyOnAgentTask(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"}, http.StatusCreated)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "Agent work", "target": "AGENT"}, http.StatusCreated)

	// Act
	updated := testkit.DecodeSuccess[taskData](t, testkit.Request(t, router, http.MethodPatch, "/api/v1/tasks/PLOT-1", map[string]any{"ready_for_agent": true}, http.StatusOK))

	// Assert
	require.True(t, updated.ReadyForAgent)
	require.True(t, updated.Blocked == false)
}

func TestPatchReparentRejectsCycle(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"}, http.StatusCreated)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "Top"}, http.StatusCreated)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "Child", "parent": "PLOT-1"}, http.StatusCreated)

	// Act
	response := testkit.Request(t, router, http.MethodPatch, "/api/v1/tasks/PLOT-1", map[string]any{"parent": "PLOT-2"}, http.StatusBadRequest)

	// Assert
	failure := testkit.DecodeFailure(t, response)
	require.Equal(t, "TASK_CYCLE", failure.Code)
}

func TestPatchBlockedByResolvesOnClosedBlocker(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"}, http.StatusCreated)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "Blocker"}, http.StatusCreated)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "Waiting", "blocked_by": []string{"PLOT-1"}}, http.StatusCreated)

	// Act: blocked while the blocker is open
	blockedList := testkit.DecodeSuccess[taskListData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/tasks?blocked=true", nil, http.StatusOK))
	require.Len(t, blockedList.Tasks, 1)
	require.Equal(t, "PLOT-2", blockedList.Tasks[0].Identifier)
	require.Equal(t, "PLOT-1", blockedList.Tasks[0].BlockedBy[0].Identifier)

	// WONTFIX closes the blocker
	testkit.Request(t, router, http.MethodPatch, "/api/v1/tasks/PLOT-1", map[string]any{"status": "WONTFIX"}, http.StatusOK)
	blockedList = testkit.DecodeSuccess[taskListData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/tasks?blocked=true", nil, http.StatusOK))

	// Assert
	require.Empty(t, blockedList.Tasks)
}

func TestListTasksFilters(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"}, http.StatusCreated)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "Add SSE channel", "description": "stream events live", "target": "AGENT"}, http.StatusCreated)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "Human work"}, http.StatusCreated)

	// Act
	statusList := testkit.DecodeSuccess[taskListData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/tasks?status=BACKLOG", nil, http.StatusOK))
	targetList := testkit.DecodeSuccess[taskListData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/tasks?target=AGENT", nil, http.StatusOK))
	queryList := testkit.DecodeSuccess[taskListData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/tasks?q=sse", nil, http.StatusOK))
	projectList := testkit.DecodeSuccess[taskListData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/tasks?project=PLOT", nil, http.StatusOK))
	missingProject := testkit.Request(t, router, http.MethodGet, "/api/v1/tasks?project=GONE", nil, http.StatusNotFound)

	// Assert
	require.Len(t, statusList.Tasks, 2)
	require.Len(t, targetList.Tasks, 1)
	require.Len(t, queryList.Tasks, 1)
	require.Equal(t, "PLOT-1", queryList.Tasks[0].Identifier)
	require.Len(t, projectList.Tasks, 2)
	require.Equal(t, http.StatusNotFound, missingProject.Code)
}

func newBoardRouter(t *testing.T) http.Handler {
	t.Helper()
	pool := testkit.NewDatabase(t)
	repo := boardsqlite.NewRepository(pool)
	svc := boardsvc.New(repo, repo, repo)
	r := httpx.NewRouter()
	handler := boardhttp.NewHandler(svc)
	handler.RegisterProjects(r.Group("/api/v1/projects"))
	handler.RegisterTasks(r.Group("/api/v1/tasks"))
	return r
}

type projectData struct {
	ID        string    `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type projectListData struct {
	Projects []projectData `json:"projects"`
}

type taskBlockerData struct {
	Identifier string `json:"identifier"`
	Status     string `json:"status"`
}

type taskData struct {
	ID            string            `json:"id"`
	Project       string            `json:"project"`
	Identifier    string            `json:"identifier"`
	Parent        *string           `json:"parent"`
	Seq           int               `json:"seq"`
	Title         string            `json:"title"`
	Status        string            `json:"status"`
	Target        string            `json:"target"`
	ReadyForAgent bool              `json:"ready_for_agent"`
	BlockedBy     []taskBlockerData `json:"blocked_by"`
	Blocked       bool              `json:"blocked"`
}

type taskListData struct {
	Tasks []taskData `json:"tasks"`
}
