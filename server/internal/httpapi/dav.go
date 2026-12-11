package httpapi

import (
	"errors"
	"net/http"
	"os"
	"sync"
	"time"

	"golang.org/x/net/webdav"

	"github.com/Lokkisanek/hamstr/server/internal/auth"
	"github.com/Lokkisanek/hamstr/server/internal/database"
	"github.com/Lokkisanek/hamstr/server/internal/repository"
)

// davPrefix is the URL path under which a device's repository is served.
func davPrefix(deviceID string) string {
	return "/dav/devices/" + deviceID
}

// davState keeps per-device WebDAV lock systems and throttles
// "last seen" updates, so a busy backup doesn't write to SQLite on every
// request.
type davState struct {
	mu       sync.Mutex
	locks    map[string]webdav.LockSystem
	lastSeen map[string]time.Time
}

func newDAVState() *davState {
	return &davState{locks: map[string]webdav.LockSystem{}, lastSeen: map[string]time.Time{}}
}

func (a *api) davLocks(id string) webdav.LockSystem {
	a.dav.mu.Lock()
	defer a.dav.mu.Unlock()
	ls, ok := a.dav.locks[id]
	if !ok {
		ls = webdav.NewMemLS()
		a.dav.locks[id] = ls
	}
	return ls
}

func (a *api) dropDAVLocks(id string) {
	a.dav.mu.Lock()
	defer a.dav.mu.Unlock()
	delete(a.dav.locks, id)
	delete(a.dav.lastSeen, id)
}

func (a *api) shouldTouch(id string) bool {
	a.dav.mu.Lock()
	defer a.dav.mu.Unlock()
	if time.Since(a.dav.lastSeen[id]) < time.Minute {
		return false
	}
	a.dav.lastSeen[id] = time.Now()
	return true
}

// deviceDAV serves a device's own Kopia repository folder over WebDAV.
// The agent authenticates with HTTP Basic auth: user = device ID,
// password = device token. A device can only reach its own folder.
func (a *api) deviceDAV(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	user, token, ok := r.BasicAuth()
	if !ok || user != id || token == "" {
		davUnauthorized(w)
		return
	}

	ctx := r.Context()
	device, err := a.DB.ActiveDeviceByToken(ctx, auth.HashToken(token))
	if errors.Is(err, database.ErrNotFound) || (err == nil && device.ID != id) {
		davUnauthorized(w)
		return
	}
	if err != nil {
		a.internalError(w, "read device", err)
		return
	}

	storageRoot, err := a.DB.Setting(ctx, database.SettingStoragePath)
	if err != nil {
		a.internalError(w, "read storage path", err)
		return
	}

	if a.shouldTouch(id) {
		if err := a.DB.TouchDevice(ctx, id); err != nil {
			a.Logger.Warn("could not update device last seen", "device", id, "err", err)
		}
	}

	h := &webdav.Handler{
		Prefix:     davPrefix(id),
		FileSystem: webdav.Dir(repository.RepoDir(storageRoot, id)),
		LockSystem: a.davLocks(id),
		Logger: func(r *http.Request, err error) {
			// "Not found" is normal while Kopia probes for blobs.
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				a.Logger.Debug("webdav", "device", id, "method", r.Method, "path", r.URL.Path, "err", err)
			}
		},
	}
	h.ServeHTTP(w, r)
}

func davUnauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Basic realm="Hamstr device", charset="UTF-8"`)
	writeError(w, http.StatusUnauthorized, "invalid_device_credentials", "Unknown device or wrong device token.")
}
