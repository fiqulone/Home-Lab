CREATE TABLE panel_profile (
    id INTEGER PRIMARY KEY CHECK(id=1),
    alias TEXT NOT NULL CHECK(length(alias) BETWEEN 1 AND 63),
    interface TEXT NOT NULL CHECK(length(interface) BETWEEN 1 AND 15),
    revision INTEGER NOT NULL CHECK(revision>0)
) STRICT;
INSERT INTO panel_profile VALUES(1,'homelabs','auto',1);
