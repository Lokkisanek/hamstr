// Package indexer keeps the search index in step with the backups: it
// looks for new backups every few minutes and lists their files and
// folders into the database.
package indexer

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Lokkisanek/hamstr/server/internal/database"
	"github.com/Lokkisanek/hamstr/server/internal/library"
)

// Indexer updates the search index.
type Indexer struct {
	DB      *database.DB
	Library *library.Library
	Logger  *slog.Logger
	// Every is how often to look for new backups.
	Every time.Duration
}

// Run indexes until ctx ends: shortly after start, then every x.Every.
func (x *Indexer) Run(ctx context.Context) {
	t := time.NewTimer(10 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := x.Once(ctx); err != nil && ctx.Err() == nil {
			x.Logger.Warn("search index update failed", "err", err)
		}
		t.Reset(x.Every)
	}
}

// Once brings the index up to date with the newest backups.
func (x *Indexer) Once(ctx context.Context) error {
	devices, err := x.DB.ListDevices(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, d := range devices {
		if err := x.device(ctx, d.ID); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (x *Indexer) device(ctx context.Context, id string) error {
	folders, err := x.Library.Folders(ctx, id)
	if errors.Is(err, library.ErrNoBackups) {
		return nil
	}
	if err != nil {
		return err
	}
	keep := make([]string, 0, len(folders))
	for _, f := range folders {
		keep = append(keep, f.Path)
		have, err := x.DB.IndexedSnapshot(ctx, id, f.Path)
		if err != nil {
			return err
		}
		if have == f.Latest.ID {
			continue
		}
		start := time.Now()
		var entries []database.IndexEntry
		err = x.Library.Walk(ctx, id, f.Latest.ID, "", func(e library.WalkEntry) error {
			entries = append(entries, database.IndexEntry{
				Path: e.Path, Name: e.Name, Type: e.Type, Size: e.Size, Modified: e.Modified,
			})
			return nil
		})
		if err != nil {
			return err
		}
		if err := x.DB.ReplaceFolderIndex(ctx, id, f.Path, f.Name, f.Latest.ID, entries); err != nil {
			return err
		}
		x.Logger.Info("indexed backup for search", "device", id, "folder", f.Name,
			"entries", len(entries), "took", time.Since(start).Round(time.Millisecond))
	}
	return x.DB.PruneIndex(ctx, id, keep)
}
