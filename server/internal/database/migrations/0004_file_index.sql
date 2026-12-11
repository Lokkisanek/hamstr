-- A searchable list of the files and folders in the newest backup of each
-- backed-up folder. Rebuilt from the backups whenever a new one appears,
-- so it can always be thrown away.
CREATE TABLE indexed_folders (
    device_id   TEXT NOT NULL REFERENCES devices (id) ON DELETE CASCADE,
    folder      TEXT NOT NULL, -- path on the device
    folder_name TEXT NOT NULL,
    snapshot_id TEXT NOT NULL,
    indexed_at  TEXT NOT NULL,
    PRIMARY KEY (device_id, folder)
);

CREATE TABLE file_index (
    device_id TEXT    NOT NULL,
    folder    TEXT    NOT NULL,
    path      TEXT    NOT NULL, -- inside the backup, "/"-separated
    name      TEXT    NOT NULL,
    -- name in lower case without accents, for matching
    search    TEXT    NOT NULL,
    type      TEXT    NOT NULL, -- "file" or "folder"
    size      INTEGER NOT NULL,
    modified  TEXT    NOT NULL,
    FOREIGN KEY (device_id, folder) REFERENCES indexed_folders (device_id, folder) ON DELETE CASCADE
);

CREATE INDEX file_index_folder ON file_index (device_id, folder);
