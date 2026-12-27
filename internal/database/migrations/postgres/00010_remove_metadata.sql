-- +goose Up
ALTER TABLE uploads DROP COLUMN keep_metadata;
ALTER TABLE uploads ADD COLUMN remove_metadata BOOLEAN NOT NULL DEFAULT FALSE;
