package backup

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"life/core/blobs"
	"life/core/store"
	"life/core/syncapi"
)

// A restore while lifed runs (decision 0073): the admin API starts it, it
// goes on in the background, and the server answers 503 only while the
// database is swapped.

// ErrBusy: a restore is already running.
var ErrBusy = errors.New("a restore is already running")

// Swap pauses the server around a restore.
type Swap interface {
	// Pause waits for the running requests to end, answers the next ones
	// with 503, and returns the live database, still open.
	Pause() *store.DB
	// Resume serves db; nil keeps answering 503 (the database could not be
	// opened again).
	Resume(db *store.DB)
}

// Backups returns the settings, the backups and the last restore.
func (m *Manager) Backups(ctx context.Context) (syncapi.Backups, error) {
	s, err := m.Settings(ctx)
	if err != nil {
		return syncapi.Backups{}, err
	}
	all, err := list(s.Dir)
	if err != nil {
		return syncapi.Backups{}, err
	}
	return syncapi.Backups{Settings: s, Backups: all, Restore: m.RestoreStatus()}, nil
}

// RestoreStatus returns how the last restore went; nil when there was none
// since the server started.
func (m *Manager) RestoreStatus() *syncapi.RestoreStatus {
	m.stMu.Lock()
	defer m.stMu.Unlock()
	if m.restore == nil {
		return nil
	}
	st := *m.restore
	return &st
}

// StartRestore restores the backup name while the server runs and returns
// at once; RestoreStatus tells how it went. A name that is not a backup is
// an error wrapping os.ErrNotExist; ErrBusy when a restore is running.
func (m *Manager) StartRestore(ctx context.Context, name string, sw Swap) error {
	if _, _, err := m.Find(ctx, name); err != nil {
		return err
	}
	m.stMu.Lock()
	defer m.stMu.Unlock()
	if m.restore != nil && m.restore.State == syncapi.RestoreRunning {
		return ErrBusy
	}
	m.restore = &syncapi.RestoreStatus{Name: name, State: syncapi.RestoreRunning, Started: m.now().UTC()}
	m.running.Add(1)
	go func() {
		defer m.running.Done()
		epoch, files, err := m.restoreLive(context.Background(), name, sw)
		m.stMu.Lock()
		defer m.stMu.Unlock()
		done := m.now().UTC()
		st := m.restore
		st.Finished, st.Epoch, st.Files = &done, epoch, files
		switch {
		case epoch == "":
			st.State, st.Error = syncapi.RestoreFailed, err.Error()
			m.log().Error("restore failed", "backup", name, "err", err)
		case err != nil:
			st.State, st.Error = syncapi.RestoreDone, err.Error()
			m.log().Warn("restored, but not every attachment file", "backup", name, "epoch", epoch, "err", err)
		default:
			st.State = syncapi.RestoreDone
			m.log().Info("restored", "backup", name, "epoch", epoch, "files", files)
		}
	}()
	return nil
}

// Wait waits for the restore StartRestore started, if any.
func (m *Manager) Wait() { m.running.Wait() }

// restoreLive restores the backup name. An empty epoch means nothing
// changed; with an epoch, err tells which attachment files are missing.
func (m *Manager) restoreLive(ctx context.Context, name string, sw Swap) (string, int, error) {
	// Copy and check the backup while the server serves on. Lock order:
	// the server's (Pause) before m.mu, as a request making a backup takes
	// them, so m.mu is let go in between.
	m.mu.Lock()
	src, err := m.Source(ctx, name)
	var staged string
	if err == nil {
		staged, err = Prepare(ctx, m.Cfg, src, false)
	}
	m.mu.Unlock()
	if err != nil {
		return "", 0, err
	}

	cur := sw.Pause()
	m.mu.Lock()
	defer m.mu.Unlock()
	var db *store.DB
	defer func() { m.SetDB(db); sw.Resume(db) }()
	reopen := func() {
		var err error
		if db, err = store.Open(ctx, m.Cfg.DBPath(), store.RoleServer); err != nil {
			m.log().Error("open the database again after a failed restore", "err", err)
			db = nil
		}
	}
	kept, err := KeptSettings(ctx, cur)
	if err != nil {
		RemoveDB(staged)
		db = cur
		return "", 0, err
	}
	if err := cur.Close(); err != nil {
		m.log().Warn("close the database for a restore", "err", err)
	}
	keep, err := SwapIn(m.Cfg, staged, m.now())
	if err != nil {
		RemoveDB(staged)
		reopen()
		return "", 0, err
	}
	undo := func(err error) (string, int, error) {
		if uerr := Undo(m.Cfg, keep); uerr != nil {
			m.log().Error("put the database back after a failed restore", "kept", keep, "err", uerr)
		}
		reopen()
		return "", 0, err
	}
	if db, err = store.Open(ctx, m.Cfg.DBPath(), store.RoleServer); err != nil {
		db = nil
		return undo(err)
	}
	epoch, files, err := Finish(ctx, db, kept, keep, src, m.Blobs)
	if epoch == "" {
		db.Close()
		db = nil
		return undo(err)
	}
	if err != nil {
		err = fmt.Errorf("attachment files: %w", err)
	}
	return epoch, files, err
}

// WriteTar writes the backup name as a tar: <name>/ with its files, and
// blobs/ with the attachment files it names, laid out as in the backup
// directory, so that the unpacked folder <name> can be restored with
// `lifed restore`.
func (m *Manager) WriteTar(ctx context.Context, name string, w io.Writer) error {
	dir, _, err := m.Find(ctx, name)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(w)
	for _, f := range []string{"manifest.json", "lifed.db", "lifed.toml", "blobs.txt"} {
		if err := addFile(tw, filepath.Join(dir, f), name+"/"+f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	want := map[string]bool{}
	if err := readList(filepath.Join(dir, "blobs.txt"), want); err != nil {
		return err
	}
	sums := make([]string, 0, len(want))
	for sum := range want {
		sums = append(sums, sum)
	}
	sort.Strings(sums)
	bdir := filepath.Join(filepath.Dir(dir), "blobs")
	bs := blobs.New(bdir, 0)
	for _, sum := range sums {
		p := bs.Path(sum)
		rel, err := filepath.Rel(bdir, p)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		if err := addFile(tw, p, "blobs/"+filepath.ToSlash(rel)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return tw.Close()
}

func addFile(tw *tar.Writer, path, name string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: fi.Size(), ModTime: fi.ModTime(),
		Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	_, err = io.CopyN(tw, f, fi.Size())
	return err
}
