package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/Lokkisanek/hamstr/server/internal/version"
)

type healthResponse struct {
	Status     string            `json:"status"`
	Version    string            `json:"version"`
	Commit     string            `json:"commit"`
	InstanceID string            `json:"instance_id"`
	Checks     map[string]string `json:"checks"`
}

// health reports whether the server and its dependencies work.
// It returns 503 when any check fails, so Docker and orchestrators can react.
func (a *api) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	resp := healthResponse{
		Status:     "ok",
		Version:    version.Version,
		Commit:     version.Commit,
		InstanceID: a.InstanceID,
		Checks:     map[string]string{"database": "ok"},
	}
	code := http.StatusOK

	if err := a.DB.PingContext(ctx); err != nil {
		a.Logger.Error("health check: database unreachable", "err", err)
		resp.Status = "degraded"
		resp.Checks["database"] = "unreachable"
		code = http.StatusServiceUnavailable
	}

	writeJSON(w, code, resp)
}
