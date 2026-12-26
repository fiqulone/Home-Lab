CREATE TABLE deferred_totp (
    user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE
) STRICT;

CREATE TABLE pending_totp (
    session_id TEXT PRIMARY KEY REFERENCES sessions(id) ON DELETE CASCADE,
    ciphertext BLOB NOT NULL,
    expires_at INTEGER NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE TRIGGER finish_deferred AFTER UPDATE OF mfa_enabled ON users
WHEN NEW.mfa_enabled=1 BEGIN
    DELETE FROM deferred_totp WHERE user_id=NEW.id;
END;
