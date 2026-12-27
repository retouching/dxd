-- +goose NO TRANSACTION
-- +goose Up
-- The rows deleted before secure_delete was turned on are still in the file.
VACUUM;
