//go:build darwin

package service

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlistIsValid(t *testing.T) {
	s := Spec{
		Exe:           "/Users/ada/Library/Application Support/hamstr-agent/bin/hamstr-agent",
		ConfigDir:     "/Users/ada/Tom & Jerry <test>",
		PassConfigDir: true,
		LogFile:       "/Users/ada/Tom & Jerry <test>/agent.log",
	}
	p := Plist(s)
	if !strings.Contains(p, "Tom &amp; Jerry &lt;test&gt;") || !strings.Contains(p, "<string>--dir</string>") {
		t.Fatalf("plist not escaped or missing args:\n%s", p)
	}
	if _, err := exec.LookPath("plutil"); err != nil {
		t.Skip("plutil not available")
	}
	file := filepath.Join(t.TempDir(), "job.plist")
	os.WriteFile(file, []byte(p), 0o644)
	if out, err := exec.Command("plutil", "-lint", file).CombinedOutput(); err != nil {
		t.Fatalf("plutil: %v %s", err, out)
	}
}
