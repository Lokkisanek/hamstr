package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestZipAndSearch(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: runs Kopia")
	}
	s := newTestServer(t)
	s.completeSetup()
	_, body := s.do("POST", "/api/v1/devices/pair", pairBody(s.newPairingCode()))
	creds := body["credentials"].(map[string]any)
	id := creds["username"].(string)
	dev := "/api/v1/devices/" + id

	src := filepath.Join(t.TempDir(), "Documents")
	os.MkdirAll(filepath.Join(src, "Daně", "2026"), 0o700)
	os.MkdirAll(filepath.Join(src, "Empty"), 0o700)
	os.WriteFile(filepath.Join(src, "Daně", "Faktura_Září.pdf"), []byte("%PDF fake"), 0o600)
	os.WriteFile(filepath.Join(src, "Daně", "2026", "notes.txt"), bytes.Repeat([]byte("hamster "), 1000), 0o600)
	os.WriteFile(filepath.Join(src, "photo.jpg"), []byte("jpeg bytes"), 0o600)
	backUp(t, s, creds, src)

	_, body = s.do("GET", dev+"/folders", nil)
	snap := body["folders"].([]any)[0].(map[string]any)["latest"].(map[string]any)["id"].(string)

	getZip := func(query string) (*http.Response, []byte) {
		t.Helper()
		resp, err := s.client.Get(s.URL + dev + "/snapshots/" + snap + "/zip?" + query)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}

	// The whole backup.
	resp, b := getZip("name=Documents")
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/zip" ||
		!strings.Contains(resp.Header.Get("Content-Disposition"), `filename=Documents.zip`) {
		t.Fatalf("zip: %d %v", resp.StatusCode, resp.Header)
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	var names []string
	contents := map[string]string{}
	for _, f := range zr.File {
		names = append(names, f.Name)
		if !strings.HasSuffix(f.Name, "/") {
			rc, _ := f.Open()
			c, _ := io.ReadAll(rc)
			rc.Close()
			contents[f.Name] = string(c)
			if f.Name == "photo.jpg" && f.Method != zip.Store {
				t.Errorf("jpg should be stored, not compressed")
			}
		}
	}
	slices.Sort(names)
	want := []string{"Daně/", "Daně/2026/", "Daně/2026/notes.txt", "Daně/Faktura_Září.pdf", "Empty/", "photo.jpg"}
	if !slices.Equal(names, want) {
		t.Errorf("zip entries %q, want %q", names, want)
	}
	if contents["Daně/Faktura_Září.pdf"] != "%PDF fake" || len(contents["Daně/2026/notes.txt"]) != 8000 {
		t.Errorf("zip contents wrong")
	}

	// A subfolder, named after itself.
	resp, b = getZip("path=" + url.QueryEscape("Daně/2026"))
	zr, err = zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if resp.StatusCode != 200 || err != nil || len(zr.File) != 1 || zr.File[0].Name != "notes.txt" ||
		!strings.Contains(resp.Header.Get("Content-Disposition"), "2026.zip") {
		t.Errorf("subfolder zip: %d %v %v", resp.StatusCode, err, resp.Header)
	}
	if resp, _ := getZip("path=photo.jpg"); resp.StatusCode != 400 {
		t.Errorf("zip of a file: %d", resp.StatusCode)
	}
	if resp, _ := getZip("path=../x"); resp.StatusCode != 400 {
		t.Errorf("zip escape: %d", resp.StatusCode)
	}

	// Search needs the index first.
	search := func(q string) []any {
		t.Helper()
		resp, body := s.do("GET", "/api/v1/search?q="+url.QueryEscape(q), nil)
		if resp.StatusCode != 200 {
			t.Fatalf("search %q: %d %v", q, resp.StatusCode, body)
		}
		return body["results"].([]any)
	}
	if got := search("faktura"); len(got) != 0 {
		t.Errorf("found before indexing: %v", got)
	}
	if err := s.idx.Once(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := search("faktura zari")
	if len(got) != 1 {
		t.Fatalf("search: %v", got)
	}
	hit := got[0].(map[string]any)
	if hit["path"] != "Daně/Faktura_Září.pdf" || hit["device"] != id || hit["snapshot"] != snap ||
		hit["folder"] != src || hit["folder_name"] != "Documents" || hit["device_name"] != "Ada's MacBook" {
		t.Errorf("hit: %v", hit)
	}
	if got := search("dane"); len(got) != 1 || got[0].(map[string]any)["type"] != "folder" {
		t.Errorf("folder search: %v", got)
	}

	s.do("POST", "/api/v1/auth/logout", nil)
	if resp, _ := s.do("GET", "/api/v1/search?q=faktura", nil); resp.StatusCode != 401 {
		t.Errorf("signed-out search: %d", resp.StatusCode)
	}
}
