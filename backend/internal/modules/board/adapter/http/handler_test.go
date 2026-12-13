// Module-level HTTP integration for the board handler contract.
package http_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

	boardhttp "github.com/larb26656/plot/backend/internal/modules/board/adapter/http"
	boardsqlite "github.com/larb26656/plot/backend/internal/modules/board/adapter/sqlite"
	boarddomain "github.com/larb26656/plot/backend/internal/modules/board/domain"
	boardsvc "github.com/larb26656/plot/backend/internal/modules/board/service"
	"github.com/larb26656/plot/backend/internal/platform/database"
	httpx "github.com/larb26656/plot/backend/internal/platform/http"
	"github.com/larb26656/plot/backend/internal/platform/http/middleware"
	"github.com/larb26656/plot/backend/internal/platform/pubsub"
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
	byIdentifier := testkit.DecodeSuccess[taskDetailData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/tasks/PLOT-1", nil, http.StatusOK))
	byUUID := testkit.DecodeSuccess[taskDetailData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/tasks/"+created.ID, nil, http.StatusOK))

	// Assert
	require.Equal(t, created.Identifier, byIdentifier.Task.Identifier)
	require.Equal(t, created.ID, byUUID.Task.ID)
	require.Empty(t, byIdentifier.Ancestors)
	require.Empty(t, byIdentifier.Children)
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
	router, _ := newBoardRouterWithEvents(t)
	return router
}

// newBoardRouterWithEvents builds the router with the SSE route mounted and
// returns the broadcast bus so tests can observe or wait for events.
func newBoardRouterWithEvents(t *testing.T) (http.Handler, *pubsub.Bus[boarddomain.Event]) {
	t.Helper()
	pool := testkit.NewDatabase(t)
	repo := boardsqlite.NewRepository(pool)
	bus := pubsub.NewBus[boarddomain.Event]()
	svc := boardsvc.New(repo, repo, repo, pool, bus)
	r := httpx.NewRouter()
	handler := boardhttp.NewHandler(svc)
	handler.RegisterProjects(r.Group("/api/v1/projects"))
	handler.RegisterTasks(r.Group("/api/v1/tasks"))
	boardhttp.NewEventsHandler(bus).RegisterEvents(r.Group("/api/v1/events"))
	return r, bus
}

// newBoardRouterWithPool builds the default board router and returns its
// database pool for direct assertions on persisted rows.
func newBoardRouterWithPool(t *testing.T) (http.Handler, *database.Pool) {
	t.Helper()
	pool := testkit.NewDatabase(t)
	repo := boardsqlite.NewRepository(pool)
	bus := pubsub.NewBus[boarddomain.Event]()
	svc := boardsvc.New(repo, repo, repo, pool, bus)
	r := httpx.NewRouter()
	handler := boardhttp.NewHandler(svc)
	handler.RegisterProjects(r.Group("/api/v1/projects"))
	handler.RegisterTasks(r.Group("/api/v1/tasks"))
	boardhttp.NewEventsHandler(bus).RegisterEvents(r.Group("/api/v1/events"))
	return r, pool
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

type taskSummaryData struct {
	Identifier string `json:"identifier"`
	Title      string `json:"title"`
	Status     string `json:"status"`
}

type taskDetailData struct {
	Task      taskData          `json:"task"`
	Ancestors []taskSummaryData `json:"ancestors"`
	Children  []taskSummaryData `json:"children"`
}

type commentData struct {
	ID        string    `json:"id"`
	TaskID    string    `json:"task_id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type commentListData struct {
	Comments []commentData `json:"comments"`
}

type activityEventData struct {
	Type      string    `json:"type"`
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	Actor     string    `json:"actor"`
	Via       string    `json:"via"`
	Action    string    `json:"action"`
	Detail    string    `json:"detail"`
	CreatedAt time.Time `json:"created_at"`
}

type activityListData struct {
	Events []activityEventData `json:"events"`
}

func TestAddCommentStoresAuthorAndBody(t *testing.T) {
	// Arrange: the router has no auth middleware, so the REST default maps an
	// unknown credential to HUMAN.
	router := newBoardRouter(t)
	seedProjectAndTask(t, router)

	// Act
	comment := testkit.DecodeSuccess[commentData](t, testkit.Request(t, router, http.MethodPost, "/api/v1/tasks/PLOT-1/comments", map[string]string{
		"body": "first note",
	}, http.StatusCreated))

	// Assert
	require.NotEmpty(t, comment.ID)
	require.Equal(t, "HUMAN", comment.Author)
	require.Equal(t, "first note", comment.Body)
	list := testkit.DecodeSuccess[commentListData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/tasks/PLOT-1/comments", nil, http.StatusOK))
	require.Len(t, list.Comments, 1)
	require.Equal(t, "first note", list.Comments[0].Body)
}

func TestAddCommentRejectsBlankBody(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)
	seedProjectAndTask(t, router)

	// Act
	response := testkit.Request(t, router, http.MethodPost, "/api/v1/tasks/PLOT-1/comments", map[string]string{"body": "  "}, http.StatusBadRequest)

	// Assert
	failure := testkit.DecodeFailure(t, response)
	require.Equal(t, "INVALID_COMMENT", failure.Code)
}

func TestTaskDetailReturnsAncestorsAndChildren(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)
	seedProjectAndTask(t, router)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{
		"title": "Child", "parent": "PLOT-1",
	}, http.StatusCreated)

	// Act
	detail := testkit.DecodeSuccess[taskDetailData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/tasks/PLOT-2", nil, http.StatusOK))

	// Assert
	require.Len(t, detail.Ancestors, 1)
	require.Equal(t, "PLOT-1", detail.Ancestors[0].Identifier)
	require.Empty(t, detail.Children)

	root := testkit.DecodeSuccess[taskDetailData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/tasks/PLOT-1", nil, http.StatusOK))
	require.Empty(t, root.Ancestors)
	require.Len(t, root.Children, 1)
	require.Equal(t, "PLOT-2", root.Children[0].Identifier)
	require.Equal(t, "Child", root.Children[0].Title)
}

func TestActivityFeedMergesCommentsAndAuditsChronologically(t *testing.T) {
	// Arrange
	router := newBoardRouter(t)
	seedProjectAndTask(t, router)

	// Act: comment, then a status change, then another comment.
	testkit.Request(t, router, http.MethodPost, "/api/v1/tasks/PLOT-1/comments", map[string]string{"body": "first"}, http.StatusCreated)
	testkit.Request(t, router, http.MethodPatch, "/api/v1/tasks/PLOT-1", map[string]any{"status": "IN_PROGRESS"}, http.StatusOK)
	testkit.Request(t, router, http.MethodPost, "/api/v1/tasks/PLOT-1/comments", map[string]string{"body": "second"}, http.StatusCreated)

	// Assert
	feed := testkit.DecodeSuccess[activityListData](t, testkit.Request(t, router, http.MethodGet, "/api/v1/tasks/PLOT-1/activity", nil, http.StatusOK))
	require.Len(t, feed.Events, 4) // task_created audit + comment + status_change audit + comment
	require.Equal(t, "audit", feed.Events[0].Type)
	require.Equal(t, "task_created", feed.Events[0].Action)
	require.Equal(t, "comment", feed.Events[1].Type)
	require.Equal(t, "first", feed.Events[1].Body)
	require.Equal(t, "audit", feed.Events[2].Type)
	require.Equal(t, "status_change", feed.Events[2].Action)
	require.Equal(t, "BACKLOG → IN_PROGRESS", feed.Events[2].Detail)
	require.Equal(t, "WEB_UI", feed.Events[2].Via)
	require.Equal(t, "comment", feed.Events[3].Type)
	require.Equal(t, "second", feed.Events[3].Body)
}

func seedProjectAndTask(t *testing.T, router http.Handler) {
	t.Helper()
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"}, http.StatusCreated)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "Work"}, http.StatusCreated)
}

func TestEventsStreamBroadcastsMutationsOverSSE(t *testing.T) {
	// Arrange — router with the SSE route and a browser subscribed over
	// real HTTP.
	router, _ := newBoardRouterWithEvents(t)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v1/events", nil)
	require.NoError(t, err)
	response, err := server.Client().Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	require.Equal(t, http.StatusOK, response.StatusCode)
	require.Equal(t, "text/event-stream", response.Header.Get("Content-Type"))

	streamed := make(chan boarddomain.Event, 8)
	go func() {
		scanner := bufio.NewScanner(response.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), 64*1024)
		var payload []byte
		for scanner.Scan() {
			line := scanner.Bytes()
			switch {
			case bytes.HasPrefix(line, []byte("data: ")):
				payload = line[len("data: "):]
			case len(line) == 0 && payload != nil:
				var event boarddomain.Event
				if json.Unmarshal(payload, &event) == nil {
					streamed <- event
				}
				payload = nil
			}
		}
	}()

	// Act — mutate through REST while the stream is open.
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"}, http.StatusCreated)

	// Assert — the project_created broadcast reaches the browser.
	select {
	case event := <-streamed:
		require.Equal(t, boarddomain.EventKindProjectCreated, event.Kind)
		require.Equal(t, "PLOT", event.ProjectCode)
		require.NotEmpty(t, event.ProjectID)
		require.Equal(t, boarddomain.ViaWebUI, event.Via)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the SSE event")
	}
}

func TestEventsStreamCarriesTaskMutationForFrontendInvalidation(t *testing.T) {
	// Arrange
	router, _ := newBoardRouterWithEvents(t)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	seedProjectAndTask(t, router)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/v1/events", nil)
	require.NoError(t, err)
	response, err := server.Client().Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()

	streamed := make(chan boarddomain.Event, 8)
	go func() {
		scanner := bufio.NewScanner(response.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), 64*1024)
		var payload []byte
		for scanner.Scan() {
			line := scanner.Bytes()
			switch {
			case bytes.HasPrefix(line, []byte("data: ")):
				payload = line[len("data: "):]
			case len(line) == 0 && payload != nil:
				var event boarddomain.Event
				if json.Unmarshal(payload, &event) == nil {
					streamed <- event
				}
				payload = nil
			}
		}
	}()

	// Act — change status through REST (same code path as kanban drag).
	testkit.Request(t, router, http.MethodPatch, "/api/v1/tasks/PLOT-1", map[string]any{"status": "IN_PROGRESS"}, http.StatusOK)

	// Assert — the event carries everything the frontend hook keys on:
	// project code for the board keys, identifier for the detail page.
	select {
	case event := <-streamed:
		require.Equal(t, boarddomain.AuditActionStatusChange, event.Kind)
		require.Equal(t, "PLOT", event.ProjectCode)
		require.Equal(t, "PLOT-1", event.TaskIdentifier)
		require.NotEmpty(t, event.TaskID)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the SSE event")
	}
}

// newBoardRouterWithCredential mounts the board routes behind real
// Authenticate middleware so tests exercise the credential → actor mapping.
// It returns the router and the bearer token for the requested credential.
func newBoardRouterWithCredential(t *testing.T, credential middleware.CredentialKind) (http.Handler, string) {
	t.Helper()
	pool := testkit.NewDatabase(t)
	repo := boardsqlite.NewRepository(pool)
	bus := pubsub.NewBus[boarddomain.Event]()
	svc := boardsvc.New(repo, repo, repo, pool, bus)
	r := httpx.NewRouter()
	handler := boardhttp.NewHandler(svc)
	protected := r.Group("/api/v1")
	protected.Use(middleware.Authenticate("test-secret", "test-key"))
	handler.RegisterProjects(protected.Group("/projects"))
	handler.RegisterTasks(protected.Group("/tasks"))
	if credential == middleware.CredentialAPIKey {
		return r, "test-key"
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject: "plot-user",
	}).SignedString([]byte("test-secret"))
	require.NoError(t, err)
	return r, token
}

// requestWithCredential sends one JSON request with a Bearer credential.
func requestWithCredential(t *testing.T, handler http.Handler, token, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(t, err)
	request := httptest.NewRequest(method, path, bytes.NewReader(raw))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestPatchViaAPIKeyRejectsHumanOnlyGates(t *testing.T) {
	// Arrange: an API key caller is an AGENT, even over REST.
	router, token := newBoardRouterWithCredential(t, middleware.CredentialAPIKey)
	requestWithCredential(t, router, token, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"})
	require.Equal(t, http.StatusCreated, requestWithCredential(t, router, token, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "Agent work", "target": "AGENT"}).Code)

	// Act: the agent tries to close the task and to approve readiness.
	response := requestWithCredential(t, router, token, http.MethodPatch, "/api/v1/tasks/PLOT-1", map[string]any{"status": "DONE"})

	// Assert
	require.Equal(t, http.StatusForbidden, response.Code)
	failure := testkit.DecodeFailure(t, response)
	require.Equal(t, "HUMAN_ONLY_CHANGE", failure.Code)

	response = requestWithCredential(t, router, token, http.MethodPatch, "/api/v1/tasks/PLOT-1", map[string]any{"ready_for_agent": true})
	require.Equal(t, http.StatusForbidden, response.Code)
	require.Equal(t, "HUMAN_ONLY_CHANGE", testkit.DecodeFailure(t, response).Code)
}

func TestPatchViaJWTAllowsHumanOnlyGates(t *testing.T) {
	// Arrange: a JWT caller is a HUMAN over REST.
	router, token := newBoardRouterWithCredential(t, middleware.CredentialJWT)
	requestWithCredential(t, router, token, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"})
	require.Equal(t, http.StatusCreated, requestWithCredential(t, router, token, http.MethodPost, "/api/v1/projects/PLOT/tasks", map[string]any{"title": "Agent work", "target": "AGENT"}).Code)

	// Act
	response := requestWithCredential(t, router, token, http.MethodPatch, "/api/v1/tasks/PLOT-1", map[string]any{"ready_for_agent": true})
	require.Equal(t, http.StatusOK, response.Code)
	response = requestWithCredential(t, router, token, http.MethodPatch, "/api/v1/tasks/PLOT-1", map[string]any{"status": "DONE"})

	// Assert
	require.Equal(t, http.StatusOK, response.Code)
	updated := testkit.DecodeSuccess[taskData](t, response)
	require.Equal(t, "DONE", updated.Status)
	require.True(t, updated.ReadyForAgent)
}

func TestCreateProjectWritesProjectScopedAuditEvent(t *testing.T) {
	// Arrange
	router, pool := newBoardRouterWithPool(t)
	testkit.Request(t, router, http.MethodPost, "/api/v1/projects", map[string]string{"code": "PLOT", "name": "Plot"}, http.StatusCreated)

	// Act / Assert: the audit trail holds the project creation without a task.
	var count int
	require.NoError(t, pool.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM audit_events WHERE action = 'project_created' AND task_id IS NULL").Scan(&count))
	require.Equal(t, 1, count)
}
