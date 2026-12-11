package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Setting keys.
const (
	SettingStoragePath        = "storage_path"
	SettingRepositoryPassword = "repository_password"
)

// ErrNotFound is returned when a requested row does not exist.
var ErrNotFound = errors.New("not found")

// ErrSetupAlreadyComplete is returned when setup runs a second time.
var ErrSetupAlreadyComplete = errors.New("setup has already been completed")

// User is a person who can sign in.
type User struct {
	ID           int64
	Username     string
	DisplayName  string
	PasswordHash string
	Role         string
	CreatedAt    time.Time
}

// SetupInput is everything the first-run wizard creates in one go.
type SetupInput struct {
	Admin              User
	StoragePath        string
	RepositoryPassword string
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

// SetupComplete reports whether an admin account exists.
func (db *DB) SetupComplete(ctx context.Context) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&n)
	return n > 0, err
}

// CompleteSetup creates the first admin and stores the initial settings
// atomically. It fails with ErrSetupAlreadyComplete if an admin exists.
func (db *DB) CompleteSetup(ctx context.Context, in SetupInput) (User, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit

	var admins int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&admins); err != nil {
		return User{}, err
	}
	if admins > 0 {
		return User{}, ErrSetupAlreadyComplete
	}

	created := now()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO users (username, display_name, password_hash, role, created_at) VALUES (?, ?, ?, 'admin', ?)`,
		in.Admin.Username, in.Admin.DisplayName, in.Admin.PasswordHash, created)
	if err != nil {
		return User{}, fmt.Errorf("create admin: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return User{}, err
	}

	for key, value := range map[string]string{
		SettingStoragePath:        in.StoragePath,
		SettingRepositoryPassword: in.RepositoryPassword,
	} {
		if _, err := tx.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)`, key, value); err != nil {
			return User{}, fmt.Errorf("store setting %s: %w", key, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	return db.UserByID(ctx, id)
}

// Setting returns a setting value or ErrNotFound.
func (db *DB) Setting(ctx context.Context, key string) (string, error) {
	var v string
	err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return v, err
}

const userColumns = `id, username, display_name, password_hash, role, created_at`

func scanUser(row *sql.Row) (User, error) {
	var u User
	var created string
	err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &u.PasswordHash, &u.Role, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	u.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return u, nil
}

// UserByID returns a user or ErrNotFound.
func (db *DB) UserByID(ctx context.Context, id int64) (User, error) {
	return scanUser(db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id))
}

// UserByUsername returns a user (case-insensitive) or ErrNotFound.
func (db *DB) UserByUsername(ctx context.Context, username string) (User, error) {
	return scanUser(db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE username = ?`, username))
}

// CreateSession stores a session for the given token hash.
func (db *DB) CreateSession(ctx context.Context, tokenHash string, userID int64, expires time.Time) error {
	_, err := db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES (?, ?, ?, ?)`,
		tokenHash, userID, now(), expires.UTC().Format(time.RFC3339))
	return err
}

// SessionUser returns the user owning a valid, unexpired session.
func (db *DB) SessionUser(ctx context.Context, tokenHash string) (User, error) {
	return scanUser(db.QueryRowContext(ctx,
		`SELECT u.id, u.username, u.display_name, u.password_hash, u.role, u.created_at
		   FROM sessions s JOIN users u ON u.id = s.user_id
		  WHERE s.token_hash = ? AND s.expires_at > ?`,
		tokenHash, now()))
}

// DeleteSession removes a session (sign out).
func (db *DB) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

// DeleteExpiredSessions cleans up old sessions.
func (db *DB) DeleteExpiredSessions(ctx context.Context) error {
	_, err := db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now())
	return err
}
