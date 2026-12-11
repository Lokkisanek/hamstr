package httpapi

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrowseBackups(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: runs Kopia")
	}
	s := newTestServer(t)
	s.completeSetup()
	_, body := s.do("POST", "/api/v1/devices/pair", pairBody(s.newPairingCode()))
	creds := body["credentials"].(map[string]any)
	id := creds["username"].(string)
	dev := "/api/v1/devices/" + id

	// Before any backup: no folders, not an error.
	resp, body := s.do("GET", dev+"/folders", nil)
	if resp.StatusCode != 200 || len(body["folders"].([]any)) != 0 {
		t.Fatalf("folders before backup: %d %v", resp.StatusCode, body)
	}

	src := filepath.Join(t.TempDir(), "Pictures")
	os.MkdirAll(filepath.Join(src, "Summer 2026"), 0o700)
	os.WriteFile(filepath.Join(src, "readme.txt"), []byte("hamsters hoard"), 0o600)
	os.WriteFile(filepath.Join(src, "evil.html"), []byte("<script>alert(1)</script>"), 0o600)
	os.WriteFile(filepath.Join(src, "Summer 2026", "beach & sun.jpg"), []byte("0123456789"), 0o600)
	backUp(t, s, creds, src)

	resp, body = s.do("GET", dev+"/folders", nil)
	folders := body["folders"].([]any)
	if resp.StatusCode != 200 || len(folders) != 1 {
		t.Fatalf("folders: %d %v", resp.StatusCode, body)
	}
	f := folders[0].(map[string]any)
	latest := f["latest"].(map[string]any)
	if f["name"] != "Pictures" || f["path"] != src || latest["files"] != float64(3) {
		t.Fatalf("folder: %v", f)
	}
	snap := latest["id"].(string)

	resp, body = s.do("GET", dev+"/snapshots?folder="+url.QueryEscape(src), nil)
	if resp.StatusCode != 200 || len(body["snapshots"].([]any)) != 1 {
		t.Fatalf("snapshots: %d %v", resp.StatusCode, body)
	}

	// Top level: the folder first, then files by name.
	resp, body = s.do("GET", dev+"/snapshots/"+snap+"/entries", nil)
	entries := body["entries"].([]any)
	if resp.StatusCode != 200 || len(entries) != 3 {
		t.Fatalf("entries: %d %v", resp.StatusCode, body)
	}
	first := entries[0].(map[string]any)
	if first["name"] != "Summer 2026" || first["type"] != "folder" || first["files"] != float64(1) {
		t.Errorf("first entry: %v", first)
	}
	if entries[1].(map[string]any)["name"] != "evil.html" {
		t.Errorf("order: %v", entries)
	}

	resp, body = s.do("GET", dev+"/snapshots/"+snap+"/entries?path="+url.QueryEscape("Summer 2026"), nil)
	if resp.StatusCode != 200 || body["entries"].([]any)[0].(map[string]any)["name"] != "beach & sun.jpg" {
		t.Fatalf("subfolder: %d %v", resp.StatusCode, body)
	}

	get := func(path string, header ...string) (*http.Response, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", s.URL+dev+"/snapshots/"+snap+"/file?path="+url.QueryEscape(path), nil)
		for i := 0; i+1 < len(header); i += 2 {
			req.Header.Set(header[i], header[i+1])
		}
		resp, err := s.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b)
	}

	// An image is shown inline, in a sandbox.
	resp, content := get("Summer 2026/beach & sun.jpg")
	if resp.StatusCode != 200 || content != "0123456789" || resp.Header.Get("Content-Type") != "image/jpeg" ||
		!strings.HasPrefix(resp.Header.Get("Content-Disposition"), "inline") ||
		!strings.Contains(resp.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("image: %d %q %v", resp.StatusCode, content, resp.Header)
	}
	// Ranges work, for video seeking.
	resp, content = get("Summer 2026/beach & sun.jpg", "Range", "bytes=2-4")
	if resp.StatusCode != 206 || content != "234" {
		t.Errorf("range: %d %q", resp.StatusCode, content)
	}
	// HTML is shown as plain text, never rendered.
	resp, _ = get("evil.html")
	if ct := resp.Header.Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("html served as %q", ct)
	}
	// ?download=1 always downloads.
	req, _ := http.NewRequest("GET", s.URL+dev+"/snapshots/"+snap+"/file?download=1&path=readme.txt", nil)
	r2, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r2.Body.Close()
	if !strings.HasPrefix(r2.Header.Get("Content-Disposition"), "attachment") {
		t.Errorf("download disposition: %q", r2.Header.Get("Content-Disposition"))
	}

	// Mistakes and escapes.
	for path, want := range map[string]int{
		"":                          400, // a folder
		"Summer 2026":               400,
		"missing.txt":               404,
		"../readme.txt":             400,
		"Summer 2026/../readme.txt": 400,
	} {
		if resp, _ := get(path); resp.StatusCode != want {
			t.Errorf("file %q: got %d, want %d", path, resp.StatusCode, want)
		}
	}
	if resp, _ := s.do("GET", dev+"/snapshots/nope/entries", nil); resp.StatusCode != 404 {
		t.Errorf("unknown snapshot: %d", resp.StatusCode)
	}
	if resp, _ := s.do("GET", "/api/v1/devices/nope/folders", nil); resp.StatusCode != 404 {
		t.Errorf("unknown device: %d", resp.StatusCode)
	}

	// Signed out: nothing.
	s.do("POST", "/api/v1/auth/logout", nil)
	if resp, _ := get("readme.txt"); resp.StatusCode != 401 {
		t.Errorf("signed out file: %d", resp.StatusCode)
	}
}
