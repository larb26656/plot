package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/larb26656/plot/backend/internal/modules/board/domain"
	"github.com/larb26656/plot/backend/internal/modules/board/repository"
	"github.com/larb26656/plot/backend/internal/platform/apperr"
	"github.com/larb26656/plot/backend/internal/testkit"
)

func TestProjectRoundTrip(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	project := domain.NewProject("PLOT", "Plot", now)
	ctx := context.Background()
	require.NoError(t, repo.CreateProject(ctx, project))

	// Act
	loaded, err := repo.GetProject(ctx, project.ID)

	// Assert
	require.NoError(t, err)
	require.Equal(t, "PLOT", loaded.Code)
	require.Equal(t, "Plot", loaded.Name)
	require.Equal(t, now, loaded.CreatedAt)
}

func TestProjectCodeIsUnique(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))
	ctx := context.Background()
	require.NoError(t, repo.CreateProject(ctx, domain.NewProject("PLOT", "First", time.Now())))

	// Act
	err := repo.CreateProject(ctx, domain.NewProject("PLOT", "Second", time.Now()))

	// Assert
	var failure *apperr.AppError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, domain.ErrProjectCodeTaken.Code, failure.Code)
}

func TestTaskIdentifierIsUnique(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))
	ctx := context.Background()
	project := domain.NewProject("PLOT", "Plot", time.Now())
	require.NoError(t, repo.CreateProject(ctx, project))
	first := domain.NewTask(project.ID, 1, "PLOT-1", "First", "", domain.TargetHuman, time.Now())
	require.NoError(t, repo.CreateTask(ctx, first))

	// Act
	duplicate := domain.NewTask(project.ID, 2, "PLOT-1", "Duplicate", "", domain.TargetHuman, time.Now())
	err := repo.CreateTask(ctx, duplicate)

	// Assert
	require.Error(t, err)
}

func TestNextSeqIsMonotonicPerProject(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))
	ctx := context.Background()
	plot := domain.NewProject("PLOT", "Plot", time.Now())
	myf := domain.NewProject("MYF", "My Feed", time.Now())
	require.NoError(t, repo.CreateProject(ctx, plot))
	require.NoError(t, repo.CreateProject(ctx, myf))
	require.NoError(t, repo.CreateTask(ctx, domain.NewTask(plot.ID, 1, "PLOT-1", "First", "", domain.TargetHuman, time.Now())))
	require.NoError(t, repo.CreateTask(ctx, domain.NewTask(plot.ID, 5, "PLOT-5", "Gapped", "", domain.TargetHuman, time.Now())))

	// Act
	nextPlot, err := repo.NextSeq(ctx, plot.ID)
	nextMyf, err2 := repo.NextSeq(ctx, myf.ID)

	// Assert
	require.NoError(t, err)
	require.NoError(t, err2)
	require.Equal(t, 6, nextPlot)
	require.Equal(t, 1, nextMyf)
}

func seedTaskBoard(t *testing.T, repo *Repository) (*domain.Project, []*domain.Task) {
	t.Helper()
	ctx := context.Background()
	project := domain.NewProject("PLOT", "Plot", time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC))
	require.NoError(t, repo.CreateProject(ctx, project))
	now := time.Now().UTC()

	top := domain.NewTask(project.ID, 1, "PLOT-1", "Add SSE channel", "stream events live", domain.TargetAgent, now)
	require.NoError(t, repo.CreateTask(ctx, top))
	parent := top.ID
	mid := domain.NewTask(project.ID, 2, "PLOT-2", "Board Web UI", "list and kanban", domain.TargetAgent, now)
	mid.SetParent(&parent, now)
	mid.SetStatus(domain.StatusTodo, now)
	require.NoError(t, repo.CreateTask(ctx, mid))
	human := domain.NewTask(project.ID, 3, "PLOT-3", "Approve naming", "", domain.TargetHuman, now)
	require.NoError(t, repo.CreateTask(ctx, human))

	require.NoError(t, top.SetReadyForAgent(true, now))
	require.NoError(t, repo.UpdateTask(ctx, top))
	require.NoError(t, repo.ReplaceBlockers(ctx, mid.ID, []uuid.UUID{top.ID}))
	return project, []*domain.Task{top, mid, human}
}

func TestListTasksFilters(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))
	ctx := context.Background()
	project, tasks := seedTaskBoard(t, repo)

	cases := []struct {
		name   string
		filter repository.TaskFilter
		want   []string
	}{
		{"project", repository.TaskFilter{ProjectID: &project.ID}, []string{"PLOT-1", "PLOT-2", "PLOT-3"}},
		{"parent", repository.TaskFilter{ParentID: &tasks[0].ID}, []string{"PLOT-2"}},
		{"status", repository.TaskFilter{Status: statusPtr(domain.StatusTodo)}, []string{"PLOT-2"}},
		{"target agent", repository.TaskFilter{ExecutionTarget: targetPtr(domain.TargetAgent)}, []string{"PLOT-1", "PLOT-2"}},
		{"target", repository.TaskFilter{ExecutionTarget: targetPtr(domain.TargetHuman)}, []string{"PLOT-3"}},
		{"ready true", repository.TaskFilter{ReadyForAgent: boolPtr2(true)}, []string{"PLOT-1"}},
		{"blocked", repository.TaskFilter{Blocked: boolPtr2(true)}, []string{"PLOT-2"}},
		{"unblocked", repository.TaskFilter{Blocked: boolPtr2(false)}, []string{"PLOT-1", "PLOT-3"}},
		{"query case-insensitive", repository.TaskFilter{Query: "SSE"}, []string{"PLOT-1"}},
		{"query description", repository.TaskFilter{Query: "kanban"}, []string{"PLOT-2"}},
	}

	for _, tc := range cases {
		// Act
		found, err := repo.ListTasks(ctx, tc.filter)

		// Assert
		require.NoError(t, err, tc.name)
		got := make([]string, 0, len(found))
		for _, task := range found {
			got = append(got, task.Identifier)
		}
		require.Equal(t, tc.want, got, tc.name)
	}
}

func TestSubtreeDepth(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))
	ctx := context.Background()
	project := domain.NewProject("PLOT", "Plot", time.Now())
	require.NoError(t, repo.CreateProject(ctx, project))
	now := time.Now().UTC()
	top := domain.NewTask(project.ID, 1, "PLOT-1", "Top", "", domain.TargetHuman, now)
	require.NoError(t, repo.CreateTask(ctx, top))
	parent := top.ID
	mid := domain.NewTask(project.ID, 2, "PLOT-2", "Mid", "", domain.TargetHuman, now)
	mid.SetParent(&parent, now)
	mid.SetStatus(domain.StatusTodo, now)
	require.NoError(t, repo.CreateTask(ctx, mid))
	grand := mid.ID
	leaf := domain.NewTask(project.ID, 3, "PLOT-3", "Leaf", "", domain.TargetHuman, now)
	leaf.SetParent(&grand, now)
	require.NoError(t, repo.CreateTask(ctx, leaf))

	// Act
	depthTop, err := repo.SubtreeDepth(ctx, top.ID)
	depthMid, err2 := repo.SubtreeDepth(ctx, mid.ID)
	depthLeaf, err3 := repo.SubtreeDepth(ctx, leaf.ID)

	// Assert
	require.NoError(t, err)
	require.NoError(t, err2)
	require.NoError(t, err3)
	require.Equal(t, 3, depthTop)
	require.Equal(t, 2, depthMid)
	require.Equal(t, 1, depthLeaf)
}

func TestReplaceBlockersSwapsTheSet(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))
	ctx := context.Background()
	project := domain.NewProject("PLOT", "Plot", time.Now())
	require.NoError(t, repo.CreateProject(ctx, project))
	now := time.Now().UTC()
	first := domain.NewTask(project.ID, 1, "PLOT-1", "First", "", domain.TargetHuman, now)
	second := domain.NewTask(project.ID, 2, "PLOT-2", "Second", "", domain.TargetHuman, now)
	waiting := domain.NewTask(project.ID, 3, "PLOT-3", "Waiting", "", domain.TargetHuman, now)
	for _, task := range []*domain.Task{first, second, waiting} {
		require.NoError(t, repo.CreateTask(ctx, task))
	}
	require.NoError(t, repo.ReplaceBlockers(ctx, waiting.ID, []uuid.UUID{first.ID}))

	// Act
	require.NoError(t, repo.ReplaceBlockers(ctx, waiting.ID, []uuid.UUID{second.ID}))
	blockers, err := repo.ListBlockers(ctx, waiting.ID)

	// Assert
	require.NoError(t, err)
	require.Len(t, blockers, 1)
	require.Equal(t, "PLOT-2", blockers[0].Identifier)
}

func TestGetMissingTaskFails(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))

	// Act
	_, err := repo.GetTask(context.Background(), uuid.New())

	// Assert
	var failure *apperr.AppError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, domain.ErrTaskNotFound.Code, failure.Code)
}

func statusPtr(s domain.Status) *domain.Status { return &s }

func targetPtr(x domain.ExecutionTarget) *domain.ExecutionTarget { return &x }

func boolPtr2(v bool) *bool { return &v }

func TestCommentRoundTripOrderedByCreated(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))
	_, tasks := seedTaskBoard(t, repo)
	ctx := context.Background()
	task := tasks[0]
	early := domain.NewComment(task.ID, domain.ActorAgent, "first", time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC))
	late := domain.NewComment(task.ID, domain.ActorHuman, "second", time.Date(2026, 12, 10, 11, 0, 0, 0, time.UTC))

	// Act
	require.NoError(t, repo.CreateComment(ctx, late))
	require.NoError(t, repo.CreateComment(ctx, early))
	comments, err := repo.ListComments(ctx, task.ID)

	// Assert
	require.NoError(t, err)
	require.Len(t, comments, 2)
	require.Equal(t, "first", comments[0].Body)
	require.Equal(t, domain.ActorAgent, comments[0].Author)
	require.Equal(t, domain.ActorHuman, comments[1].Author)
}

func TestAuditEventRoundTripOrderedByCreated(t *testing.T) {
	// Arrange
	repo := NewRepository(testkit.NewDatabase(t))
	_, tasks := seedTaskBoard(t, repo)
	ctx := context.Background()
	task := tasks[0]
	first := domain.NewAuditEvent(task.ID, domain.ActorHuman, domain.ViaWebUI, domain.AuditActionStatusChange, "BACKLOG → TODO", time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC))
	second := domain.NewAuditEvent(task.ID, domain.ActorAgent, domain.ViaMCP, domain.AuditActionReadyApproved, "ready: false → true", time.Date(2026, 12, 10, 11, 0, 0, 0, time.UTC))

	// Act
	require.NoError(t, repo.CreateAuditEvent(ctx, second))
	require.NoError(t, repo.CreateAuditEvent(ctx, first))
	events, err := repo.ListAuditEvents(ctx, task.ID)

	// Assert
	require.NoError(t, err)
	require.Len(t, events, 2)
	require.Equal(t, domain.AuditActionStatusChange, events[0].Action)
	require.Equal(t, domain.ViaWebUI, events[0].Via)
	require.Equal(t, domain.AuditActionReadyApproved, events[1].Action)
	require.Equal(t, domain.ViaMCP, events[1].Via)
}
