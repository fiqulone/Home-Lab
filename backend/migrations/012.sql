CREATE TABLE db_connections (
    id TEXT PRIMARY KEY,
    engine TEXT NOT NULL CHECK(engine IN ('mysql','mariadb','postgresql','mongodb','redis','sqlite')),
    target TEXT NOT NULL,
    registered_at INTEGER NOT NULL
) STRICT;
