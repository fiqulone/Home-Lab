ALTER TABLE jobs RENAME COLUMN kind TO old_kind;
ALTER TABLE jobs ADD COLUMN kind TEXT NOT NULL DEFAULT 'worker.readiness' CHECK(kind IN ('worker.readiness','files.change','application.deploy'));
UPDATE jobs SET kind=old_kind;
ALTER TABLE jobs DROP COLUMN old_kind;
CREATE TABLE deployments (
 job_id TEXT PRIMARY KEY REFERENCES jobs(id) ON DELETE CASCADE,
 session_id TEXT NOT NULL,
 app TEXT NOT NULL,
 request BLOB NOT NULL
) STRICT;
CREATE UNIQUE INDEX single_deploy ON jobs(kind) WHERE kind='application.deploy' AND state IN ('queued','running');
CREATE TRIGGER deployment_result AFTER UPDATE OF state ON jobs
WHEN NEW.kind='application.deploy' AND NEW.state IN ('success','failed','interrupted') BEGIN
    INSERT INTO audit_events(actor,role,action,resource,event_ref,source,outcome)
    SELECT NEW.actor,'administrator','application.'||NEW.state,app,NEW.id,'loopback',
        CASE WHEN NEW.state='success' THEN 'success' ELSE 'denied' END
    FROM deployments WHERE job_id=NEW.id;
END;
