//go:build !darwin && !linux && !windows

package service

import "path/filepath"

// InstallDir is where the agent would copy itself for the service.
func InstallDir(configDir string) string { return filepath.Join(configDir, "bin") }

// ExeName is the agent's file name on this platform.
const ExeName = "hamstr-agent"

// Install is not supported here.
func Install(Spec) (string, error) { return "", ErrUnsupported }

// Uninstall is not supported here.
func Uninstall() error { return ErrUnsupported }

// Status always reports NotInstalled here.
func Status() (State, error) { return NotInstalled, nil }

// RunningAsService is only meaningful on Windows.
func RunningAsService() bool { return false }
