package repository

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDevicePasswordIsStableAndUnique(t *testing.T) {
	a1, _ := DevicePassword("KEY-ONE", "device-a")
	a2, _ := DevicePassword("KEY-ONE", "device-a")
	b, _ := DevicePassword("KEY-ONE", "device-b")
	other, _ := DevicePassword("KEY-TWO", "device-a")

	if a1 != a2 {
		t.Error("same inputs must give the same password")
	}
	if a1 == b || a1 == other {
		t.Error("different devices or keys must give different passwords")
	}
	if len(a1) != 43 { // 32 bytes, base64url without padding
		t.Errorf("unexpected password length %d", len(a1))
	}
	// Pin the derivation so an accidental change can't lock people out of
	// existing backups. Value cross-checked with an independent RFC 5869
	// HKDF implementation (Python hmac/hashlib).
	if a1 != "zU9ikiaRVPKWSZMLkwj2tKysj9TJZRiz4R2SmwkOwbY" {
		t.Errorf("derivation changed: %s", a1)
	}
}

func TestInitDevice(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	info := DeviceInfo{ID: "abc123", Name: "Laptop", Platform: "linux", CreatedAt: time.Now()}

	if err := InitDevice(ctx, root, info, "KEY"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(DeviceDir(root, "abc123"), "device.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got DeviceInfo
	if err := json.Unmarshal(raw, &got); err != nil || got.Name != "Laptop" || got.KDF == "" {
		t.Errorf("device.json: %s %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(RepoDir(root, "abc123"), "kopia.repository.f")); err != nil {
		t.Errorf("repository not created: %v", err)
	}

	if err := InitDevice(ctx, root, info, "KEY"); err == nil {
		t.Error("initialising twice must fail")
	}
}
