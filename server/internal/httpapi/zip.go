package httpapi

import (
	"archive/zip"
	"errors"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/Lokkisanek/hamstr/server/internal/library"
)

// Already-compressed files are stored as they are; compressing them again
// only costs time.
var storedExtensions = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".avif": true,
	".heic": true, ".heif": true, ".mp4": true, ".m4v": true, ".mov": true, ".webm": true,
	".mkv": true, ".avi": true, ".mp3": true, ".m4a": true, ".aac": true, ".ogg": true,
	".opus": true, ".flac": true, ".zip": true, ".7z": true, ".rar": true, ".gz": true,
	".xz": true, ".zst": true, ".bz2": true, ".docx": true, ".xlsx": true, ".pptx": true,
	".pdf": true, ".dmg": true, ".iso": true,
}

// downloadZip streams a folder from a backup as a zip file. It is built
// while it downloads, so it starts at once and needs no temporary space;
// the size isn't known in advance.
func (a *api) downloadZip(w http.ResponseWriter, r *http.Request) {
	d, ok := a.deviceForBrowsing(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	snap := r.PathValue("snapshot")
	rel := r.URL.Query().Get("path")
	name := r.URL.Query().Get("name")

	// Check the folder exists before sending headers, so mistakes get a
	// proper error instead of a broken zip.
	if _, err := a.Library.List(ctx, d.ID, snap, rel); err != nil {
		a.libraryError(w, "open folder", err)
		return
	}
	if name == "" {
		name = path.Base("/" + strings.Trim(rel, "/"))
		if name == "/" {
			name = "backup"
		}
	}
	name = strings.NewReplacer("/", "_", "\\", "_").Replace(name)

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + ".zip"}))
	w.Header().Set("Cache-Control", "no-store")

	zw := zip.NewWriter(w)
	err := a.Library.Walk(ctx, d.ID, snap, rel, func(e library.WalkEntry) error {
		h := &zip.FileHeader{Name: e.Path, Modified: e.Modified}
		if e.Type == "folder" {
			h.Name += "/"
			_, err := zw.CreateHeader(h)
			return err
		}
		h.Method = zip.Deflate
		if storedExtensions[strings.ToLower(path.Ext(e.Name))] {
			h.Method = zip.Store
		}
		h.UncompressedSize64 = uint64(e.Size)
		fw, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		f, err := e.Open(ctx)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(fw, f)
		return err
	})
	if err == nil {
		err = zw.Close()
	}
	if err != nil && !errors.Is(err, ctx.Err()) {
		// Headers are gone; the zip ends early and the browser reports a
		// failed download.
		a.Logger.Warn("zip download stopped", "device", d.ID, "err", err)
	}
}
