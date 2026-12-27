-- +goose Up
ALTER TABLE files ADD COLUMN thumbnail INTEGER NOT NULL DEFAULT 0;

CREATE TABLE pending_thumbnails (
    file_id  TEXT    PRIMARY KEY REFERENCES files (id) ON DELETE CASCADE,
    file_key BLOB    NOT NULL,
    tries    INTEGER NOT NULL,
    next_try INTEGER NOT NULL
) STRICT;

CREATE INDEX pending_thumbnails_next ON pending_thumbnails (next_try);
