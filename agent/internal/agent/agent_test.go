package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"golang.org/x/net/webdav"

	"github.com/kopia/kopia/repo"
	"github.com/kopia/kopia/repo/blob/filesystem"
	"github.com/kopia/kopia/repo/maintenance"
	"github.com/kopia/kopia/snapshot/policy"
)

const (
	fakeCode     = "TEST-CODE"
	fakeDevice   = "dev123"
	fakeToken    = "token-abc"
	fakeRepoPass = "repo-password"
)

// fakeServer mimics the parts of the Hamstr server the agent talks to:
// the pairing endpoint and a device's WebDAV repository folder.
func fakeServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	ctx := context.Background()
	repoDir := t.TempDir()
	st, err := filesystem.New(ctx, &filesystem.Options{Path: repoDir}, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Initialize(ctx, st, &repo.NewRepositoryOptions{}, fakeRepoPass); err != nil {
		t.Fatal(err)
	}
	st.Close(ctx)

	dav := &webdav.Handler{Prefix: "/dav/devices/" + fakeDevice, FileSystem: webdav.Dir(repoDir), LockSystem: webdav.NewMemLS()}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/devices/pair", func(w http.ResponseWriter, r *http.Request) {
		var req pairRequest
		json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		if req.Code != fakeCode {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":{"code":"invalid_pairing_code","message":"That pairing code is wrong."}}`))
			return
		}
		if req.Platform == "" || req.Name == "" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{
			"device": map[string]any{"id": fakeDevice, "name": req.Name},
			"credentials": map[string]any{
				"username": fakeDevice, "token": fakeToken,
				"repository_password": fakeRepoPass, "repository_path": "/dav/devices/" + fakeDevice + "/",
			},
			"instance_id": "instance-1",
		})
	})
	mux.HandleFunc("/dav/devices/"+fakeDevice+"/", func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != fakeDevice || p != fakeToken {
			// Like the real server: the WebDAV client only sends
			// credentials after this challenge.
			w.Header().Set("WWW-Authenticate", `Basic realm="Hamstr device"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		dav.ServeHTTP(w, r)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, repoDir
}

func testDirs(t *testing.T) Dirs {
	d := t.TempDir()
	return Dirs{Config: filepath.Join(d, "config"), Cache: filepath.Join(d, "cache")}
}

func TestPairBackupAndIncrementalBackup(t *testing.T) {
	ctx := context.Background()
	srv, _ := fakeServer(t)
	dirs := testDirs(t)

	if _, err := Pair(ctx, PairOptions{Server: srv.URL, Code: "WRONG"}); err == nil || err.Error() != "That pairing code is wrong." {
		t.Fatalf("wrong code: %v", err)
	}

	cfg, err := Pair(ctx, PairOptions{Server: srv.URL + "/", Code: fakeCode, Name: "Test laptop"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server != srv.URL || cfg.DeviceID != fakeDevice || cfg.DeviceName != "Test laptop" {
		t.Fatalf("config: %+v", cfg)
	}
	if err := SaveConfig(dirs, cfg); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(dirs.configFile())
		if info.Mode().Perm() != 0o600 {
			t.Errorf("config permissions %v, want 0600", info.Mode().Perm())
		}
	}
	if err := Connect(ctx, dirs, cfg); err != nil {
		t.Fatalf("connect: %v", err)
	}

	// Folders to back up.
	docs := t.TempDir()
	os.WriteFile(filepath.Join(docs, "a.txt"), []byte("first"), 0o600)
	os.MkdirAll(filepath.Join(docs, "sub"), 0o700)
	os.WriteFile(filepath.Join(docs, "sub", "b.txt"), []byte("second file"), 0o600)
	os.WriteFile(filepath.Join(docs, ".DS_Store"), []byte("junk"), 0o600)
	if _, err := cfg.AddFolders(docs); err != nil {
		t.Fatal(err)
	}

	results, err := Backup(ctx, dirs, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Error != "" || results[0].Files != 2 {
		t.Fatalf("first backup (expected 2 files, .DS_Store ignored): %+v", results)
	}

	// Second run: one new file, the old ones are reused.
	os.WriteFile(filepath.Join(docs, "c.txt"), []byte("third"), 0o600)
	results, err = Backup(ctx, dirs, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Files != 3 || results[0].Unchanged < 2 {
		t.Fatalf("second backup should reuse unchanged files: %+v", results[0])
	}

	snaps, err := ListSnapshots(ctx, dirs, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(snaps) != 2 || snaps[0].Files != 3 || snaps[0].Path != docs {
		t.Fatalf("snapshots: %+v", snaps)
	}

	// The agent owns maintenance and set the defaults.
	r, err := repo.Open(ctx, dirs.kopiaConfig(), cfg.RepositoryPassword, &repo.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close(ctx)
	p, err := maintenance.GetParams(ctx, r)
	if err != nil || p.Owner != kopiaUsername+"@"+fakeDevice {
		t.Errorf("maintenance owner = %q, %v", p.Owner, err)
	}
	pol, err := policy.GetDefinedPolicy(ctx, r, policy.GlobalPolicySourceInfo)
	if err != nil || pol.CompressionPolicy.CompressorName != "zstd-fastest" {
		t.Errorf("global policy: %+v %v", pol, err)
	}
}

func TestBackupKeepsGoingWhenAFolderFails(t *testing.T) {
	ctx := context.Background()
	srv, _ := fakeServer(t)
	dirs := testDirs(t)
	cfg, err := Pair(ctx, PairOptions{Server: srv.URL, Code: fakeCode})
	if err != nil {
		t.Fatal(err)
	}

	good, gone := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(good, "x.txt"), []byte("x"), 0o600)
	cfg.AddFolders(good, gone)
	os.RemoveAll(gone)

	results, err := Backup(ctx, dirs, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	failed, ok := 0, 0
	for _, r := range results {
		if r.Error != "" {
			failed++
		} else {
			ok++
		}
	}
	if failed != 1 || ok != 1 {
		t.Fatalf("results: %+v", results)
	}
}

func TestBackupWithWrongTokenFails(t *testing.T) {
	ctx := context.Background()
	srv, _ := fakeServer(t)
	dirs := testDirs(t)
	cfg, _ := Pair(ctx, PairOptions{Server: srv.URL, Code: fakeCode})
	cfg.Token = "stolen-or-revoked"
	cfg.Folders = []string{t.TempDir()}
	if _, err := Backup(ctx, dirs, cfg, nil); !errors.Is(err, ErrDeviceRejected) {
		t.Fatalf("backup with a wrong token: %v", err)
	}
}

func TestNormalizeServer(t *testing.T) {
	good := map[string]string{
		"http://192.168.1.10:4267":  "http://192.168.1.10:4267",
		"https://hamstr.example/":   "https://hamstr.example",
		" http://localhost:4267/  ": "http://localhost:4267",
	}
	for in, want := range good {
		if got, err := NormalizeServer(in); err != nil || got != want {
			t.Errorf("NormalizeServer(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"192.168.1.10:4267", "ftp://x", "http://x/api", ""} {
		if _, err := NormalizeServer(bad); err == nil {
			t.Errorf("NormalizeServer(%q) should fail", bad)
		}
	}
}

func TestFolders(t *testing.T) {
	c := &Config{}
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")
	os.WriteFile(file, nil, 0o600)

	if added, err := c.AddFolders(dir, dir); err != nil || len(added) != 1 {
		t.Fatalf("add: %v %v", added, err)
	}
	if _, err := c.AddFolders(file); err == nil {
		t.Error("adding a file must fail")
	}
	if _, err := c.AddFolders(filepath.Join(dir, "missing")); err == nil {
		t.Error("adding a missing folder must fail")
	}
	if removed := c.RemoveFolders(dir); len(removed) != 1 || len(c.Folders) != 0 {
		t.Errorf("remove: %v %v", removed, c.Folders)
	}
}

func TestNextRun(t *testing.T) {
	now := time.Now()
	s := &State{}
	if !s.NextRun(time.Hour).IsZero() {
		t.Error("never ran: due now")
	}
	s.Record(now, []FolderResult{{Path: "/a"}}, nil)
	if got := s.NextRun(time.Hour); !got.Equal(now.Add(time.Hour)) {
		t.Errorf("after success: %v", got)
	}
	s.Record(now, []FolderResult{{Path: "/a", Error: "boom"}}, nil)
	if got := s.NextRun(6 * time.Hour); !got.Equal(now.Add(15 * time.Minute)) {
		t.Errorf("after failure should retry in 15 min: %v", got)
	}
}
