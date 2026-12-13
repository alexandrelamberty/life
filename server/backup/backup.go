// Package backup makes, lists and prunes the server's backups (decision
// 0072). A backup is a folder in the backup directory, named by its UTC time:
//
//	<dir>/20261213T030000Z/lifed.db       the database (VACUUM INTO), checked
//	<dir>/20261213T030000Z/lifed.toml     the configuration file, when there is one
//	<dir>/20261213T030000Z/blobs.txt      the attachment files it names, one SHA-256 a line
//	<dir>/20261213T030000Z/manifest.json  what it holds (Info)
//	<dir>/blobs/                          the attachment files, shared by every backup
//
// Attachment files are content-addressed, so a backup copies only the files
// that no earlier backup has. A backup is written as <name>.partial and
// renamed when complete. Its settings (directory, daily time, days kept)
// are kept in server_meta, so the app can change them.
package backup

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	gosync "sync"
	"time"

	"life/core/blobs"
	"life/core/store"
	"life/internal/buildinfo"
	"life/server/config"
)

// Keys of server_meta.
const (
	keyDir      = "backup_dir"
	keyAt       = "backup_at"
	keyKeepDays = "backup_keep_days"
	keyLast     = "backup_last"       // name of the last backup made
	keyLastErr  = "backup_last_error" // why the last attempt failed; "" after a success
	keyLastTry  = "backup_last_try"   // RFC 3339 time of the last scheduled attempt
)

// SettingKeys are the server_meta keys of the backup settings, which a
// restore keeps from the running server (decision 0073).
var SettingKeys = []string{keyDir, keyAt, keyKeepDays, keyLast, keyLastErr, keyLastTry}

// DefaultKeepDays is how many days of backups are kept unless set.
const DefaultKeepDays = 14

const (
	nameLayout = "20060102T150405Z"
	partial    = ".partial"
)

// Settings say where and when the server backs itself up.
type Settings struct {
	Dir      string `json:"dir"`       // absolute path; default <data_dir>/backups
	At       string `json:"at"`        // daily time HH:MM in the server's time zone; "" = no schedule
	KeepDays int    `json:"keep_days"` // backups older than this are removed (the newest is always kept)
	// Read only.
	DefaultDir string `json:"default_dir"`
	Last       string `json:"last,omitempty"`       // name of the last backup made
	LastError  string `json:"last_error,omitempty"` // why the last scheduled backup failed
}

// Info describes one backup (manifest.json).
type Info struct {
	Name        string    `json:"name"` // its folder: 20261213T030000Z
	Created     time.Time `json:"created"`
	Version     string    `json:"version"` // lifed's version
	Epoch       string    `json:"epoch"`
	DBBytes     int64     `json:"db_bytes"`
	Blobs       int       `json:"blobs"`      // attachment files it names
	BlobBytes   int64     `json:"blob_bytes"` // their size
	MissingBlob int       `json:"missing_blobs,omitempty"`
	Config      bool      `json:"config"` // lifed.toml is in it
	Schedule    bool      `json:"scheduled,omitempty"`
}

// Manager backs up one server.
type Manager struct {
	DB    *store.DB
	Blobs *blobs.Store // the live attachment files
	Cfg   *config.Config
	Log   *slog.Logger
	Now   func() time.Time // nil = time.Now

	mu gosync.Mutex // one backup, prune or restore at a time
}

func (m *Manager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func (m *Manager) log() *slog.Logger {
	if m.Log != nil {
		return m.Log
	}
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// DefaultDir is <data_dir>/backups.
func (m *Manager) DefaultDir() string { return filepath.Join(m.Cfg.DataDir, "backups") }

// Settings returns the backup settings.
func (m *Manager) Settings(ctx context.Context) (Settings, error) {
	kv, err := m.DB.MetaPrefix(ctx, "backup_")
	if err != nil {
		return Settings{}, err
	}
	s := Settings{Dir: kv[keyDir], At: kv[keyAt], KeepDays: DefaultKeepDays, DefaultDir: m.DefaultDir(),
		Last: kv[keyLast], LastError: kv[keyLastErr]}
	if s.Dir == "" {
		s.Dir = s.DefaultDir
	}
	if n, err := strconv.Atoi(kv[keyKeepDays]); err == nil {
		s.KeepDays = n
	}
	return s, nil
}

// ErrSettings: a setting is not valid.
var ErrSettings = errors.New("backup settings")

// SetSettings checks and stores the directory, the daily time and the
// days kept. The directory is created when missing.
func (m *Manager) SetSettings(ctx context.Context, s Settings) (Settings, error) {
	s.Dir = strings.TrimSpace(s.Dir)
	if s.Dir == "" {
		s.Dir = m.DefaultDir()
	}
	if !filepath.IsAbs(s.Dir) {
		return Settings{}, fmt.Errorf("%w: the directory must be an absolute path, not %q", ErrSettings, s.Dir)
	}
	s.Dir = filepath.Clean(s.Dir)
	if within(s.Dir, m.Cfg.BlobDir()) || s.Dir == filepath.Clean(m.Cfg.DataDir) {
		return Settings{}, fmt.Errorf("%w: back up next to the data, not into it: %s", ErrSettings, s.Dir)
	}
	s.At = strings.TrimSpace(s.At)
	if s.At != "" {
		if _, err := time.Parse("15:04", s.At); err != nil {
			return Settings{}, fmt.Errorf("%w: the time must be HH:MM, not %q", ErrSettings, s.At)
		}
	}
	if s.KeepDays < 1 || s.KeepDays > 3650 {
		return Settings{}, fmt.Errorf("%w: keep backups 1 to 3650 days, not %d", ErrSettings, s.KeepDays)
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return Settings{}, fmt.Errorf("%w: %v", ErrSettings, err)
	}
	dir := s.Dir
	if dir == m.DefaultDir() {
		dir = "" // follow data_dir
	}
	if err := m.DB.SetMeta(ctx, map[string]string{keyDir: dir, keyAt: s.At, keyKeepDays: strconv.Itoa(s.KeepDays)}); err != nil {
		return Settings{}, err
	}
	return m.Settings(ctx)
}

// within reports whether path is dir or inside it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Run makes a backup now, then removes the backups older than the days kept.
func (m *Manager) Run(ctx context.Context) (*Info, error) {
	return m.run(ctx, false)
}

func (m *Manager) run(ctx context.Context, scheduled bool) (*Info, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, err := m.Settings(ctx)
	if err != nil {
		return nil, err
	}
	info, err := m.make(ctx, s.Dir, scheduled)
	if err != nil {
		return nil, err
	}
	if err := m.DB.SetMeta(ctx, map[string]string{keyLast: info.Name, keyLastErr: ""}); err != nil {
		return nil, err
	}
	if _, err := m.prune(s); err != nil {
		m.log().Error("prune backups", "err", err)
	}
	return info, nil
}

func (m *Manager) make(ctx context.Context, dir string, scheduled bool) (*Info, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	now := m.now().UTC()
	name := now.Format(nameLayout)
	final := filepath.Join(dir, name)
	if _, err := os.Stat(final); err == nil {
		return nil, fmt.Errorf("backup %s already exists; try again in a second", name)
	}
	work := final + partial
	os.RemoveAll(work)
	if err := os.Mkdir(work, 0o700); err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(work)
		}
	}()

	dbPath := filepath.Join(work, "lifed.db")
	if err := m.DB.BackupTo(ctx, dbPath); err != nil {
		return nil, err
	}
	info := &Info{Name: name, Created: now, Version: buildinfo.Version, Schedule: scheduled}
	refs, err := checkCopy(ctx, dbPath, info)
	if err != nil {
		return nil, err
	}
	if err := m.copyBlobs(refs, filepath.Join(dir, "blobs"), work, info); err != nil {
		return nil, err
	}
	if m.Cfg.File != "" {
		if err := copyFile(m.Cfg.File, filepath.Join(work, "lifed.toml")); err != nil {
			return nil, fmt.Errorf("copy %s: %w", m.Cfg.File, err)
		}
		info.Config = true
	}
	if err := writeJSON(filepath.Join(work, "manifest.json"), info); err != nil {
		return nil, err
	}
	if err := os.Rename(work, final); err != nil {
		return nil, err
	}
	ok = true
	m.log().Info("backup made", "name", name, "dir", dir, "db_bytes", info.DBBytes, "blobs", info.Blobs,
		"missing_blobs", info.MissingBlob)
	return info, nil
}

// checkCopy opens the copy, checks it like `lifed check` and returns the
// attachment files it names.
func checkCopy(ctx context.Context, path string, info *Info) ([]string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	info.DBBytes = fi.Size()
	db, err := store.Open(ctx, path, store.RoleServer)
	if err != nil {
		return nil, fmt.Errorf("the copy does not open: %w", err)
	}
	defer db.Close()
	rs, err := db.Check(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		if !r.OK {
			return nil, fmt.Errorf("the copy fails the %s check (%s); run lifed check", r.Name, r.Detail)
		}
	}
	if info.Epoch, err = db.Epoch(ctx); err != nil {
		return nil, err
	}
	in, err := db.BlobRefs(ctx)
	if err != nil {
		return nil, err
	}
	refs := make([]string, 0, len(in))
	for sum := range in {
		refs = append(refs, sum)
	}
	sort.Strings(refs)
	// Opening the copy may have written a WAL beside it: fold it back.
	_, err = db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return refs, err
}

// copyBlobs copies the attachment files the backup names into the shared
// blob folder, unless an earlier backup has them, and writes blobs.txt. A
// file the server does not have (an upload still on its way) is counted,
// not an error.
func (m *Manager) copyBlobs(refs []string, blobDir, work string, info *Info) error {
	dst := blobs.New(blobDir, 0)
	var list strings.Builder
	for _, sum := range refs {
		has, err := dst.Has(sum)
		if err != nil {
			return err
		}
		if !has {
			f, err := m.Blobs.Open(sum)
			if errors.Is(err, blobs.ErrNotFound) {
				info.MissingBlob++
				continue
			}
			if err != nil {
				return err
			}
			_, _, err = dst.Put(f, sum)
			f.Close()
			if err != nil {
				return fmt.Errorf("copy attachment file %s: %w", sum, err)
			}
		}
		if fi, err := os.Stat(dst.Path(sum)); err == nil {
			info.BlobBytes += fi.Size()
		}
		info.Blobs++
		list.WriteString(sum + "\n")
	}
	return os.WriteFile(filepath.Join(work, "blobs.txt"), []byte(list.String()), 0o600)
}

// List returns the backups, newest first.
func (m *Manager) List(ctx context.Context) ([]Info, error) {
	s, err := m.Settings(ctx)
	if err != nil {
		return nil, err
	}
	return list(s.Dir)
}

func list(dir string) ([]Info, error) {
	ents, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Info{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Info{}
	for _, e := range ents {
		if !e.IsDir() || !validName(e.Name()) {
			continue
		}
		var info Info
		b, err := os.ReadFile(filepath.Join(dir, e.Name(), "manifest.json"))
		if err != nil || json.Unmarshal(b, &info) != nil || info.Name != e.Name() {
			continue // not a backup, or not a complete one
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}

func validName(name string) bool {
	_, err := time.Parse(nameLayout, name)
	return err == nil
}

// Find returns the folder of the backup name, or an error.
func (m *Manager) Find(ctx context.Context, name string) (string, *Info, error) {
	if !validName(name) {
		return "", nil, fmt.Errorf("no backup %q: %w", name, os.ErrNotExist)
	}
	s, err := m.Settings(ctx)
	if err != nil {
		return "", nil, err
	}
	all, err := list(s.Dir)
	if err != nil {
		return "", nil, err
	}
	for i := range all {
		if all[i].Name == name {
			return filepath.Join(s.Dir, name), &all[i], nil
		}
	}
	return "", nil, fmt.Errorf("no backup %q: %w", name, os.ErrNotExist)
}

// BlobDir is the shared attachment folder of the backups.
func (m *Manager) BlobDir(ctx context.Context) (string, error) {
	s, err := m.Settings(ctx)
	if err != nil {
		return "", err
	}
	return filepath.Join(s.Dir, "blobs"), nil
}

// Prune removes the backups older than the days kept (never the newest),
// left-over partial ones, and the attachment files no remaining backup
// names. It returns how many backups it removed.
func (m *Manager) Prune(ctx context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, err := m.Settings(ctx)
	if err != nil {
		return 0, err
	}
	return m.prune(s)
}

func (m *Manager) prune(s Settings) (int, error) {
	all, err := list(s.Dir)
	if err != nil {
		return 0, err
	}
	cut := m.now().UTC().AddDate(0, 0, -s.KeepDays)
	removed := 0
	keep := map[string]bool{}
	for i, b := range all {
		if i > 0 && b.Created.Before(cut) {
			if err := os.RemoveAll(filepath.Join(s.Dir, b.Name)); err != nil {
				return removed, err
			}
			removed++
			continue
		}
		if err := readList(filepath.Join(s.Dir, b.Name, "blobs.txt"), keep); err != nil {
			return removed, err
		}
	}
	// Partial backups older than an hour were interrupted.
	ents, _ := os.ReadDir(s.Dir)
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), partial) {
			if fi, err := e.Info(); err == nil && m.now().Sub(fi.ModTime()) > time.Hour {
				os.RemoveAll(filepath.Join(s.Dir, e.Name()))
			}
		}
	}
	bs := blobs.New(filepath.Join(s.Dir, "blobs"), 0)
	if _, err := bs.RemoveUnused(keep, 0, m.now()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return removed, err
	}
	if removed > 0 {
		m.log().Info("old backups removed", "removed", removed, "keep_days", s.KeepDays)
	}
	return removed, nil
}

// readList adds the sums of a blobs.txt to set.
func readList(path string, set map[string]bool) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if s := strings.TrimSpace(sc.Text()); s != "" {
			set[s] = true
		}
	}
	return sc.Err()
}

// Due reports whether a scheduled backup should run at now: a time is set,
// it has passed today, and today's backup has not been tried yet.
func Due(at string, lastTry, now time.Time) bool {
	if at == "" {
		return false
	}
	t, err := time.Parse("15:04", at)
	if err != nil {
		return false
	}
	due := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	return !now.Before(due) && lastTry.Before(due)
}

// Loop runs the scheduled backups until ctx ends; it looks once a minute.
func (m *Manager) Loop(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		m.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick runs the scheduled backup when it is due.
func (m *Manager) Tick(ctx context.Context) {
	kv, err := m.DB.MetaPrefix(ctx, "backup_")
	if err != nil {
		m.log().Error("backup schedule", "err", err)
		return
	}
	last, _ := time.Parse(time.RFC3339, kv[keyLastTry])
	now := m.now()
	if !Due(kv[keyAt], last, now) {
		return
	}
	if err := m.DB.SetMeta(ctx, map[string]string{keyLastTry: now.Format(time.RFC3339)}); err != nil {
		m.log().Error("backup schedule", "err", err)
		return
	}
	if _, err := m.run(ctx, true); err != nil {
		m.log().Error("scheduled backup failed", "err", err)
		m.DB.SetMeta(ctx, map[string]string{keyLastErr: err.Error()})
	}
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o600)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
