package agent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/kopia/kopia/fs/localfs"
	"github.com/kopia/kopia/repo"
	"github.com/kopia/kopia/repo/blob/webdav"
	"github.com/kopia/kopia/repo/content"
	"github.com/kopia/kopia/repo/maintenance"
	"github.com/kopia/kopia/snapshot"
	"github.com/kopia/kopia/snapshot/policy"
	"github.com/kopia/kopia/snapshot/snapshotmaintenance"
	"github.com/kopia/kopia/snapshot/upload"
)

// Kopia identity of the agent. Using the device ID (not the computer's
// hostname) keeps maintenance ownership stable if the computer is renamed.
const kopiaUsername = "hamstr-agent"

// Files people almost never want back.
var defaultIgnoreRules = []string{".DS_Store", "Thumbs.db", ".Trash", ".Trashes", "$RECYCLE.BIN"}

// connect sets up the local Kopia connection to this device's repository
// on the server, and the repository-wide defaults on first use.
func connect(ctx context.Context, d Dirs, c *Config) error {
	if err := checkAccess(ctx, c); err != nil {
		return err
	}
	st, err := webdav.New(ctx, &webdav.Options{
		URL:      c.RepositoryURL(),
		Username: c.DeviceID,
		Password: c.Token,
	}, false)
	if err != nil {
		return fmt.Errorf("open repository on %s: %w", c.Server, err)
	}
	defer st.Close(ctx)

	if err := os.MkdirAll(filepath.Dir(d.kopiaConfig()), 0o700); err != nil {
		return err
	}
	err = repo.Connect(ctx, d.kopiaConfig(), st, c.RepositoryPassword, &repo.ConnectOptions{
		ClientOptions: repo.ClientOptions{
			Hostname:    c.DeviceID,
			Username:    kopiaUsername,
			Description: "Hamstr agent: " + c.DeviceName,
		},
		CachingOptions: content.CachingOptions{
			CacheDirectory:         filepath.Join(d.Cache, c.DeviceID),
			ContentCacheSizeBytes:  256 << 20,
			MetadataCacheSizeBytes: 256 << 20,
		},
	})
	if err != nil {
		return fmt.Errorf("connect to repository: %w", err)
	}

	r, err := repo.Open(ctx, d.kopiaConfig(), c.RepositoryPassword, &repo.Options{})
	if err != nil {
		return err
	}
	defer r.Close(ctx)
	dr, ok := r.(repo.DirectRepository)
	if !ok {
		return errors.New("unexpected repository type")
	}
	return repo.DirectWriteSession(ctx, dr, repo.WriteSessionOptions{Purpose: "hamstr-agent setup"},
		func(ctx context.Context, w repo.DirectRepositoryWriter) error {
			return setDefaults(ctx, w)
		})
}

// setDefaults makes this agent the maintenance owner (so deleted backups
// really free space) and sets compression and ignore rules, unless they
// were already set.
func setDefaults(ctx context.Context, w repo.DirectRepositoryWriter) error {
	p, err := maintenance.GetParams(ctx, w)
	if err != nil {
		return err
	}
	if p.Owner == "" {
		def := maintenance.DefaultParams()
		def.Owner = w.ClientOptions().UsernameAtHost()
		if err := maintenance.SetParams(ctx, w, &def); err != nil {
			return fmt.Errorf("set maintenance owner: %w", err)
		}
	}

	_, err = policy.GetDefinedPolicy(ctx, w, policy.GlobalPolicySourceInfo)
	if errors.Is(err, policy.ErrPolicyNotFound) {
		pol := *policy.DefaultPolicy
		pol.CompressionPolicy.CompressorName = "zstd-fastest"
		pol.FilesPolicy.IgnoreRules = append([]string(nil), defaultIgnoreRules...)
		if err := policy.SetPolicy(ctx, w, policy.GlobalPolicySourceInfo, &pol); err != nil {
			return fmt.Errorf("set backup policy: %w", err)
		}
		return nil
	}
	return err
}

// ErrDeviceRejected means the server no longer accepts this device.
var ErrDeviceRejected = errors.New("the server doesn't accept this computer any more (was it removed in Hamstr?); pair again with: hamstr-agent pair --force --server URL --code CODE")

// checkAccess asks the server once whether it still accepts this device,
// so problems are reported clearly instead of after Kopia's retries.
func checkAccess(ctx context.Context, c *Config) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "PROPFIND", c.RepositoryURL(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Depth", "0")
	req.SetBasicAuth(c.DeviceID, c.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("can't reach Hamstr at %s: %w", c.Server, err)
	}
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return ErrDeviceRejected
	case resp.StatusCode >= 300:
		return fmt.Errorf("unexpected answer from %s: %s", c.Server, resp.Status)
	}
	return nil
}

// open opens the repository, connecting first if needed.
func open(ctx context.Context, d Dirs, c *Config) (repo.Repository, error) {
	if err := checkAccess(ctx, c); err != nil {
		return nil, err
	}
	if _, err := os.Stat(d.kopiaConfig()); errors.Is(err, os.ErrNotExist) {
		if err := connect(ctx, d, c); err != nil {
			return nil, err
		}
	}
	r, err := repo.Open(ctx, d.kopiaConfig(), c.RepositoryPassword, &repo.Options{})
	if err != nil {
		return nil, fmt.Errorf("open repository: %w", err)
	}
	return r, nil
}

// Connect sets up the repository connection right after pairing, so
// problems show up immediately rather than at the first backup.
func Connect(ctx context.Context, d Dirs, c *Config) error {
	_ = os.RemoveAll(filepath.Dir(d.kopiaConfig()))
	return connect(ctx, d, c)
}

// FolderResult is the outcome of backing up one folder.
type FolderResult struct {
	Path       string        `json:"path"`
	Started    time.Time     `json:"started"`
	Duration   time.Duration `json:"duration"`
	Files      int64         `json:"files"`
	Bytes      int64         `json:"bytes"`
	Unchanged  int64         `json:"unchanged_files"`
	FileErrors int64         `json:"file_errors"`
	Error      string        `json:"error,omitempty"`
}

func (c *Config) source(path string) snapshot.SourceInfo {
	host := c.Hostname
	if host == "" {
		host = c.DeviceID
	}
	user := c.Username
	if user == "" {
		user = currentUser()
	}
	return snapshot.SourceInfo{Host: host, UserName: user, Path: path}
}

// Backup backs up every configured folder, then runs repository maintenance
// when it is due. A failing folder doesn't stop the others.
func Backup(ctx context.Context, d Dirs, c *Config, onFolder func(FolderResult)) ([]FolderResult, error) {
	if len(c.Folders) == 0 {
		return nil, errors.New("no folders to back up; add one with: hamstr-agent add PATH")
	}
	r, err := open(ctx, d, c)
	if err != nil {
		return nil, err
	}
	defer r.Close(ctx)

	results := make([]FolderResult, 0, len(c.Folders))
	for _, path := range c.Folders {
		res := backupFolder(ctx, r, c.source(path))
		results = append(results, res)
		if onFolder != nil {
			onFolder(res)
		}
		if ctx.Err() != nil {
			return results, ctx.Err()
		}
	}

	if dr, ok := r.(repo.DirectRepository); ok {
		err := repo.DirectWriteSession(ctx, dr, repo.WriteSessionOptions{Purpose: "hamstr-agent maintenance"},
			func(ctx context.Context, w repo.DirectRepositoryWriter) error {
				return snapshotmaintenance.Run(ctx, w, maintenance.ModeAuto, false, maintenance.SafetyFull)
			})
		var notOwned maintenance.NotOwnedError
		if err != nil && !errors.As(err, &notOwned) {
			return results, fmt.Errorf("maintenance: %w", err)
		}
	}
	return results, nil
}

func backupFolder(ctx context.Context, r repo.Repository, si snapshot.SourceInfo) FolderResult {
	res := FolderResult{Path: si.Path, Started: time.Now().UTC()}
	err := repo.WriteSession(ctx, r, repo.WriteSessionOptions{Purpose: "hamstr-agent backup"},
		func(ctx context.Context, w repo.RepositoryWriter) error {
			dir, err := localfs.Directory(si.Path)
			if err != nil {
				return err
			}
			tree, err := policy.TreeForSource(ctx, w, si)
			if err != nil {
				return err
			}
			previous, err := snapshot.FindPreviousManifests(ctx, w, si, nil)
			if err != nil {
				return err
			}
			man, err := upload.NewUploader(w).Upload(ctx, dir, tree, si, previous...)
			if err != nil {
				return err
			}
			if _, err := snapshot.SaveSnapshot(ctx, w, man); err != nil {
				return err
			}
			res.Files, res.Bytes = totals(man)
			res.Unchanged = int64(man.Stats.CachedFiles)
			res.FileErrors = int64(man.Stats.ErrorCount)
			if m := man.RootEntry; m != nil && m.DirSummary != nil && int64(m.DirSummary.FatalErrorCount) > res.FileErrors {
				res.FileErrors = int64(m.DirSummary.FatalErrorCount)
			}
			if man.IncompleteReason != "" {
				return fmt.Errorf("backup incomplete: %s", man.IncompleteReason)
			}
			_, err = policy.ApplyRetentionPolicy(ctx, w, si, true)
			return err
		})
	res.Duration = time.Since(res.Started).Round(time.Millisecond)
	if err != nil {
		res.Error = err.Error()
	}
	return res
}

// Snapshot is one backup of one folder, as shown by `hamstr-agent snapshots`.
type Snapshot struct {
	Path  string
	Time  time.Time
	Files int64
	Bytes int64
}

// totals returns the number and size of all files in a snapshot. (Kopia's
// upload stats count only files that had to be uploaded this time.)
func totals(m *snapshot.Manifest) (files, bytes int64) {
	if m.RootEntry != nil && m.RootEntry.DirSummary != nil {
		return m.RootEntry.DirSummary.TotalFileCount, m.RootEntry.DirSummary.TotalFileSize
	}
	return int64(m.Stats.TotalFileCount), m.Stats.TotalFileSize
}

// ListSnapshots lists the backups of the configured folders, newest first.
func ListSnapshots(ctx context.Context, d Dirs, c *Config) ([]Snapshot, error) {
	r, err := open(ctx, d, c)
	if err != nil {
		return nil, err
	}
	defer r.Close(ctx)

	sources, err := snapshot.ListSources(ctx, r)
	if err != nil {
		return nil, err
	}
	var out []Snapshot
	for _, si := range sources {
		mans, err := snapshot.ListSnapshots(ctx, r, si)
		if err != nil {
			return nil, err
		}
		for _, m := range snapshot.SortByTime(mans, true) {
			files, bytes := totals(m)
			out = append(out, Snapshot{Path: si.Path, Time: m.StartTime.ToTime(), Files: files, Bytes: bytes})
		}
	}
	return out, nil
}
