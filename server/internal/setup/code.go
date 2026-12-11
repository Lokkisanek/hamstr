// Package setup guards the first-run wizard with a one-time setup code.
//
// Until an admin exists, anyone who can reach the server could otherwise claim
// it. The server prints a short random code to its log on start; only someone
// with access to the server's log (the person who installed it) can finish
// setup.
package setup

import (
	"crypto/rand"
	"crypto/subtle"
	"math/big"
	"strings"
	"sync"
)

// Unambiguous characters: no 0/O, 1/I/L.
const alphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// MaxFailedAttempts locks the wizard until the server restarts.
const MaxFailedAttempts = 20

// Guard holds the current setup code and counts failed attempts.
type Guard struct {
	mu       sync.Mutex
	code     string
	failures int
}

// NewGuard creates a guard with a fresh random code.
func NewGuard() (*Guard, error) {
	code, err := newCode(8)
	if err != nil {
		return nil, err
	}
	return &Guard{code: code}, nil
}

// Code returns the code formatted for display, e.g. "ABCD-2345".
func (g *Guard) Code() string {
	return g.code[:4] + "-" + g.code[4:]
}

// Check compares an entered code (case, spaces and dashes ignored).
// It returns false for every attempt once the guard is locked.
func (g *Guard) Check(input string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.failures >= MaxFailedAttempts {
		return false
	}
	normalized := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(input))
	if subtle.ConstantTimeCompare([]byte(normalized), []byte(g.code)) == 1 {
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

func newCode(n int) (string, error) {
	var b strings.Builder
	max := big.NewInt(int64(len(alphabet)))
	for range n {
		i, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b.WriteByte(alphabet[i.Int64()])
	}
	return b.String(), nil
}
