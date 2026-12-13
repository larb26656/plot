-- +goose Up
CREATE TABLE IF NOT EXISTS comments (
    id         TEXT PRIMARY KEY,
    task_id    TEXT NOT NULL REFERENCES tasks (id),
    author     TEXT NOT NULL CHECK (author IN ('HUMAN', 'AGENT')),
    body       TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    CONSTRAINT comments_body_non_empty CHECK (length(trim(body)) > 0)
);

CREATE INDEX IF NOT EXISTS comments_task ON comments (task_id, created_at);

-- +goose Down
DROP INDEX IF EXISTS comments_task;
DROP TABLE IF EXISTS comments;
