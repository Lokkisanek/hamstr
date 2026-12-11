// Package httpapi exposes the Hamstr REST API and serves the web UI.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/Lokkisanek/hamstr/server/internal/clientip"
	"github.com/Lokkisanek/hamstr/server/internal/database"
	"github.com/Lokkisanek/hamstr/server/internal/library"
	"github.com/Lokkisanek/hamstr/server/internal/setup"
)

// Deps are the services the API handlers need.
type Deps struct {
	Logger     *slog.Logger
	DB         *database.DB
	Setup      *setup.Guard
	InstanceID string
	// Web serves the web UI for every path outside /api/. Optional.
	Web http.Handler
	// ClientIPs finds the real client address behind proxies. Optional;
	// defaults to trusting proxies on private networks.
	ClientIPs *clientip.Resolver
	// Library reads devices' backups for browsing.
	Library *library.Library
}

type api struct {
	Deps
	logins   *loginLimiter
	pairings *loginLimiter
	dav      *davState
}

// NewHandler returns the root HTTP handler with all routes registered.
func NewHandler(d Deps) http.Handler {
	if d.ClientIPs == nil {
		d.ClientIPs, _ = clientip.Parse(clientip.Default)
	}
	a := &api{
		Deps:     d,
		logins:   newLoginLimiter(10, 15*time.Minute),
		pairings: newLoginLimiter(10, 15*time.Minute),
		dav:      newDAVState(),
	}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/health", a.health)

	mux.HandleFunc("GET /api/v1/setup/status", a.setupStatus)
	mux.HandleFunc("POST /api/v1/setup/verify-code", a.requireSetupPending(a.setupVerifyCode))
	mux.HandleFunc("POST /api/v1/setup/check-storage", a.requireSetupPending(a.setupCheckStorage))
	mux.HandleFunc("POST /api/v1/setup", a.requireSetupPending(a.setupComplete))

	mux.HandleFunc("POST /api/v1/auth/login", a.login)
	mux.HandleFunc("POST /api/v1/auth/logout", a.logout)
	mux.HandleFunc("GET /api/v1/auth/me", a.requireUser(a.me))

	mux.HandleFunc("GET /api/v1/server", a.requireUser(a.serverInfo))

	mux.HandleFunc("GET /api/v1/devices", a.requireUser(a.listDevices))
	mux.HandleFunc("POST /api/v1/devices/pairing-codes", a.requireAdmin(a.createPairingCode))
	mux.HandleFunc("POST /api/v1/devices/pair", a.pair)
	mux.HandleFunc("DELETE /api/v1/devices/{id}", a.requireAdmin(a.removeDevice))

	// Browsing and searching backups.
	mux.HandleFunc("GET /api/v1/search", a.requireUser(a.searchFiles))
	mux.HandleFunc("GET /api/v1/devices/{id}/folders", a.requireUser(a.listBackedUpFolders))
	mux.HandleFunc("GET /api/v1/devices/{id}/snapshots", a.requireUser(a.listSnapshots))
	mux.HandleFunc("GET /api/v1/devices/{id}/snapshots/{snapshot}/entries", a.requireUser(a.listEntries))
	mux.HandleFunc("GET /api/v1/devices/{id}/snapshots/{snapshot}/file", a.requireUser(a.downloadFile))
	mux.HandleFunc("GET /api/v1/devices/{id}/snapshots/{snapshot}/zip", a.requireUser(a.downloadZip))

	// Each device's backup repository, served over WebDAV (see ADR 0003).
	mux.HandleFunc("/dav/devices/{id}/", a.deviceDAV)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "This API endpoint does not exist.")
	})
	if d.Web != nil {
		mux.Handle("/", d.Web)
	}

	return securityHeaders(logRequests(d.Logger, d.ClientIPs, mux))
}

// apiError is the JSON body of every error response.
type apiError struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	var body apiError
	body.Error.Code = code
	body.Error.Message = message
	writeJSON(w, status, body)
}

// decodeJSON reads a JSON request body into v. Requiring the JSON content
// type also protects against cross-site form posts (CSRF): browsers cannot
// send application/json to another origin without a CORS preflight.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send the request body as application/json.")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_json", "The request body is not valid JSON: "+err.Error())
		return false
	}
	return true
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func logRequests(logger *slog.Logger, ips *clientip.Resolver, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		logger.Debug("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"client", ips.ClientIP(r),
			"status", rec.status,
			"duration", time.Since(start).String(),
		)
	})
}
