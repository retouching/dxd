-- +goose Up
-- SQL has no access to the master key, so the passkeys stored in clear text are deleted. Their owners log in with their password and add them again.
DROP TABLE passkeys;

CREATE TABLE passkeys (
    id            TEXT    PRIMARY KEY,
    account_id    TEXT    NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    credential_id BYTEA    NOT NULL UNIQUE,
    credential    BYTEA    NOT NULL,
    name          BYTEA    NOT NULL,
    created_at    BIGINT NOT NULL,
    last_used_at  BIGINT
);

CREATE INDEX passkeys_account ON passkeys (account_id);
