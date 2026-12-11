// Package httpapi exposes the Hamstr REST API.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/Lokkisanek/hamstr/server/internal/version"
)

// Pinger reports whether a dependency (such as the database) is reachable.
type Pinger interface {
	PingContext(ctx context.Context) error
}

// Deps are the services the API handlers need.
type Deps struct {
	Logger     *slog.Logger
	DB         Pinger
	InstanceID string
}

// NewHandler returns the root HTTP handler with all routes registered.
func NewHandler(d Deps) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", d.health)
	return logRequests(d.Logger, mux)
}

type healthResponse struct {
	Status     string            `json:"status"`
	Version    string            `json:"version"`
	Commit     string            `json:"commit"`
	InstanceID string            `json:"instance_id"`
	Checks     map[string]string `json:"checks"`
}

// health reports whether the server and its dependencies work.
// It returns 503 when any check fails, so Docker and orchestrators can react.
func (d Deps) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	resp := healthResponse{
		Status:     "ok",
		Version:    version.Version,
		Commit:     version.Commit,
		InstanceID: d.InstanceID,
		Checks:     map[string]string{"database": "ok"},
	}
	code := http.StatusOK

	if err := d.DB.PingContext(ctx); err != nil {
		d.Logger.Error("health check: database unreachable", "err", err)
		resp.Status = "degraded"
		resp.Checks["database"] = "unreachable"
		code = http.StatusServiceUnavailable
	}

	writeJSON(w, code, resp)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		logger.Debug("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", time.Since(start).String(),
		)
	})
}
