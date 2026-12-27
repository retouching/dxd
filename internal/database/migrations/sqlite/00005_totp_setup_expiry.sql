-- +goose Up
ALTER TABLE accounts ADD COLUMN totp_pending_until INTEGER;
UPDATE accounts SET totp_pending = NULL;
