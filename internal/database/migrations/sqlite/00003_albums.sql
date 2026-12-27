-- +goose Up
CREATE TABLE albums (
    id            TEXT    PRIMARY KEY,
    account_id    TEXT    NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    name          TEXT    NOT NULL,
    password_hash TEXT,
    created_at    INTEGER NOT NULL
) STRICT;

CREATE INDEX albums_account ON albums (account_id, created_at);
CREATE INDEX albums_date ON albums (created_at);

CREATE TABLE album_files (
    album_id TEXT    NOT NULL REFERENCES albums (id) ON DELETE CASCADE,
    file_id  TEXT    NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    PRIMARY KEY (album_id, file_id)
) STRICT;

CREATE INDEX album_files_position ON album_files (album_id, position);
CREATE INDEX album_files_file ON album_files (file_id);
