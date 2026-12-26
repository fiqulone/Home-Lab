CREATE TABLE settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 1 CHECK (version > 0),
    CHECK (
        (key = 'locale' AND value IN ('id-ID', 'en-US')) OR
        (key = 'timezone' AND value IN ('UTC', 'Asia/Jakarta', 'Asia/Makassar', 'Asia/Jayapura'))
    )
) STRICT;
