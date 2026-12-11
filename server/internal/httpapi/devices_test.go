package httpapi

import (
	"context"
	"math"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"testing"

	"github.com/kopia/kopia/fs/localfs"
	"github.com/kopia/kopia/repo"
	"github.com/kopia/kopia/repo/blob/filesystem"
	"github.com/kopia/kopia/repo/blob/webdav"
	"github.com/kopia/kopia/snapshot"
	"github.com/kopia/kopia/snapshot/policy"
	"github.com/kopia/kopia/snapshot/restore"
	"github.com/kopia/kopia/snapshot/snapshotfs"
	"github.com/kopia/kopia/snapshot/upload"

	"github.com/Lokkisanek/hamstr/server/internal/database"
	"github.com/Lokkisanek/hamstr/server/internal/repository"
)

// completeSetup runs the setup wizard and returns the storage folder.
func (s *testServer) completeSetup() string {
	s.t.Helper()
	storagePath := filepath.Join(s.t.TempDir(), "backups")
	resp, body := s.do("POST", "/api/v1/setup", s.setupBody(storagePath))
	if resp.StatusCode != 201 {
		s.t.Fatalf("setup: %d %v", resp.StatusCode, body)
	}
	return storagePath
}

func (s *testServer) newPairingCode() string {
	s.t.Helper()
	resp, body := s.do("POST", "/api/v1/devices/pairing-codes", map[string]any{})
	if resp.StatusCode != 201 {
		s.t.Fatalf("pairing code: %d %v", resp.StatusCode, body)
	}
	return body["code"].(string)
}

func pairBody(code string) map[string]any {
	return map[string]any{"code": code, "name": "Ada's MacBook", "platform": "macos", "hostname": "ada-mbp"}
}

func TestPairingFlow(t *testing.T) {
	s := newTestServer(t)
	storage := s.completeSetup()
	code := s.newPairingCode()

	resp, body := s.do("POST", "/api/v1/devices/pair", pairBody(code))
	if resp.StatusCode != 201 {
		t.Fatalf("pair: %d %v", resp.StatusCode, body)
	}
	device := body["device"].(map[string]any)
	creds := body["credentials"].(map[string]any)
	id := device["id"].(string)
	if creds["username"] != id || creds["repository_path"] != "/dav/devices/"+id+"/" || creds["token"] == "" {
		t.Fatalf("unexpected credentials: %v", creds)
	}

	// The repository and device.json exist on disk.
	if _, err := os.Stat(filepath.Join(repository.DeviceDir(storage, id), "device.json")); err != nil {
		t.Errorf("device.json missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repository.RepoDir(storage, id), "kopia.repository.f")); err != nil {
		t.Errorf("kopia repository not initialised: %v", err)
	}

	// A code works only once.
	resp, body = s.do("POST", "/api/v1/devices/pair", pairBody(code))
	if resp.StatusCode != 401 || errCode(body) != "invalid_pairing_code" {
		t.Fatalf("reused code: %d %v", resp.StatusCode, body)
	}

	// The device is listed.
	_, body = s.do("GET", "/api/v1/devices", nil)
	list := body["devices"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["name"] != "Ada's MacBook" {
		t.Fatalf("device list: %v", body)
	}

	// Removing it revokes access and hides it.
	resp, _ = s.do("DELETE", "/api/v1/devices/"+id, nil)
	if resp.StatusCode != 204 {
		t.Fatalf("remove: %d", resp.StatusCode)
	}
	_, body = s.do("GET", "/api/v1/devices", nil)
	if len(body["devices"].([]any)) != 0 {
		t.Fatalf("removed device still listed: %v", body)
	}
	req, _ := http.NewRequest("PROPFIND", s.URL+"/dav/devices/"+id+"/", nil)
	req.SetBasicAuth(id, creds["token"].(string))
	davResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	davResp.Body.Close()
	if davResp.StatusCode != 401 {
		t.Errorf("removed device can still use WebDAV: %d", davResp.StatusCode)
	}
}

func TestPairingRejectsBadInput(t *testing.T) {
	s := newTestServer(t)
	s.completeSetup()

	cases := map[string]struct {
		body   map[string]any
		status int
		code   string
	}{
		"unknown code": {pairBody("AAAA-AAAA"), 401, "invalid_pairing_code"},
		"no name":      {map[string]any{"code": "x", "name": " ", "platform": "macos"}, 422, "invalid_name"},
		"bad platform": {map[string]any{"code": "x", "name": "PC", "platform": "amiga"}, 422, "invalid_platform"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resp, body := s.do("POST", "/api/v1/devices/pair", tc.body)
			if resp.StatusCode != tc.status || errCode(body) != tc.code {
				t.Fatalf("got %d %v", resp.StatusCode, body)
			}
		})
	}
}

func TestPairingCodesNeedAdmin(t *testing.T) {
	s := newTestServer(t)
	s.completeSetup()
	jar, _ := cookiejar.New(nil)
	s.client.Jar = jar // forget the session

	resp, _ := s.do("POST", "/api/v1/devices/pairing-codes", map[string]any{})
	if resp.StatusCode != 401 {
		t.Fatalf("anonymous pairing code: %d", resp.StatusCode)
	}
}

func TestDAVRejectsOtherDevicesAndBadTokens(t *testing.T) {
	s := newTestServer(t)
	s.completeSetup()

	pair := func() (string, string) {
		_, body := s.do("POST", "/api/v1/devices/pair", pairBody(s.newPairingCode()))
		c := body["credentials"].(map[string]any)
		return c["username"].(string), c["token"].(string)
	}
	idA, tokenA := pair()
	idB, _ := pair()

	check := func(path, user, pass string, want int) {
		t.Helper()
		req, _ := http.NewRequest("PROPFIND", s.URL+path, nil)
		req.Header.Set("Depth", "1")
		if user != "" {
			req.SetBasicAuth(user, pass)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("PROPFIND %s as %s: %d, want %d", path, user, resp.StatusCode, want)
		}
	}

	check("/dav/devices/"+idA+"/", idA, tokenA, 207)
	check("/dav/devices/"+idA+"/", "", "", 401)
	check("/dav/devices/"+idA+"/", idA, "wrong", 401)
	check("/dav/devices/"+idB+"/", idA, tokenA, 401) // A's token for B's folder
	check("/dav/devices/"+idB+"/", idB, tokenA, 401) // B's name with A's token
}

// TestDeviceBackupOverWebDAV runs a real Kopia backup the way the desktop
// agent will: pair, connect over WebDAV, upload a folder. Then the server
// opens the repository with only the recovery key and restores the files.
func TestDeviceBackupOverWebDAV(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: runs Kopia")
	}
	ctx := context.Background()
	s := newTestServer(t)
	storage := s.completeSetup()

	_, body := s.do("POST", "/api/v1/devices/pair", pairBody(s.newPairingCode()))
	creds := body["credentials"].(map[string]any)
	id := creds["username"].(string)

	// --- agent side -------------------------------------------------------
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "photos"), 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(src, "notes.txt"), []byte("hamsters hoard"), 0o600)
	os.WriteFile(filepath.Join(src, "photos", "cheeks.jpg"), []byte("not really a jpeg"), 0o600)
	password := backUp(t, s, creds, src)

	// The device shows as seen.
	d, err := s.db.DeviceByID(ctx, id)
	if err != nil || d.LastSeenAt == nil {
		t.Errorf("last seen not recorded: %+v %v", d, err)
	}

	// --- server side, from the recovery key alone --------------------------
	recoveryKey, err := s.db.Setting(ctx, database.SettingRepositoryPassword)
	if err != nil {
		t.Fatal(err)
	}
	derived, err := repository.DevicePassword(recoveryKey, id)
	if err != nil || derived != password {
		t.Fatalf("derived password differs from the one given to the device")
	}
	fsSt, err := filesystem.New(ctx, &filesystem.Options{Path: repository.RepoDir(storage, id)}, false)
	if err != nil {
		t.Fatal(err)
	}
	serverCfg := filepath.Join(t.TempDir(), "server", "repo.config")
	if err := repo.Connect(ctx, serverCfg, fsSt, derived, &repo.ConnectOptions{
		ClientOptions: repo.ClientOptions{Hostname: "hamstr", Username: "server", ReadOnly: true},
	}); err != nil {
		t.Fatal(err)
	}
	sr, err := repo.Open(ctx, serverCfg, derived, &repo.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer sr.Close(ctx)

	si := snapshot.SourceInfo{Host: "ada-mbp", UserName: "ada", Path: src}
	mans, err := snapshot.ListSnapshots(ctx, sr, si)
	if err != nil || len(mans) != 1 {
		t.Fatalf("snapshots: %v %v", mans, err)
	}
	root, err := snapshotfs.SnapshotRoot(sr, mans[0])
	if err != nil {
		t.Fatal(err)
	}
	out := &restore.FilesystemOutput{TargetPath: t.TempDir(), SkipOwners: true}
	if err := out.Init(ctx); err != nil {
		t.Fatal(err)
	}
	// RestoreDirEntryAtDepth must be set, or Kopia writes placeholder
	// ".kopia-entry" files instead of real ones.
	if _, err := restore.Entry(ctx, sr, out, root, restore.Options{Parallel: 2, RestoreDirEntryAtDepth: math.MaxInt32}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(out.TargetPath, "photos", "cheeks.jpg"))
	if err != nil || string(got) != "not really a jpeg" {
		t.Fatalf("restored file: %q %v", got, err)
	}
}

// backUp backs src up the way the agent does: Kopia over the device's
// WebDAV share. It returns the repository password.
func backUp(t *testing.T, s *testServer, creds map[string]any, src string) string {
	t.Helper()
	ctx := context.Background()
	id := creds["username"].(string)
	st, err := webdav.New(ctx, &webdav.Options{
		URL:      s.URL + creds["repository_path"].(string),
		Username: id,
		Password: creds["token"].(string),
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	agentCfg := filepath.Join(t.TempDir(), "agent", "repo.config")
	password := creds["repository_password"].(string)
	if err := repo.Connect(ctx, agentCfg, st, password, &repo.ConnectOptions{
		ClientOptions: repo.ClientOptions{Hostname: "ada-mbp", Username: "ada"},
	}); err != nil {
		t.Fatalf("connect over webdav: %v", err)
	}
	r, err := repo.Open(ctx, agentCfg, password, &repo.Options{})
	if err != nil {
		t.Fatal(err)
	}
	si := snapshot.SourceInfo{Host: "ada-mbp", UserName: "ada", Path: src}
	err = repo.WriteSession(ctx, r, repo.WriteSessionOptions{Purpose: "test"}, func(ctx context.Context, w repo.RepositoryWriter) error {
		dir, err := localfs.Directory(src)
		if err != nil {
			return err
		}
		tree, err := policy.TreeForSource(ctx, w, si)
		if err != nil {
			return err
		}
		man, err := upload.NewUploader(w).Upload(ctx, dir, tree, si)
		if err != nil {
			return err
		}
		_, err = snapshot.SaveSnapshot(ctx, w, man)
		return err
	})
	r.Close(ctx)
	if err != nil {
		t.Fatalf("backup: %v", err)
	}
	return password
}
