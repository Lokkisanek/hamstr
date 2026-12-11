package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Lokkisanek/hamstr/server/internal/database"
	"github.com/Lokkisanek/hamstr/server/internal/indexer"
	"github.com/Lokkisanek/hamstr/server/internal/library"
	"github.com/Lokkisanek/hamstr/server/internal/setup"
)

type testServer struct {
	*httptest.Server
	db     *database.DB
	idx    *indexer.Indexer
	guard  *setup.Guard
	client *http.Client
	t      *testing.T
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	db, err := database.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	guard, err := setup.NewGuard()
	if err != nil {
		t.Fatal(err)
	}
	lib := library.New(t.TempDir(), func(ctx context.Context) (string, string, error) {
		root, err := db.Setting(ctx, database.SettingStoragePath)
		if err != nil {
			return "", "", err
		}
		key, err := db.Setting(ctx, database.SettingRepositoryPassword)
		return root, key, err
	})
	srv := httptest.NewServer(NewHandler(Deps{
		Library:    lib,
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:         db,
		Setup:      guard,
		InstanceID: "test-instance",
		Web: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("web ui"))
		}),
	}))
	t.Cleanup(func() { srv.Close(); lib.Close(); db.Close() })

	jar, _ := cookiejar.New(nil)
	idx := &indexer.Indexer{DB: db, Library: lib, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	return &testServer{Server: srv, db: db, idx: idx, guard: guard, client: &http.Client{Jar: jar}, t: t}
}

// do sends a request; body (if not nil) is encoded as JSON.
func (s *testServer) do(method, path string, body any) (*http.Response, map[string]any) {
	s.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, s.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &out)
	return resp, out
}

func errCode(body map[string]any) string {
	e, _ := body["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

func (s *testServer) setupBody(path string) map[string]any {
	return map[string]any{
		"code": s.guard.Code(),
		"admin": map[string]any{
			"username":     "ada",
			"display_name": "Ada",
			"password":     "correct horse battery",
		},
		"storage_path": path,
	}
}

func TestHealth(t *testing.T) {
	s := newTestServer(t)
	resp, body := s.do("GET", "/api/v1/health", nil)
	if resp.StatusCode != 200 || body["status"] != "ok" || body["instance_id"] != "test-instance" {
		t.Fatalf("got %d %v", resp.StatusCode, body)
	}

	s.db.Close()
	resp, body = s.do("GET", "/api/v1/health", nil)
	if resp.StatusCode != 503 || body["status"] != "degraded" {
		t.Fatalf("with closed DB got %d %v", resp.StatusCode, body)
	}
}

func TestFullSetupAndSignInFlow(t *testing.T) {
	s := newTestServer(t)
	storagePath := filepath.Join(t.TempDir(), "backups")

	_, body := s.do("GET", "/api/v1/setup/status", nil)
	if body["complete"] != false {
		t.Fatalf("fresh server should need setup: %v", body)
	}

	// Signing in before setup is refused.
	resp, body := s.do("POST", "/api/v1/auth/login", map[string]any{"username": "ada", "password": "x"})
	if resp.StatusCode != 409 || errCode(body) != "setup_required" {
		t.Fatalf("login before setup: %d %v", resp.StatusCode, body)
	}

	resp, _ = s.do("POST", "/api/v1/setup/verify-code", map[string]any{"code": strings.ToLower(s.guard.Code())})
	if resp.StatusCode != 204 {
		t.Fatalf("verify-code: %d", resp.StatusCode)
	}

	resp, body = s.do("POST", "/api/v1/setup/check-storage", map[string]any{"code": s.guard.Code(), "path": storagePath})
	if resp.StatusCode != 200 || body["path"] != storagePath {
		t.Fatalf("check-storage: %d %v", resp.StatusCode, body)
	}

	resp, body = s.do("POST", "/api/v1/setup", s.setupBody(storagePath))
	if resp.StatusCode != 201 {
		t.Fatalf("setup: %d %v", resp.StatusCode, body)
	}
	key, _ := body["recovery_key"].(string)
	if len(key) != 39 { // 8 groups of 4 + 7 dashes
		t.Errorf("recovery key %q has unexpected length", key)
	}

	// Setup signed us in.
	resp, body = s.do("GET", "/api/v1/auth/me", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("me after setup: %d %v", resp.StatusCode, body)
	}

	resp, body = s.do("GET", "/api/v1/server", nil)
	if resp.StatusCode != 200 || body["instance_id"] != "test-instance" {
		t.Fatalf("server info: %d %v", resp.StatusCode, body)
	}

	// Setup cannot run twice.
	resp, body = s.do("POST", "/api/v1/setup", s.setupBody(storagePath))
	if resp.StatusCode != 409 || errCode(body) != "setup_complete" {
		t.Fatalf("second setup: %d %v", resp.StatusCode, body)
	}

	// Sign out, then protected endpoints refuse.
	resp, _ = s.do("POST", "/api/v1/auth/logout", nil)
	if resp.StatusCode != 204 {
		t.Fatalf("logout: %d", resp.StatusCode)
	}
	resp, _ = s.do("GET", "/api/v1/auth/me", nil)
	if resp.StatusCode != 401 {
		t.Fatalf("me after logout: %d", resp.StatusCode)
	}

	// Wrong password, then right password (username is case-insensitive).
	resp, body = s.do("POST", "/api/v1/auth/login", map[string]any{"username": "ada", "password": "wrong password"})
	if resp.StatusCode != 401 || errCode(body) != "invalid_credentials" {
		t.Fatalf("wrong password: %d %v", resp.StatusCode, body)
	}
	resp, body = s.do("POST", "/api/v1/auth/login", map[string]any{"username": "ADA", "password": "correct horse battery"})
	if resp.StatusCode != 200 {
		t.Fatalf("login: %d %v", resp.StatusCode, body)
	}
	resp, _ = s.do("GET", "/api/v1/auth/me", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("me after login: %d", resp.StatusCode)
	}
}

func TestSetupRejectsBadInput(t *testing.T) {
	s := newTestServer(t)
	good := filepath.Join(t.TempDir(), "b")

	cases := []struct {
		name   string
		mutate func(map[string]any)
		status int
		code   string
	}{
		{"wrong code", func(b map[string]any) { b["code"] = "AAAA-AAAA" }, 401, "invalid_setup_code"},
		{"short password", func(b map[string]any) { b["admin"].(map[string]any)["password"] = "short" }, 422, "weak_password"},
		{"bad username", func(b map[string]any) { b["admin"].(map[string]any)["username"] = "a b" }, 422, "invalid_username"},
		{"relative path", func(b map[string]any) { b["storage_path"] = "backups" }, 422, "storage_unusable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := s.setupBody(good)
			tc.mutate(body)
			resp, out := s.do("POST", "/api/v1/setup", body)
			if resp.StatusCode != tc.status || errCode(out) != tc.code {
				t.Fatalf("got %d %v, want %d %s", resp.StatusCode, out, tc.status, tc.code)
			}
		})
	}
}

func TestPostsRequireJSON(t *testing.T) {
	s := newTestServer(t)
	resp, err := s.client.Post(s.URL+"/api/v1/setup/verify-code", "application/x-www-form-urlencoded",
		strings.NewReader("code=x"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("form post: %d, want 415", resp.StatusCode)
	}
}

func TestProtectedEndpointsNeedSession(t *testing.T) {
	s := newTestServer(t)
	for _, p := range []string{"/api/v1/auth/me", "/api/v1/server"} {
		resp, body := s.do("GET", p, nil)
		if resp.StatusCode != 401 || errCode(body) != "not_signed_in" {
			t.Errorf("%s: %d %v", p, resp.StatusCode, body)
		}
	}
}

func TestRoutingAPIAndWeb(t *testing.T) {
	s := newTestServer(t)
	resp, body := s.do("GET", "/api/v1/nope", nil)
	if resp.StatusCode != 404 || errCode(body) != "not_found" {
		t.Errorf("unknown API path: %d %v", resp.StatusCode, body)
	}
	resp, _ = s.do("GET", "/some/page", nil)
	if resp.StatusCode != 200 {
		t.Errorf("web path: %d", resp.StatusCode)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("security headers missing")
	}
}

func TestLoginLimiter(t *testing.T) {
	l := newLoginLimiter(3, time.Hour)
	for range 3 {
		if !l.allow("1.2.3.4") {
			t.Fatal("blocked too early")
		}
		l.fail("1.2.3.4")
	}
	if l.allow("1.2.3.4") {
		t.Error("should be blocked after 3 failures")
	}
	if !l.allow("5.6.7.8") {
		t.Error("other IPs must not be affected")
	}
	l.reset("1.2.3.4")
	if !l.allow("1.2.3.4") {
		t.Error("reset should unblock")
	}
}
