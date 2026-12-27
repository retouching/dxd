-- +goose Up
CREATE TABLE settings (
    id                     INTEGER PRIMARY KEY CHECK (id = 1),
    registration_mode      TEXT    NOT NULL CHECK (registration_mode IN ('disabled', 'invite', 'open')),
    anonymous_uploads      INTEGER NOT NULL,
    user_permanent_files   INTEGER NOT NULL,
    anonymous_max_duration INTEGER NOT NULL,
    user_max_duration      INTEGER NOT NULL,
    admin_max_duration     INTEGER NOT NULL,
    anonymous_max_size     INTEGER,
    user_max_size          INTEGER,
    admin_max_size         INTEGER,
    total_storage          INTEGER,
    user_storage           INTEGER,
    anonymous_storage      INTEGER,
    anonymous_upload_limit INTEGER NOT NULL,
    blocked_types          TEXT    NOT NULL,
    master_key_id          TEXT    NOT NULL,
    next_master_key_id     TEXT    NOT NULL
) STRICT;

INSERT INTO settings VALUES (
    1, 'disabled', 0, 1, 604800, 31536000, 31536000, 250000000, 5000000000, NULL, NULL, NULL, NULL, 30,
    '["bat","cmd","com","cpl","dll","exe","jar","js","jse","lnk","msi","pif","ps1","scr","vbe","vbs","wsf","application/vnd.microsoft.portable-executable","application/x-ms-installer","application/x-ms-shortcut","application/x-elf","application/x-executable","application/x-mach-binary","application/x-java-applet"]',
    '', ''
);

CREATE TABLE pages (
    name       TEXT    PRIMARY KEY,
    content    TEXT    NOT NULL,
    enabled    INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
) STRICT;

INSERT INTO pages VALUES ('faq', '', 0, 0), ('privacy', '', 0, 0), ('terms', '', 0, 0);

CREATE TABLE storages (
    name           TEXT    PRIMARY KEY,
    url_path       TEXT    NOT NULL,
    enabled        INTEGER NOT NULL,
    used           INTEGER NOT NULL,
    anonymous_used INTEGER NOT NULL
) STRICT;

CREATE TABLE accounts (
    id             TEXT    PRIMARY KEY,
    username       TEXT    NOT NULL,
    username_key   TEXT    NOT NULL UNIQUE,
    role           TEXT    NOT NULL CHECK (role IN ('user', 'admin', 'root')),
    password_hash  TEXT    NOT NULL,
    totp_secret    BLOB,
    totp_pending   BLOB,
    totp_last_step INTEGER NOT NULL,
    storage_limit  INTEGER,
    storage_used   INTEGER NOT NULL,
    blocked_until  INTEGER,
    banned_until   INTEGER,
    created_at     INTEGER NOT NULL
) STRICT;

CREATE UNIQUE INDEX accounts_single_root ON accounts (role) WHERE role = 'root';

CREATE TABLE sessions (
    id             TEXT    PRIMARY KEY,
    account_id     TEXT    NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    refresh_id     TEXT    NOT NULL,
    key_thumbprint TEXT    NOT NULL,
    sudo_until     INTEGER NOT NULL,
    created_at     INTEGER NOT NULL,
    expires_at     INTEGER NOT NULL
) STRICT;

CREATE INDEX sessions_account ON sessions (account_id);
CREATE INDEX sessions_expiry ON sessions (expires_at);

CREATE TABLE passkeys (
    id            TEXT    PRIMARY KEY,
    account_id    TEXT    NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    credential_id BLOB    NOT NULL UNIQUE,
    credential    TEXT    NOT NULL,
    name          TEXT    NOT NULL,
    created_at    INTEGER NOT NULL,
    last_used_at  INTEGER
) STRICT;

CREATE INDEX passkeys_account ON passkeys (account_id);

CREATE TABLE recovery_codes (
    account_id TEXT NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
    code_hash  TEXT NOT NULL,
    PRIMARY KEY (account_id, code_hash)
) STRICT;

CREATE TABLE api_keys (
    account_id TEXT    PRIMARY KEY REFERENCES accounts (id) ON DELETE CASCADE,
    key_id     TEXT    NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE invites (
    id         TEXT    PRIMARY KEY,
    code_hash  TEXT    NOT NULL UNIQUE,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
) STRICT;

CREATE TABLE password_resets (
    account_id TEXT    PRIMARY KEY REFERENCES accounts (id) ON DELETE CASCADE,
    code_hash  TEXT    NOT NULL UNIQUE,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
) STRICT;

CREATE TABLE files (
    id            TEXT    PRIMARY KEY,
    storage       TEXT    NOT NULL REFERENCES storages (name),
    account_id    TEXT    REFERENCES accounts (id),
    name          TEXT    NOT NULL,
    extension     TEXT    NOT NULL,
    type          TEXT    NOT NULL,
    category      TEXT    NOT NULL CHECK (category IN ('image', 'video', 'audio', 'document', 'other')),
    size          INTEGER NOT NULL,
    private       INTEGER NOT NULL,
    uploaded_at   INTEGER NOT NULL,
    expires_at    INTEGER,
    deletion_hash TEXT    UNIQUE,
    ip            TEXT,
    meta_outdated INTEGER NOT NULL
) STRICT;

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
    size          INTEGER NOT NULL,
    private       INTEGER NOT NULL,
    duration      INTEGER,
    part_size     INTEGER NOT NULL,
    file_key      BLOB    NOT NULL,
    sealed_key    BLOB,
    password_salt BLOB,
    deletable     INTEGER NOT NULL,
    ip            TEXT,
    created_at    INTEGER NOT NULL,
    expires_at    INTEGER NOT NULL
) STRICT;

CREATE INDEX uploads_account ON uploads (account_id);
CREATE INDEX uploads_expiry ON uploads (expires_at);

CREATE TABLE upload_parts (
    upload_id TEXT    NOT NULL REFERENCES uploads (id) ON DELETE CASCADE,
    number    INTEGER NOT NULL,
    size      INTEGER NOT NULL,
    PRIMARY KEY (upload_id, number)
) STRICT;

CREATE TABLE ip_blocks (
    id         TEXT    PRIMARY KEY,
    "range"    TEXT    NOT NULL UNIQUE,
    until      INTEGER NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE daily_uploads (
    day   INTEGER PRIMARY KEY,
    count INTEGER NOT NULL,
    size  INTEGER NOT NULL
) STRICT;
