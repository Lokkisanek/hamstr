// Package storage checks folders that Hamstr will store backups in.
package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Info describes a usable storage location.
type Info struct {
	Path       string `json:"path"`
	FreeBytes  uint64 `json:"free_bytes"`
	TotalBytes uint64 `json:"total_bytes"`
}

// Check makes sure path is an absolute folder Hamstr can write to, creating
// it if needed, and reports the free space on its disk.
func Check(path string) (Info, error) {
	if path == "" {
		return Info{}, errors.New("enter a folder path")
	}
	if !filepath.IsAbs(path) {
		return Info{}, fmt.Errorf("%q is not a full path; it must start with /", path)
	}
	path = filepath.Clean(path)

	if err := os.MkdirAll(path, 0o750); err != nil {
		return Info{}, fmt.Errorf("can't create the folder: %w", err)
	}
	st, err := os.Stat(path)
	if err != nil {
		return Info{}, err
	}
	if !st.IsDir() {
		return Info{}, fmt.Errorf("%q is a file, not a folder", path)
	}

	probe, err := os.CreateTemp(path, ".hamstr-write-test-*")
	if err != nil {
		return Info{}, fmt.Errorf("Hamstr can't write to this folder: %w", err)
	}
	probe.Close()
	os.Remove(probe.Name())

	free, total, err := diskSpace(path)
	if err != nil {
		return Info{}, fmt.Errorf("can't read free space: %w", err)
	}
	return Info{Path: path, FreeBytes: free, TotalBytes: total}, nil
}
