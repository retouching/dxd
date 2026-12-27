-- +goose Up
ALTER TABLE uploads ADD COLUMN keep_metadata INTEGER NOT NULL DEFAULT 0;
