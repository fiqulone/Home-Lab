CREATE TABLE approved_volumes (
    uuid TEXT PRIMARY KEY CHECK(length(uuid) BETWEEN 4 AND 64),
    mount_point TEXT NOT NULL UNIQUE,
    managed_by TEXT NOT NULL CHECK(managed_by IN ('external','panel')),
    filesystem TEXT NOT NULL,
    capacity INTEGER NOT NULL CHECK(capacity>0),
    created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE application_inventory (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL CHECK(length(name) BETWEEN 1 AND 80),
    url TEXT NOT NULL CHECK(length(url) BETWEEN 1 AND 512),
    online INTEGER NOT NULL CHECK(online IN (0,1)),
    checked_at INTEGER NOT NULL
) STRICT;
