package httpapi

import (
	"errors"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/Lokkisanek/hamstr/server/internal/database"
	"github.com/Lokkisanek/hamstr/server/internal/library"
)

// deviceForBrowsing loads the device in the URL and checks the signed-in
// user may see its backups: admins see all, others only their own devices.
// Removed devices stay browsable, since their backups are kept.
func (a *api) deviceForBrowsing(w http.ResponseWriter, r *http.Request) (database.Device, bool) {
	d, err := a.DB.DeviceByID(r.Context(), r.PathValue("id"))
	u := currentUser(r)
	if errors.Is(err, database.ErrNotFound) || (err == nil && u.Role != "admin" && d.CreatedBy != u.ID) {
		writeError(w, http.StatusNotFound, "device_not_found", "There is no device with that ID.")
		return d, false
	}
	if err != nil {
		a.internalError(w, "read device", err)
		return d, false
	}
	return d, true
}

func (a *api) libraryError(w http.ResponseWriter, what string, err error) {
	switch {
	case errors.Is(err, library.ErrNoBackups):
		writeError(w, http.StatusNotFound, "no_backups", "This device hasn't backed anything up yet.")
	case errors.Is(err, library.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "That backup, folder or file doesn't exist.")
	case errors.Is(err, library.ErrBadPath):
		writeError(w, http.StatusBadRequest, "invalid_path", "That path isn't valid.")
	case errors.Is(err, library.ErrNotAFolder):
		writeError(w, http.StatusBadRequest, "not_a_folder", "That is a file, not a folder.")
	case errors.Is(err, library.ErrNotAFile):
		writeError(w, http.StatusBadRequest, "not_a_file", "That is a folder, not a file.")
	default:
		a.internalError(w, what, err)
	}
}

func (a *api) listBackedUpFolders(w http.ResponseWriter, r *http.Request) {
	d, ok := a.deviceForBrowsing(w, r)
	if !ok {
		return
	}
	folders, err := a.Library.Folders(r.Context(), d.ID)
	if errors.Is(err, library.ErrNoBackups) {
		writeJSON(w, http.StatusOK, map[string]any{"folders": []library.Folder{}})
		return
	}
	if err != nil {
		a.libraryError(w, "list folders", err)
		return
	}
	if folders == nil {
		folders = []library.Folder{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"folders": folders})
}

func (a *api) listSnapshots(w http.ResponseWriter, r *http.Request) {
	d, ok := a.deviceForBrowsing(w, r)
	if !ok {
		return
	}
	folder := r.URL.Query().Get("folder")
	if folder == "" {
		writeError(w, http.StatusBadRequest, "folder_required", "Say which folder, with ?folder=.")
		return
	}
	snaps, err := a.Library.Snapshots(r.Context(), d.ID, folder)
	if err != nil {
		a.libraryError(w, "list snapshots", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"snapshots": snaps})
}

func (a *api) listEntries(w http.ResponseWriter, r *http.Request) {
	d, ok := a.deviceForBrowsing(w, r)
	if !ok {
		return
	}
	p := r.URL.Query().Get("path")
	entries, err := a.Library.List(r.Context(), d.ID, r.PathValue("snapshot"), p)
	if err != nil {
		a.libraryError(w, "list folder", err)
		return
	}
	if entries == nil {
		entries = []library.Entry{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": strings.Trim(p, "/"), "entries": entries})
}

// Types the browser may show directly. Anything else (HTML, SVG, scripts,
// unknown files) is only offered as a download, so a backed-up file can
// never run code on the Hamstr page.
var inlineTypes = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif",
	".webp": "image/webp", ".avif": "image/avif", ".bmp": "image/bmp",
	".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm",
	".ogv": "video/ogg",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".aac": "audio/aac", ".ogg": "audio/ogg",
	".oga": "audio/ogg", ".opus": "audio/ogg", ".wav": "audio/wav", ".flac": "audio/flac",
	".pdf": "application/pdf",
}

// Files shown as plain text. Served as text/plain whatever they contain.
var textExtensions = map[string]bool{
	".txt": true, ".md": true, ".markdown": true, ".log": true, ".csv": true, ".tsv": true,
	".json": true, ".yaml": true, ".yml": true, ".toml": true, ".ini": true, ".conf": true,
	".cfg": true, ".env": true, ".xml": true, ".html": true, ".htm": true, ".css": true,
	".js": true, ".ts": true, ".go": true, ".py": true, ".rb": true, ".rs": true, ".java": true,
	".kt": true, ".swift": true, ".c": true, ".h": true, ".cpp": true, ".cs": true, ".php": true,
	".sh": true, ".ps1": true, ".bat": true, ".sql": true, ".svg": true, ".tex": true,
	".srt": true, ".vtt": true,
}

// fileContentType decides how a file is served: its type and whether the
// browser may display it.
func fileContentType(name string) (ctype string, inline bool) {
	ext := strings.ToLower(path.Ext(name))
	if t, ok := inlineTypes[ext]; ok {
		return t, true
	}
	if textExtensions[ext] {
		return "text/plain; charset=utf-8", true
	}
	return "application/octet-stream", false
}

func (a *api) downloadFile(w http.ResponseWriter, r *http.Request) {
	d, ok := a.deviceForBrowsing(w, r)
	if !ok {
		return
	}
	f, err := a.Library.Open(r.Context(), d.ID, r.PathValue("snapshot"), r.URL.Query().Get("path"))
	if err != nil {
		a.libraryError(w, "open file", err)
		return
	}
	defer f.Close()

	ctype, inline := fileContentType(f.Name)
	disposition := "attachment"
	if inline && r.URL.Query().Get("download") == "" {
		disposition = "inline"
	}

	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": f.Name}))
	// A file in a backup never changes.
	h.Set("Cache-Control", "private, max-age=86400, immutable")
	if ctype != "application/pdf" {
		// Opened on its own, the file gets an empty, script-less origin.
		// (Browsers' PDF viewers don't work in a sandbox.)
		h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'; sandbox")
	}
	http.ServeContent(w, r, "", f.Modified, f.Reader)
}
