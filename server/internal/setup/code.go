// Package setup guards the first-run wizard with a one-time setup code.
//
// Until an admin exists, anyone who can reach the server could otherwise claim
// it. The server prints a short random code to its log on start; only someone
// with access to the server's log (the person who installed it) can finish
// setup.
package setup

import (
	"crypto/subtle"
	"sync"

	"github.com/Lokkisanek/hamstr/server/internal/auth"
)

// MaxFailedAttempts locks the wizard until the server restarts.
const MaxFailedAttempts = 20

// Guard holds the current setup code and counts failed attempts.
type Guard struct {
	mu       sync.Mutex
	display  string // "ABCD-2345"
	code     string // "ABCD2345"
	failures int
}

// NewGuard creates a guard with a fresh random code.
func NewGuard() (*Guard, error) {
	code, err := auth.NewShortCode()
	if err != nil {
		return nil, err
	}
	return &Guard{display: code, code: auth.NormalizeShortCode(code)}, nil
}

// Code returns the code formatted for display, e.g. "ABCD-2345".
func (g *Guard) Code() string {
	return g.display
}

// Check compares an entered code (case, spaces and dashes ignored).
// It returns false for every attempt once the guard is locked.
func (g *Guard) Check(input string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.failures >= MaxFailedAttempts {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(auth.NormalizeShortCode(input)), []byte(g.code)) == 1 {
		return true
	}
	g.failures++
	return false
}

// Locked reports whether too many wrong codes were entered.
func (g *Guard) Locked() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.failures >= MaxFailedAttempts
}
