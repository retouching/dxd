-- +goose Up
ALTER TABLE accounts ADD COLUMN totp_pending_until BIGINT;
UPDATE accounts SET totp_pending = NULL;
