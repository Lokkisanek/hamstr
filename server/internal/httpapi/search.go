package httpapi

import (
	"net/http"
	"time"

	"github.com/Lokkisanek/hamstr/server/internal/database"
)

type searchHit struct {
	Device     string    `json:"device"`
	DeviceName string    `json:"device_name"`
	Folder     string    `json:"folder"`
	FolderName string    `json:"folder_name"`
	Snapshot   string    `json:"snapshot"`
	Path       string    `json:"path"`
	Name       string    `json:"name"`
	Type       string    `json:"type"`
	Size       int64     `json:"size"`
	Modified   time.Time `json:"modified"`
}

const searchLimit = 200

func (a *api) searchFiles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if len(q) > 200 {
		writeError(w, http.StatusBadRequest, "query_too_long", "Search for at most 200 characters.")
		return
	}
	hits, err := a.DB.SearchFiles(r.Context(), currentUser(r), q, searchLimit+1)
	if err != nil {
		a.internalError(w, "search", err)
		return
	}
	more := len(hits) > searchLimit
	if more {
		hits = hits[:searchLimit]
	}
	out := make([]searchHit, 0, len(hits))
	for _, h := range hits {
		out = append(out, toSearchHit(h))
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": out, "more": more})
}

func toSearchHit(h database.SearchHit) searchHit {
	return searchHit{
		Device: h.DeviceID, DeviceName: h.DeviceName, Folder: h.Folder, FolderName: h.FolderName,
		Snapshot: h.SnapshotID, Path: h.Path, Name: h.Name, Type: h.Type, Size: h.Size,
		Modified: h.Modified,
	}
}
