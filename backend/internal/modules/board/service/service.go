package service

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/larb26656/plot/backend/internal/modules/board/domain"
	"github.com/larb26656/plot/backend/internal/modules/board/repository"
)

// Clock supplies the current time for board timestamps.
type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now().UTC() }

// Service handles board invariants and persistence.
type Service struct {
	projects repository.ProjectRepository
	tasks    repository.TaskRepository
	comments repository.CommentRepository
	clock    Clock
}

func New(projects repository.ProjectRepository, tasks repository.TaskRepository, comments repository.CommentRepository) *Service {
	return &Service{projects: projects, tasks: tasks, comments: comments, clock: realClock{}}
}

// WithClock overrides the clock (tests).
func (s *Service) WithClock(clock Clock) *Service {
	return &Service{projects: s.projects, tasks: s.tasks, comments: s.comments, clock: clock}
}

var projectCodePattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,15}$`)

// CreateProject validates and stores a new Project. The code is set once
// and cannot change afterwards.
func (s *Service) CreateProject(ctx context.Context, in CreateProjectInput) (*domain.Project, error) {
	code := strings.ToUpper(strings.TrimSpace(in.Code))
	name := strings.TrimSpace(in.Name)
	switch {
	case code == "":
		return nil, domain.ErrInvalidProject.New("code is required")
	case len(code) > 16:
		return nil, domain.ErrInvalidProject.New("code must be at most 16 characters")
	case !projectCodePattern.MatchString(code):
		return nil, domain.ErrInvalidProject.New("code must start with a letter and contain only uppercase letters and digits")
	case name == "":
		return nil, domain.ErrInvalidProject.New("name is required")
	}

	if existing, err := s.projects.GetProjectByCode(ctx, code); err == nil && existing != nil {
		return nil, domain.ErrProjectCodeTaken.New("project code " + code + " is already in use")
	}
	project := domain.NewProject(code, name, s.clock.Now())
	if err := s.projects.CreateProject(ctx, project); err != nil {
		return nil, err
	}
	return project, nil
}

// ListProjects returns every Project ordered by creation.
func (s *Service) ListProjects(ctx context.Context) ([]domain.Project, error) {
	return s.projects.ListProjects(ctx)
}

// CreateTask validates and stores a new Task with the spec defaults
// (BACKLOG / ready=false) and a fresh per-project identifier.
func (s *Service) CreateTask(ctx context.Context, mutation Mutation, in CreateTaskInput) (*TaskView, error) {
	project, err := s.resolveProject(ctx, in.ProjectCode)
	if err != nil {
		return nil, err
	}
	target, err := executionTarget(in.ExecutionTarget)
	if err != nil {
		return nil, err
	}
	task, err := newTask(ctx, s, project, in, target)
	if err != nil {
		return nil, err
	}
	if err := s.tasks.CreateTask(ctx, task); err != nil {
		return nil, err
	}
	if err := s.applyBlockers(ctx, task, in.BlockedBy); err != nil {
		return nil, err
	}
	return singleTaskView(s, ctx, task)
}

func newTask(ctx context.Context, s *Service, project *domain.Project, in CreateTaskInput, target domain.ExecutionTarget) (*domain.Task, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, domain.ErrInvalidTask.New("title is required")
	}
	if len(title) > 200 {
		return nil, domain.ErrInvalidTask.New("title must be at most 200 characters")
	}

	var parent *domain.Task
	if in.ParentRef != "" {
		found, err := s.resolveTask(ctx, in.ParentRef)
		if err != nil {
			return nil, err
		}
		if found.ProjectID != project.ID {
			return nil, domain.ErrInvalidTask.New("parent must belong to the same project")
		}
		parent = found
	}

	if parent != nil {
		if err := domain.ValidateParentChain(project.ID, nil, parent, s.depthOf(ctx, parent), 1); err != nil {
			return nil, err
		}
	}

	seq, err := s.tasks.NextSeq(ctx, project.ID)
	if err != nil {
		return nil, err
	}
	task := domain.NewTask(project.ID, seq, project.Code+"-"+strconv.Itoa(seq), title, strings.TrimSpace(in.Description), target, s.clock.Now())
	if parent != nil {
		parentID := parent.ID
		task.SetParent(&parentID, s.clock.Now())
	}
	return task, nil
}

// TaskView is a Task plus derived display data: the parent identifier and
// the tasks blocking it.
type TaskView struct {
	Task             domain.Task
	ParentIdentifier string
	Blockers         []domain.Task
}

// GetTask returns one Task by UUID or identifier.
func (s *Service) GetTask(ctx context.Context, ref string) (*TaskView, error) {
	task, err := s.resolveTask(ctx, ref)
	if err != nil {
		return nil, err
	}
	return singleTaskView(s, ctx, task)
}

// PatchTask applies the supplied changes to one Task, enforcing every invariant:
// identifier stays immutable, HUMAN tasks cannot be ready, re-parenting
// prevents cycles and stays within three levels.
func (s *Service) PatchTask(ctx context.Context, mutation Mutation, ref string, in PatchTaskInput) (*TaskView, error) {
	task, err := s.resolveTask(ctx, ref)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()

	if in.Title != nil || in.Description != nil {
		title := task.Title
		if in.Title != nil {
			title = strings.TrimSpace(*in.Title)
			if title == "" {
				return nil, domain.ErrInvalidTask.New("title cannot be blank")
			}
			if len(title) > 200 {
				return nil, domain.ErrInvalidTask.New("title must be at most 200 characters")
			}
		}
		description := task.Description
		if in.Description != nil {
			description = strings.TrimSpace(*in.Description)
		}
		task.Rename(title, description, now)
	}

	if in.Status != nil {
		status, err := domain.ParseStatus(*in.Status)
		if err != nil {
			return nil, domain.ErrInvalidTask.New("unknown status " + *in.Status)
		}
		task.SetStatus(status, now)
	}

	if in.ExecutionTarget != nil {
		target, err := domain.ParseExecutionTarget(*in.ExecutionTarget)
		if err != nil {
			return nil, domain.ErrInvalidTask.New("unknown execution target " + *in.ExecutionTarget)
		}
		task.SetExecutionTarget(target, now)
	}

	if in.ParentRef != nil {
		if err := s.reparent(ctx, task, *in.ParentRef); err != nil {
			return nil, err
		}
	}

	if in.ReadyForAgent != nil {
		if err := task.SetReadyForAgent(*in.ReadyForAgent, now); err != nil {
			return nil, err
		}
	}

	if err := s.tasks.UpdateTask(ctx, task); err != nil {
		return nil, err
	}
	if in.BlockedBy != nil {
		if err := s.applyBlockers(ctx, task, in.BlockedBy); err != nil {
			return nil, err
		}
	}
	return singleTaskView(s, ctx, task)
}

func (s *Service) reparent(ctx context.Context, task *domain.Task, parentRef string) error {
	if parentRef == "" {
		task.SetParent(nil, s.clock.Now())
		return nil
	}
	parent, err := s.resolveTask(ctx, parentRef)
	if err != nil {
		return err
	}
	if s.wouldCycle(ctx, task.ID, parent) {
		return domain.ErrTaskCycle.New("parent must not be a descendant of the task")
	}
	chainDepth := s.depthOf(ctx, parent)
	subtree, err := s.tasks.SubtreeDepth(ctx, task.ID)
	if err != nil {
		return err
	}
	if err := domain.ValidateParentChain(task.ProjectID, &task.ID, parent, chainDepth, subtree); err != nil {
		return err
	}
	parentID := parent.ID
	task.SetParent(&parentID, s.clock.Now())
	return nil
}

// depthOf returns the nesting level of a task (1 for top-level), walking
// parents through the repository.
func (s *Service) depthOf(ctx context.Context, task *domain.Task) int {
	depth := 1
	current := task
	for current.ParentID != nil {
		depth++
		parent, err := s.tasks.GetTask(ctx, *current.ParentID)
		if err != nil {
			return depth
		}
		current = parent
	}
	return depth
}

// wouldCycle walks the ancestor chain of parent looking for taskID.
func (s *Service) wouldCycle(ctx context.Context, taskID uuid.UUID, parent *domain.Task) bool {
	current := parent
	for {
		if current.ID == taskID {
			return true
		}
		if current.ParentID == nil {
			return false
		}
		next, err := s.tasks.GetTask(ctx, *current.ParentID)
		if err != nil {
			return false
		}
		current = next
	}
}

// ListTasks returns Tasks matching the filter, per project and sequence.
func (s *Service) ListTasks(ctx context.Context, query TaskQuery) ([]TaskView, error) {
	filter := repository.TaskFilter{Query: query.Query}
	if query.ProjectRef != "" {
		project, err := s.resolveProject(ctx, query.ProjectRef)
		if err != nil {
			return nil, err
		}
		filter.ProjectID = &project.ID
	}
	if query.ParentRef != "" {
		parent, err := s.resolveTask(ctx, query.ParentRef)
		if err != nil {
			return nil, err
		}
		filter.ParentID = &parent.ID
	}
	if query.Status != "" {
		status, err := domain.ParseStatus(query.Status)
		if err != nil {
			return nil, domain.ErrInvalidTask.New("unknown status " + query.Status)
		}
		filter.Status = &status
	}
	if query.Target != "" {
		target, err := domain.ParseExecutionTarget(query.Target)
		if err != nil {
			return nil, domain.ErrInvalidTask.New("unknown execution target " + query.Target)
		}
		filter.ExecutionTarget = &target
	}
	filter.ReadyForAgent = query.Ready
	filter.Blocked = query.Blocked
	tasks, err := s.tasks.ListTasks(ctx, filter)
	if err != nil {
		return nil, err
	}
	return s.enrich(ctx, tasks, uuid.Nil)
}

func singleTaskView(s *Service, ctx context.Context, task *domain.Task) (*TaskView, error) {
	views, err := s.enrich(ctx, []domain.Task{*task}, task.ID)
	if err != nil || len(views) == 0 {
		return nil, err
	}
	return &views[0], nil
}

// enrich fills ParentIdentifier and Blockers for every task; tasks whose ID
// differs from only skip their blocker lookup.
func (s *Service) enrich(ctx context.Context, tasks []domain.Task, only uuid.UUID) ([]TaskView, error) {
	views := make([]TaskView, len(tasks))
	parentIDs := make(map[uuid.UUID]struct{})
	for i, task := range tasks {
		views[i] = TaskView{Task: task}
		if task.ParentID != nil {
			parentIDs[*task.ParentID] = struct{}{}
		}
	}
	parents := make(map[uuid.UUID]domain.Task, len(parentIDs))
	for id := range parentIDs {
		parent, err := s.tasks.GetTask(ctx, id)
		if err != nil {
			return nil, err
		}
		parents[id] = *parent
	}
	for i, task := range tasks {
		if task.ParentID != nil {
			views[i].ParentIdentifier = parents[*task.ParentID].Identifier
		}
		if only == uuid.Nil || task.ID == only {
			blockers, err := s.tasks.ListBlockers(ctx, task.ID)
			if err != nil {
				return nil, err
			}
			views[i].Blockers = blockers
		}
	}
	return views, nil
}

// ListBlockers returns the tasks blocking the given task, by UUID or identifier.
func (s *Service) ListBlockers(ctx context.Context, ref string) ([]domain.Task, error) {
	task, err := s.resolveTask(ctx, ref)
	if err != nil {
		return nil, err
	}
	return s.tasks.ListBlockers(ctx, task.ID)
}

// AddComment appends an immutable Comment to one Task. The comment author is
// the caller: AGENT comments come from MCP, HUMAN comments from the Web UI.
func (s *Service) AddComment(ctx context.Context, mutation Mutation, taskRef, body string) (*domain.Comment, error) {
	caller := mutation.normalized()
	commentBody := strings.TrimSpace(body)
	if commentBody == "" {
		return nil, domain.ErrInvalidTask.New("comment body is required")
	}
	task, err := s.resolveTask(ctx, taskRef)
	if err != nil {
		return nil, err
	}
	comment := domain.NewComment(task.ID, caller.Actor, commentBody, s.clock.Now())
	if err := s.comments.CreateComment(ctx, comment); err != nil {
		return nil, err
	}
	return comment, nil
}

// ListComments returns the comments of one Task, oldest first.
func (s *Service) ListComments(ctx context.Context, taskRef string) ([]domain.Comment, error) {
	task, err := s.resolveTask(ctx, taskRef)
	if err != nil {
		return nil, err
	}
	return s.comments.ListComments(ctx, task.ID)
}

func (s *Service) resolveProject(ctx context.Context, ref string) (*domain.Project, error) {
	if id, err := uuid.Parse(ref); err == nil {
		return s.projects.GetProject(ctx, id)
	}
	code := strings.ToUpper(strings.TrimSpace(ref))
	project, err := s.projects.GetProjectByCode(ctx, code)
	if err != nil {
		return nil, domain.ErrProjectNotFound.Wrap(err, "Project not found")
	}
	return project, nil
}

// resolveTask accepts a UUID or an identifier such as PLOT-4.
func (s *Service) resolveTask(ctx context.Context, ref string) (*domain.Task, error) {
	if id, err := uuid.Parse(ref); err == nil {
		return s.tasks.GetTask(ctx, id)
	}
	identifier := strings.TrimSpace(ref)
	if identifier == "" {
		return nil, domain.ErrInvalidTask.New("task reference is required")
	}
	task, err := s.tasks.GetTaskByIdentifier(ctx, identifier)
	if err != nil {
		return nil, domain.ErrTaskNotFound.Wrap(err, "Task not found")
	}
	return task, nil
}

func (s *Service) applyBlockers(ctx context.Context, task *domain.Task, refs []string) error {
	blockerIDs := make([]uuid.UUID, 0, len(refs))
	for _, ref := range refs {
		blocker, err := s.resolveTask(ctx, ref)
		if err != nil {
			return err
		}
		if blocker.ID == task.ID {
			return domain.ErrInvalidTask.New("a task cannot block itself")
		}
		blockerIDs = append(blockerIDs, blocker.ID)
	}
	return s.tasks.ReplaceBlockers(ctx, task.ID, blockerIDs)
}

func executionTarget(raw string) (domain.ExecutionTarget, error) {
	if raw == "" {
		return domain.TargetHuman, nil
	}
	target, err := domain.ParseExecutionTarget(raw)
	if err != nil {
		return "", domain.ErrInvalidTask.New("unknown execution target " + raw)
	}
	return target, nil
}
