-- +goose Up
CREATE TABLE settings (
    id                     BIGINT PRIMARY KEY CHECK (id = 1),
    registration_mode      TEXT    NOT NULL CHECK (registration_mode IN ('disabled', 'invite', 'open')),
    anonymous_uploads      BOOLEAN NOT NULL,
    user_permanent_files   BOOLEAN NOT NULL,
    anonymous_max_duration BIGINT NOT NULL,
    user_max_duration      BIGINT NOT NULL,
    admin_max_duration     BIGINT NOT NULL,
    anonymous_max_size     BIGINT,
    user_max_size          BIGINT,
    admin_max_size         BIGINT,
    total_storage          BIGINT,
    user_storage           BIGINT,
    anonymous_storage      BIGINT,
    anonymous_upload_limit BIGINT NOT NULL,
    blocked_types          TEXT    NOT NULL,
    master_key_id          TEXT    NOT NULL,
    next_master_key_id     TEXT    NOT NULL
);

INSERT INTO settings VALUES (
    1, 'disabled', FALSE, TRUE, 604800, 31536000, 31536000, 250000000, 5000000000, NULL, NULL, NULL, NULL, 30,
    '["bat","cmd","com","cpl","dll","exe","jar","js","jse","lnk","msi","pif","ps1","scr","vbe","vbs","wsf","application/vnd.microsoft.portable-executable","application/x-ms-installer","application/x-ms-shortcut","application/x-elf","application/x-executable","application/x-mach-binary","application/x-java-applet"]',
    '', ''
);

CREATE TABLE pages (
    name       TEXT    PRIMARY KEY,
    content    TEXT    NOT NULL,
    enabled    BOOLEAN NOT NULL,
    updated_at BIGINT NOT NULL
);

INSERT INTO pages VALUES ('faq', '', FALSE, 0), ('privacy', '', FALSE, 0), ('terms', '', FALSE, 0);

CREATE TABLE storages (
    name           TEXT    PRIMARY KEY,
    url_path       TEXT    NOT NULL,
    enabled        BOOLEAN NOT NULL,
    used           BIGINT NOT NULL,
    anonymous_used BIGINT NOT NULL
);

CREATE TABLE accounts (
    id             TEXT    PRIMARY KEY,
    username       TEXT    NOT NULL,
    username_key   TEXT    NOT NULL UNIQUE,
    role           TEXT    NOT NULL CHECK (role IN ('user', 'admin', 'root')),
    password_hash  TEXT    NOT NULL,
    totp_secret    BYTEA,
    totp_pending   BYTEA,
    totp_last_step BIGINT NOT NULL,
    storage_limit  BIGINT,
    storage_used   BIGINT NOT NULL,
    blocked_until  BIGINT,
    banned_until   BIGINT,
    created_at     BIGINT NOT NULL
);

CREATE UNIQUE INDEX accounts_single_root ON accounts (role) WHERE role = 'root';

CREATE TABLE sessions (
    id             TEXT    PRIMARY KEY,
    account_id     TEXT    NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    refresh_id     TEXT    NOT NULL,
    key_thumbprint TEXT    NOT NULL,
    sudo_until     BIGINT NOT NULL,
    created_at     BIGINT NOT NULL,
    expires_at     BIGINT NOT NULL
);

CREATE INDEX sessions_account ON sessions (account_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);

CREATE TABLE passkeys (
    id            TEXT    PRIMARY KEY,
    account_id    TEXT    NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    credential_id BYTEA    NOT NULL UNIQUE,
    credential    TEXT    NOT NULL,
    name          TEXT    NOT NULL,
    created_at    BIGINT NOT NULL,
    last_used_at  BIGINT
);

CREATE INDEX passkeys_account ON passkeys (account_id);

CREATE TABLE recovery_codes (
    account_id TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    code_hash  TEXT NOT NULL,
    PRIMARY KEY (account_id, code_hash)
);

CREATE TABLE api_keys (
    account_id TEXT    PRIMARY KEY REFERENCES accounts (id) ON DELETE CASCADE,
    key_id     TEXT    NOT NULL,
    created_at BIGINT NOT NULL
);

CREATE TABLE invites (
    id         TEXT    PRIMARY KEY,
    code_hash  TEXT    NOT NULL UNIQUE,
    created_at BIGINT NOT NULL,
    expires_at BIGINT NOT NULL
);

CREATE TABLE password_resets (
    account_id TEXT    PRIMARY KEY REFERENCES accounts (id) ON DELETE CASCADE,
    code_hash  TEXT    NOT NULL UNIQUE,
    created_at BIGINT NOT NULL,
    expires_at BIGINT NOT NULL
);

CREATE TABLE files (
    id            TEXT    PRIMARY KEY,
    storage       TEXT    NOT NULL REFERENCES storages (name),
    account_id    TEXT    REFERENCES accounts (id),
    name          TEXT    NOT NULL,
    extension     TEXT    NOT NULL,
    type          TEXT    NOT NULL,
    category      TEXT    NOT NULL CHECK (category IN ('image', 'video', 'audio', 'document', 'other')),
    size          BIGINT NOT NULL,
    private       BOOLEAN NOT NULL,
    uploaded_at   BIGINT NOT NULL,
    expires_at    BIGINT,
    deletion_hash TEXT    UNIQUE,
    ip            TEXT,
    meta_outdated BOOLEAN NOT NULL
);

CREATE INDEX files_account ON files (account_id, uploaded_at);
CREATE INDEX files_expiry ON files (expires_at);
CREATE INDEX files_date ON files (uploaded_at);
CREATE INDEX files_outdated ON files (id) WHERE meta_outdated;

CREATE TABLE uploads (
    id            TEXT    PRIMARY KEY,
    storage       TEXT    NOT NULL REFERENCES storages (name),
    account_id    TEXT    REFERENCES accounts (id) ON DELETE CASCADE,
    token_id      TEXT    NOT NULL,
    name          TEXT    NOT NULL,
    extension     TEXT    NOT NULL,
    size          BIGINT NOT NULL,
    private       BOOLEAN NOT NULL,
    duration      BIGINT,
    part_size     BIGINT NOT NULL,
    file_key      BYTEA    NOT NULL,
    sealed_key    BYTEA,
    password_salt BYTEA,
    deletable     BOOLEAN NOT NULL,
    ip            TEXT,
    created_at    BIGINT NOT NULL,
    expires_at    BIGINT NOT NULL
);

CREATE INDEX uploads_account ON uploads (account_id);
CREATE INDEX uploads_expiry ON uploads (expires_at);

CREATE TABLE upload_parts (
    upload_id TEXT    NOT NULL REFERENCES uploads (id) ON DELETE CASCADE,
    number    BIGINT NOT NULL,
    size      BIGINT NOT NULL,
    PRIMARY KEY (upload_id, number)
);

CREATE TABLE ip_blocks (
    id         TEXT    PRIMARY KEY,
    "range"      TEXT    NOT NULL UNIQUE,
    until      BIGINT NOT NULL,
    created_at BIGINT NOT NULL
);

CREATE TABLE daily_uploads (
    day   BIGINT PRIMARY KEY,
    count BIGINT NOT NULL,
    size  BIGINT NOT NULL
);
