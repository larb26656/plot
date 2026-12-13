package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/larb26656/plot/backend/internal/modules/board/domain"
	"github.com/larb26656/plot/backend/internal/modules/board/repository"
	"github.com/larb26656/plot/backend/internal/platform/database"
)

// Repository stores Projects, Tasks, and blocker relations in SQLite.
type Repository struct {
	q database.Executor
}

func NewRepository(db database.Executor) *Repository { return &Repository{q: db} }

func (r *Repository) CreateProject(ctx context.Context, project *domain.Project) error {
	_, err := r.q.ExecContext(ctx,
		`INSERT INTO projects (id, code, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		project.ID.String(), project.Code, project.Name,
		unix(project.CreatedAt), unix(project.UpdatedAt))
	if err != nil {
		if isUniqueViolation(err) {
			return domain.ErrProjectCodeTaken.New("project code " + project.Code + " is already in use")
		}
		return fmt.Errorf("create project: %w", err)
	}
	return nil
}

func (r *Repository) GetProject(ctx context.Context, id uuid.UUID) (*domain.Project, error) {
	row := r.q.QueryRowContext(ctx,
		`SELECT id, code, name, created_at, updated_at FROM projects WHERE id = ?`, id.String())
	project, err := scanProject(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrProjectNotFound.Wrap(err, "Project not found")
	}
	return project, err
}

func (r *Repository) GetProjectByCode(ctx context.Context, code string) (*domain.Project, error) {
	row := r.q.QueryRowContext(ctx,
		`SELECT id, code, name, created_at, updated_at FROM projects WHERE UPPER(code) = UPPER(?)`, code)
	project, err := scanProject(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrProjectNotFound.Wrap(err, "Project not found")
	}
	return project, err
}

func (r *Repository) ListProjects(ctx context.Context) ([]domain.Project, error) {
	rows, err := r.q.QueryContext(ctx,
		`SELECT id, code, name, created_at, updated_at FROM projects ORDER BY created_at ASC, id`)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var projects []domain.Project
	for rows.Next() {
		project, err := scanProject(rows.Scan)
		if err != nil {
			return nil, err
		}
		projects = append(projects, *project)
	}
	return projects, rows.Err()
}

func (r *Repository) NextSeq(ctx context.Context, projectID uuid.UUID) (int, error) {
	var next sql.NullInt64
	err := r.q.QueryRowContext(ctx,
		`SELECT MAX(seq) FROM tasks WHERE project_id = ?`, projectID.String()).Scan(&next)
	if err != nil {
		return 0, fmt.Errorf("next task seq: %w", err)
	}
	return int(next.Int64) + 1, nil
}

func (r *Repository) CreateTask(ctx context.Context, task *domain.Task) error {
	parentID := nullString(task.ParentID)
	_, err := r.q.ExecContext(ctx,
		`INSERT INTO tasks
			(id, project_id, parent_id, seq, identifier, title, description,
			 status, execution_target, ready_for_agent, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		task.ID.String(), task.ProjectID.String(), parentID, task.Seq, task.Identifier,
		task.Title, task.Description, string(task.Status), string(task.ExecutionTarget),
		boolInt(task.ReadyForAgent), unix(task.CreatedAt), unix(task.UpdatedAt))
	if err != nil {
		if isUniqueViolation(err) {
			return domain.ErrTaskIdentifierTaken.New("task identifier " + task.Identifier + " is already in use")
		}
		return fmt.Errorf("create task: %w", err)
	}
	return nil
}

func (r *Repository) GetTask(ctx context.Context, id uuid.UUID) (*domain.Task, error) {
	row := r.q.QueryRowContext(ctx,
		`SELECT id, project_id, parent_id, seq, identifier, title, description,
			status, execution_target, ready_for_agent, created_at, updated_at
		 FROM tasks WHERE id = ?`, id.String())
	task, err := scanTask(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrTaskNotFound.Wrap(err, "Task not found")
	}
	return task, err
}

func (r *Repository) GetTaskByIdentifier(ctx context.Context, identifier string) (*domain.Task, error) {
	row := r.q.QueryRowContext(ctx,
		`SELECT id, project_id, parent_id, seq, identifier, title, description,
			status, execution_target, ready_for_agent, created_at, updated_at
		 FROM tasks WHERE identifier = ?`, identifier)
	task, err := scanTask(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrTaskNotFound.Wrap(err, "Task not found")
	}
	return task, err
}

func (r *Repository) UpdateTask(ctx context.Context, task *domain.Task) error {
	parentID := nullString(task.ParentID)
	res, err := r.q.ExecContext(ctx,
		`UPDATE tasks SET parent_id = ?, title = ?, description = ?, status = ?,
		 execution_target = ?, ready_for_agent = ?, updated_at = ?
		 WHERE id = ? AND identifier = ?`,
		parentID, task.Title, task.Description, string(task.Status),
		string(task.ExecutionTarget), boolInt(task.ReadyForAgent), unix(task.UpdatedAt),
		task.ID.String(), task.Identifier)
	if err != nil {
		return fmt.Errorf("update task: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return domain.ErrTaskNotFound.New("Task not found")
	}
	return nil
}

const taskColumns = `t.id, t.project_id, t.parent_id, t.seq, t.identifier, t.title, t.description,
	t.status, t.execution_target, t.ready_for_agent, t.created_at, t.updated_at`

// closedStatuses holds every domain Status that closes a task, derived from
// the enum so the SQL never hardcodes status literals.
var closedStatuses = func() []string {
	var out []string
	for _, status := range domain.Statuses() {
		if status.Closed() {
			out = append(out, string(status))
		}
	}
	return out
}()

func (r *Repository) ListTasks(ctx context.Context, filter repository.TaskFilter) ([]domain.Task, error) {
	var conditions []string
	var args []any
	appendCondition := func(cond string, arg any) {
		conditions = append(conditions, cond)
		args = append(args, arg)
	}
	if filter.ProjectID != nil {
		appendCondition(`t.project_id = ?`, filter.ProjectID.String())
	}
	if filter.ParentID != nil {
		appendCondition(`t.parent_id = ?`, filter.ParentID.String())
	}
	if filter.Status != nil {
		appendCondition(`t.status = ?`, string(*filter.Status))
	}
	if filter.ExecutionTarget != nil {
		appendCondition(`t.execution_target = ?`, string(*filter.ExecutionTarget))
	}
	if filter.ReadyForAgent != nil {
		appendCondition(`t.ready_for_agent = ?`, boolInt(*filter.ReadyForAgent))
	}
	if filter.Blocked != nil {
		operator := "EXISTS"
		if !*filter.Blocked {
			operator = "NOT EXISTS"
		}
		// Closed statuses come from the domain enum; the SQL never hardcodes
		// them.
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(closedStatuses)), ",")
		conditions = append(conditions, fmt.Sprintf(
			`%s (SELECT 1 FROM task_blockers b JOIN tasks bt ON bt.id = b.blocker_id
				WHERE b.task_id = t.id AND bt.status NOT IN (%s))`,
			operator, placeholders))
		for _, status := range closedStatuses {
			args = append(args, status)
		}
	}
	if query := strings.TrimSpace(filter.Query); query != "" {
		pattern := "%" + strings.ToLower(query) + "%"
		conditions = append(conditions,
			`(LOWER(t.identifier) LIKE ? OR LOWER(t.title) LIKE ? OR LOWER(t.description) LIKE ?)`)
		args = append(args, pattern, pattern, pattern)
	}

	statement := `SELECT ` + taskColumns + ` FROM tasks t`
	if len(conditions) > 0 {
		statement += ` WHERE ` + strings.Join(conditions, " AND ")
	}
	statement += ` ORDER BY t.project_id, t.seq ASC`

	rows, err := r.q.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var tasks []domain.Task
	for rows.Next() {
		task, err := scanTask(rows.Scan)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, *task)
	}
	return tasks, rows.Err()
}

func (r *Repository) SubtreeDepth(ctx context.Context, taskID uuid.UUID) (int, error) {
	var depth int
	err := r.q.QueryRowContext(ctx,
		`WITH RECURSIVE subtree(id, level) AS (
			SELECT id, 1 FROM tasks WHERE id = ?
			UNION ALL
			SELECT child.id, subtree.level + 1
			FROM tasks child JOIN subtree ON child.parent_id = subtree.id
		 )
		 SELECT COALESCE(MAX(level), 1) FROM subtree`, taskID.String()).Scan(&depth)
	if err != nil {
		return 0, fmt.Errorf("subtree depth: %w", err)
	}
	return depth, nil
}

func (r *Repository) ReplaceBlockers(ctx context.Context, taskID uuid.UUID, blockerIDs []uuid.UUID) error {
	if _, err := r.q.ExecContext(ctx,
		`DELETE FROM task_blockers WHERE task_id = ?`, taskID.String()); err != nil {
		return fmt.Errorf("replace blockers: %w", err)
	}
	for _, blockerID := range blockerIDs {
		if _, err := r.q.ExecContext(ctx,
			`INSERT INTO task_blockers (task_id, blocker_id) VALUES (?, ?)`,
			taskID.String(), blockerID.String()); err != nil {
			return fmt.Errorf("replace blockers: %w", err)
		}
	}
	return nil
}

func (r *Repository) ListBlockers(ctx context.Context, taskID uuid.UUID) ([]domain.Task, error) {
	rows, err := r.q.QueryContext(ctx,
		`SELECT `+strings.ReplaceAll(taskColumns, "t.", "b.")+
			` FROM task_blockers kb JOIN tasks b ON b.id = kb.blocker_id
		 WHERE kb.task_id = ? ORDER BY b.seq ASC`, taskID.String())
	if err != nil {
		return nil, fmt.Errorf("list blockers: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var tasks []domain.Task
	for rows.Next() {
		task, err := scanTask(rows.Scan)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, *task)
	}
	return tasks, rows.Err()
}

func scanProject(scan func(dest ...any) error) (*domain.Project, error) {
	var (
		rawID, code, name    string
		createdAt, updatedAt int64
	)
	if err := scan(&rawID, &code, &name, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, fmt.Errorf("parse project id: %w", err)
	}
	return &domain.Project{
		ID:        id,
		Code:      code,
		Name:      name,
		CreatedAt: fromUnix(createdAt),
		UpdatedAt: fromUnix(updatedAt),
	}, nil
}

func scanTask(scan func(dest ...any) error) (*domain.Task, error) {
	var (
		rawID, rawProject, identifier, title, description string
		rawParent                                         sql.NullString
		rawStatus, rawTarget                              string
		ready                                             int64
		seq                                               int64
		createdAt, updatedAt                              int64
	)
	if err := scan(&rawID, &rawProject, &rawParent, &seq, &identifier, &title, &description,
		&rawStatus, &rawTarget, &ready, &createdAt, &updatedAt); err != nil {
		return nil, err
	}
	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, fmt.Errorf("parse task id: %w", err)
	}
	projectID, err := uuid.Parse(rawProject)
	if err != nil {
		return nil, fmt.Errorf("parse task project id: %w", err)
	}
	var parentID *uuid.UUID
	if rawParent.Valid {
		parsed, err := uuid.Parse(rawParent.String)
		if err != nil {
			return nil, fmt.Errorf("parse task parent id: %w", err)
		}
		parentID = &parsed
	}
	return &domain.Task{
		ID:              id,
		ProjectID:       projectID,
		ParentID:        parentID,
		Seq:             int(seq),
		Identifier:      identifier,
		Title:           title,
		Description:     description,
		Status:          domain.Status(rawStatus),
		ExecutionTarget: domain.ExecutionTarget(rawTarget),
		ReadyForAgent:   ready == 1,
		CreatedAt:       fromUnix(createdAt),
		UpdatedAt:       fromUnix(updatedAt),
	}, nil
}

func isUniqueViolation(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "unique")
}

func nullString(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func unix(t time.Time) int64 { return t.UTC().UnixNano() }

func fromUnix(ns int64) time.Time { return time.Unix(0, ns).UTC() }

func (r *Repository) CreateComment(ctx context.Context, comment *domain.Comment) error {
	_, err := r.q.ExecContext(ctx,
		`INSERT INTO comments (id, task_id, author, body, created_at) VALUES (?, ?, ?, ?, ?)`,
		comment.ID.String(), comment.TaskID.String(), string(comment.Author),
		comment.Body, unix(comment.CreatedAt))
	if err != nil {
		return fmt.Errorf("create comment: %w", err)
	}
	return nil
}

func (r *Repository) ListComments(ctx context.Context, taskID uuid.UUID) ([]domain.Comment, error) {
	rows, err := r.q.QueryContext(ctx,
		`SELECT id, task_id, author, body, created_at FROM comments
		 WHERE task_id = ? ORDER BY created_at ASC, rowid ASC`, taskID.String())
	if err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var comments []domain.Comment
	for rows.Next() {
		comment, err := scanComment(rows.Scan)
		if err != nil {
			return nil, err
		}
		comments = append(comments, *comment)
	}
	return comments, rows.Err()
}

func (r *Repository) CreateAuditEvent(ctx context.Context, event *domain.AuditEvent) error {
	// Project-scoped events carry no Task (uuid.Nil → NULL task_id).
	var taskID any
	if event.TaskID != uuid.Nil {
		taskID = event.TaskID.String()
	}
	_, err := r.q.ExecContext(ctx,
		`INSERT INTO audit_events (id, task_id, actor, via, action, detail, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		event.ID.String(), taskID, string(event.Actor),
		string(event.Via), event.Action, event.Detail, unix(event.CreatedAt))
	if err != nil {
		return fmt.Errorf("create audit event: %w", err)
	}
	return nil
}

func (r *Repository) ListAuditEvents(ctx context.Context, taskID uuid.UUID) ([]domain.AuditEvent, error) {
	rows, err := r.q.QueryContext(ctx,
		`SELECT id, task_id, actor, via, action, detail, created_at FROM audit_events
		 WHERE task_id = ? ORDER BY created_at ASC, rowid ASC`, taskID.String())
	if err != nil {
		return nil, fmt.Errorf("list audit events: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var events []domain.AuditEvent
	for rows.Next() {
		event, err := scanAuditEvent(rows.Scan)
		if err != nil {
			return nil, err
		}
		events = append(events, *event)
	}
	return events, rows.Err()
}

func scanComment(scan func(dest ...any) error) (*domain.Comment, error) {
	var (
		rawID, rawTask, author, body string
		createdAt                    int64
	)
	if err := scan(&rawID, &rawTask, &author, &body, &createdAt); err != nil {
		return nil, err
	}
	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, fmt.Errorf("parse comment id: %w", err)
	}
	taskID, err := uuid.Parse(rawTask)
	if err != nil {
		return nil, fmt.Errorf("parse comment task id: %w", err)
	}
	return &domain.Comment{
		ID:        id,
		TaskID:    taskID,
		Author:    domain.ActorKind(author),
		Body:      body,
		CreatedAt: fromUnix(createdAt),
	}, nil
}

func scanAuditEvent(scan func(dest ...any) error) (*domain.AuditEvent, error) {
	var (
		rawID, actor, via, action, detail string
		rawTask                           sql.NullString
		createdAt                         int64
	)
	if err := scan(&rawID, &rawTask, &actor, &via, &action, &detail, &createdAt); err != nil {
		return nil, err
	}
	id, err := uuid.Parse(rawID)
	if err != nil {
		return nil, fmt.Errorf("parse audit event id: %w", err)
	}
	var taskID uuid.UUID
	if rawTask.Valid {
		parsed, err := uuid.Parse(rawTask.String)
		if err != nil {
			return nil, fmt.Errorf("parse audit event task id: %w", err)
		}
		taskID = parsed
	}
	return &domain.AuditEvent{
		ID:        id,
		TaskID:    taskID,
		Actor:     domain.ActorKind(actor),
		Via:       domain.Via(via),
		Action:    action,
		Detail:    detail,
		CreatedAt: fromUnix(createdAt),
	}, nil
}
