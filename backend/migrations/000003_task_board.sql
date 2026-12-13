-- +goose Up
CREATE TABLE IF NOT EXISTS projects (
    id         TEXT PRIMARY KEY,
    code       TEXT NOT NULL UNIQUE,
    name       TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    CONSTRAINT projects_code_non_empty CHECK (length(trim(code)) BETWEEN 2 AND 16),
    CONSTRAINT projects_name_non_empty CHECK (length(trim(name)) > 0)
);

CREATE TABLE IF NOT EXISTS tasks (
    id               TEXT PRIMARY KEY,
    project_id       TEXT NOT NULL REFERENCES projects (id),
    parent_id        TEXT REFERENCES tasks (id),
    seq              INTEGER NOT NULL,
    identifier       TEXT NOT NULL UNIQUE,
    title            TEXT NOT NULL,
    description      TEXT NOT NULL DEFAULT '',
    status           TEXT NOT NULL CHECK (status IN
        ('BACKLOG', 'TODO', 'IN_PROGRESS', 'NEEDS_REVIEW', 'DONE', 'NEEDS_INFO', 'WONTFIX')),
    execution_target TEXT NOT NULL CHECK (execution_target IN ('HUMAN', 'AGENT')),
    ready_for_agent  INTEGER NOT NULL CHECK (ready_for_agent IN (0, 1)),
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL,
    CONSTRAINT tasks_title_non_empty CHECK (length(trim(title)) > 0),
    CONSTRAINT tasks_seq_positive CHECK (seq > 0)
);

CREATE INDEX IF NOT EXISTS tasks_project_seq ON tasks (project_id, seq);
CREATE INDEX IF NOT EXISTS tasks_parent ON tasks (parent_id);
CREATE INDEX IF NOT EXISTS tasks_identifier ON tasks (identifier);

CREATE TABLE IF NOT EXISTS task_blockers (
    task_id    TEXT NOT NULL REFERENCES tasks (id),
    blocker_id TEXT NOT NULL REFERENCES tasks (id),
    PRIMARY KEY (task_id, blocker_id),
    CONSTRAINT task_blockers_no_self CHECK (task_id <> blocker_id)
);

CREATE INDEX IF NOT EXISTS task_blockers_blocker ON task_blockers (blocker_id);

-- +goose Down
DROP TABLE IF EXISTS task_blockers;
DROP INDEX IF EXISTS tasks_identifier;
DROP INDEX IF EXISTS tasks_parent;
DROP INDEX IF EXISTS tasks_project_seq;
DROP TABLE IF EXISTS tasks;
DROP TABLE IF EXISTS projects;
