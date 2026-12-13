-- +goose Up
DROP TABLE IF EXISTS notes;

-- +goose Down
CREATE TABLE IF NOT EXISTS notes (
    id         TEXT PRIMARY KEY,
    title      TEXT NOT NULL,
    body       TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    CONSTRAINT notes_title_non_empty CHECK (length(trim(title)) > 0)
);
