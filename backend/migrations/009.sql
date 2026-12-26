ALTER TABLE jobs DROP COLUMN kind;
ALTER TABLE jobs ADD COLUMN kind TEXT NOT NULL DEFAULT 'worker.readiness' CHECK(kind IN ('worker.readiness','files.change'));
