package database

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Device is a computer or phone that backs up to this server.
type Device struct {
	ID         string
	Name       string
	Platform   string
	Hostname   string
	CreatedBy  int64
	CreatedAt  time.Time
	LastSeenAt *time.Time
	RemovedAt  *time.Time
}

// ErrPairingCodeInvalid means the code is unknown, used or expired.
var ErrPairingCodeInvalid = errors.New("pairing code is invalid, used or expired")

// CreatePairingCode stores the hash of a new one-time pairing code.
func (db *DB) CreatePairingCode(ctx context.Context, codeHash string, userID int64, expires time.Time) error {
	_, err := db.ExecContext(ctx,
		`INSERT INTO pairing_codes (code_hash, created_by, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		codeHash, userID, now(), expires.UTC().Format(time.RFC3339))
	return err
}

// PairDevice consumes a pairing code and creates the device in one
// transaction, so a code can never pair two devices.
func (db *DB) PairDevice(ctx context.Context, codeHash string, d Device, tokenHash string) (Device, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Device{}, err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit

	ts := now()
	var createdBy int64
	err = tx.QueryRowContext(ctx,
		`UPDATE pairing_codes SET used_at = ?
		  WHERE code_hash = ? AND used_at IS NULL AND expires_at > ?
		  RETURNING created_by`,
		ts, codeHash, ts).Scan(&createdBy)
	if errors.Is(err, sql.ErrNoRows) {
		return Device{}, ErrPairingCodeInvalid
	}
	if err != nil {
		return Device{}, err
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO devices (id, name, platform, hostname, token_hash, created_by, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.Name, d.Platform, d.Hostname, tokenHash, createdBy, ts); err != nil {
		return Device{}, err
	}
	if err := tx.Commit(); err != nil {
		return Device{}, err
	}
	return db.DeviceByID(ctx, d.ID)
}

const deviceColumns = `id, name, platform, hostname, created_by, created_at, last_seen_at, removed_at`

type rowScanner interface{ Scan(...any) error }

func scanDevice(row rowScanner) (Device, error) {
	var d Device
	var created string
	var lastSeen, removed sql.NullString
	if err := row.Scan(&d.ID, &d.Name, &d.Platform, &d.Hostname, &d.CreatedBy, &created, &lastSeen, &removed); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Device{}, ErrNotFound
		}
		return Device{}, err
	}
	d.CreatedAt, _ = time.Parse(time.RFC3339, created)
	d.LastSeenAt = parseOptionalTime(lastSeen)
	d.RemovedAt = parseOptionalTime(removed)
	return d, nil
}

func parseOptionalTime(s sql.NullString) *time.Time {
	if !s.Valid {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s.String)
	if err != nil {
		return nil
	}
	return &t
}

// DeviceByID returns a device (including removed ones) or ErrNotFound.
func (db *DB) DeviceByID(ctx context.Context, id string) (Device, error) {
	return scanDevice(db.QueryRowContext(ctx, `SELECT `+deviceColumns+` FROM devices WHERE id = ?`, id))
}

// ActiveDeviceByToken returns the non-removed device owning the token hash.
func (db *DB) ActiveDeviceByToken(ctx context.Context, tokenHash string) (Device, error) {
	return scanDevice(db.QueryRowContext(ctx,
		`SELECT `+deviceColumns+` FROM devices WHERE token_hash = ? AND removed_at IS NULL`, tokenHash))
}

// ListDevices returns devices that have not been removed, newest first.
func (db *DB) ListDevices(ctx context.Context) ([]Device, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT `+deviceColumns+` FROM devices WHERE removed_at IS NULL ORDER BY created_at DESC, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	devices := []Device{}
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		devices = append(devices, d)
	}
	return devices, rows.Err()
}

// TouchDevice records that a device was just seen.
func (db *DB) TouchDevice(ctx context.Context, id string) error {
	_, err := db.ExecContext(ctx, `UPDATE devices SET last_seen_at = ? WHERE id = ?`, now(), id)
	return err
}

// RemoveDevice revokes a device's access. Its backups stay on disk.
func (db *DB) RemoveDevice(ctx context.Context, id string) error {
	res, err := db.ExecContext(ctx,
		`UPDATE devices SET removed_at = ?, token_hash = NULL WHERE id = ? AND removed_at IS NULL`, now(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
