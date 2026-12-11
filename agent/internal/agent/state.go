package agent

import (
	"encoding/json"
	"errors"
	"os"
	"os/user"
	"time"
)

// State records what happened on the last backup runs, so `status` works
// without the server and `run` knows when the next backup is due.
type State struct {
	LastRun     time.Time      `json:"last_run"`
	LastSuccess time.Time      `json:"last_success"`
	LastError   string         `json:"last_error,omitempty"`
	Folders     []FolderResult `json:"folders"`
}

// LoadState returns the saved state, or an empty one.
func LoadState(d Dirs) (*State, error) {
	raw, err := os.ReadFile(d.stateFile())
	if errors.Is(err, os.ErrNotExist) {
		return &State{}, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(raw, &s); err != nil {
		return &State{}, nil // a broken state file only costs us history
	}
	return &s, nil
}

// SaveState writes the state.
func SaveState(d Dirs, s *State) error {
	return writeJSON(d.Config, d.stateFile(), s)
}

// Record stores the outcome of a backup run.
func (s *State) Record(started time.Time, results []FolderResult, runErr error) {
	s.LastRun = started
	s.Folders = results
	s.LastError = ""
	failed := false
	for _, r := range results {
		if r.Error != "" {
			failed = true
		}
	}
	switch {
	case runErr != nil:
		s.LastError = runErr.Error()
	case failed:
		s.LastError = "some folders could not be backed up"
	default:
		s.LastSuccess = started
	}
}

// NextRun is when the next scheduled backup is due.
func (s *State) NextRun(interval time.Duration) time.Time {
	if s.LastRun.IsZero() {
		return time.Time{} // never ran: due now
	}
	next := s.LastRun.Add(interval)
	if s.LastError != "" {
		// Retry sooner after a failure (e.g. the server was off), but not
		// in a tight loop.
		if retry := s.LastRun.Add(min(interval, 15*time.Minute)); retry.Before(next) {
			next = retry
		}
	}
	return next
}

// CurrentUser is the user name recorded with backups.
func CurrentUser() string { return currentUser() }

func currentUser() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return "user"
}
