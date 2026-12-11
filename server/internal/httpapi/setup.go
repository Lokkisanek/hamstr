package httpapi

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Lokkisanek/hamstr/server/internal/auth"
	"github.com/Lokkisanek/hamstr/server/internal/database"
	"github.com/Lokkisanek/hamstr/server/internal/storage"
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{1,31}$`)

func (a *api) setupStatus(w http.ResponseWriter, r *http.Request) {
	done, err := a.DB.SetupComplete(r.Context())
	if err != nil {
		a.internalError(w, "read setup status", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"complete": done})
}

// requireSetupPending rejects setup calls once an admin exists.
func (a *api) requireSetupPending(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		done, err := a.DB.SetupComplete(r.Context())
		if err != nil {
			a.internalError(w, "read setup status", err)
			return
		}
		if done {
			writeError(w, http.StatusConflict, "setup_complete", "Hamstr is already set up. Sign in instead.")
			return
		}
		next(w, r)
	}
}

// checkCode validates the setup code and writes an error response if wrong.
func (a *api) checkCode(w http.ResponseWriter, code string) bool {
	if a.Setup.Check(code) {
		return true
	}
	if a.Setup.Locked() {
		writeError(w, http.StatusTooManyRequests, "setup_locked",
			"Too many wrong setup codes. Restart the Hamstr server to get a new code.")
		return false
	}
	writeError(w, http.StatusUnauthorized, "invalid_setup_code",
		"That setup code is not right. Copy it from the Hamstr server log.")
	return false
}

type verifyCodeRequest struct {
	Code string `json:"code"`
}

func (a *api) setupVerifyCode(w http.ResponseWriter, r *http.Request) {
	var req verifyCodeRequest
	if !decodeJSON(w, r, &req) || !a.checkCode(w, req.Code) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type checkStorageRequest struct {
	Code string `json:"code"`
	Path string `json:"path"`
}

func (a *api) setupCheckStorage(w http.ResponseWriter, r *http.Request) {
	var req checkStorageRequest
	if !decodeJSON(w, r, &req) || !a.checkCode(w, req.Code) {
		return
	}
	info, err := storage.Check(strings.TrimSpace(req.Path))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "storage_unusable", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

type setupRequest struct {
	Code  string `json:"code"`
	Admin struct {
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
	} `json:"admin"`
	StoragePath string `json:"storage_path"`
}

type setupResponse struct {
	User        userJSON     `json:"user"`
	Storage     storage.Info `json:"storage"`
	RecoveryKey string       `json:"recovery_key"`
	InstanceID  string       `json:"instance_id"`
}

func (a *api) setupComplete(w http.ResponseWriter, r *http.Request) {
	var req setupRequest
	if !decodeJSON(w, r, &req) || !a.checkCode(w, req.Code) {
		return
	}

	username := strings.TrimSpace(req.Admin.Username)
	displayName := strings.TrimSpace(req.Admin.DisplayName)
	if displayName == "" {
		displayName = username
	}
	switch {
	case !usernamePattern.MatchString(username):
		writeError(w, http.StatusUnprocessableEntity, "invalid_username",
			"Usernames are 2–32 characters: letters, numbers, dots, dashes and underscores.")
		return
	case utf8.RuneCountInString(req.Admin.Password) < auth.MinPasswordLength:
		writeError(w, http.StatusUnprocessableEntity, "weak_password",
			"Use a password with at least 10 characters.")
		return
	case utf8.RuneCountInString(displayName) > 64:
		writeError(w, http.StatusUnprocessableEntity, "invalid_display_name", "Keep the name under 64 characters.")
		return
	}

	info, err := storage.Check(strings.TrimSpace(req.StoragePath))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "storage_unusable", err.Error())
		return
	}

	hash, err := auth.HashPassword(req.Admin.Password)
	if err != nil {
		a.internalError(w, "hash password", err)
		return
	}
	recoveryKey, err := auth.NewRecoveryKey()
	if err != nil {
		a.internalError(w, "create recovery key", err)
		return
	}

	user, err := a.DB.CompleteSetup(r.Context(), database.SetupInput{
		Admin:              database.User{Username: username, DisplayName: displayName, PasswordHash: hash},
		StoragePath:        info.Path,
		RepositoryPassword: recoveryKey,
	})
	if errors.Is(err, database.ErrSetupAlreadyComplete) {
		writeError(w, http.StatusConflict, "setup_complete", "Hamstr is already set up. Sign in instead.")
		return
	}
	if err != nil {
		a.internalError(w, "complete setup", err)
		return
	}

	if err := a.startSession(w, r, user.ID); err != nil {
		a.internalError(w, "create session", err)
		return
	}

	a.Logger.Info("setup complete", "admin", user.Username, "storage", info.Path)
	writeJSON(w, http.StatusCreated, setupResponse{
		User:        toUserJSON(user),
		Storage:     info,
		RecoveryKey: recoveryKey,
		InstanceID:  a.InstanceID,
	})
}

func (a *api) internalError(w http.ResponseWriter, what string, err error) {
	a.Logger.Error(what, "err", err)
	writeError(w, http.StatusInternalServerError, "internal_error",
		"Something went wrong on the server. Check the Hamstr log for details.")
}
