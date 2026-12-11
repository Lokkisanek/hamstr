package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckCreatesFolderAndReportsSpace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b")
	info, err := Check(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Path != path || info.TotalBytes == 0 || info.FreeBytes > info.TotalBytes {
		t.Errorf("unexpected info: %+v", info)
	}
	entries, _ := os.ReadDir(path)
	if len(entries) != 0 {
		t.Errorf("write test file was left behind: %v", entries)
	}
}

func TestCheckRejectsUnusablePaths(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"", "relative/path", file} {
		if _, err := Check(p); err == nil {
			t.Errorf("Check(%q) should fail", p)
		}
	}
}
