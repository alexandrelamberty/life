package client

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"life/core/backups"
	"life/core/shares"
	"life/core/store"
	lsync "life/core/sync"
	"life/core/syncapi"
)

// This device's own backups (decision 0074): the backup folder of package
// backups with life.db and config.toml, for a device used without a server
// ("This device only") or as a copy of its own. The settings are kept in
// the database's settings table, so the CLI and the app share them.

// Keys of the settings table.
const (
	SettingBackupDir      = "backup.dir"
	SettingBackupAt       = "backup.at"
	SettingBackupKeepDays = "backup.keep_days"
	SettingBackupLast     = "backup.last"       // name of the last backup made
	SettingBackupLastErr  = "backup.last_error" // why the last scheduled backup failed
	SettingBackupLastTry  = "backup.last_try"   // RFC 3339 time of the last scheduled attempt
	// The network share each backup is copied to, and the folder in it
	// (decision 0075).
	SettingBackupShare     = "backup.share"
	SettingBackupSharePath = "backup.share_path"
	// SettingLocalOnly is "1" when the device is used without a server on
	// purpose: the app says "This device only" instead of "Not paired".
	SettingLocalOnly = "sync.local_only"
)

// LocalOnly reports whether this device is used without a server on
// purpose ("This device only").
func (c *Client) LocalOnly(ctx context.Context) (bool, error) {
	v, err := c.DB.Setting(ctx, SettingLocalOnly)
	return v == "1", err
}

// SetLocalOnly marks this device as used without a server, or not. A
// paired device refuses: unpair it first. Pairing clears the mark.
func (c *Client) SetLocalOnly(ctx context.Context, on bool) error {
	v := ""
	if on {
		if u, err := c.DB.SyncState(ctx, store.StateServerURL); err != nil || u != "" {
			if err != nil {
				return err
			}
			return errors.New("this device is paired with a server: unpair it first")
		}
		v = "1"
	}
	return c.DB.SetSettings(ctx, map[string]string{SettingLocalOnly: v})
}

// BackupSettings say where and when this device backs itself up.
type BackupSettings = syncapi.BackupSettings

// BackupInfo describes one backup.
type BackupInfo = syncapi.BackupInfo

// ErrPairedRestore: a paired device does not restore its own backups.
var ErrPairedRestore = errors.New("this device is paired with a server, which holds its data: " +
	"restore the server's backup instead (life server backups, Settings → Server), or unpair this device first")

// DefaultBackupDir is backups/ next to the database.
func (c *Client) DefaultBackupDir() string {
	return filepath.Join(filepath.Dir(c.Cfg.DBPath), "backups")
}

// BackupSettings returns this device's backup settings.
func (c *Client) BackupSettings(ctx context.Context) (BackupSettings, error) {
	kv, err := c.DB.SettingsPrefix(ctx, "backup.")
	if err != nil {
		return BackupSettings{}, err
	}
	s := BackupSettings{Dir: kv[SettingBackupDir], At: kv[SettingBackupAt], KeepDays: backups.DefaultKeepDays,
		DefaultDir: c.DefaultBackupDir(), Last: kv[SettingBackupLast], LastError: kv[SettingBackupLastErr],
		Share: kv[SettingBackupShare], SharePath: kv[SettingBackupSharePath]}
	if s.Dir == "" {
		s.Dir = s.DefaultDir
	}
	if n, err := strconv.Atoi(kv[SettingBackupKeepDays]); err == nil {
		s.KeepDays = n
	}
	return s, nil
}

// SetBackupSettings checks and stores the folder (absolute, not inside
// blobs/), the daily time (HH:MM; "" = none), the days kept, and the share
// each backup is copied to with the folder in it ("" = none). Errors wrap
// backups.ErrSettings.
func (c *Client) SetBackupSettings(ctx context.Context, s BackupSettings) (BackupSettings, error) {
	if s.Dir == "" {
		s.Dir = c.DefaultBackupDir()
	}
	dir, at, err := backups.CheckSettings(s.Dir, s.At, s.KeepDays, c.Blobs.Dir())
	if err != nil {
		return BackupSettings{}, err
	}
	sharePath := ""
	if s.Share != "" {
		if _, err := c.Share(ctx, s.Share); err != nil {
			return BackupSettings{}, fmt.Errorf("%w: %v", backups.ErrSettings, err)
		}
		if sharePath, err = shares.Clean(s.SharePath); err != nil {
			return BackupSettings{}, fmt.Errorf("%w: %v", backups.ErrSettings, err)
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return BackupSettings{}, fmt.Errorf("%w: %v", backups.ErrSettings, err)
	}
	keep := dir
	if dir == c.DefaultBackupDir() {
		keep = "" // follow the database
	}
	if err := c.DB.SetSettings(ctx, map[string]string{SettingBackupDir: keep, SettingBackupAt: at,
		SettingBackupKeepDays: strconv.Itoa(s.KeepDays), SettingBackupShare: s.Share, SettingBackupSharePath: sharePath}); err != nil {
		return BackupSettings{}, err
	}
	return c.BackupSettings(ctx)
}

// Backups lists this device's backups, newest first.
func (c *Client) Backups(ctx context.Context) ([]BackupInfo, error) {
	s, err := c.BackupSettings(ctx)
	if err != nil {
		return nil, err
	}
	return backups.List(s.Dir)
}

// backupLock keeps two processes on one database (the CLI and the app)
// from backing up at once.
func (c *Client) backupLock() (*lsync.Lock, error) {
	l, err := lsync.TryLock(c.Cfg.DBPath + ".backup.lock")
	if errors.Is(err, lsync.ErrLocked) {
		return nil, errors.New("another process is backing up or restoring this database")
	}
	return l, err
}

// Backup makes a backup now, then removes those older than the days kept.
func (c *Client) Backup(ctx context.Context, now time.Time) (*BackupInfo, error) {
	l, err := c.backupLock()
	if err != nil {
		return nil, err
	}
	defer l.Unlock()
	return c.backup(ctx, now, false)
}

func (c *Client) backup(ctx context.Context, now time.Time, scheduled bool) (*BackupInfo, error) {
	s, err := c.BackupSettings(ctx)
	if err != nil {
		return nil, err
	}
	info, err := backups.Make(ctx, backups.Options{DB: c.DB, Blobs: c.Blobs, Dir: s.Dir, Layout: backups.ClientLayout,
		ConfigFile: c.Cfg.File, Device: c.Flow.Device, Now: now, Scheduled: scheduled})
	if err != nil {
		return nil, err
	}
	if err := c.DB.SetSettings(ctx, map[string]string{SettingBackupLast: info.Name, SettingBackupLastErr: ""}); err != nil {
		return nil, err
	}
	if _, err := backups.Prune(s.Dir, s.KeepDays, now); err != nil {
		return info, fmt.Errorf("backed up as %s, but removing old backups failed: %w", info.Name, err)
	}
	if s.Share != "" {
		if err := c.copyToShare(ctx, s, info.Name, now); err != nil {
			return info, fmt.Errorf("backed up as %s, but the copy to share %s failed: %w", info.Name, s.Share, err)
		}
	}
	return info, nil
}

// copyToShare copies the backup name, and any earlier one the share
// lacks, to the share, then removes the share's old ones.
func (c *Client) copyToShare(ctx context.Context, s BackupSettings, name string, now time.Time) error {
	f, err := c.OpenShare(ctx, s.Share)
	if err != nil {
		return err
	}
	defer f.Close()
	r := backups.Remote{FS: f, Root: s.SharePath}
	if err := f.Mkdir(ctx, s.SharePath); err != nil {
		return err
	}
	all, err := backups.List(s.Dir)
	if err != nil {
		return err
	}
	for i := len(all) - 1; i >= 0; i-- { // oldest first: one that failed before goes now
		if _, err := backups.Push(ctx, r, s.Dir, all[i].Name); err != nil {
			return err
		}
	}
	_, err = backups.PruneRemote(ctx, r, s.KeepDays, now)
	return err
}

// ShareBackups lists the backups on the share they are copied to, newest
// first; none when there is no share.
func (c *Client) ShareBackups(ctx context.Context) ([]BackupInfo, error) {
	s, err := c.BackupSettings(ctx)
	if err != nil || s.Share == "" {
		return []BackupInfo{}, err
	}
	f, err := c.OpenShare(ctx, s.Share)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return backups.ListRemote(ctx, backups.Remote{FS: f, Root: s.SharePath})
}

// shareRef is a backup on the share, written <share>:<name>.
func (c *Client) shareRef(ctx context.Context, ref string) (share, name string, ok bool) {
	share, name, ok = strings.Cut(ref, ":")
	if !ok || !shares.ValidName(share) || !backups.ValidName(name) {
		return "", "", false
	}
	if _, err := c.Share(ctx, share); err != nil {
		return "", "", false
	}
	return share, name, true
}

// pullFromShare copies a backup from the share the backups are copied to
// into the backup folder.
func (c *Client) pullFromShare(ctx context.Context, s BackupSettings, share, name string) error {
	if share != s.Share {
		return fmt.Errorf("the backups are copied to share %q, not %q", s.Share, share)
	}
	f, err := c.OpenShare(ctx, share)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = backups.Pull(ctx, backups.Remote{FS: f, Root: s.SharePath}, name, s.Dir)
	return err
}

// BackupIfDue makes the scheduled backup when its daily time has passed
// and today's was not tried yet; nil when none was due. A failure is kept
// as the last error (BackupSettings.LastError) and returned.
func (c *Client) BackupIfDue(ctx context.Context, now time.Time) (*BackupInfo, error) {
	kv, err := c.DB.SettingsPrefix(ctx, "backup.")
	if err != nil {
		return nil, err
	}
	last, _ := time.Parse(time.RFC3339, kv[SettingBackupLastTry])
	if !backups.Due(kv[SettingBackupAt], last, now) {
		return nil, nil
	}
	l, err := c.backupLock()
	if err != nil {
		return nil, nil // the other process makes it
	}
	defer l.Unlock()
	// Read again under the lock: the other process may have just made it.
	if v, _ := c.DB.Setting(ctx, SettingBackupLastTry); v != kv[SettingBackupLastTry] {
		return nil, nil
	}
	if err := c.DB.SetSettings(ctx, map[string]string{SettingBackupLastTry: now.Format(time.RFC3339)}); err != nil {
		return nil, err
	}
	info, err := c.backup(ctx, now, true)
	if err != nil {
		c.DB.SetSettings(ctx, map[string]string{SettingBackupLastErr: err.Error()})
	}
	return info, err
}

// RestoreResult says what a restore did.
type RestoreResult struct {
	Name  string `json:"name"`  // the backup's name, "" for a database file
	Files int    `json:"files"` // attachment files copied back
	Kept  string `json:"kept"`  // where the replaced database was kept
}

// Restore replaces this device's data with a backup: the name of one of
// its backups, a backup folder, or a life.db file. The backup is copied
// next to the database, migrated and checked (force keeps one that fails),
// the current database is kept as life.db.before-restore-<time>, and the
// backup's content replaces the database's in place, so a running app sees
// it as after any change. This device's pairing, backup settings and
// "This device only" stay as they are. A paired device refuses
// (ErrPairedRestore). Attachment files the backup has and this device
// lacks are copied back.
func (c *Client) Restore(ctx context.Context, ref string, force bool, now time.Time) (*RestoreResult, error) {
	if u, err := c.DB.SyncState(ctx, store.StateServerURL); err != nil || u != "" {
		if err != nil {
			return nil, err
		}
		return nil, ErrPairedRestore
	}
	s, err := c.BackupSettings(ctx)
	if err != nil {
		return nil, err
	}
	l, err := c.backupLock()
	if err != nil {
		return nil, err
	}
	defer l.Unlock()
	if share, name, ok := c.shareRef(ctx, ref); ok {
		if err := c.pullFromShare(ctx, s, share, name); err != nil {
			return nil, err
		}
		ref = name
	}
	src, err := backups.Lookup(s.Dir, ref, backups.ClientLayout)
	if err != nil {
		return nil, err
	}
	sl, err := lsync.TryLock(c.LockPath()) // no sync meanwhile
	if err != nil {
		return nil, err
	}
	defer sl.Unlock()

	staged := c.Cfg.DBPath + ".restoring"
	if err := backups.Stage(ctx, src, staged, store.RoleClient, force); err != nil {
		return nil, err
	}
	defer backups.RemoveDB(staged)
	if err := c.keepDeviceState(ctx, staged); err != nil {
		return nil, err
	}
	kept := c.Cfg.DBPath + ".before-restore-" + now.UTC().Format("20060102T150405Z")
	if err := c.DB.BackupTo(ctx, kept); err != nil {
		return nil, fmt.Errorf("keep the current database: %w", err)
	}
	if err := c.DB.RestoreFrom(ctx, staged); err != nil {
		return nil, err
	}
	files, err := backups.RestoreBlobs(src, c.Blobs)
	res := &RestoreResult{Name: src.Name, Files: files, Kept: kept}
	if err != nil {
		return res, fmt.Errorf("restored, but not every attachment file: %w", err)
	}
	return res, nil
}

// keepDeviceState writes this device's pairing identity and its backup,
// sync and share settings into the staged backup, so they survive the
// restore (a share's password is in this device's keyring). The
// backup's epoch and cursor stay: pairing again with the server the backup
// knew goes on from where it was.
func (c *Client) keepDeviceState(ctx context.Context, staged string) error {
	db, err := store.Open(ctx, staged, store.RoleClient)
	if err != nil {
		return err
	}
	defer db.Close()
	state := map[string]string{}
	for _, k := range []string{store.StateServerURL, store.StateDeviceID, store.StateDeviceName} {
		if state[k], err = c.DB.SyncState(ctx, k); err != nil {
			return err
		}
	}
	keep := map[string]string{}
	for _, prefix := range []string{"backup.", "sync.", settingSharePrefix} {
		cur, err := c.DB.SettingsPrefix(ctx, prefix)
		if err != nil {
			return err
		}
		old, err := db.SettingsPrefix(ctx, prefix)
		if err != nil {
			return err
		}
		for k := range old {
			keep[k] = "" // the backup's own, unless this device has it
		}
		for k, v := range cur {
			keep[k] = v
		}
	}
	err = db.Update(ctx, func(tx *store.Tx) error {
		for k, v := range state {
			if v == "" && k == store.StateDeviceName {
				continue // keep the backup's name rather than none
			}
			if err := tx.SetSyncState(k, v); err != nil {
				return err
			}
		}
		for k, v := range keep {
			if err := tx.SetSetting(k, v); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		_, err = db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	}
	return err
}
