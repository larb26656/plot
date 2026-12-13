package service_test

import (
	"context"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/larb26656/plot/backend/internal/modules/board/domain"
	"github.com/larb26656/plot/backend/internal/modules/board/repository"
	"github.com/larb26656/plot/backend/internal/modules/board/service"
	"github.com/larb26656/plot/backend/internal/platform/apperr"
)

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

// fakeRepo is an in-memory Repository port for service unit tests.
type fakeRepo struct {
	projects map[uuid.UUID]*domain.Project
	tasks    map[uuid.UUID]*domain.Task
	blockers map[uuid.UUID][]uuid.UUID
	comments []domain.Comment
	audits   []domain.AuditEvent
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		projects: map[uuid.UUID]*domain.Project{},
		tasks:    map[uuid.UUID]*domain.Task{},
		blockers: map[uuid.UUID][]uuid.UUID{},
	}
}

func (f *fakeRepo) CreateProject(_ context.Context, project *domain.Project) error {
	for _, existing := range f.projects {
		if existing.Code == project.Code {
			return domain.ErrProjectCodeTaken.New("duplicate code")
		}
	}
	f.projects[project.ID] = project
	return nil
}

func (f *fakeRepo) GetProject(_ context.Context, id uuid.UUID) (*domain.Project, error) {
	project, ok := f.projects[id]
	if !ok {
		return nil, domain.ErrProjectNotFound.New("missing")
	}
	return project, nil
}

func (f *fakeRepo) GetProjectByCode(_ context.Context, code string) (*domain.Project, error) {
	for _, project := range f.projects {
		if project.Code == code {
			return project, nil
		}
	}
	return nil, domain.ErrProjectNotFound.New("missing")
}

func (f *fakeRepo) ListProjects(_ context.Context) ([]domain.Project, error) {
	return nil, nil
}

func (f *fakeRepo) NextSeq(_ context.Context, projectID uuid.UUID) (int, error) {
	max := 0
	for _, task := range f.tasks {
		if task.ProjectID == projectID && task.Seq > max {
			max = task.Seq
		}
	}
	return max + 1, nil
}

func (f *fakeRepo) CreateTask(_ context.Context, task *domain.Task) error {
	for _, existing := range f.tasks {
		if existing.Identifier == task.Identifier {
			return domain.ErrTaskIdentifierTaken.New("duplicate identifier")
		}
	}
	f.tasks[task.ID] = task
	return nil
}

func (f *fakeRepo) GetTask(_ context.Context, id uuid.UUID) (*domain.Task, error) {
	task, ok := f.tasks[id]
	if !ok {
		return nil, domain.ErrTaskNotFound.New("missing")
	}
	return task, nil
}

func (f *fakeRepo) GetTaskByIdentifier(_ context.Context, identifier string) (*domain.Task, error) {
	for _, task := range f.tasks {
		if task.Identifier == identifier {
			return task, nil
		}
	}
	return nil, domain.ErrTaskNotFound.New("missing")
}

func (f *fakeRepo) UpdateTask(_ context.Context, task *domain.Task) error {
	if _, ok := f.tasks[task.ID]; !ok {
		return domain.ErrTaskNotFound.New("missing")
	}
	stored := f.tasks[task.ID]
	// Identifier is immutable: keep whatever was stored.
	task.Identifier = stored.Identifier
	*f.tasks[task.ID] = *task
	return nil
}

func (f *fakeRepo) ListTasks(_ context.Context, filter repository.TaskFilter) ([]domain.Task, error) {
	out := []domain.Task{}
	for _, task := range f.tasks {
		if filter.ProjectID != nil && task.ProjectID != *filter.ProjectID {
			continue
		}
		if filter.ParentID != nil && (task.ParentID == nil || *task.ParentID != *filter.ParentID) {
			continue
		}
		if filter.Status != nil && task.Status != *filter.Status {
			continue
		}
		if filter.ExecutionTarget != nil && task.ExecutionTarget != *filter.ExecutionTarget {
			continue
		}
		if filter.ReadyForAgent != nil && task.ReadyForAgent != *filter.ReadyForAgent {
			continue
		}
		if filter.Blocked != nil {
			blocked := f.hasOpenBlocker(task.ID)
			if blocked != *filter.Blocked {
				continue
			}
		}
		if q := strings.ToLower(filter.Query); q != "" && !strings.Contains(
			strings.ToLower(task.Identifier+task.Title+task.Description), q) {
			continue
		}
		out = append(out, *task)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ProjectID == out[j].ProjectID {
			return out[i].Seq < out[j].Seq
		}
		return out[i].ProjectID.String() < out[j].ProjectID.String()
	})
	return out, nil
}

func (f *fakeRepo) SubtreeDepth(_ context.Context, taskID uuid.UUID) (int, error) {
	max := 1
	var walk func(id uuid.UUID, level int)
	walk = func(id uuid.UUID, level int) {
		if level > max {
			max = level
		}
		for _, task := range f.tasks {
			if task.ParentID != nil && *task.ParentID == id {
				walk(task.ID, level+1)
			}
		}
	}
	walk(taskID, 1)
	return max, nil
}

func (f *fakeRepo) ReplaceBlockers(_ context.Context, taskID uuid.UUID, blockerIDs []uuid.UUID) error {
	f.blockers[taskID] = blockerIDs
	return nil
}

func (f *fakeRepo) ListBlockers(_ context.Context, taskID uuid.UUID) ([]domain.Task, error) {
	out := []domain.Task{}
	for _, id := range f.blockers[taskID] {
		task, ok := f.tasks[id]
		if !ok {
			return nil, domain.ErrBlockerNotFound.New("missing blocker")
		}
		out = append(out, *task)
	}
	return out, nil
}

func (f *fakeRepo) hasOpenBlocker(taskID uuid.UUID) bool {
	for _, id := range f.blockers[taskID] {
		if task, ok := f.tasks[id]; ok && !task.Status.Closed() {
			return true
		}
	}
	return false
}

func (f *fakeRepo) CreateComment(_ context.Context, comment *domain.Comment) error {
	f.comments = append(f.comments, *comment)
	return nil
}

func (f *fakeRepo) ListComments(_ context.Context, taskID uuid.UUID) ([]domain.Comment, error) {
	out := []domain.Comment{}
	for _, comment := range f.comments {
		if comment.TaskID == taskID {
			out = append(out, comment)
		}
	}
	return out, nil
}

func (f *fakeRepo) CreateAuditEvent(_ context.Context, event *domain.AuditEvent) error {
	f.audits = append(f.audits, *event)
	return nil
}

func (f *fakeRepo) ListAuditEvents(_ context.Context, taskID uuid.UUID) ([]domain.AuditEvent, error) {
	out := []domain.AuditEvent{}
	for _, event := range f.audits {
		if event.TaskID == taskID {
			out = append(out, event)
		}
	}
	return out, nil
}

func TestCreateProjectNormalizesCode(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})

	// Act
	project, err := svc.CreateProject(context.Background(), service.CreateProjectInput{Code: " plot ", Name: "Plot"})

	// Assert
	require.NoError(t, err)
	require.Equal(t, "PLOT", project.Code)
	require.Equal(t, "Plot", project.Name)
}

func TestCreateProjectRejectsBadCode(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})

	// Act
	_, err := svc.CreateProject(context.Background(), service.CreateProjectInput{Code: "plot-1", Name: "Plot"})

	// Assert
	requireAppError(t, err, domain.ErrInvalidProject.Code)
}

func TestCreateProjectRejectsDuplicateCode(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "First"})
	require.NoError(t, err)

	// Act
	_, err = svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Second"})

	// Assert
	requireAppError(t, err, domain.ErrProjectCodeTaken.Code)
}

func TestCreateTaskAppliesDefaultsAndIdentifier(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)

	// Act
	task, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "First task", ExecutionTarget: "AGENT"})

	// Assert
	require.NoError(t, err)
	require.Equal(t, "PLOT-1", task.Task.Identifier)
	require.Equal(t, domain.StatusBacklog, task.Task.Status)
	require.Equal(t, domain.TargetAgent, task.Task.ExecutionTarget)
	require.False(t, task.Task.ReadyForAgent)
}

func TestCreateTaskSeqIsMonotonicAndDoesNotReuse(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	first, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "First"})
	require.NoError(t, err)

	// Act
	second, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Second"})

	// Assert
	require.NoError(t, err)
	require.Equal(t, "PLOT-1", first.Task.Identifier)
	require.Equal(t, "PLOT-2", second.Task.Identifier)
	require.NotEqual(t, first.Task.ID, second.Task.ID)
}

func TestCreateTaskRejectsUnknownProject(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})

	// Act
	_, err := svc.CreateTask(context.Background(), humanMutation, service.CreateTaskInput{ProjectCode: "GONE", Title: "Lost"})

	// Assert
	requireAppError(t, err, domain.ErrProjectNotFound.Code)
}

func TestCreateTaskNestedStaysWithinThreeLevels(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	top, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Top"})
	require.NoError(t, err)
	mid, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Mid", ParentRef: top.Task.Identifier})
	require.NoError(t, err)

	// Act: level 3 is the last allowed level
	bottom, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Bottom", ParentRef: mid.Task.Identifier})
	require.NoError(t, err)
	_, tooDeep := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Too deep", ParentRef: bottom.Task.Identifier})

	// Assert
	require.NoError(t, err)
	requireAppError(t, tooDeep, domain.ErrTaskDepth.Code)
}

func TestPatchCannotMoveTaskUnderItsOwnDescendant(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	top, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Top"})
	require.NoError(t, err)
	child, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Child", ParentRef: top.Task.Identifier})
	require.NoError(t, err)

	// Act: re-parent top under its own child would create a cycle
	_, err = svc.PatchTask(ctx, humanMutation, top.Task.Identifier, service.PatchTaskInput{ParentRef: &child.Task.Identifier})

	// Assert
	requireAppError(t, err, domain.ErrTaskCycle.Code)
}

func TestPatchCannotMoveSubtreeDeeperThanThree(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	top, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Top"})
	require.NoError(t, err)
	mid, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Mid", ParentRef: top.Task.Identifier})
	require.NoError(t, err)
	leaf, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Leaf", ParentRef: mid.Task.Identifier})
	require.NoError(t, err)
	other, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Other"})
	require.NoError(t, err)
	childOfOther, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Child of other", ParentRef: other.Task.Identifier})
	require.NoError(t, err)

	// Act: moving leaf (with no children) under a depth-2 parent is fine
	_, err = svc.PatchTask(ctx, humanMutation, leaf.Task.Identifier, service.PatchTaskInput{ParentRef: &childOfOther.Task.Identifier})
	require.NoError(t, err)

	// A task with children cannot go below level 3
	_, err = svc.PatchTask(ctx, humanMutation, top.Task.Identifier, service.PatchTaskInput{ParentRef: &childOfOther.Task.Identifier})

	// Assert
	requireAppError(t, err, domain.ErrTaskDepth.Code)
}

func TestPatchKeepsIdentifierImmutable(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	created, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Original"})
	require.NoError(t, err)

	// Act
	updated, err := svc.PatchTask(ctx, humanMutation, created.Task.Identifier, service.PatchTaskInput{Title: strPtr("Renamed")})

	// Assert
	require.NoError(t, err)
	require.Equal(t, "PLOT-1", updated.Task.Identifier)
	require.Equal(t, "Renamed", updated.Task.Title)
	require.Equal(t, created.Task.CreatedAt, updated.Task.CreatedAt)
}

func TestPatchHumanTaskCannotBecomeReady(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	created, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Human work"})
	require.NoError(t, err)
	require.True(t, created.Task.ExecutionTarget == domain.TargetHuman)

	// Act
	ready := true
	_, err = svc.PatchTask(ctx, humanMutation, created.Task.Identifier, service.PatchTaskInput{ReadyForAgent: &ready})

	// Assert
	requireAppError(t, err, domain.ErrInvalidTask.Code)
}

func TestPatchAgentTaskCanBecomeReady(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	created, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Agent work", ExecutionTarget: "AGENT"})
	require.NoError(t, err)

	// Act
	ready := true
	updated, err := svc.PatchTask(ctx, humanMutation, created.Task.Identifier, service.PatchTaskInput{ReadyForAgent: &ready})

	// Assert
	require.NoError(t, err)
	require.True(t, updated.Task.ReadyForAgent)
}

func TestPatchSwitchingTargetToHumanClearsReadiness(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	created, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Agent work", ExecutionTarget: "AGENT"})
	require.NoError(t, err)
	ready := true
	_, err = svc.PatchTask(ctx, humanMutation, created.Task.Identifier, service.PatchTaskInput{ReadyForAgent: &ready})
	require.NoError(t, err)
	human := string(domain.TargetHuman)

	// Act
	updated, err := svc.PatchTask(ctx, humanMutation, created.Task.Identifier, service.PatchTaskInput{ExecutionTarget: &human})

	// Assert
	require.NoError(t, err)
	require.Equal(t, domain.TargetHuman, updated.Task.ExecutionTarget)
	require.False(t, updated.Task.ReadyForAgent)
}

func TestReadinessDoesNotCascadeToChildren(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	parent, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Parent", ExecutionTarget: "AGENT"})
	require.NoError(t, err)
	child, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{
		ProjectCode: "PLOT", Title: "Child", ExecutionTarget: "AGENT", ParentRef: parent.Task.Identifier,
	})
	require.NoError(t, err)
	ready := true

	// Act
	updated, err := svc.PatchTask(ctx, humanMutation, parent.Task.Identifier, service.PatchTaskInput{ReadyForAgent: &ready})

	// Assert
	require.NoError(t, err)
	require.True(t, updated.Task.ReadyForAgent)
	children, err := svc.ListTasks(ctx, service.TaskQuery{ParentRef: parent.Task.Identifier})
	require.NoError(t, err)
	require.Len(t, children, 1)
	require.Equal(t, child.Task.Identifier, children[0].Task.Identifier)
	require.False(t, children[0].Task.ReadyForAgent)
}

func TestBlockedFilterResolvesWhenBlockerCloses(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	blocker, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Blocker"})
	require.NoError(t, err)
	blockedTask, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{
		ProjectCode: "PLOT", Title: "Waiting", BlockedBy: []string{blocker.Task.Identifier},
	})
	require.NoError(t, err)

	// Act: while the blocker is open the task counts as blocked
	blocked, err := svc.ListTasks(ctx, service.TaskQuery{Blocked: boolPtr(true)})
	require.NoError(t, err)
	require.Len(t, blocked, 1)
	require.Equal(t, blockedTask.Task.Identifier, blocked[0].Task.Identifier)

	// Closing (WONTFIX) the blocker releases the task
	done := string(domain.StatusWontfix)
	_, err = svc.PatchTask(ctx, humanMutation, blocker.Task.Identifier, service.PatchTaskInput{Status: &done})
	require.NoError(t, err)
	blocked, err = svc.ListTasks(ctx, service.TaskQuery{Blocked: boolPtr(true)})

	// Assert
	require.NoError(t, err)
	require.Empty(t, blocked)
}

func TestListTasksQuerySearchesIdentifierTitleAndDescription(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Add SSE channel", Description: "stream events live"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Unrelated"})
	require.NoError(t, err)

	// Act
	byTitle, err := svc.ListTasks(ctx, service.TaskQuery{Query: "sse"})
	require.NoError(t, err)
	byDescription, err := svc.ListTasks(ctx, service.TaskQuery{Query: "STREAM EVENTS"})
	byIdentifier, err2 := svc.ListTasks(ctx, service.TaskQuery{Query: "plot-1"})

	// Assert
	require.NoError(t, err)
	require.NoError(t, err2)
	require.Len(t, byTitle, 1)
	require.Len(t, byDescription, 1)
	require.Len(t, byIdentifier, 1)
}

func TestListTasksFiltersByStatusAndTargetAndReady(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	agentTask, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Agent", ExecutionTarget: "AGENT"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Human"})
	require.NoError(t, err)
	ready := true
	_, err = svc.PatchTask(ctx, humanMutation, agentTask.Task.Identifier, service.PatchTaskInput{ReadyForAgent: &ready})
	require.NoError(t, err)

	// Act
	agent, err := svc.ListTasks(ctx, service.TaskQuery{Target: "AGENT"})
	require.NoError(t, err)
	readyOnly, err := svc.ListTasks(ctx, service.TaskQuery{Ready: boolPtr(true)})
	require.NoError(t, err)
	inProgress, err := svc.ListTasks(ctx, service.TaskQuery{Status: "IN_PROGRESS"})

	// Assert
	require.NoError(t, err)
	require.Len(t, agent, 1)
	require.Len(t, readyOnly, 1)
	require.Empty(t, inProgress)
}

func requireAppError(t *testing.T, err error, code string) {
	t.Helper()
	var failure *apperr.AppError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, code, failure.Code)
}

// Mutation identities used by the tests: REST handlers pass the human via
// WEB_UI, the MCP adapter passes the agent via MCP.
var (
	humanMutation = service.Mutation{Actor: domain.ActorHuman, Via: domain.ViaWebUI}
	agentMutation = service.Mutation{Actor: domain.ActorAgent, Via: domain.ViaMCP}
)

func strPtr(v string) *string { return &v }

func boolPtr(v bool) *bool { return &v }

// fakeTransactor runs the work immediately without any ambient transaction,
// so AfterCommit hooks fire inline (mirrors the unit-test path).
type fakeTransactor struct{}

func (fakeTransactor) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func newBoardService(clock fixedClock) *service.Service {
	repo := newFakeRepo()
	return service.New(repo, repo, repo, fakeTransactor{}, &eventRecorder{}).WithClock(clock)
}

// newBoardServiceWithEvents builds a service whose broadcasts land in a
// recorder the test can inspect.
func newBoardServiceWithEvents(clock fixedClock) (*service.Service, *eventRecorder) {
	repo := newFakeRepo()
	recorder := &eventRecorder{}
	return service.New(repo, repo, repo, fakeTransactor{}, recorder).WithClock(clock), recorder
}

// auditsFor returns the audit events recorded for one task reference.
func auditsFor(t *testing.T, f *fakeRepo, ref string) []domain.AuditEvent {
	t.Helper()
	task, err := f.GetTaskByIdentifier(context.Background(), ref)
	require.NoError(t, err)
	out := []domain.AuditEvent{}
	for _, event := range f.audits {
		if event.TaskID == task.ID {
			out = append(out, event)
		}
	}
	return out
}

func TestCreateTaskEmitsTaskCreatedAudit(t *testing.T) {
	// Arrange
	f := newFakeRepo()
	svc := newBoardServiceWithRepo(f, fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)

	// Act
	_, err = svc.CreateTask(ctx, agentMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "First"})
	require.NoError(t, err)

	// Assert
	events := auditsFor(t, f, "PLOT-1")
	require.Len(t, events, 1)
	require.Equal(t, domain.AuditActionTaskCreated, events[0].Action)
	require.Equal(t, domain.ActorAgent, events[0].Actor)
	require.Equal(t, domain.ViaMCP, events[0].Via)
}

func TestPatchStatusEmitsStatusChangeAuditWithOldAndNew(t *testing.T) {
	// Arrange
	f := newFakeRepo()
	svc := newBoardServiceWithRepo(f, fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Work"})
	require.NoError(t, err)
	status := string(domain.StatusInProgress)

	// Act
	_, err = svc.PatchTask(ctx, agentMutation, "PLOT-1", service.PatchTaskInput{Status: &status})
	require.NoError(t, err)

	// Assert
	events := auditsFor(t, f, "PLOT-1")
	require.Len(t, events, 2) // task_created + status_change
	change := events[1]
	require.Equal(t, domain.AuditActionStatusChange, change.Action)
	require.Equal(t, "BACKLOG → IN_PROGRESS", change.Detail)
	require.Equal(t, domain.ActorAgent, change.Actor)
	require.Equal(t, domain.ViaMCP, change.Via)
}

func TestPatchReadyEmitsApprovedAndRevokedAudits(t *testing.T) {
	// Arrange
	f := newFakeRepo()
	svc := newBoardServiceWithRepo(f, fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Work", ExecutionTarget: "AGENT"})
	require.NoError(t, err)

	// Act
	ready := true
	_, err = svc.PatchTask(ctx, humanMutation, "PLOT-1", service.PatchTaskInput{ReadyForAgent: &ready})
	require.NoError(t, err)
	ready = false
	_, err = svc.PatchTask(ctx, humanMutation, "PLOT-1", service.PatchTaskInput{ReadyForAgent: &ready})
	require.NoError(t, err)

	// Assert
	events := auditsFor(t, f, "PLOT-1")
	require.Len(t, events, 3) // task_created + approved + revoked
	require.Equal(t, domain.AuditActionReadyApproved, events[1].Action)
	require.Equal(t, "ready: false → true", events[1].Detail)
	require.Equal(t, domain.AuditActionReadyRevoked, events[2].Action)
	require.Equal(t, "ready: true → false", events[2].Detail)
}

func TestPatchTargetEmitsTargetChangeAudit(t *testing.T) {
	// Arrange
	f := newFakeRepo()
	svc := newBoardServiceWithRepo(f, fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Work", ExecutionTarget: "AGENT"})
	require.NoError(t, err)
	target := string(domain.TargetHuman)

	// Act
	_, err = svc.PatchTask(ctx, humanMutation, "PLOT-1", service.PatchTaskInput{ExecutionTarget: &target})
	require.NoError(t, err)

	// Assert
	events := auditsFor(t, f, "PLOT-1")
	require.Len(t, events, 2)
	require.Equal(t, domain.AuditActionTargetChange, events[1].Action)
	require.Equal(t, "AGENT → HUMAN", events[1].Detail)
}

func TestPatchParentEmitsParentChangeAudit(t *testing.T) {
	// Arrange
	f := newFakeRepo()
	svc := newBoardServiceWithRepo(f, fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Parent"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Child"})
	require.NoError(t, err)
	parentRef := "PLOT-1"

	// Act: top-level → child of PLOT-1
	_, err = svc.PatchTask(ctx, humanMutation, "PLOT-2", service.PatchTaskInput{ParentRef: &parentRef})
	require.NoError(t, err)

	// Assert
	events := auditsFor(t, f, "PLOT-2")
	require.Len(t, events, 2)
	require.Equal(t, domain.AuditActionParentChange, events[1].Action)
	require.Equal(t, "— → PLOT-1", events[1].Detail)
}

func TestPatchBlockedByEmitsBlockedChangeAuditOnlyWhenSetDiffers(t *testing.T) {
	// Arrange
	f := newFakeRepo()
	svc := newBoardServiceWithRepo(f, fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Blocker"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Waiting"})
	require.NoError(t, err)

	// Act: add PLOT-1 as blocker
	_, err = svc.PatchTask(ctx, humanMutation, "PLOT-2", service.PatchTaskInput{BlockedBy: []string{"PLOT-1"}})
	require.NoError(t, err)
	afterAdd := auditsFor(t, f, "PLOT-2")

	// Re-sending the same set emits nothing further.
	_, err = svc.PatchTask(ctx, humanMutation, "PLOT-2", service.PatchTaskInput{BlockedBy: []string{"PLOT-1"}})
	require.NoError(t, err)
	afterRepeat := auditsFor(t, f, "PLOT-2")

	// Removing the blocker emits the reverse change.
	_, err = svc.PatchTask(ctx, humanMutation, "PLOT-2", service.PatchTaskInput{BlockedBy: []string{}})
	require.NoError(t, err)
	afterClear := auditsFor(t, f, "PLOT-2")

	// Assert
	require.Len(t, afterAdd, 2)
	require.Equal(t, domain.AuditActionBlockedChange, afterAdd[1].Action)
	require.Equal(t, "blockers: — → PLOT-1", afterAdd[1].Detail)
	require.Len(t, afterRepeat, 2)
	require.Len(t, afterClear, 3)
	require.Equal(t, "blockers: PLOT-1 → —", afterClear[2].Detail)
}

func TestPatchTitleAndDescriptionEmitTaskUpdatedAudits(t *testing.T) {
	// Arrange
	f := newFakeRepo()
	svc := newBoardServiceWithRepo(f, fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Old", Description: "before"})
	require.NoError(t, err)

	// Act
	_, err = svc.PatchTask(ctx, humanMutation, "PLOT-1", service.PatchTaskInput{Title: strPtr("New"), Description: strPtr("after")})
	require.NoError(t, err)

	// Assert
	events := auditsFor(t, f, "PLOT-1")
	require.Len(t, events, 3) // task_created + title + description
	require.Equal(t, domain.AuditActionTaskUpdated, events[1].Action)
	require.Equal(t, "title: Old → New", events[1].Detail)
	require.Equal(t, domain.AuditActionTaskUpdated, events[2].Action)
	require.Equal(t, "description updated", events[2].Detail)
}

func TestPatchWithNoEffectiveChangeEmitsNoAudit(t *testing.T) {
	// Arrange
	f := newFakeRepo()
	svc := newBoardServiceWithRepo(f, fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Same", ExecutionTarget: "AGENT"})
	require.NoError(t, err)
	sameTitle := "Same"
	sameStatus := string(domain.StatusBacklog)
	sameTarget := string(domain.TargetAgent)
	notReady := false

	// Act
	_, err = svc.PatchTask(ctx, humanMutation, "PLOT-1", service.PatchTaskInput{
		Title: &sameTitle, Status: &sameStatus, ExecutionTarget: &sameTarget, ReadyForAgent: &notReady,
	})
	require.NoError(t, err)

	// Assert
	events := auditsFor(t, f, "PLOT-1")
	require.Len(t, events, 1) // only task_created
	require.Equal(t, domain.AuditActionTaskCreated, events[0].Action)
}

func TestAddCommentStoresAuthorFromMutation(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Work"})
	require.NoError(t, err)

	// Act
	humanComment, err := svc.AddComment(ctx, humanMutation, "PLOT-1", "human note")
	require.NoError(t, err)
	agentComment, err := svc.AddComment(ctx, agentMutation, "PLOT-1", "agent note")
	require.NoError(t, err)

	// Assert
	require.Equal(t, domain.ActorHuman, humanComment.Author)
	require.Equal(t, domain.ActorAgent, agentComment.Author)
	comments, err := svc.ListComments(ctx, "PLOT-1")
	require.NoError(t, err)
	require.Len(t, comments, 2)
	require.Equal(t, "human note", comments[0].Body)
	require.Equal(t, domain.ActorHuman, comments[0].Author)
	require.Equal(t, domain.ActorAgent, comments[1].Author)
}

func TestAddCommentRecordsCommentAuditEvent(t *testing.T) {
	// Arrange
	f := newFakeRepo()
	svc := newBoardServiceWithRepo(f, fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Work"})
	require.NoError(t, err)

	// Act
	_, err = svc.AddComment(ctx, agentMutation, "PLOT-1", "agent note")
	require.NoError(t, err)

	// Assert
	events := auditsFor(t, f, "PLOT-1")
	require.Len(t, events, 2)
	require.Equal(t, domain.AuditActionComment, events[1].Action)
	require.Equal(t, domain.ActorAgent, events[1].Actor)
	require.Equal(t, domain.ViaMCP, events[1].Via)
}

func TestAddCommentRejectsBlankBody(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Work"})
	require.NoError(t, err)

	// Act
	_, err = svc.AddComment(ctx, humanMutation, "PLOT-1", "   ")

	// Assert
	requireAppError(t, err, "INVALID_COMMENT")
}

func TestListActivityMergesCommentsAndAuditChronologically(t *testing.T) {
	// Arrange
	f := newFakeRepo()
	svc := newBoardServiceWithRepo(f, fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	created, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Work"})
	require.NoError(t, err)
	taskID := created.Task.ID

	// Seed a mixed timeline: comment, audit, comment plus an excluded
	// comment-kind audit event.
	f.comments = []domain.Comment{
		*domain.NewComment(taskID, domain.ActorAgent, "agent note", time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)),
		*domain.NewComment(taskID, domain.ActorHuman, "human note", time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)),
	}
	f.audits = []domain.AuditEvent{
		*domain.NewAuditEvent(taskID, domain.ActorHuman, domain.ViaWebUI, domain.AuditActionComment, "", time.Date(2026, 12, 10, 10, 30, 0, 0, time.UTC)),
		*domain.NewAuditEvent(taskID, domain.ActorHuman, domain.ViaWebUI, domain.AuditActionStatusChange, "BACKLOG → TODO", time.Date(2026, 12, 10, 11, 0, 0, 0, time.UTC)),
	}

	// Act
	items, err := svc.ListActivity(ctx, "PLOT-1")
	require.NoError(t, err)

	// Assert
	require.Len(t, items, 3) // the comment-kind audit is not a feed entry
	require.Equal(t, "comment", items[0].Type)
	require.Equal(t, "agent note", items[0].Comment.Body)
	require.Equal(t, "audit", items[1].Type)
	require.Equal(t, domain.AuditActionStatusChange, items[1].Audit.Action)
	require.Equal(t, domain.ViaWebUI, items[1].Audit.Via)
	require.Equal(t, "comment", items[2].Type)
	require.Equal(t, "human note", items[2].Comment.Body)
}

func TestGetTaskDetailReturnsAncestorChainAndChildren(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Root"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Mid", ParentRef: "PLOT-1"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Leaf", ParentRef: "PLOT-2"})
	require.NoError(t, err)

	// Act
	detail, err := svc.GetTask(ctx, "PLOT-3")
	require.NoError(t, err)

	// Assert: ancestor chain runs root → parent, excluding the task itself.
	require.Len(t, detail.Ancestors, 2)
	require.Equal(t, "PLOT-1", detail.Ancestors[0].Identifier)
	require.Equal(t, "PLOT-2", detail.Ancestors[1].Identifier)
	require.Empty(t, detail.Children)

	top, err := svc.GetTask(ctx, "PLOT-1")
	require.NoError(t, err)
	require.Empty(t, top.Ancestors)
	require.Len(t, top.Children, 1)
	require.Equal(t, "PLOT-2", top.Children[0].Identifier)
}

func newBoardServiceWithRepo(f *fakeRepo, clock fixedClock) *service.Service {
	return service.New(f, f, f, fakeTransactor{}, &eventRecorder{}).WithClock(clock)
}

// newBoardServiceWithRepos builds a service over custom repository fakes.
func newBoardServiceWithRepos(projects repository.ProjectRepository, tasks repository.TaskRepository, activity repository.ActivityRepository, clock fixedClock) *service.Service {
	return service.New(projects, tasks, activity, fakeTransactor{}, &eventRecorder{}).WithClock(clock)
}

// eventRecorder is an in-memory EventPublisher for service unit tests.
type eventRecorder struct {
	mu     sync.Mutex
	events []domain.Event
}

func (r *eventRecorder) Publish(event domain.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
}

func (r *eventRecorder) all() []domain.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]domain.Event(nil), r.events...)
}

func TestCreateProjectBroadcastsProjectCreated(t *testing.T) {
	// Arrange
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	svc, recorder := newBoardServiceWithEvents(fixedClock{t: now})
	ctx := context.Background()

	// Act
	project, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)

	// Assert
	events := recorder.all()
	require.Len(t, events, 1)
	require.Equal(t, domain.EventKindProjectCreated, events[0].Kind)
	require.Equal(t, project.ID.String(), events[0].ProjectID)
	require.Equal(t, "PLOT", events[0].ProjectCode)
	require.Empty(t, events[0].TaskID)
	require.Empty(t, events[0].TaskIdentifier)
	require.Equal(t, domain.ActorHuman, events[0].Actor)
	require.Equal(t, domain.ViaWebUI, events[0].Via)
	require.Equal(t, now, events[0].At)
}

func TestEveryTaskMutationBroadcastsAnEvent(t *testing.T) {
	// Arrange
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	svc, recorder := newBoardServiceWithEvents(fixedClock{t: now})
	ctx := context.Background()
	project, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)

	// Act — one of every task mutation kind, through both surfaces.
	agentTask, err := svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Agent work", ExecutionTarget: "AGENT"})
	require.NoError(t, err)
	child, err := svc.CreateTask(ctx, agentMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Child", ParentRef: "PLOT-1"})
	require.NoError(t, err)

	_, err = svc.PatchTask(ctx, agentMutation, "PLOT-1", service.PatchTaskInput{Status: strPtr("IN_PROGRESS")})
	require.NoError(t, err)
	_, err = svc.PatchTask(ctx, humanMutation, "PLOT-1", service.PatchTaskInput{Title: strPtr("Renamed")})
	require.NoError(t, err)
	_, err = svc.PatchTask(ctx, humanMutation, "PLOT-1", service.PatchTaskInput{ReadyForAgent: boolPtr(true)})
	require.NoError(t, err)
	_, err = svc.PatchTask(ctx, agentMutation, "PLOT-1", service.PatchTaskInput{BlockedBy: []string{"PLOT-2"}})
	require.NoError(t, err)
	_, err = svc.PatchTask(ctx, humanMutation, "PLOT-2", service.PatchTaskInput{ParentRef: strPtr("")})
	require.NoError(t, err)
	_, err = svc.AddComment(ctx, agentMutation, "PLOT-1", "agent note")
	require.NoError(t, err)

	// Assert — one event per mutation, in order, covering every kind the
	// frontend hook invalidates on.
	kinds := make([]string, 0)
	for _, event := range recorder.all() {
		kinds = append(kinds, event.Kind)
	}
	require.Equal(t, []string{
		domain.EventKindProjectCreated,
		domain.AuditActionTaskCreated,
		domain.AuditActionTaskCreated,
		domain.AuditActionStatusChange,
		domain.AuditActionTaskUpdated,
		domain.AuditActionReadyApproved,
		domain.AuditActionBlockedChange,
		domain.AuditActionParentChange,
		domain.AuditActionComment,
	}, kinds)

	// Every event is scoped to the right project and task.
	events := recorder.all()
	require.Equal(t, project.ID.String(), events[0].ProjectID)
	require.Equal(t, "PLOT", events[1].ProjectCode)
	require.Equal(t, agentTask.Task.ID.String(), events[1].TaskID)
	require.Equal(t, "PLOT-1", events[1].TaskIdentifier)
	require.Equal(t, child.Task.ID.String(), events[2].TaskID)
	require.Equal(t, "PLOT-2", events[2].TaskIdentifier)

	// Caller identity mirrors the audit event: actor and via travel along.
	require.Equal(t, domain.ActorHuman, events[0].Actor)
	require.Equal(t, domain.ViaWebUI, events[0].Via)
	require.Equal(t, domain.ActorHuman, events[1].Actor)
	require.Equal(t, domain.ViaWebUI, events[1].Via)
	require.Equal(t, domain.ActorAgent, events[3].Actor)
	require.Equal(t, domain.ViaMCP, events[3].Via)
	require.Equal(t, domain.AuditActionReadyApproved, events[5].Kind)
	require.Equal(t, domain.AuditActionParentChange, events[7].Kind)
	require.Equal(t, "PLOT-2", events[7].TaskIdentifier)
	require.Equal(t, now, events[len(events)-1].At)
}

func TestFailedMutationBroadcastsNothing(t *testing.T) {
	// Arrange
	svc, recorder := newBoardServiceWithEvents(fixedClock{t: time.Now()})
	ctx := context.Background()

	// Act
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "plot-1", Name: "Bad"})
	requireAppError(t, err, domain.ErrInvalidProject.Code)

	// Assert
	require.Empty(t, recorder.all())
}

func TestPatchTaskRejectsHumanOnlyGatesForAgent(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, agentMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Agent work", ExecutionTarget: "AGENT"})
	require.NoError(t, err)
	done := string(domain.StatusDone)
	wontfix := string(domain.StatusWontfix)
	ready := true

	// Act / Assert: closing a task is human-only, readiness approval too.
	_, err = svc.PatchTask(ctx, agentMutation, "PLOT-1", service.PatchTaskInput{Status: &done})
	requireAppError(t, err, domain.ErrHumanOnlyChange.Code)
	_, err = svc.PatchTask(ctx, agentMutation, "PLOT-1", service.PatchTaskInput{Status: &wontfix})
	requireAppError(t, err, domain.ErrHumanOnlyChange.Code)
	_, err = svc.PatchTask(ctx, agentMutation, "PLOT-1", service.PatchTaskInput{ReadyForAgent: &ready})
	requireAppError(t, err, domain.ErrHumanOnlyChange.Code)

	// Non-closed statuses stay open to agents.
	inProgress := string(domain.StatusInProgress)
	_, err = svc.PatchTask(ctx, agentMutation, "PLOT-1", service.PatchTaskInput{Status: &inProgress})
	require.NoError(t, err)
}

func TestPatchTaskAllowsHumanOnlyGatesForHuman(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Agent work", ExecutionTarget: "AGENT"})
	require.NoError(t, err)
	done := string(domain.StatusDone)
	ready := true

	// Act
	updated, err := svc.PatchTask(ctx, humanMutation, "PLOT-1", service.PatchTaskInput{ReadyForAgent: &ready})
	require.NoError(t, err)
	require.True(t, updated.Task.ReadyForAgent)
	updated, err = svc.PatchTask(ctx, humanMutation, "PLOT-1", service.PatchTaskInput{Status: &done})
	require.NoError(t, err)

	// Assert
	require.Equal(t, domain.StatusDone, updated.Task.Status)
}

// identifierConflictRepo reports the repository-level identifier conflict on
// every CreateTask, standing in for a concurrent writer.
type identifierConflictRepo struct {
	*fakeRepo
}

func (r *identifierConflictRepo) CreateTask(context.Context, *domain.Task) error {
	return domain.ErrTaskIdentifierTaken.New("duplicate identifier")
}

func TestCreateTaskSurfacesIdentifierConflict(t *testing.T) {
	// Arrange
	svc := newBoardServiceWithRepos(&identifierConflictRepo{fakeRepo: newFakeRepo()}, &identifierConflictRepo{fakeRepo: newFakeRepo()}, &identifierConflictRepo{fakeRepo: newFakeRepo()}, fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)

	// Act
	_, err = svc.CreateTask(ctx, humanMutation, service.CreateTaskInput{ProjectCode: "PLOT", Title: "First"})

	// Assert
	requireAppError(t, err, domain.ErrTaskIdentifierTaken.Code)
}

func TestCreateProjectRecordsProjectScopedAuditEvent(t *testing.T) {
	// Arrange
	f := newFakeRepo()
	svc := newBoardServiceWithRepo(f, fixedClock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)})
	ctx := context.Background()

	// Act
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)

	// Assert: project-scoped actions are audited without a task (task_id nil).
	require.Len(t, f.audits, 1)
	require.Equal(t, domain.AuditActionProjectCreated, f.audits[0].Action)
	require.Equal(t, uuid.Nil, f.audits[0].TaskID)
	require.Equal(t, domain.ActorHuman, f.audits[0].Actor)
	require.Equal(t, domain.ViaWebUI, f.audits[0].Via)
}
