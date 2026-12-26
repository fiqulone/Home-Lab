CREATE TABLE jobs (
    id TEXT PRIMARY KEY,
    actor TEXT NOT NULL CHECK (length(actor) BETWEEN 1 AND 128),
    profile TEXT NOT NULL CHECK (profile IN ('files','docker','database','backup','terminal','system')),
    kind TEXT NOT NULL DEFAULT 'worker.readiness' CHECK (kind = 'worker.readiness'),
    request_key TEXT NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
    retry_of TEXT UNIQUE REFERENCES jobs(id),
    state TEXT NOT NULL CHECK (state IN ('queued','running','success','failed','cancelled','interrupted')),
    progress INTEGER NOT NULL CHECK (progress BETWEEN 0 AND 100),
    sequence INTEGER NOT NULL DEFAULT 1 CHECK (sequence > 0),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(actor, request_key)
) STRICT;

CREATE INDEX jobs_queue ON jobs(state, created_at, id);
CREATE INDEX jobs_actor ON jobs(actor, created_at, id);

CREATE TABLE job_events (
    job_id TEXT NOT NULL REFERENCES jobs(id) ON DELETE CASCADE,
    sequence INTEGER NOT NULL,
    state TEXT NOT NULL,
    progress INTEGER NOT NULL,
    recorded_at TEXT NOT NULL,
    PRIMARY KEY(job_id, sequence)
) STRICT;

CREATE TRIGGER jobs_created AFTER INSERT ON jobs BEGIN
    INSERT INTO job_events VALUES (NEW.id, NEW.sequence, NEW.state, NEW.progress, NEW.updated_at);
END;

CREATE TRIGGER jobs_changed AFTER UPDATE OF sequence ON jobs BEGIN
    INSERT INTO job_events VALUES (NEW.id, NEW.sequence, NEW.state, NEW.progress, NEW.updated_at);
    DELETE FROM job_events WHERE job_id = NEW.id AND sequence <= NEW.sequence - 32;
END;
