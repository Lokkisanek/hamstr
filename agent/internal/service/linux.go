//go:build linux

package service

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// System-wide when run as root (servers), per user otherwise (desktops).
func systemWide() bool { return os.Geteuid() == 0 }

func unitPath() (string, error) {
	if systemWide() {
		return filepath.Join("/etc/systemd/system", UnitName), nil
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfg, "systemd", "user", UnitName), nil
}

func systemctl(args ...string) *exec.Cmd {
	if !systemWide() {
		args = append([]string{"--user"}, args...)
	}
	return exec.Command("systemctl", args...)
}

// InstallDir is where the agent copies itself for the service.
func InstallDir(configDir string) string {
	if systemWide() {
		return "/usr/local/bin"
	}
	return filepath.Join(configDir, "bin")
}

// ExeName is the agent's file name on this platform.
const ExeName = "hamstr-agent"

// quote quotes a systemd command-line argument.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%").Replace(s) + `"`
}

// Unit renders the systemd unit.
func Unit(s Spec, systemWide bool) string {
	cmd := []string{quote(s.Exe)}
	for _, a := range s.Args() {
		cmd = append(cmd, quote(a))
	}
	target := "default.target"
	if systemWide {
		target = "multi-user.target"
	}
	return fmt.Sprintf(`[Unit]
Description=%s: %s
Wants=network-online.target
After=network-online.target

[Service]
ExecStart=%s
Restart=always
RestartSec=60
Nice=10
IOSchedulingClass=idle

[Install]
WantedBy=%s
`, DisplayName, Description, strings.Join(cmd, " "), target)
}

// Install writes the unit, enables it and starts it.
func Install(s Spec) (string, error) {
	if _, err := exec.LookPath("systemctl"); err != nil {
		return "", ErrUnsupported
	}
	path, err := unitPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(Unit(s, systemWide())), 0o644); err != nil {
		return "", err
	}
	for _, args := range [][]string{{"daemon-reload"}, {"enable", UnitName}, {"restart", UnitName}} {
		if out, err := systemctl(args...).CombinedOutput(); err != nil {
			return "", fmt.Errorf("systemctl %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
		}
	}
	if systemWide() {
		return "It starts automatically when this computer starts.", nil
	}
	return "It starts automatically when you log in. To keep it running when you are logged out, run: sudo loginctl enable-linger " + os.Getenv("USER"), nil
}

// Uninstall stops and removes the unit.
func Uninstall() error {
	path, err := unitPath()
	if err != nil {
		return err
	}
	_ = systemctl("disable", "--now", UnitName).Run()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = systemctl("daemon-reload").Run()
	return nil
}

// Status reports whether the unit is installed and running.
func Status() (State, error) {
	path, err := unitPath()
	if err != nil {
		return NotInstalled, err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return NotInstalled, nil
	}
	if systemctl("is-active", "--quiet", UnitName).Run() == nil {
		return Running, nil
	}
	return Stopped, nil
}

// RunningAsService is only meaningful on Windows.
func RunningAsService() bool { return false }
