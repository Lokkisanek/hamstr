// Package repository manages the Kopia backup repository of each device.
//
// Layout inside the storage folder chosen during setup:
//
//	<storage>/devices/<device-id>/device.json   non-secret description
//	<storage>/devices/<device-id>/repo/          Kopia repository
//
// Every repository has its own password, derived from the installation's
// recovery key, so the recovery key alone can open all backups.
// See docs/adr/0003-one-repository-per-device-over-webdav.md.
package repository

import (
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/kopia/kopia/repo"
	"github.com/kopia/kopia/repo/blob/filesystem"
)

// kdfInfoPrefix versions the password derivation; never change it for
// existing repositories.
const kdfInfoPrefix = "hamstr/device-repository/v1/"

// DevicePassword derives the repository password for a device.
func DevicePassword(recoveryKey, deviceID string) (string, error) {
	key, err := hkdf.Key(sha256.New, []byte(recoveryKey), nil, kdfInfoPrefix+deviceID, 32)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(key), nil
}

// DeviceDir is the folder holding everything for one device.
func DeviceDir(storageRoot, deviceID string) string {
	return filepath.Join(storageRoot, "devices", deviceID)
}

// RepoDir is the Kopia repository folder of a device.
func RepoDir(storageRoot, deviceID string) string {
	return filepath.Join(DeviceDir(storageRoot, deviceID), "repo")
}

// DeviceInfo is written next to each repository as device.json. It holds no
// secrets; it helps people (and a future recovery tool) know what is what.
type DeviceInfo struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Platform  string    `json:"platform"`
	CreatedAt time.Time `json:"created_at"`
	KDF       string    `json:"password_derivation"`
}

// InitDevice creates the device folder and an empty, encrypted Kopia
// repository in it.
func InitDevice(ctx context.Context, storageRoot string, info DeviceInfo, recoveryKey string) error {
	if info.ID == "" {
		return errors.New("device id is required")
	}
	dir := RepoDir(storageRoot, info.ID)
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("repository for device %s already exists", info.ID)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create device folder: %w", err)
	}

	info.KDF = "hkdf-sha256:" + kdfInfoPrefix + "<id>"
	meta, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(DeviceDir(storageRoot, info.ID), "device.json"), meta, 0o640); err != nil {
		return fmt.Errorf("write device.json: %w", err)
	}

	password, err := DevicePassword(recoveryKey, info.ID)
	if err != nil {
		return err
	}
	st, err := filesystem.New(ctx, &filesystem.Options{Path: dir}, true)
	if err != nil {
		return fmt.Errorf("open repository storage: %w", err)
	}
	defer st.Close(ctx)

	if err := repo.Initialize(ctx, st, &repo.NewRepositoryOptions{}, password); err != nil {
		return fmt.Errorf("initialize repository: %w", err)
	}
	return nil
}
