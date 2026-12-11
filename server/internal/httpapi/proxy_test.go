package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

// Behind a tunnel or reverse proxy every request comes from the proxy's
// address. One visitor guessing passwords must not lock out everyone else.
func TestLoginLimitIsPerClientBehindProxy(t *testing.T) {
	s := newTestServer(t)
	s.completeSetup()

	login := func(forwardedFor string) int {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"username": "ada", "password": "wrong-password-123"})
		req, _ := http.NewRequest("POST", s.URL+"/api/v1/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", forwardedFor)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}

	for range 10 {
		if got := login("198.51.100.1"); got != http.StatusUnauthorized {
			t.Fatalf("wrong password: %d", got)
		}
	}
	if got := login("198.51.100.1"); got != http.StatusTooManyRequests {
		t.Fatalf("attacker should be blocked, got %d", got)
	}
	// The test server's peer is 127.0.0.1, a trusted proxy by default.
	if got := login("198.51.100.2"); got != http.StatusUnauthorized {
		t.Fatalf("another visitor must not be blocked, got %d", got)
	}
}
