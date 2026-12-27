-- +goose Up
ALTER TABLE files ADD COLUMN thumbnail BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE pending_thumbnails (
    file_id  TEXT   PRIMARY KEY REFERENCES files (id) ON DELETE CASCADE,
    file_key BYTEA  NOT NULL,
    tries    BIGINT NOT NULL,
    next_try BIGINT NOT NULL
);

CREATE INDEX pending_thumbnails_next ON pending_thumbnails (next_try);
