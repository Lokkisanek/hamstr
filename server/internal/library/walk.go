package library

import (
	"context"
	"strings"
	"time"

	"github.com/kopia/kopia/fs"
	"github.com/kopia/kopia/repo"
)

// WalkEntry is one file or folder met by Walk.
type WalkEntry struct {
	// Path inside the backup, "/"-separated, e.g. "Summer 2026/beach.jpg".
	Path     string
	Name     string
	Type     string // "folder" or "file"
	Size     int64
	Modified time.Time
	// Open reads a file; nil for folders.
	Open func(ctx context.Context) (fs.Reader, error)
}

// safeName reports whether a name from a backup can be used as one part
// of a path. Normal file systems can't produce anything else, but the
// data comes from a device, so don't trust it blindly.
func safeName(n string) bool {
	return n != "" && n != "." && n != ".." && !strings.ContainsAny(n, "/\x00")
}

// Walk visits everything below relPath in a backup, folders before their
// contents. Links and anything that isn't a plain file are skipped. fn
// may return an error to stop.
func (l *Library) Walk(ctx context.Context, deviceID, snapshotID, relPath string, fn func(WalkEntry) error) error {
	r, err := l.repo(ctx, deviceID, false)
	if err != nil {
		return err
	}
	return l.walk(ctx, r, snapshotID, relPath, fn)
}

func (l *Library) walk(ctx context.Context, r repo.Repository, snapshotID, relPath string, fn func(WalkEntry) error) error {
	e, _, err := l.resolve(ctx, r, snapshotID, relPath)
	if err != nil {
		return err
	}
	dir, ok := e.(fs.Directory)
	if !ok {
		return ErrNotAFolder
	}
	return walkDir(ctx, dir, "", fn)
}

func walkDir(ctx context.Context, dir fs.Directory, prefix string, fn func(WalkEntry) error) error {
	return fs.IterateEntries(ctx, dir, func(ctx context.Context, c fs.Entry) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := c.Name()
		if !safeName(name) {
			return nil
		}
		p := name
		if prefix != "" {
			p = prefix + "/" + name
		}
		switch c := c.(type) {
		case fs.Directory:
			if err := fn(WalkEntry{Path: p, Name: name, Type: "folder", Modified: c.ModTime().UTC()}); err != nil {
				return err
			}
			return walkDir(ctx, c, p, fn)
		case fs.File:
			return fn(WalkEntry{Path: p, Name: name, Type: "file", Size: c.Size(), Modified: c.ModTime().UTC(), Open: c.Open})
		}
		return nil
	})
}
