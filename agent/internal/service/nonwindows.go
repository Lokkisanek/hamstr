//go:build !windows

package service

import (
	"context"
	"errors"
)

// RunService is only used on Windows.
func RunService(func(ctx context.Context) error) error {
	return errors.New("not running as a Windows service")
}

// Preflight checks that the service can be installed before anything is
// copied. Nothing to check outside Windows.
func Preflight() error { return nil }
