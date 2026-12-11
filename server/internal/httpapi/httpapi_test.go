package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeDB struct{ err error }

func (f fakeDB) PingContext(context.Context) error { return f.err }

func newTestHandler(db Pinger) http.Handler {
	return NewHandler(Deps{
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:         db,
		InstanceID: "test-instance",
	})
}

func getHealth(t *testing.T, h http.Handler) (*httptest.ResponseRecorder, healthResponse) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))

	var body healthResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return rec, body
}

func TestHealthOK(t *testing.T) {
	rec, body := getHealth(t, newTestHandler(fakeDB{}))

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
	if body.Status != "ok" || body.Checks["database"] != "ok" || body.InstanceID != "test-instance" {
		t.Errorf("unexpected body: %+v", body)
	}
}

func TestHealthDatabaseDown(t *testing.T) {
	rec, body := getHealth(t, newTestHandler(fakeDB{err: errors.New("disk on fire")}))

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", rec.Code)
	}
	if body.Status != "degraded" || body.Checks["database"] != "unreachable" {
		t.Errorf("unexpected body: %+v", body)
	}
}

func TestHealthRejectsOtherMethods(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestHandler(fakeDB{}).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/health", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", rec.Code)
	}
}
