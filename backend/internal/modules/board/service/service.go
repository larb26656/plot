package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/larb26656/plot/backend/internal/modules/board/domain"
	"github.com/larb26656/plot/backend/internal/modules/board/repository"
	"github.com/larb26656/plot/backend/internal/platform/database"
)

// Clock supplies the current time for board timestamps.
type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now().UTC() }

// Service handles board invariants and persistence.
type Service struct {
	projects  repository.ProjectRepository
	tasks     repository.TaskRepository
	activity  repository.ActivityRepository
	db        database.Transactor
	publisher EventPublisher
	clock     Clock
}

// EventPublisher receives one broadcast per board mutation. *pubsub.Bus is
// the production implementation; tests record events with a fake.
type EventPublisher interface {
	Publish(event domain.Event)
}

func New(projects repository.ProjectRepository, tasks repository.TaskRepository, activity repository.ActivityRepository, db database.Transactor, publisher EventPublisher) *Service {
	return &Service{projects: projects, tasks: tasks, activity: activity, db: db, publisher: publisher, clock: realClock{}}
}

// WithClock overrides the clock (tests).
func (s *Service) WithClock(clock Clock) *Service {
	return &Service{projects: s.projects, tasks: s.tasks, activity: s.activity, db: s.db, publisher: s.publisher, clock: clock}
}

// Mutation identifies the caller of a board mutation: which kind of actor
// (HUMAN from a JWT, AGENT from an API key) and through which surface.
// REST handlers pass Via WEB_UI; the MCP adapter passes Via MCP.
type Mutation struct {
	Actor domain.ActorKind
	Via   domain.Via
}

// resolve fills unset fields with the caller defaults: Via falls back to
// WEB_UI (REST), and an unset Actor follows the surface (WEB_UI → HUMAN,
// MCP → AGENT).
func (m Mutation) resolve() Mutation {
	if m.Via == "" {
		m.Via = domain.ViaWebUI
	}
	if m.Actor == "" {
		if m.Via == domain.ViaMCP {
			m.Actor = domain.ActorAgent
		} else {
			m.Actor = domain.ActorHuman
		}
	}
	return m
}

func (m Mutation) auditEvent(taskID uuid.UUID, action, detail string, now time.Time) *domain.AuditEvent {
	return domain.NewAuditEvent(taskID, m.Actor, m.Via, action, detail, now)
}

var projectCodePattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,15}$`)

// CreateProject validates and stores a new Project in one transaction,
// recording a project-scoped audit event (task_id NULL) and broadcasting
// the SSE event only after the commit. The code is set once and cannot
// change afterwards.
func (s *Service) CreateProject(ctx context.Context, in CreateProjectInput) (*domain.Project, error) {
	var project *domain.Project
	err := s.db.WithinTransaction(ctx, func(ctx context.Context) error {
		var err error
		project, err = s.createProject(ctx, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	return project, nil
}

func (s *Service) createProject(ctx context.Context, in CreateProjectInput) (*domain.Project, error) {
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
		return nil, fmt.Errorf("create project: %w", err)
	}
	// Projects are created only through the Web UI, which Mutation{}'s
	// caller defaults resolve to (WEB_UI → HUMAN).
	caller := Mutation{}.resolve()
	if err := s.recordProject(ctx, project, caller, domain.AuditActionProjectCreated, "code: "+project.Code); err != nil {
		return nil, err
	}
	return project, nil
}

// ListProjects returns every Project ordered by creation.
func (s *Service) ListProjects(ctx context.Context) ([]domain.Project, error) {
	return s.projects.ListProjects(ctx)
}

// CreateTask validates and stores a new Task with the spec defaults
// (BACKLOG / ready=false) and a fresh per-project identifier inside one
// transaction (task row, blockers, audit event), broadcasting after the
// commit.
func (s *Service) CreateTask(ctx context.Context, mutation Mutation, in CreateTaskInput) (*TaskView, error) {
	var view *TaskView
	err := s.db.WithinTransaction(ctx, func(ctx context.Context) error {
		var err error
		view, err = s.createTask(ctx, mutation, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

func (s *Service) createTask(ctx context.Context, mutation Mutation, in CreateTaskInput) (*TaskView, error) {
	caller := mutation.resolve()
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
		return nil, fmt.Errorf("create task: %w", err)
	}
	if err := s.applyBlockers(ctx, task, in.BlockedBy); err != nil {
		return nil, err
	}
	if err := s.record(ctx, task, caller, domain.AuditActionTaskCreated, ""); err != nil {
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

// TaskView is a Task plus derived display data: the parent identifier, the
// tasks blocking it, and — on detail reads — the ancestor chain and children.
type TaskView struct {
	Task             domain.Task
	ParentIdentifier string
	Blockers         []domain.Task
	Ancestors        []domain.Task
	Children         []domain.Task
}

// GetTask returns one Task by UUID or identifier, with the ancestor chain
// (root → parent) and its child tasks filled in for the detail view.
func (s *Service) GetTask(ctx context.Context, ref string) (*TaskView, error) {
	task, err := s.resolveTask(ctx, ref)
	if err != nil {
		return nil, err
	}
	view, err := singleTaskView(s, ctx, task)
	if err != nil {
		return nil, err
	}
	view.Ancestors = s.ancestors(ctx, task)
	children, err := s.tasks.ListTasks(ctx, repository.TaskFilter{ParentID: &task.ID})
	if err != nil {
		return nil, fmt.Errorf("list child tasks: %w", err)
	}
	view.Children = children
	return view, nil
}

// ancestors walks the parent chain from root to the task's direct parent.
func (s *Service) ancestors(ctx context.Context, task *domain.Task) []domain.Task {
	var reversed []domain.Task
	current := task
	for current.ParentID != nil {
		parent, err := s.tasks.GetTask(ctx, *current.ParentID)
		if err != nil {
			break
		}
		reversed = append(reversed, *parent)
		current = parent
	}
	chain := make([]domain.Task, 0, len(reversed))
	for i := len(reversed) - 1; i >= 0; i-- {
		chain = append(chain, reversed[i])
	}
	return chain
}

// PatchTask applies the supplied changes to one Task inside one transaction,
// enforcing every invariant: identifier stays immutable, HUMAN tasks cannot
// be ready, re-parenting prevents cycles and stays within three levels, and
// AGENT callers may not set the human-only gates (DONE/WONTFIX, readiness).
// Every field that actually changes emits an audit event with the old→new
// detail; broadcasts happen after the commit.
func (s *Service) PatchTask(ctx context.Context, mutation Mutation, ref string, in PatchTaskInput) (*TaskView, error) {
	var view *TaskView
	err := s.db.WithinTransaction(ctx, func(ctx context.Context) error {
		var err error
		view, err = s.patchTask(ctx, mutation, ref, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

func (s *Service) patchTask(ctx context.Context, mutation Mutation, ref string, in PatchTaskInput) (*TaskView, error) {
	caller := mutation.resolve()
	if caller.Actor == domain.ActorAgent {
		// Human-only gates (ADR-0013): agents close no tasks and approve no
		// readiness, no matter which surface they call through.
		if in.ReadyForAgent != nil && *in.ReadyForAgent {
			return nil, domain.ErrHumanOnlyChange.New("ready_for_agent can only be set by a human through the Web UI")
		}
		if in.Status != nil {
			if status, err := domain.ParseStatus(*in.Status); err == nil && status.Closed() {
				return nil, domain.ErrHumanOnlyChange.New("status " + *in.Status + " can only be set by a human through the Web UI")
			}
		}
	}
	task, err := s.resolveTask(ctx, ref)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()

	if in.Title != nil || in.Description != nil {
		oldTitle, oldDescription := task.Title, task.Description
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
		if title != oldTitle {
			if err := s.record(ctx, task, caller, domain.AuditActionTaskUpdated, "title: "+oldTitle+" → "+title); err != nil {
				return nil, err
			}
		}
		if description != oldDescription {
			if err := s.record(ctx, task, caller, domain.AuditActionTaskUpdated, "description updated"); err != nil {
				return nil, err
			}
		}
	}

	if in.Status != nil {
		status, err := domain.ParseStatus(*in.Status)
		if err != nil {
			return nil, domain.ErrInvalidTask.New("unknown status " + *in.Status)
		}
		old := task.Status
		task.SetStatus(status, now)
		if status != old {
			if err := s.record(ctx, task, caller, domain.AuditActionStatusChange, string(old)+" → "+string(status)); err != nil {
				return nil, err
			}
		}
	}

	if in.ExecutionTarget != nil {
		target, err := domain.ParseExecutionTarget(*in.ExecutionTarget)
		if err != nil {
			return nil, domain.ErrInvalidTask.New("unknown execution target " + *in.ExecutionTarget)
		}
		old := task.ExecutionTarget
		task.SetExecutionTarget(target, now)
		if target != old {
			if err := s.record(ctx, task, caller, domain.AuditActionTargetChange, string(old)+" → "+string(target)); err != nil {
				return nil, err
			}
		}
	}

	if in.ParentRef != nil {
		if err := s.reparent(ctx, task, caller, *in.ParentRef); err != nil {
			return nil, err
		}
	}

	if in.ReadyForAgent != nil && *in.ReadyForAgent != task.ReadyForAgent {
		if err := task.SetReadyForAgent(*in.ReadyForAgent, now); err != nil {
			return nil, err
		}
		action, detail := domain.AuditActionReadyApproved, "ready: false → true"
		if !*in.ReadyForAgent {
			action, detail = domain.AuditActionReadyRevoked, "ready: true → false"
		}
		if err := s.record(ctx, task, caller, action, detail); err != nil {
			return nil, err
		}
	}

	if err := s.tasks.UpdateTask(ctx, task); err != nil {
		return nil, fmt.Errorf("update task: %w", err)
	}
	if in.BlockedBy != nil {
		oldBlockers, err := s.tasks.ListBlockers(ctx, task.ID)
		if err != nil {
			return nil, fmt.Errorf("list blockers: %w", err)
		}
		if err := s.applyBlockers(ctx, task, in.BlockedBy); err != nil {
			return nil, err
		}
		newBlockers, err := s.tasks.ListBlockers(ctx, task.ID)
		if err != nil {
			return nil, fmt.Errorf("list blockers: %w", err)
		}
		if blockerSetsDiffer(oldBlockers, newBlockers) {
			detail := "blockers: " + joinIdentifiers(oldBlockers) + " → " + joinIdentifiers(newBlockers)
			if err := s.record(ctx, task, caller, domain.AuditActionBlockedChange, detail); err != nil {
				return nil, err
			}
		}
	}
	return singleTaskView(s, ctx, task)
}

// blockerSetsDiffer reports whether the two blocker lists hold different
// task sets, ignoring order.
func blockerSetsDiffer(oldBlockers, newBlockers []domain.Task) bool {
	if len(oldBlockers) != len(newBlockers) {
		return true
	}
	newIDs := make(map[uuid.UUID]struct{}, len(newBlockers))
	for _, blocker := range newBlockers {
		newIDs[blocker.ID] = struct{}{}
	}
	for _, blocker := range oldBlockers {
		if _, ok := newIDs[blocker.ID]; !ok {
			return true
		}
	}
	return false
}

func joinIdentifiers(tasks []domain.Task) string {
	if len(tasks) == 0 {
		return "—"
	}
	names := make([]string, 0, len(tasks))
	for _, task := range tasks {
		names = append(names, task.Identifier)
	}
	return strings.Join(names, ", ")
}

func (s *Service) reparent(ctx context.Context, task *domain.Task, caller Mutation, parentRef string) error {
	oldParentID := task.ParentID
	var newParentID *uuid.UUID
	if parentRef != "" {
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
			return fmt.Errorf("measure subtree depth: %w", err)
		}
		if err := domain.ValidateParentChain(task.ProjectID, &task.ID, parent, chainDepth, subtree); err != nil {
			return err
		}
		newParentID = &parent.ID
	}
	if sameParent(oldParentID, newParentID) {
		return nil
	}
	oldIdentifier, err := s.taskIdentifier(ctx, oldParentID)
	if err != nil {
		return err
	}
	task.SetParent(newParentID, s.clock.Now())
	newIdentifier, err := s.taskIdentifier(ctx, newParentID)
	if err != nil {
		return err
	}
	return s.record(ctx, task, caller, domain.AuditActionParentChange, oldIdentifier+" → "+newIdentifier)
}

func sameParent(old, new *uuid.UUID) bool {
	if old == nil || new == nil {
		return old == nil && new == nil
	}
	return *old == *new
}

// taskIdentifier renders a parent pointer as its identifier, or "—" when nil.
func (s *Service) taskIdentifier(ctx context.Context, id *uuid.UUID) (string, error) {
	if id == nil {
		return "—", nil
	}
	task, err := s.tasks.GetTask(ctx, *id)
	if err != nil {
		return "", fmt.Errorf("get task: %w", err)
	}
	return task.Identifier, nil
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
		return nil, fmt.Errorf("list tasks: %w", err)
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
			return nil, fmt.Errorf("get parent task: %w", err)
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
				return nil, fmt.Errorf("list blockers: %w", err)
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

// AddComment appends an immutable Markdown comment to a Task and records a
// comment audit event for the same caller, atomically.
func (s *Service) AddComment(ctx context.Context, mutation Mutation, taskRef, body string) (*domain.Comment, error) {
	var comment *domain.Comment
	err := s.db.WithinTransaction(ctx, func(ctx context.Context) error {
		var err error
		comment, err = s.addComment(ctx, mutation, taskRef, body)
		return err
	})
	if err != nil {
		return nil, err
	}
	return comment, nil
}

func (s *Service) addComment(ctx context.Context, mutation Mutation, taskRef, body string) (*domain.Comment, error) {
	caller := mutation.resolve()
	task, err := s.resolveTask(ctx, taskRef)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return nil, domain.ErrInvalidComment.New("comment body is required")
	}
	if len(trimmed) > 10000 {
		return nil, domain.ErrInvalidComment.New("comment must be at most 10000 characters")
	}
	comment := domain.NewComment(task.ID, caller.Actor, trimmed, s.clock.Now())
	if err := s.activity.CreateComment(ctx, comment); err != nil {
		return nil, fmt.Errorf("create comment: %w", err)
	}
	if err := s.record(ctx, task, caller, domain.AuditActionComment, ""); err != nil {
		return nil, err
	}
	return comment, nil
}

// ListComments returns a Task's comments, oldest first.
func (s *Service) ListComments(ctx context.Context, taskRef string) ([]domain.Comment, error) {
	task, err := s.resolveTask(ctx, taskRef)
	if err != nil {
		return nil, err
	}
	return s.activity.ListComments(ctx, task.ID)
}

// ActivityItem is one entry of the merged per-task timeline: either a
// Comment or an AuditEvent.
type ActivityItem struct {
	Type    string // "comment" or "audit"
	Comment *domain.Comment
	Audit   *domain.AuditEvent
}

// ListActivity returns a Task's comments and audit events merged into one
// timeline, oldest first. Audit events with action "comment" are skipped so
// the comment itself is the single feed entry for that action.
func (s *Service) ListActivity(ctx context.Context, taskRef string) ([]ActivityItem, error) {
	task, err := s.resolveTask(ctx, taskRef)
	if err != nil {
		return nil, err
	}
	comments, err := s.activity.ListComments(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	audits, err := s.activity.ListAuditEvents(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	items := make([]ActivityItem, 0, len(comments)+len(audits))
	for i := range comments {
		items = append(items, ActivityItem{Type: "comment", Comment: &comments[i]})
	}
	for i := range audits {
		if audits[i].Action == domain.AuditActionComment {
			continue
		}
		items = append(items, ActivityItem{Type: "audit", Audit: &audits[i]})
	}
	sort.SliceStable(items, func(i, j int) bool {
		return activityTime(items[i]).Before(activityTime(items[j]))
	})
	return items, nil
}

func activityTime(item ActivityItem) time.Time {
	if item.Comment != nil {
		return item.Comment.CreatedAt
	}
	return item.Audit.CreatedAt
}

// record stores one audit event for the caller inside the caller's
// transaction; a failed audit write fails the mutation. The broadcast is
// registered with AfterCommit so listeners never observe an uncommitted
// mutation, and stays best effort (the audit log is the durable record).
func (s *Service) record(ctx context.Context, task *domain.Task, caller Mutation, action, detail string) error {
	event := caller.auditEvent(task.ID, action, detail, s.clock.Now())
	if err := s.activity.CreateAuditEvent(ctx, event); err != nil {
		return fmt.Errorf("record audit event: %w", err)
	}
	return s.afterCommit(ctx, func(ctx context.Context) {
		s.publish(ctx, task, caller, action)
	})
}

// recordProject stores one project-scoped audit event (task_id NULL) for
// mutations that are not attached to a Task, and broadcasts after commit.
func (s *Service) recordProject(ctx context.Context, project *domain.Project, caller Mutation, action, detail string) error {
	event := caller.auditEvent(uuid.Nil, action, detail, s.clock.Now())
	if err := s.activity.CreateAuditEvent(ctx, event); err != nil {
		return fmt.Errorf("record audit event: %w", err)
	}
	return s.afterCommit(ctx, func(ctx context.Context) {
		s.publisher.Publish(domain.NewEvent(project, nil, action, caller.Actor, caller.Via, s.clock.Now()))
	})
}

// afterCommit runs fn once the ambient transaction commits. Without a
// transaction (unit tests over in-memory fakes) fn runs immediately.
func (s *Service) afterCommit(ctx context.Context, fn func(context.Context)) error {
	err := database.AfterCommit(ctx, func(ctx context.Context) error {
		fn(ctx)
		return nil
	})
	if errors.Is(err, database.ErrNoTransaction) {
		fn(ctx)
		return nil
	}
	return err
}

// publish broadcasts one board mutation. The event carries the project id
// and code so the frontend can invalidate exactly that project's keys, plus
// the task id and identifier for the open detail page.
func (s *Service) publish(ctx context.Context, task *domain.Task, caller Mutation, kind string) {
	code := ""
	if project, err := s.projects.GetProject(ctx, task.ProjectID); err == nil {
		code = project.Code
	}
	s.publisher.Publish(domain.NewEvent(&domain.Project{ID: task.ProjectID, Code: code}, task, kind, caller.Actor, caller.Via, s.clock.Now()))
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
