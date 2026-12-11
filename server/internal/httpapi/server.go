package httpapi

import (
	"net/http"

	"github.com/Lokkisanek/hamstr/server/internal/database"
	"github.com/Lokkisanek/hamstr/server/internal/storage"
	"github.com/Lokkisanek/hamstr/server/internal/version"
)

type serverInfoResponse struct {
	Version    string        `json:"version"`
	Commit     string        `json:"commit"`
	InstanceID string        `json:"instance_id"`
	Storage    *storage.Info `json:"storage"`
	// StorageError explains why the storage location can't be used right now.
	StorageError string `json:"storage_error,omitempty"`
}

// serverInfo describes this installation for the dashboard.
func (a *api) serverInfo(w http.ResponseWriter, r *http.Request) {
	resp := serverInfoResponse{
		Version:    version.Version,
		Commit:     version.Commit,
		InstanceID: a.InstanceID,
	}

	path, err := a.DB.Setting(r.Context(), database.SettingStoragePath)
	if err != nil {
		a.internalError(w, "read storage path", err)
		return
	}
	info, err := storage.Check(path)
	if err != nil {
		resp.Storage = &storage.Info{Path: path}
		resp.StorageError = err.Error()
	} else {
		resp.Storage = &info
	}

	writeJSON(w, http.StatusOK, resp)
}
