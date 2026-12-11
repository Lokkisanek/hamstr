package database

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// IndexEntry is a file or folder in a backup, for searching.
type IndexEntry struct {
	Path     string
	Name     string
	Type     string
	Size     int64
	Modified time.Time
}

// SearchHit is a search result.
type SearchHit struct {
	DeviceID   string
	DeviceName string
	Folder     string
	FolderName string
	SnapshotID string
	IndexEntry
}

// SearchKey folds a name for matching: lower case, accents removed, so
// "faktura" finds "Faktura_Září.pdf" and "zari" finds it too.
func SearchKey(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	out, _, err := transform.String(t, s)
	if err != nil {
		out = s
	}
	return strings.ToLower(out)
}

// IndexedSnapshot returns the backup a folder was last indexed from, or "".
func (db *DB) IndexedSnapshot(ctx context.Context, deviceID, folder string) (string, error) {
	var id string
	err := db.QueryRowContext(ctx,
		`SELECT snapshot_id FROM indexed_folders WHERE device_id = ? AND folder = ?`,
		deviceID, folder).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// ReplaceFolderIndex swaps a folder's index for the given entries in one
// transaction, so searches never see it half built.
func (db *DB) ReplaceFolderIndex(ctx context.Context, deviceID, folder, folderName, snapshotID string, entries []IndexEntry) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM file_index WHERE device_id = ? AND folder = ?`, deviceID, folder); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO indexed_folders (device_id, folder, folder_name, snapshot_id, indexed_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT (device_id, folder) DO UPDATE SET
		   folder_name = excluded.folder_name, snapshot_id = excluded.snapshot_id, indexed_at = excluded.indexed_at`,
		deviceID, folder, folderName, snapshotID, now()); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO file_index (device_id, folder, path, name, search, type, size, modified)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, e := range entries {
		if _, err := stmt.ExecContext(ctx, deviceID, folder, e.Path, e.Name, SearchKey(e.Name),
			e.Type, e.Size, e.Modified.UTC().Format(time.RFC3339)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// PruneIndex forgets folders of a device that are no longer backed up.
func (db *DB) PruneIndex(ctx context.Context, deviceID string, keepFolders []string) error {
	rows, err := db.QueryContext(ctx, `SELECT folder FROM indexed_folders WHERE device_id = ?`, deviceID)
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, f := range keepFolders {
		keep[f] = true
	}
	var drop []string
	for rows.Next() {
		var f string
		if err := rows.Scan(&f); err != nil {
			rows.Close()
			return err
		}
		if !keep[f] {
			drop = append(drop, f)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, f := range drop {
		if _, err := db.ExecContext(ctx,
			`DELETE FROM indexed_folders WHERE device_id = ? AND folder = ?`, deviceID, f); err != nil {
			return err
		}
	}
	return nil
}

// SearchFiles finds files and folders whose name contains every word of
// the query. Admins search all devices, others only devices they paired.
// It returns at most limit hits, best first.
func (db *DB) SearchFiles(ctx context.Context, user User, query string, limit int) ([]SearchHit, error) {
	words := strings.Fields(SearchKey(query))
	if len(words) == 0 {
		return []SearchHit{}, nil
	}
	where := []string{"d.removed_at IS NULL"}
	var args []any
	if user.Role != "admin" {
		where = append(where, "d.created_by = ?")
		args = append(args, user.ID)
	}
	for _, w := range words {
		where = append(where, `f.search LIKE ? ESCAPE '\'`)
		args = append(args, "%"+likeEscaper.Replace(w)+"%")
	}
	whole := strings.Join(words, " ")
	args = append(args, whole, whole+"%", limit)

	rows, err := db.QueryContext(ctx,
		`SELECT f.device_id, d.name, f.folder, i.folder_name, i.snapshot_id,
		        f.path, f.name, f.type, f.size, f.modified
		   FROM file_index f
		   JOIN indexed_folders i ON i.device_id = f.device_id AND i.folder = f.folder
		   JOIN devices d ON d.id = f.device_id
		  WHERE `+strings.Join(where, " AND ")+`
		  ORDER BY (f.search = ?) DESC, (f.search LIKE ?) DESC, f.type = 'folder' DESC,
		           length(f.name), f.search
		  LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hits := []SearchHit{}
	for rows.Next() {
		var h SearchHit
		var modified string
		if err := rows.Scan(&h.DeviceID, &h.DeviceName, &h.Folder, &h.FolderName, &h.SnapshotID,
			&h.Path, &h.Name, &h.Type, &h.Size, &modified); err != nil {
			return nil, err
		}
		h.Modified, _ = time.Parse(time.RFC3339, modified)
		hits = append(hits, h)
	}
	return hits, rows.Err()
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
