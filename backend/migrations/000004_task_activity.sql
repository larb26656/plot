-- +goose Up
CREATE TABLE IF NOT EXISTS comments (
    id         TEXT PRIMARY KEY,
    task_id    TEXT NOT NULL REFERENCES tasks (id),
    author     TEXT NOT NULL CHECK (author IN ('HUMAN', 'AGENT')),
    body       TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    CONSTRAINT comments_body_non_empty CHECK (length(trim(body)) > 0)
);

CREATE INDEX IF NOT EXISTS comments_task_created ON comments (task_id, created_at);

CREATE TABLE IF NOT EXISTS audit_events (
    id         TEXT PRIMARY KEY,
    task_id    TEXT REFERENCES tasks (id),
    actor      TEXT NOT NULL CHECK (actor IN ('HUMAN', 'AGENT')),
    via        TEXT NOT NULL CHECK (via IN ('WEB_UI', 'MCP')),
    action     TEXT NOT NULL,
    detail     TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS audit_events_task_created ON audit_events (task_id, created_at);

-- +goose Down
DROP INDEX IF EXISTS audit_events_task_created;
DROP TABLE IF EXISTS audit_events;
DROP INDEX IF EXISTS comments_task_created;
DROP TABLE IF EXISTS comments;
