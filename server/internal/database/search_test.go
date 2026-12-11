package database

import (
	"context"
	"testing"
	"time"
)

func TestSearchKey(t *testing.T) {
	for in, want := range map[string]string{
		"Faktura_Září.PDF": "faktura_zari.pdf",
		"Účtenka ŘÍJEN":    "uctenka rijen",
		"plain.txt":        "plain.txt",
	} {
		if got := SearchKey(in); got != want {
			t.Errorf("SearchKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSearchFiles(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	admin, err := db.CompleteSetup(ctx, SetupInput{
		Admin: User{Username: "ada", DisplayName: "Ada", PasswordHash: "x"}, StoragePath: "/s", RepositoryPassword: "k",
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := db.ExecContext(ctx, `INSERT INTO users (username, display_name, password_hash, role, created_at)
		VALUES ('bob', 'Bob', 'x', 'member', ?)`, now())
	if err != nil {
		t.Fatal(err)
	}
	bobID, _ := res.LastInsertId()
	bob := User{ID: bobID, Role: "member"}

	for _, d := range []struct {
		id string
		by int64
	}{{"ada-mac", admin.ID}, {"bob-pc", bobID}} {
		if _, err := db.ExecContext(ctx, `INSERT INTO devices (id, name, platform, hostname, token_hash, created_by, created_at)
			VALUES (?, ?, 'macos', 'h', ?, ?, ?)`, d.id, d.id+" name", d.id, d.by, now()); err != nil {
			t.Fatal(err)
		}
	}
	mod := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	if err := db.ReplaceFolderIndex(ctx, "ada-mac", "/Users/ada/Documents", "Documents", "snap1", []IndexEntry{
		{Path: "Taxes", Name: "Taxes", Type: "folder", Modified: mod},
		{Path: "Taxes/Faktura_Září.pdf", Name: "Faktura_Září.pdf", Type: "file", Size: 10, Modified: mod},
		{Path: "Taxes/faktura.pdf", Name: "faktura.pdf", Type: "file", Size: 5, Modified: mod},
		{Path: "100%_done.txt", Name: "100%_done.txt", Type: "file", Modified: mod},
		{Path: "1000 done.txt", Name: "1000 done.txt", Type: "file", Modified: mod},
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.ReplaceFolderIndex(ctx, "bob-pc", `C:\Users\bob\Docs`, "Docs", "snapB", []IndexEntry{
		{Path: "faktura bob.pdf", Name: "faktura bob.pdf", Type: "file", Modified: mod},
	}); err != nil {
		t.Fatal(err)
	}

	names := func(u User, q string) []string {
		t.Helper()
		hits, err := db.SearchFiles(ctx, u, q, 50)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, h := range hits {
			out = append(out, h.Name)
		}
		return out
	}

	// Exact name first, then shorter names; accents don't matter.
	if got := names(admin, "faktura.pdf"); len(got) != 1 || got[0] != "faktura.pdf" {
		t.Errorf("exact: %q", got)
	}
	if got := names(admin, "FAKTURA"); len(got) != 3 || got[0] != "faktura.pdf" {
		t.Errorf("admin sees all devices, best first: %q", got)
	}
	if got := names(admin, "zari"); len(got) != 1 || got[0] != "Faktura_Září.pdf" {
		t.Errorf("accents: %q", got)
	}
	if got := names(admin, "září faktura"); len(got) != 1 {
		t.Errorf("all words must match: %q", got)
	}
	// % and _ are literal.
	if got := names(admin, "100%"); len(got) != 1 || got[0] != "100%_done.txt" {
		t.Errorf("escaping: %q", got)
	}
	if got := names(admin, "   "); len(got) != 0 {
		t.Errorf("blank query: %q", got)
	}
	// Bob only sees his own device.
	if got := names(bob, "faktura"); len(got) != 1 || got[0] != "faktura bob.pdf" {
		t.Errorf("member: %q", got)
	}

	// Re-indexing replaces; pruning forgets a folder that's no longer backed up.
	if err := db.ReplaceFolderIndex(ctx, "ada-mac", "/Users/ada/Documents", "Documents", "snap2", nil); err != nil {
		t.Fatal(err)
	}
	if got := names(admin, "faktura"); len(got) != 1 {
		t.Errorf("after re-index: %q", got)
	}
	if snap, _ := db.IndexedSnapshot(ctx, "ada-mac", "/Users/ada/Documents"); snap != "snap2" {
		t.Errorf("indexed snapshot %q", snap)
	}
	if err := db.PruneIndex(ctx, "bob-pc", nil); err != nil {
		t.Fatal(err)
	}
	if got := names(admin, "faktura"); len(got) != 0 {
		t.Errorf("after prune: %q", got)
	}
	if snap, _ := db.IndexedSnapshot(ctx, "bob-pc", `C:\Users\bob\Docs`); snap != "" {
		t.Errorf("pruned folder still indexed: %q", snap)
	}
}
