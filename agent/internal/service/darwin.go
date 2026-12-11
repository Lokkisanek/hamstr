//go:build darwin

package service

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func plistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", Label+".plist"), nil
}

func domain() string { return fmt.Sprintf("gui/%d", os.Getuid()) }

// InstallDir is where the agent copies itself for the service.
func InstallDir(configDir string) string { return filepath.Join(configDir, "bin") }

// ExeName is the agent's file name on this platform.
const ExeName = "hamstr-agent"

// Plist renders the launchd job. It runs while the user is logged in,
// starts at login and restarts if it stops.
func Plist(s Spec) string {
	var b strings.Builder
	esc := func(v string) string {
		var e bytes.Buffer
		_ = xml.EscapeText(&e, []byte(v))
		return e.String()
	}
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>` + Label + `</string>
  <key>ProgramArguments</key>
  <array>
    <string>` + esc(s.Exe) + `</string>
`)
	for _, a := range s.Args() {
		b.WriteString("    <string>" + esc(a) + "</string>\n")
	}
	b.WriteString(`  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>ThrottleInterval</key>
  <integer>60</integer>
  <key>ProcessType</key>
  <string>Background</string>
  <key>LowPriorityIO</key>
  <true/>
  <key>Nice</key>
  <integer>10</integer>
  <key>StandardErrorPath</key>
  <string>` + esc(s.LogFile) + `</string>
</dict>
</plist>
`)
	return b.String()
}

// Install writes the launchd job and starts it.
func Install(s Spec) (string, error) {
	path, err := plistPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	// Replace a running job (re-install after an update).
	_ = exec.Command("launchctl", "bootout", domain()+"/"+Label).Run()
	if err := os.WriteFile(path, []byte(Plist(s)), 0o644); err != nil {
		return "", err
	}
	if out, err := exec.Command("launchctl", "bootstrap", domain(), path).CombinedOutput(); err != nil {
		return "", fmt.Errorf("launchctl bootstrap: %v: %s", err, strings.TrimSpace(string(out)))
	}
	return "It starts automatically when you log in to this Mac.", nil
}

// Uninstall stops the job and removes it.
func Uninstall() error {
	path, err := plistPath()
	if err != nil {
		return err
	}
	_ = exec.Command("launchctl", "bootout", domain()+"/"+Label).Run()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Status reports whether the job is installed and running.
func Status() (State, error) {
	path, err := plistPath()
	if err != nil {
		return NotInstalled, err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return NotInstalled, nil
	}
	out, err := exec.Command("launchctl", "print", domain()+"/"+Label).Output()
	if err != nil {
		return Stopped, nil
	}
	if strings.Contains(string(out), "state = running") {
		return Running, nil
	}
	return Stopped, nil
}

// RunningAsService is only meaningful on Windows.
func RunningAsService() bool { return false }
