package service

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSpecArgs(t *testing.T) {
	s := Spec{Exe: "/x/hamstr-agent", ConfigDir: "/cfg dir", LogFile: "/cfg dir/agent.log"}
	if got := s.Args(); !slices.Equal(got, []string{"run", "--log", "/cfg dir/agent.log"}) {
		t.Errorf("args: %q", got)
	}
	s.PassConfigDir = true
	if got := s.Args(); !slices.Equal(got, []string{"run", "--log", "/cfg dir/agent.log", "--dir", "/cfg dir"}) {
		t.Errorf("args with dir: %q", got)
	}
}

func TestCopyExecutable(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "bin", ExeName)
	if err := CopyExecutable(dst); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dst)
	if err != nil || info.Size() == 0 {
		t.Fatalf("copy: %v %v", info, err)
	}
	// Copying again (update) replaces the file.
	if err := CopyExecutable(dst); err != nil {
		t.Fatal(err)
	}
}
