-- Basic information about this Hamstr installation (always exactly one row).
CREATE TABLE server_info (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    instance_id TEXT    NOT NULL,
    created_at  TEXT    NOT NULL
);
