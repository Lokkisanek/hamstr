// Package service installs Hamstr Agent as a background service that starts
// on its own: a launchd agent on macOS, a systemd unit on Linux and a
// Windows service on Windows.
package service

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Name identifies the service on every platform.
const (
	Label       = "io.github.lokkisanek.hamstr-agent" // launchd
	UnitName    = "hamstr-agent.service"              // systemd
	WindowsName = "HamstrAgent"                       // Windows service
	DisplayName = "Hamstr Agent"
	Description = "Backs up chosen folders to your Hamstr server."
)

// ErrUnsupported is returned on platforms without a service manager we know.
var ErrUnsupported = errors.New("installing as a service is not supported on this system; keep `hamstr-agent run` running instead")

// Spec describes how the service runs the agent.
type Spec struct {
	// Exe is the installed copy of hamstr-agent that the service runs.
	Exe string
	// ConfigDir is the agent's config folder. It is passed explicitly when
	// the service runs as another user (Windows) or when HAMSTR_AGENT_DIR
	// was set at install time.
	ConfigDir string
	// PassConfigDir makes the service use ConfigDir explicitly.
	PassConfigDir bool
	// LogFile receives the agent's output.
	LogFile string
}

// Args are the arguments the service starts the agent with.
func (s Spec) Args() []string {
	args := []string{"run", "--log", s.LogFile}
	if s.PassConfigDir {
		args = append(args, "--dir", s.ConfigDir)
	}
	return args
}

// State is what Status reports.
type State string

const (
	NotInstalled State = "not installed"
	Stopped      State = "installed, not running"
	Running      State = "running"
)

// CopyExecutable copies the running hamstr-agent to dst, so the service
// keeps working if the downloaded file is moved or deleted. It does
// nothing when the agent already runs from dst.
func CopyExecutable(dst string) error {
	src, err := os.Executable()
	if err != nil {
		return err
	}
	if src, err = filepath.EvalSymlinks(src); err != nil {
		return err
	}
	if abs, err := filepath.Abs(dst); err == nil {
		if same, _ := sameFile(src, abs); same {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp := dst + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("replace %s (is the service still running?): %w", dst, err)
	}
	return nil
}

func sameFile(a, b string) (bool, error) {
	ia, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	ib, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	return os.SameFile(ia, ib), nil
}
