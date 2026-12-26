ALTER TABLE backup_repositories ADD COLUMN minimum_days INTEGER NOT NULL DEFAULT 0;
ALTER TABLE backup_repositories ADD COLUMN source TEXT NOT NULL DEFAULT '';
CREATE TABLE archive_permissions (
 user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 repository TEXT NOT NULL REFERENCES backup_repositories(id),
 capability TEXT NOT NULL CHECK(capability IN ('backup','restore')),
 expires INTEGER NOT NULL,
 PRIMARY KEY(user_id,repository,capability)
) STRICT;
CREATE TABLE archive_plans (
 repository TEXT PRIMARY KEY REFERENCES backup_repositories(id),
 target TEXT NOT NULL,
 actor TEXT NOT NULL,
 config TEXT NOT NULL,
 due INTEGER NOT NULL
) STRICT;
CREATE TABLE archive_runs (
 id TEXT PRIMARY KEY,
 repository TEXT NOT NULL,
 target TEXT NOT NULL,
 source TEXT NOT NULL,
 actor TEXT NOT NULL,
 request_key TEXT NOT NULL,
 operation TEXT NOT NULL,
 snapshot TEXT NOT NULL,
 started INTEGER NOT NULL,
 state TEXT NOT NULL,
 evidence TEXT NOT NULL DEFAULT '{}',
 UNIQUE(actor,request_key)
) STRICT;
CREATE UNIQUE INDEX archive_active ON archive_runs(state) WHERE state='running';
CREATE TABLE archive_reviews (
 ticket TEXT PRIMARY KEY,
 actor TEXT NOT NULL,
 session_id TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
 snapshot TEXT NOT NULL,
 issued INTEGER NOT NULL
) STRICT;
CREATE TABLE volume_guard (
 volume TEXT PRIMARY KEY,
 reason TEXT NOT NULL,
 at INTEGER NOT NULL
) STRICT;
CREATE TABLE volume_activity (
 volume TEXT NOT NULL,
 session TEXT NOT NULL,
 at INTEGER NOT NULL,
 destructive INTEGER NOT NULL
) STRICT;
CREATE INDEX volume_activity_time ON volume_activity(at);
CREATE TRIGGER archive_role_change AFTER UPDATE OF role ON users WHEN OLD.role<>NEW.role BEGIN
 DELETE FROM archive_permissions WHERE user_id=NEW.id;
END;
