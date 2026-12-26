CREATE TABLE audit_events (
    id INTEGER PRIMARY KEY,
    at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    actor TEXT NOT NULL,
    role TEXT NOT NULL,
    action TEXT NOT NULL,
    resource TEXT NOT NULL,
    outcome TEXT NOT NULL DEFAULT 'success' CHECK(outcome IN ('success','denied')),
    source TEXT NOT NULL DEFAULT 'local',
    event_ref TEXT NOT NULL DEFAULT (lower(hex(randomblob(16))))
) STRICT;
CREATE INDEX audit_actor ON audit_events(actor,id);
CREATE TRIGGER audit_no_update BEFORE UPDATE ON audit_events BEGIN
    SELECT RAISE(ABORT,'immutable audit');
END;
CREATE TRIGGER audit_no_delete BEFORE DELETE ON audit_events BEGIN
    SELECT RAISE(ABORT,'immutable audit');
END;
CREATE TRIGGER audit_setup AFTER INSERT ON users BEGIN
    INSERT INTO audit_events(actor,role,action,resource) VALUES(NEW.id,NEW.role,'account.create','account');
END;
CREATE TRIGGER audit_account AFTER UPDATE OF password_hash,role,mfa_enabled ON users BEGIN
    INSERT INTO audit_events(actor,role,action,resource) VALUES(NEW.id,NEW.role,
        CASE WHEN OLD.role<>NEW.role THEN 'role.change' WHEN OLD.password_hash<>NEW.password_hash THEN 'password.change' ELSE 'mfa.change' END,'account');
END;
CREATE TRIGGER audit_session AFTER INSERT ON sessions BEGIN
    INSERT INTO audit_events(actor,role,action,resource,source)
    SELECT id,role,'session.start','session','loopback' FROM users WHERE id=NEW.user_id;
END;
CREATE TRIGGER audit_end AFTER DELETE ON sessions BEGIN
    INSERT INTO audit_events(actor,role,action,resource)
    SELECT id,role,'session.end','session' FROM users WHERE id=OLD.user_id;
END;
CREATE TRIGGER audit_reauth AFTER UPDATE OF token_hash ON sessions BEGIN
    INSERT INTO audit_events(actor,role,action,resource,source)
    SELECT id,role,'session.reauth','session','loopback' FROM users WHERE id=NEW.user_id;
END;
CREATE TRIGGER audit_cancel AFTER UPDATE OF state ON jobs WHEN NEW.state='cancelled' AND OLD.state<>NEW.state BEGIN
    INSERT INTO audit_events(actor,role,action,resource)
    SELECT id,role,'job.cancel',NEW.id FROM users WHERE id=NEW.actor;
END;
