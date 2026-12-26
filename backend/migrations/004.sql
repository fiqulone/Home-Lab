CREATE TABLE users (
    id TEXT PRIMARY KEY,
    username TEXT NOT NULL UNIQUE COLLATE NOCASE CHECK (length(username) BETWEEN 3 AND 64),
    role TEXT NOT NULL CHECK (role IN ('administrator','operator','viewer')),
    password_algorithm TEXT NOT NULL CHECK (password_algorithm = 'argon2id'),
    password_version INTEGER NOT NULL CHECK (password_version = 19),
    memory_kib INTEGER NOT NULL CHECK (memory_kib = 65536),
    iterations INTEGER NOT NULL CHECK (iterations = 3),
    parallelism INTEGER NOT NULL CHECK (parallelism = 2),
    salt BLOB NOT NULL UNIQUE CHECK (length(salt) = 16),
    password_hash BLOB NOT NULL CHECK (length(password_hash) = 32),
    mfa_enabled INTEGER NOT NULL DEFAULT 0 CHECK (mfa_enabled IN (0,1)),
    created_at TEXT NOT NULL
) STRICT;

CREATE TABLE initial_setup (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    administrator_id TEXT NOT NULL REFERENCES users(id),
    completed_at TEXT NOT NULL
) STRICT;

CREATE TABLE login_attempts (
    id INTEGER PRIMARY KEY,
    account TEXT NOT NULL,
    address TEXT NOT NULL,
    attempted_at INTEGER NOT NULL
) STRICT;

CREATE INDEX attempts_time ON login_attempts(attempted_at);
