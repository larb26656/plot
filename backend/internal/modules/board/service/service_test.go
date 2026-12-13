package service_test

import (
	"context"
	"fmt"
	"sort"
	"strings"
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
	comments map[uuid.UUID][]*domain.Comment
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		projects: map[uuid.UUID]*domain.Project{},
		tasks:    map[uuid.UUID]*domain.Task{},
		blockers: map[uuid.UUID][]uuid.UUID{},
		comments: map[uuid.UUID][]*domain.Comment{},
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
			return fmt.Errorf("UNIQUE constraint failed: tasks.identifier")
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
	f.comments[comment.TaskID] = append(f.comments[comment.TaskID], comment)
	return nil
}

func (f *fakeRepo) ListComments(_ context.Context, taskID uuid.UUID) ([]domain.Comment, error) {
	out := []domain.Comment{}
	for _, comment := range f.comments[taskID] {
		out = append(out, *comment)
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
	task, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "First task", ExecutionTarget: "AGENT"})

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
	first, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "First"})
	require.NoError(t, err)

	// Act
	second, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Second"})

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
	_, err := svc.CreateTask(context.Background(), service.Mutation{}, service.CreateTaskInput{ProjectCode: "GONE", Title: "Lost"})

	// Assert
	requireAppError(t, err, domain.ErrProjectNotFound.Code)
}

func TestCreateTaskNestedStaysWithinThreeLevels(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	top, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Top"})
	require.NoError(t, err)
	mid, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Mid", ParentRef: top.Task.Identifier})
	require.NoError(t, err)

	// Act: level 3 is the last allowed level
	bottom, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Bottom", ParentRef: mid.Task.Identifier})
	require.NoError(t, err)
	_, tooDeep := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Too deep", ParentRef: bottom.Task.Identifier})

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
	top, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Top"})
	require.NoError(t, err)
	child, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Child", ParentRef: top.Task.Identifier})
	require.NoError(t, err)

	// Act: re-parent top under its own child would create a cycle
	_, err = svc.PatchTask(ctx, service.Mutation{}, top.Task.Identifier, service.PatchTaskInput{ParentRef: &child.Task.Identifier})

	// Assert
	requireAppError(t, err, domain.ErrTaskCycle.Code)
}

func TestPatchCannotMoveSubtreeDeeperThanThree(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	top, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Top"})
	require.NoError(t, err)
	mid, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Mid", ParentRef: top.Task.Identifier})
	require.NoError(t, err)
	leaf, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Leaf", ParentRef: mid.Task.Identifier})
	require.NoError(t, err)
	other, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Other"})
	require.NoError(t, err)
	childOfOther, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Child of other", ParentRef: other.Task.Identifier})
	require.NoError(t, err)

	// Act: moving leaf (with no children) under a depth-2 parent is fine
	_, err = svc.PatchTask(ctx, service.Mutation{}, leaf.Task.Identifier, service.PatchTaskInput{ParentRef: &childOfOther.Task.Identifier})
	require.NoError(t, err)

	// A task with children cannot go below level 3
	_, err = svc.PatchTask(ctx, service.Mutation{}, top.Task.Identifier, service.PatchTaskInput{ParentRef: &childOfOther.Task.Identifier})

	// Assert
	requireAppError(t, err, domain.ErrTaskDepth.Code)
}

func TestPatchKeepsIdentifierImmutable(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	created, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Original"})
	require.NoError(t, err)

	// Act
	updated, err := svc.PatchTask(ctx, service.Mutation{}, created.Task.Identifier, service.PatchTaskInput{Title: strPtr("Renamed")})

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
	created, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Human work"})
	require.NoError(t, err)
	require.True(t, created.Task.ExecutionTarget == domain.TargetHuman)

	// Act
	ready := true
	_, err = svc.PatchTask(ctx, service.Mutation{}, created.Task.Identifier, service.PatchTaskInput{ReadyForAgent: &ready})

	// Assert
	requireAppError(t, err, domain.ErrInvalidTask.Code)
}

func TestPatchAgentTaskCanBecomeReady(t *testing.T) {
	// Arrange
	svc := newBoardService(fixedClock{t: time.Now()})
	ctx := context.Background()
	_, err := svc.CreateProject(ctx, service.CreateProjectInput{Code: "PLOT", Name: "Plot"})
	require.NoError(t, err)
	created, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Agent work", ExecutionTarget: "AGENT"})
	require.NoError(t, err)

	// Act
	ready := true
	updated, err := svc.PatchTask(ctx, service.Mutation{}, created.Task.Identifier, service.PatchTaskInput{ReadyForAgent: &ready})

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
	created, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Agent work", ExecutionTarget: "AGENT"})
	require.NoError(t, err)
	ready := true
	_, err = svc.PatchTask(ctx, service.Mutation{}, created.Task.Identifier, service.PatchTaskInput{ReadyForAgent: &ready})
	require.NoError(t, err)
	human := string(domain.TargetHuman)

	// Act
	updated, err := svc.PatchTask(ctx, service.Mutation{}, created.Task.Identifier, service.PatchTaskInput{ExecutionTarget: &human})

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
	parent, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Parent", ExecutionTarget: "AGENT"})
	require.NoError(t, err)
	child, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{
		ProjectCode: "PLOT", Title: "Child", ExecutionTarget: "AGENT", ParentRef: parent.Task.Identifier,
	})
	require.NoError(t, err)
	ready := true

	// Act
	updated, err := svc.PatchTask(ctx, service.Mutation{}, parent.Task.Identifier, service.PatchTaskInput{ReadyForAgent: &ready})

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
	blocker, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Blocker"})
	require.NoError(t, err)
	blockedTask, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{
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
	_, err = svc.PatchTask(ctx, service.Mutation{}, blocker.Task.Identifier, service.PatchTaskInput{Status: &done})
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
	_, err = svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Add SSE channel", Description: "stream events live"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Unrelated"})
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
	agentTask, err := svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Agent", ExecutionTarget: "AGENT"})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, service.Mutation{}, service.CreateTaskInput{ProjectCode: "PLOT", Title: "Human"})
	require.NoError(t, err)
	ready := true
	_, err = svc.PatchTask(ctx, service.Mutation{}, agentTask.Task.Identifier, service.PatchTaskInput{ReadyForAgent: &ready})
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

func strPtr(v string) *string { return &v }

func boolPtr(v bool) *bool { return &v }

func newBoardService(clock fixedClock) *service.Service {
	repo := newFakeRepo()
	return service.New(repo, repo, repo).WithClock(clock)
}
