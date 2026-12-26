ALTER TABLE sessions ADD COLUMN reauthenticated_at INTEGER;

CREATE TABLE resource_grants (
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('volume','database','database_object','application','container','terminal')),
    resource_id TEXT NOT NULL CHECK (length(resource_id) BETWEEN 1 AND 128),
    object_id TEXT NOT NULL DEFAULT '' CHECK (length(object_id) <= 128),
    action TEXT NOT NULL CHECK (action IN ('read','upload','download','operate','connect','manage')),
    expires_at INTEGER NOT NULL CHECK (expires_at > 0),
    CHECK ((kind = 'database_object') = (length(object_id) > 0)),
    PRIMARY KEY (user_id, kind, resource_id, object_id, action)
) STRICT;

CREATE TRIGGER clear_role_grants AFTER UPDATE OF role ON users
WHEN OLD.role <> NEW.role BEGIN
    DELETE FROM resource_grants WHERE user_id=NEW.id;
END;
