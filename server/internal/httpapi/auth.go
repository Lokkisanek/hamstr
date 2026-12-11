package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Lokkisanek/hamstr/server/internal/auth"
	"github.com/Lokkisanek/hamstr/server/internal/database"
)

const (
	sessionCookie   = "hamstr_session"
	sessionLifetime = 30 * 24 * time.Hour
)

type userJSON struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
}

func toUserJSON(u database.User) userJSON {
	return userJSON{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Role: u.Role}
}

type ctxKey struct{}

// currentUser returns the user that requireUser put on the request context.
func currentUser(r *http.Request) database.User {
	u, _ := r.Context().Value(ctxKey{}).(database.User)
	return u
}

// requireUser only lets signed-in users through.
func (a *api) requireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil || c.Value == "" {
			writeError(w, http.StatusUnauthorized, "not_signed_in", "Sign in to continue.")
			return
		}
		user, err := a.DB.SessionUser(r.Context(), auth.HashToken(c.Value))
		if errors.Is(err, database.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "not_signed_in", "Your session has ended. Sign in again.")
			return
		}
		if err != nil {
			a.internalError(w, "read session", err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, user)))
	}
}

func (a *api) startSession(w http.ResponseWriter, r *http.Request, userID int64) error {
	token, hash, err := auth.NewSessionToken()
	if err != nil {
		return err
	}
	expires := time.Now().Add(sessionLifetime)
	if err := a.DB.CreateSession(r.Context(), hash, userID, expires); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   a.isHTTPS(r),
		SameSite: http.SameSiteStrictMode,
	})
	return nil
}

// isHTTPS reports whether the browser reached Hamstr over HTTPS, directly
// or through a trusted proxy that terminates TLS.
func (a *api) isHTTPS(r *http.Request) bool {
	return r.TLS != nil ||
		(a.ClientIPs.FromTrustedProxy(r) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"))
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// dummyHash is verified when a username doesn't exist, so a wrong username
// takes as long as a wrong password and doesn't reveal which accounts exist.
var dummyHash = sync.OnceValue(func() string {
	h, _ := auth.HashPassword("hamstr-dummy-password")
	return h
})

func (a *api) login(w http.ResponseWriter, r *http.Request) {
	done, err := a.DB.SetupComplete(r.Context())
	if err != nil {
		a.internalError(w, "read setup status", err)
		return
	}
	if !done {
		writeError(w, http.StatusConflict, "setup_required", "Finish setting up Hamstr first.")
		return
	}

	ip := a.ClientIPs.ClientIP(r)
	if !a.logins.allow(ip) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts",
			"Too many failed sign-ins. Wait 15 minutes and try again.")
		return
	}

	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	user, err := a.DB.UserByUsername(r.Context(), strings.TrimSpace(req.Username))
	hash := user.PasswordHash
	if errors.Is(err, database.ErrNotFound) {
		hash = dummyHash()
	} else if err != nil {
		a.internalError(w, "read user", err)
		return
	}

	ok, verr := auth.VerifyPassword(req.Password, hash)
	if verr != nil {
		a.internalError(w, "verify password", verr)
		return
	}
	if !ok || err != nil {
		a.logins.fail(ip)
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "That username and password don't match.")
		return
	}

	a.logins.reset(ip)
	if err := a.startSession(w, r, user.ID); err != nil {
		a.internalError(w, "create session", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]userJSON{"user": toUserJSON(user)})
}

func (a *api) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		if err := a.DB.DeleteSession(r.Context(), auth.HashToken(c.Value)); err != nil {
			a.internalError(w, "delete session", err)
			return
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: a.isHTTPS(r), SameSite: http.SameSiteStrictMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (a *api) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]userJSON{"user": toUserJSON(currentUser(r))})
}

// loginLimiter blocks an IP after too many failed sign-ins within a window.
type loginLimiter struct {
	mu       sync.Mutex
	max      int
	window   time.Duration
	failures map[string][]time.Time
}

func newLoginLimiter(max int, window time.Duration) *loginLimiter {
	return &loginLimiter{max: max, window: window, failures: map[string][]time.Time{}}
}

func (l *loginLimiter) recent(ip string) []time.Time {
	cutoff := time.Now().Add(-l.window)
	kept := l.failures[ip][:0]
	for _, t := range l.failures[ip] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.failures, ip)
		return nil
	}
	l.failures[ip] = kept
	return kept
}

func (l *loginLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(ip)) < l.max
}

func (l *loginLimiter) fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures[ip] = append(l.recent(ip), time.Now())
}

func (l *loginLimiter) reset(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, ip)
}
