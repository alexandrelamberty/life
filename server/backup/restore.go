package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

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
type Source struct {
	Name    string // the backup's name, "" for a database file
	DB      string // its lifed.db
	BlobDir string // the attachment files ("" = none: a database file only)
	List    string // its blobs.txt ("" = none)
}

// Source finds what to restore from ref: the name of a backup in the backup
// directory, a backup folder, or a database file (from `lifed backup` or
// Litestream; its attachment files are not restored).
func (m *Manager) Source(ctx context.Context, ref string) (Source, error) {
	if validName(ref) && !strings.ContainsAny(ref, `/\`) {
		dir, info, err := m.Find(ctx, ref)
		if err == nil {
			return folderSource(dir, info.Name), nil
		}
	}
	if _, err := os.Stat(ref); err != nil {
		return Source{}, fmt.Errorf("%s: not a backup name, folder or database file", ref)
	}
	return m.SourceFile(ref)
}

// SourceFile is Source for a folder or a database file, without a live
// database to look a backup name up in.
func (m *Manager) SourceFile(ref string) (Source, error) {
	fi, err := os.Stat(ref)
	if err != nil {
		return Source{}, fmt.Errorf("%s: not a backup folder or database file", ref)
	}
	if fi.IsDir() {
		if _, err := os.Stat(filepath.Join(ref, "lifed.db")); err != nil {
			return Source{}, fmt.Errorf("%s: no lifed.db in this folder", ref)
		}
		abs, _ := filepath.Abs(ref)
		return folderSource(abs, filepath.Base(abs)), nil
	}
	return Source{DB: ref}, nil
}

func folderSource(dir, name string) Source {
	return Source{Name: name, DB: filepath.Join(dir, "lifed.db"), BlobDir: filepath.Join(filepath.Dir(dir), "blobs"),
		List: filepath.Join(dir, "blobs.txt")}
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
	RemoveDB(staged)
	if err := copyFileOver(src.DB, staged); err != nil {
		return "", err
	}
	db, err := store.Open(ctx, staged, store.RoleServer)
	if err != nil {
		RemoveDB(staged)
		return "", fmt.Errorf("%s: %w", src.DB, err)
	}
	rs, err := db.Check(ctx)
	if err == nil {
		for _, r := range rs {
			if !r.OK && !force {
				err = fmt.Errorf("the backup fails the %s check (%s); nothing was changed", r.Name, r.Detail)
				break
			}
		}
	}
	if err == nil {
		// Checkpoint, so the staged database is one file again.
		_, err = db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	}
	db.Close()
	if err != nil {
		RemoveDB(staged)
		return "", err
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		os.Remove(staged + suffix)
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
	n, err := restoreBlobs(src, live)
	return epoch, n, err
}

func restoreBlobs(src Source, live *blobs.Store) (int, error) {
	if src.BlobDir == "" || live == nil {
		return 0, nil
	}
	want := map[string]bool{}
	if err := readList(src.List, want); err != nil {
		return 0, err
	}
	from := blobs.New(src.BlobDir, 0)
	n := 0
	for sum := range want {
		if has, err := live.Has(sum); err != nil || has {
			if err != nil {
				return n, err
			}
			continue
		}
		f, err := from.Open(sum)
		if errors.Is(err, blobs.ErrNotFound) {
			continue // the backup lacked it too; a client uploads it again
		}
		if err != nil {
			return n, err
		}
		_, _, err = live.Put(f, sum)
		f.Close()
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// KeptSettings returns the running server's backup settings, for Finish.
func KeptSettings(ctx context.Context, db *store.DB) (map[string]string, error) {
	if db == nil {
		return map[string]string{}, nil
	}
	return db.MetaPrefix(ctx, "backup_")
}

// RemoveDB removes a database file with its -wal and -shm.
func RemoveDB(path string) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		os.Remove(path + suffix)
	}
}

func copyFileOver(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
