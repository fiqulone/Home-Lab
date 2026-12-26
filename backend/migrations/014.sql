CREATE TABLE backup_repositories (
    id TEXT PRIMARY KEY,
    target TEXT NOT NULL,
    attempted INTEGER NOT NULL,
    registered INTEGER NOT NULL DEFAULT 0 CHECK(registered IN (0,1)),
    checked INTEGER NOT NULL DEFAULT 0,
    locked_until INTEGER NOT NULL DEFAULT 0,
    verified_bytes INTEGER NOT NULL DEFAULT 0
) STRICT;
