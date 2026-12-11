package database

import (
	"context"
	"io/fs"
	"path/filepath"
	"testing"
)

func TestOpenCreatesDatabaseAndKeepsInstanceID(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "nested", "data")

	db, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	first, err := db.InstanceID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 32 {
		t.Errorf("instance id %q should be 32 hex chars", first)
	}
	db.Close()

	// Re-opening must not re-run migrations or change the instance ID.
	db, err = Open(ctx, dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer db.Close()

	second, err := db.InstanceID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Errorf("instance id changed across restarts: %q -> %q", first, second)
	}

	var applied int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	files, _ := fs.Glob(migrationFiles, "migrations/*.sql")
	if applied != len(files) {
		t.Errorf("applied migrations = %d, want %d", applied, len(files))
	}
}

func TestOpenEnablesWALAndForeignKeys(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var mode string
	if err := db.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want wal", mode)
	}

	var fk int
	if err := db.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if fk != 1 {
		t.Errorf("foreign_keys = %d, want 1", fk)
	}
}
