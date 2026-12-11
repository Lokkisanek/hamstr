// Package library reads what devices have backed up: the folders, their
// backups (snapshots) and the files inside, for browsing in the web UI.
//
// The server opens each device's repository read-only from the storage
// folder, with the password derived from the recovery key (ADR 3).
package library

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kopia/kopia/fs"
	"github.com/kopia/kopia/repo"
	"github.com/kopia/kopia/repo/blob/filesystem"
	"github.com/kopia/kopia/repo/content"
	"github.com/kopia/kopia/repo/manifest"
	"github.com/kopia/kopia/snapshot"
	"github.com/kopia/kopia/snapshot/snapshotfs"

	"github.com/Lokkisanek/hamstr/server/internal/repository"
)

// Errors callers turn into HTTP answers.
var (
	ErrNoBackups  = errors.New("this device has no backups yet")
	ErrNotFound   = errors.New("not found")
	ErrBadPath    = errors.New("invalid path")
	ErrNotAFile   = errors.New("not a file")
	ErrNotAFolder = errors.New("not a folder")
)

// Open repositories stay open. Listing folders and backups always looks for
// new backups; reading inside a backup (which never changes) only does
// when it hasn't looked for a while.
const refreshAfter = time.Minute

// Library opens device repositories on demand.
type Library struct {
	dataDir string
	// Secrets returns the storage folder and the recovery key. Read on
	// every open, so it works right after setup.
	Secrets func(ctx context.Context) (storageRoot, recoveryKey string, err error)

	mu    sync.Mutex
	repos map[string]*openRepo
	// opening serialises first opens of the same device.
	opening sync.Mutex
}

type openRepo struct {
	r         repo.Repository
	mu        sync.Mutex
	refreshed time.Time
}

// New creates a library that keeps Kopia connection files and caches in
// dataDir.
func New(dataDir string, secrets func(ctx context.Context) (string, string, error)) *Library {
	return &Library{dataDir: dataDir, Secrets: secrets, repos: map[string]*openRepo{}}
}

// Close closes every open repository. Call it only after requests stopped.
func (l *Library) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for id, o := range l.repos {
		o.r.Close(context.Background())
		delete(l.repos, id)
	}
}

// with runs fn with the device's repository open and up to date.
func (l *Library) with(ctx context.Context, deviceID string, fn func(r repo.Repository) error) error {
	r, err := l.repo(ctx, deviceID, true)
	if err != nil {
		return err
	}
	return fn(r)
}

func (l *Library) repo(ctx context.Context, id string, fresh bool) (repo.Repository, error) {
	l.mu.Lock()
	o, ok := l.repos[id]
	l.mu.Unlock()
	if !ok {
		l.opening.Lock()
		defer l.opening.Unlock()
		l.mu.Lock()
		o, ok = l.repos[id]
		l.mu.Unlock()
		if !ok {
			r, err := l.open(ctx, id)
			if err != nil {
				return nil, err
			}
			o = &openRepo{r: r, refreshed: time.Now()}
			l.mu.Lock()
			l.repos[id] = o
			l.mu.Unlock()
			return r, nil
		}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if fresh || time.Since(o.refreshed) > refreshAfter {
		if dr, ok := o.r.(repo.DirectRepository); ok {
			if err := dr.Refresh(ctx); err != nil {
				return nil, fmt.Errorf("look for new backups: %w", err)
			}
		}
		o.refreshed = time.Now()
	}
	return o.r, nil
}

func (l *Library) open(ctx context.Context, id string) (repo.Repository, error) {
	storageRoot, recoveryKey, err := l.Secrets(ctx)
	if err != nil {
		return nil, err
	}
	repoDir := repository.RepoDir(storageRoot, id)
	if _, err := os.Stat(filepath.Join(repoDir, "kopia.repository.f")); err != nil {
		return nil, ErrNoBackups
	}
	password, err := repository.DevicePassword(recoveryKey, id)
	if err != nil {
		return nil, err
	}

	cfgFile := filepath.Join(l.dataDir, "kopia", id, "repository.config")
	if _, err := os.Stat(cfgFile); errors.Is(err, os.ErrNotExist) {
		st, err := filesystem.New(ctx, &filesystem.Options{Path: repoDir}, false)
		if err != nil {
			return nil, err
		}
		defer st.Close(ctx)
		if err := os.MkdirAll(filepath.Dir(cfgFile), 0o700); err != nil {
			return nil, err
		}
		err = repo.Connect(ctx, cfgFile, st, password, &repo.ConnectOptions{
			ClientOptions: repo.ClientOptions{Hostname: "hamstr-server", Username: "library", ReadOnly: true},
			CachingOptions: content.CachingOptions{
				CacheDirectory:         filepath.Join(l.dataDir, "cache", "kopia", id),
				ContentCacheSizeBytes:  128 << 20,
				MetadataCacheSizeBytes: 128 << 20,
			},
		})
		if err != nil {
			return nil, fmt.Errorf("connect to device repository: %w", err)
		}
	}
	r, err := repo.Open(ctx, cfgFile, password, &repo.Options{})
	if err != nil {
		return nil, fmt.Errorf("open device repository: %w", err)
	}
	return r, nil
}

// Snapshot is one backup of one folder.
type Snapshot struct {
	ID         string    `json:"id"`
	Time       time.Time `json:"time"`
	Files      int64     `json:"files"`
	Bytes      int64     `json:"bytes"`
	Incomplete bool      `json:"incomplete,omitempty"`
}

// Folder is a backed-up folder of a device with its latest backup.
type Folder struct {
	Path      string   `json:"path"`
	Name      string   `json:"name"`
	Host      string   `json:"host"`
	User      string   `json:"user"`
	Latest    Snapshot `json:"latest"`
	Snapshots int      `json:"snapshots"`
}

func toSnapshot(m *snapshot.Manifest) Snapshot {
	s := Snapshot{ID: string(m.ID), Time: m.StartTime.ToTime().UTC(), Incomplete: m.IncompleteReason != ""}
	if m.RootEntry != nil && m.RootEntry.DirSummary != nil {
		s.Files, s.Bytes = m.RootEntry.DirSummary.TotalFileCount, m.RootEntry.DirSummary.TotalFileSize
	} else {
		s.Files, s.Bytes = int64(m.Stats.TotalFileCount), m.Stats.TotalFileSize
	}
	return s
}

// baseName works for both "/Users/ada/Photos" and `C:\Users\ada\Photos`.
func baseName(p string) string {
	p = strings.TrimRight(p, `/\`)
	if i := strings.LastIndexAny(p, `/\`); i >= 0 && i < len(p)-1 {
		return p[i+1:]
	}
	if p == "" {
		return "/"
	}
	return p
}

// Folders lists the device's backed-up folders, by name.
func (l *Library) Folders(ctx context.Context, deviceID string) ([]Folder, error) {
	var out []Folder
	err := l.with(ctx, deviceID, func(r repo.Repository) error {
		sources, err := snapshot.ListSources(ctx, r)
		if err != nil {
			return err
		}
		for _, si := range sources {
			mans, err := snapshot.ListSnapshots(ctx, r, si)
			if err != nil {
				return err
			}
			if len(mans) == 0 {
				continue
			}
			latest := snapshot.SortByTime(mans, true)[0]
			out = append(out, Folder{
				Path: si.Path, Name: baseName(si.Path), Host: si.Host, User: si.UserName,
				Latest: toSnapshot(latest), Snapshots: len(mans),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b Folder) int {
		return strings.Compare(strings.ToLower(a.Name+a.Path), strings.ToLower(b.Name+b.Path))
	})
	return out, nil
}

// Snapshots lists the backups of one folder, newest first.
func (l *Library) Snapshots(ctx context.Context, deviceID, folderPath string) ([]Snapshot, error) {
	var out []Snapshot
	err := l.with(ctx, deviceID, func(r repo.Repository) error {
		sources, err := snapshot.ListSources(ctx, r)
		if err != nil {
			return err
		}
		found := false
		for _, si := range sources {
			if si.Path != folderPath {
				continue
			}
			found = true
			mans, err := snapshot.ListSnapshots(ctx, r, si)
			if err != nil {
				return err
			}
			for _, m := range mans {
				out = append(out, toSnapshot(m))
			}
		}
		if !found {
			return ErrNotFound
		}
		return nil
	})
	slices.SortFunc(out, func(a, b Snapshot) int { return b.Time.Compare(a.Time) })
	return out, err
}

// Entry is a file or folder inside a backup.
type Entry struct {
	Name     string    `json:"name"`
	Type     string    `json:"type"` // "folder", "file" or "link"
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	// For folders: how many files and bytes they hold, when known.
	Files int64 `json:"files,omitempty"`
}

// SplitPath turns "a/b/c" into its parts, refusing anything that could
// escape the backup ("..", empty parts, backslashes are fine as names).
func SplitPath(p string) ([]string, error) {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil, nil
	}
	parts := strings.Split(p, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return nil, ErrBadPath
		}
	}
	return parts, nil
}

func (l *Library) resolve(ctx context.Context, r repo.Repository, snapshotID, relPath string) (fs.Entry, *snapshot.Manifest, error) {
	parts, err := SplitPath(relPath)
	if err != nil {
		return nil, nil, err
	}
	m, err := snapshot.LoadSnapshot(ctx, r, manifest.ID(snapshotID))
	if err != nil {
		return nil, nil, ErrNotFound
	}
	root, err := snapshotfs.SnapshotRoot(r, m)
	if err != nil {
		return nil, nil, err
	}
	e := root
	for _, part := range parts {
		dir, ok := e.(fs.Directory)
		if !ok {
			return nil, nil, ErrNotFound
		}
		e, err = dir.Child(ctx, part)
		if err != nil {
			return nil, nil, ErrNotFound
		}
	}
	return e, m, nil
}

// List returns the contents of a folder inside a backup: folders first,
// then files, by name.
func (l *Library) List(ctx context.Context, deviceID, snapshotID, relPath string) ([]Entry, error) {
	var out []Entry
	r, err := l.repo(ctx, deviceID, false)
	if err != nil {
		return nil, err
	}
	err = func() error {
		e, _, err := l.resolve(ctx, r, snapshotID, relPath)
		if err != nil {
			return err
		}
		dir, ok := e.(fs.Directory)
		if !ok {
			return ErrNotAFolder
		}
		return fs.IterateEntries(ctx, dir, func(ctx context.Context, c fs.Entry) error {
			item := Entry{Name: c.Name(), Size: c.Size(), Modified: c.ModTime().UTC()}
			switch c.(type) {
			case fs.Directory:
				item.Type = "folder"
				if ds, ok := c.(fs.DirectoryWithSummary); ok {
					if sum, err := ds.Summary(ctx); err == nil && sum != nil {
						item.Size, item.Files = sum.TotalFileSize, sum.TotalFileCount
					}
				}
			case fs.Symlink:
				item.Type = "link"
			default:
				item.Type = "file"
			}
			out = append(out, item)
			return nil
		})
	}()
	if err != nil {
		return nil, err
	}
	slices.SortFunc(out, func(a, b Entry) int {
		if (a.Type == "folder") != (b.Type == "folder") {
			if a.Type == "folder" {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out, nil
}

// File is an open file from a backup. Close it when done.
type File struct {
	Name     string
	Size     int64
	Modified time.Time
	Reader   fs.Reader
}

// Close releases the file.
func (f *File) Close() { f.Reader.Close() }

// Open opens a file inside a backup for reading (with seeking, so ranges
// and video streaming work).
func (l *Library) Open(ctx context.Context, deviceID, snapshotID, relPath string) (*File, error) {
	if relPath == "" {
		return nil, ErrNotAFile
	}
	r, err := l.repo(ctx, deviceID, false)
	if err != nil {
		return nil, err
	}
	e, _, err := l.resolve(ctx, r, snapshotID, relPath)
	if err != nil {
		return nil, err
	}
	f, ok := e.(fs.File)
	if !ok {
		return nil, ErrNotAFile
	}
	rd, err := f.Open(ctx)
	if err != nil {
		return nil, err
	}
	return &File{Name: f.Name(), Size: f.Size(), Modified: f.ModTime(), Reader: rd}, nil
}
