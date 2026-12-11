// Package agent is the Hamstr desktop agent: it pairs a computer with a
// Hamstr server and backs up chosen folders to the device's own encrypted
// repository on that server.
package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// DefaultInterval is how often `hamstr-agent run` backs up.
const DefaultInterval = time.Hour

// MinInterval keeps people from hammering their own server.
const MinInterval = 5 * time.Minute

// ErrNotPaired means there is no config yet.
var ErrNotPaired = errors.New("this computer is not paired yet; run: hamstr-agent pair --server URL --code CODE")

// Config is everything the agent remembers. It holds secrets, so it is
// written with permissions only the current user can read.
type Config struct {
	Server             string    `json:"server"`
	InstanceID         string    `json:"instance_id"`
	DeviceID           string    `json:"device_id"`
	DeviceName         string    `json:"device_name"`
	Hostname           string    `json:"hostname"`
	Username           string    `json:"username,omitempty"`
	Token              string    `json:"token"`
	RepositoryPassword string    `json:"repository_password"`
	RepositoryPath     string    `json:"repository_path"`
	PairedAt           time.Time `json:"paired_at"`

	Folders  []string `json:"folders"`
	Interval string   `json:"interval,omitempty"`
}

// BackupInterval returns the configured interval, or the default.
func (c *Config) BackupInterval() time.Duration {
	d, err := time.ParseDuration(c.Interval)
	if err != nil || d < MinInterval {
		return DefaultInterval
	}
	return d
}

// RepositoryURL is the WebDAV address of this device's repository.
func (c *Config) RepositoryURL() string {
	return c.Server + c.RepositoryPath
}

// Dirs says where the agent keeps its files.
type Dirs struct {
	Config string // config.json, state.json, Kopia connection
	Cache  string // Kopia cache; safe to delete
}

// DefaultDirs uses HAMSTR_AGENT_DIR when set (handy for tests and for
// running several agents), otherwise the OS config and cache folders.
func DefaultDirs() (Dirs, error) {
	if d := os.Getenv("HAMSTR_AGENT_DIR"); d != "" {
		return Dirs{Config: d, Cache: filepath.Join(d, "cache")}, nil
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return Dirs{}, err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return Dirs{}, err
	}
	return Dirs{Config: filepath.Join(cfg, "hamstr-agent"), Cache: filepath.Join(cache, "hamstr-agent")}, nil
}

func (d Dirs) configFile() string { return filepath.Join(d.Config, "config.json") }
func (d Dirs) stateFile() string  { return filepath.Join(d.Config, "state.json") }
func (d Dirs) kopiaConfig() string {
	return filepath.Join(d.Config, "kopia", "repository.config")
}

// LoadConfig reads the config, or returns ErrNotPaired.
func LoadConfig(d Dirs) (*Config, error) {
	raw, err := os.ReadFile(d.configFile())
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotPaired
	}
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, fmt.Errorf("read %s: %w", d.configFile(), err)
	}
	return &c, nil
}

// SaveConfig writes the config atomically, readable only by this user.
func SaveConfig(d Dirs, c *Config) error {
	return writeJSON(d.Config, d.configFile(), c)
}

func writeJSON(dir, file string, v any) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}

// AddFolders adds folders to back up. Paths are made absolute and must be
// existing folders. It returns the folders that were actually added.
func (c *Config) AddFolders(paths ...string) ([]string, error) {
	var added []string
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return added, err
		}
		info, err := os.Stat(abs)
		if err != nil {
			return added, fmt.Errorf("%s: %w", abs, err)
		}
		if !info.IsDir() {
			return added, fmt.Errorf("%s is a file; add the folder that contains it", abs)
		}
		if slices.Contains(c.Folders, abs) {
			continue
		}
		c.Folders = append(c.Folders, abs)
		added = append(added, abs)
	}
	slices.Sort(c.Folders)
	return added, nil
}

// RemoveFolders stops backing up folders. Existing backups are kept.
func (c *Config) RemoveFolders(paths ...string) []string {
	var removed []string
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		if i := slices.Index(c.Folders, abs); i >= 0 {
			c.Folders = slices.Delete(c.Folders, i, i+1)
			removed = append(removed, abs)
		}
	}
	return removed
}
