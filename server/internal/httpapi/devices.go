package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Lokkisanek/hamstr/server/internal/auth"
	"github.com/Lokkisanek/hamstr/server/internal/database"
	"github.com/Lokkisanek/hamstr/server/internal/repository"
)

const pairingCodeLifetime = 10 * time.Minute

// Platforms a device may report when pairing.
var platforms = map[string]bool{
	"windows": true, "macos": true, "linux": true, "ios": true, "android": true, "other": true,
}

type deviceJSON struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Platform   string     `json:"platform"`
	Hostname   string     `json:"hostname"`
	CreatedAt  time.Time  `json:"created_at"`
	LastSeenAt *time.Time `json:"last_seen_at"`
}

func toDeviceJSON(d database.Device) deviceJSON {
	return deviceJSON{
		ID: d.ID, Name: d.Name, Platform: d.Platform, Hostname: d.Hostname,
		CreatedAt: d.CreatedAt, LastSeenAt: d.LastSeenAt,
	}
}

// requireAdmin only lets signed-in admins through.
func (a *api) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return a.requireUser(func(w http.ResponseWriter, r *http.Request) {
		if currentUser(r).Role != "admin" {
			writeError(w, http.StatusForbidden, "admin_only", "Only an admin can do this.")
			return
		}
		next(w, r)
	})
}

func (a *api) listDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := a.DB.ListDevices(r.Context())
	if err != nil {
		a.internalError(w, "list devices", err)
		return
	}
	out := make([]deviceJSON, 0, len(devices))
	for _, d := range devices {
		out = append(out, toDeviceJSON(d))
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": out})
}

type pairingCodeResponse struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (a *api) createPairingCode(w http.ResponseWriter, r *http.Request) {
	code, err := auth.NewShortCode()
	if err != nil {
		a.internalError(w, "create pairing code", err)
		return
	}
	expires := time.Now().Add(pairingCodeLifetime).UTC().Truncate(time.Second)
	if err := a.DB.CreatePairingCode(r.Context(), hashPairingCode(code), currentUser(r).ID, expires); err != nil {
		a.internalError(w, "store pairing code", err)
		return
	}
	writeJSON(w, http.StatusCreated, pairingCodeResponse{Code: code, ExpiresAt: expires})
}

func hashPairingCode(code string) string {
	return auth.HashToken("pairing:" + auth.NormalizeShortCode(code))
}

type pairRequest struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Hostname string `json:"hostname"`
}

// deviceCredentials is everything an agent needs to back up. It is returned
// exactly once, when the device is paired.
type deviceCredentials struct {
	Username           string `json:"username"`
	Token              string `json:"token"`
	RepositoryPassword string `json:"repository_password"`
	RepositoryPath     string `json:"repository_path"`
}

type pairResponse struct {
	Device      deviceJSON        `json:"device"`
	Credentials deviceCredentials `json:"credentials"`
	InstanceID  string            `json:"instance_id"`
}

// pair exchanges a one-time pairing code for device credentials.
func (a *api) pair(w http.ResponseWriter, r *http.Request) {
	ip := a.ClientIPs.ClientIP(r)
	if !a.pairings.allow(ip) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts",
			"Too many wrong pairing codes. Wait 15 minutes and try again.")
		return
	}

	var req pairRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	platform := strings.ToLower(strings.TrimSpace(req.Platform))
	hostname := strings.TrimSpace(req.Hostname)
	switch {
	case name == "" || utf8.RuneCountInString(name) > 64:
		writeError(w, http.StatusUnprocessableEntity, "invalid_name", "Give the device a name of up to 64 characters.")
		return
	case !platforms[platform]:
		writeError(w, http.StatusUnprocessableEntity, "invalid_platform",
			"Platform must be one of: windows, macos, linux, ios, android, other.")
		return
	case utf8.RuneCountInString(hostname) > 255:
		writeError(w, http.StatusUnprocessableEntity, "invalid_hostname", "The hostname is too long.")
		return
	}

	ctx := r.Context()
	storageRoot, err := a.DB.Setting(ctx, database.SettingStoragePath)
	if errors.Is(err, database.ErrNotFound) {
		writeError(w, http.StatusConflict, "setup_required", "Finish setting up Hamstr first.")
		return
	}
	if err != nil {
		a.internalError(w, "read storage path", err)
		return
	}
	recoveryKey, err := a.DB.Setting(ctx, database.SettingRepositoryPassword)
	if err != nil {
		a.internalError(w, "read recovery key", err)
		return
	}

	id, err := newDeviceID()
	if err != nil {
		a.internalError(w, "create device id", err)
		return
	}
	token, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		a.internalError(w, "create device token", err)
		return
	}

	device, err := a.DB.PairDevice(ctx, hashPairingCode(req.Code),
		database.Device{ID: id, Name: name, Platform: platform, Hostname: hostname}, tokenHash)
	if errors.Is(err, database.ErrPairingCodeInvalid) {
		a.pairings.fail(ip)
		writeError(w, http.StatusUnauthorized, "invalid_pairing_code",
			"That pairing code is wrong, was already used or has expired. Create a new one in Hamstr.")
		return
	}
	if err != nil {
		a.internalError(w, "pair device", err)
		return
	}

	info := repository.DeviceInfo{ID: id, Name: name, Platform: platform, CreatedAt: device.CreatedAt}
	if err := repository.InitDevice(ctx, storageRoot, info, recoveryKey); err != nil {
		_ = a.DB.RemoveDevice(ctx, id)
		a.internalError(w, "create device repository", err)
		return
	}
	password, err := repository.DevicePassword(recoveryKey, id)
	if err != nil {
		_ = a.DB.RemoveDevice(ctx, id)
		a.internalError(w, "derive repository password", err)
		return
	}

	a.pairings.reset(ip)
	a.Logger.Info("device paired", "device", id, "name", name, "platform", platform)
	writeJSON(w, http.StatusCreated, pairResponse{
		Device: toDeviceJSON(device),
		Credentials: deviceCredentials{
			Username:           id,
			Token:              token,
			RepositoryPassword: password,
			RepositoryPath:     davPrefix(id) + "/",
		},
		InstanceID: a.InstanceID,
	})
}

func (a *api) removeDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := a.DB.RemoveDevice(r.Context(), id)
	if errors.Is(err, database.ErrNotFound) {
		writeError(w, http.StatusNotFound, "device_not_found", "There is no device with that ID.")
		return
	}
	if err != nil {
		a.internalError(w, "remove device", err)
		return
	}
	a.dropDAVLocks(id)
	a.Logger.Info("device removed", "device", id, "by", currentUser(r).Username)
	w.WriteHeader(http.StatusNoContent)
}

func newDeviceID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
