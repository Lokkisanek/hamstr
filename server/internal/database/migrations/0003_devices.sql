-- Computers and phones that back up to this server.
CREATE TABLE devices (
    id           TEXT    PRIMARY KEY,
    name         TEXT    NOT NULL,
    platform     TEXT    NOT NULL,
    hostname     TEXT    NOT NULL,
    -- SHA-256 of the device token; NULL once the device is removed.
    token_hash   TEXT    UNIQUE,
    created_by   INTEGER NOT NULL REFERENCES users (id),
    created_at   TEXT    NOT NULL,
    last_seen_at TEXT,
    removed_at   TEXT
);

-- One-time codes an admin creates to pair a new device.
CREATE TABLE pairing_codes (
    code_hash  TEXT    PRIMARY KEY,
    created_by INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TEXT    NOT NULL,
    expires_at TEXT    NOT NULL,
    used_at    TEXT
);
