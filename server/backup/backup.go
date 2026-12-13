// Package backup makes, lists and prunes the server's backups (decision
// 0072), in the backup folder of package backups: lifed.db, lifed.toml,
// blobs.txt and manifest.json, with the attachment files shared in blobs/.
// Its settings (directory, daily time, days kept) are kept in server_meta,
// so the app can change them.
package backup

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	gosync "sync"
	"time"

	"life/core/backups"
	"life/core/blobs"
	"life/core/store"
	"life/core/syncapi"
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
const DefaultKeepDays = backups.DefaultKeepDays

// Settings say where and when the server backs itself up; Info describes
// one backup (its manifest.json). They are the admin API's types.
type (
	Settings = syncapi.BackupSettings
	Info     = syncapi.BackupInfo
)

// Manager backs up one server.
type Manager struct {
	DB    *store.DB    // the live database; replaced by SetDB after a restore
	Blobs *blobs.Store // the live attachment files
	Cfg   *config.Config
	Log   *slog.Logger
	Now   func() time.Time // nil = time.Now

	mu   gosync.Mutex   // one backup, prune or restore at a time
	dbMu gosync.RWMutex // DB

	stMu    gosync.Mutex // restore
	restore *syncapi.RestoreStatus
	running gosync.WaitGroup // the restore started by StartRestore
}

func (m *Manager) db() *store.DB {
	m.dbMu.RLock()
	defer m.dbMu.RUnlock()
	return m.DB
}

// SetDB points the manager at the database that replaced the live one.
func (m *Manager) SetDB(db *store.DB) {
	m.dbMu.Lock()
	m.DB = db
	m.dbMu.Unlock()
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
	kv, err := m.db().MetaPrefix(ctx, "backup_")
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
var ErrSettings = backups.ErrSettings

// SetSettings checks and stores the directory, the daily time and the
// days kept. The directory is created when missing.
func (m *Manager) SetSettings(ctx context.Context, s Settings) (Settings, error) {
	if s.Dir == "" {
		s.Dir = m.DefaultDir()
	}
	dir, at, err := backups.CheckSettings(s.Dir, s.At, s.KeepDays, m.Cfg.BlobDir())
	if err != nil {
		return Settings{}, err
	}
	if dir == filepath.Clean(m.Cfg.DataDir) {
		return Settings{}, fmt.Errorf("%w: back up next to the data, not into it: %s", ErrSettings, dir)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Settings{}, fmt.Errorf("%w: %v", ErrSettings, err)
	}
	keep := dir
	if dir == m.DefaultDir() {
		keep = "" // follow data_dir
	}
	if err := m.db().SetMeta(ctx, map[string]string{keyDir: keep, keyAt: at, keyKeepDays: strconv.Itoa(s.KeepDays)}); err != nil {
		return Settings{}, err
	}
	return m.Settings(ctx)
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
	if err := m.db().SetMeta(ctx, map[string]string{keyLast: info.Name, keyLastErr: ""}); err != nil {
		return nil, err
	}
	if _, err := m.prune(s); err != nil {
		m.log().Error("prune backups", "err", err)
	}
	return info, nil
}

func (m *Manager) make(ctx context.Context, dir string, scheduled bool) (*Info, error) {
	info, err := backups.Make(ctx, backups.Options{DB: m.db(), Blobs: m.Blobs, Dir: dir, Layout: backups.ServerLayout,
		ConfigFile: m.Cfg.File, Now: m.now(), Scheduled: scheduled})
	if err != nil {
		return nil, err
	}
	m.log().Info("backup made", "name", info.Name, "dir", dir, "db_bytes", info.DBBytes, "blobs", info.Blobs,
		"missing_blobs", info.MissingBlob)
	return info, nil
}

// List returns the backups, newest first.
func (m *Manager) List(ctx context.Context) ([]Info, error) {
	s, err := m.Settings(ctx)
	if err != nil {
		return nil, err
	}
	return backups.List(s.Dir)
}

// Find returns the folder of the backup name, or an error wrapping
// os.ErrNotExist.
func (m *Manager) Find(ctx context.Context, name string) (string, *Info, error) {
	s, err := m.Settings(ctx)
	if err != nil {
		return "", nil, err
	}
	return backups.Find(s.Dir, name)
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
	removed, err := backups.Prune(s.Dir, s.KeepDays, m.now())
	if removed > 0 {
		m.log().Info("old backups removed", "removed", removed, "keep_days", s.KeepDays)
	}
	return removed, err
}

// Due reports whether a scheduled backup should run at now (backups.Due).
func Due(at string, lastTry, now time.Time) bool { return backups.Due(at, lastTry, now) }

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
	kv, err := m.db().MetaPrefix(ctx, "backup_")
	if err != nil {
		m.log().Error("backup schedule", "err", err)
		return
	}
	last, _ := time.Parse(time.RFC3339, kv[keyLastTry])
	now := m.now()
	if !Due(kv[keyAt], last, now) {
		return
	}
	if err := m.db().SetMeta(ctx, map[string]string{keyLastTry: now.Format(time.RFC3339)}); err != nil {
		m.log().Error("backup schedule", "err", err)
		return
	}
	if _, err := m.run(ctx, true); err != nil {
		m.log().Error("scheduled backup failed", "err", err)
		m.db().SetMeta(ctx, map[string]string{keyLastErr: err.Error()})
	}
}
