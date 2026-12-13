package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"life/core/backups"
	"life/core/blobs"
	"life/core/store"
	"life/server/config"
)

// Restoring a backup (decisions 0027, 0073) is done in steps, so that
// `lifed restore` (server stopped) and a restore from the app (server
// running, which pauses requests only for the swap) share them:
//
//	Prepare  copy the backup next to the live database, migrate and check it
//	SwapIn   with the live database closed: keep it as lifed.db.before-restore-<time>, move the copy in
//	Finish   on the restored database: keep the running server's devices and backup settings, new epoch, put back attachment files

// Source is what a restore reads.
type Source = backups.Source

// Source finds what to restore from ref: the name of a backup in the backup
// directory, a backup folder, or a database file (from `lifed backup` or
// Litestream; its attachment files are not restored).
func (m *Manager) Source(ctx context.Context, ref string) (Source, error) {
	s, err := m.Settings(ctx)
	if err != nil {
		return Source{}, err
	}
	return backups.Lookup(s.Dir, ref, backups.ServerLayout)
}

// SourceFile is Source for a folder or a database file, without a live
// database to look a backup name up in.
func (m *Manager) SourceFile(ref string) (Source, error) {
	return backups.SourceAt(ref, backups.ServerLayout)
}

// Staged is the path Prepare copies the backup to.
func Staged(cfg *config.Config) string { return cfg.DBPath() + ".restoring" }

// Prepare copies the backup's database next to the live one, migrates it
// (an older backup) and checks it; force keeps a copy that fails a check.
// It returns the staged path. Nothing live changes.
func Prepare(ctx context.Context, cfg *config.Config, src Source, force bool) (string, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return "", err
	}
	staged := Staged(cfg)
	if err := backups.Stage(ctx, src, staged, store.RoleServer, force); err != nil {
		return "", err
	}
	return staged, nil
}

// SwapIn moves the staged database in place of the live one, which must be
// closed. The live one is kept as lifed.db.before-restore-<time> (returned;
// "" when there was none).
func SwapIn(cfg *config.Config, staged string, now time.Time) (string, error) {
	dbPath := cfg.DBPath()
	keep := ""
	if _, err := os.Stat(dbPath); err == nil {
		keep = dbPath + ".before-restore-" + now.UTC().Format("20060102T150405Z")
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if err := os.Rename(dbPath+suffix, keep+suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
				return "", err
			}
		}
	}
	if err := os.Rename(staged, dbPath); err != nil {
		// Put the live database back.
		if keep != "" {
			Undo(cfg, keep)
		}
		return "", err
	}
	return keep, nil
}

// Undo puts the database SwapIn kept back in place.
func Undo(cfg *config.Config, keep string) error {
	dbPath := cfg.DBPath()
	RemoveDB(dbPath)
	var first error
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Rename(keep+suffix, dbPath+suffix); err != nil && !errors.Is(err, os.ErrNotExist) && first == nil {
			first = err
		}
	}
	return first
}

// Finish completes a restore on the restored database: it keeps the
// running server's devices (from old, the database SwapIn kept; "" = none)
// and backup settings, gives the server a new epoch, and copies back the
// attachment files the backup names that the server lacks. It returns the
// new epoch and how many files it copied.
func Finish(ctx context.Context, db *store.DB, settings map[string]string, old string, src Source, live *blobs.Store) (string, int, error) {
	if old != "" {
		if err := db.CopyDevicesFrom(ctx, old); err != nil {
			return "", 0, fmt.Errorf("keep the devices: %w", err)
		}
	}
	kv := map[string]string{}
	for _, k := range SettingKeys {
		kv[k] = settings[k] // "" removes a key the running server did not have
	}
	if err := db.SetMeta(ctx, kv); err != nil {
		return "", 0, err
	}
	epoch, err := db.NewEpoch(ctx)
	if err != nil {
		return "", 0, err
	}
	n, err := backups.RestoreBlobs(src, live)
	return epoch, n, err
}

// KeptSettings returns the running server's backup settings, for Finish.
func KeptSettings(ctx context.Context, db *store.DB) (map[string]string, error) {
	if db == nil {
		return map[string]string{}, nil
	}
	return db.MetaPrefix(ctx, "backup_")
}

// RemoveDB removes a database file with its -wal and -shm.
func RemoveDB(path string) { backups.RemoveDB(path) }
