-- +goose Up
-- The next migration fills these columns.
ALTER TABLE files ADD COLUMN name_key TEXT NOT NULL DEFAULT '';
ALTER TABLE albums ADD COLUMN name_key TEXT NOT NULL DEFAULT '';
