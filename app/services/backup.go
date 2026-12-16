package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"life/core/client"
)

// BackupService is Settings → Backup (decision 0074): this device's own
// backups, made on a daily schedule while the app runs (and by the Android
// background job), or on demand; and the restore of one of them on a
// device that is not paired.
type BackupService struct{ a *App }

// BackupState is the page: the settings, the backups (newest first),
// whether this device may restore (not paired) and whether it is used
// without a server.
type BackupState struct {
	Settings   client.BackupSettings `json:"settings"`
	Backups    []client.BackupInfo   `json:"backups"`
	CanRestore bool                  `json:"can_restore"`
	LocalOnly  bool                  `json:"local_only"`
	// Shares: the shares a backup can be copied to (decision 0075).
	Shares []string `json:"shares"`
}

// ShareBackups is the copy on the share the backups go to.
type ShareBackups struct {
	Share   string              `json:"share"`
	Backups []client.BackupInfo `json:"backups"`
}

// backupEvery is how often the app looks whether the daily backup is due.
const backupEvery = time.Minute

// State returns the settings and the backups.
func (s *BackupService) State() (*BackupState, error) {
	ctx := context.Background()
	c := s.a.c
	set, err := c.BackupSettings(ctx)
	if err != nil {
		return nil, err
	}
	list, err := c.Backups(ctx)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []client.BackupInfo{}
	}
	out := &BackupState{Settings: set, Backups: list}
	if out.LocalOnly, err = c.LocalOnly(ctx); err != nil {
		return nil, err
	}
	paired, err := s.a.paired(ctx)
	if err != nil {
		return nil, err
	}
	out.CanRestore = !paired
	shs, err := c.Shares(ctx)
	if err != nil {
		return nil, err
	}
	out.Shares = []string{}
	for _, sh := range shs {
		out.Shares = append(out.Shares, sh.Name)
	}
	return out, nil
}

// ShareBackups lists the backups on the share they are copied to; asked
// apart from State, as the share may be slow to answer.
func (s *BackupService) ShareBackups() (*ShareBackups, error) {
	ctx := context.Background()
	set, err := s.a.c.BackupSettings(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.a.c.ShareBackups(ctx)
	if err != nil {
		return nil, err
	}
	return &ShareBackups{Share: set.Share, Backups: list}, nil
}

// SetSettings changes the folder ("" = backups/ next to the database), the
// daily time (HH:MM; "" = none) and the days kept.
func (s *BackupService) SetSettings(set client.BackupSettings) (*client.BackupSettings, error) {
	out, err := s.a.c.SetBackupSettings(context.Background(), set)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// BackupNow makes a backup at once.
func (s *BackupService) BackupNow() (*client.BackupInfo, error) {
	info, err := s.a.c.Backup(context.Background(), s.a.opts.Now().In(s.a.loc()))
	if err != nil {
		s.a.log.Error("backup", "error", err)
		return info, err
	}
	s.a.log.Info("backup", "name", info.Name, "files", info.Blobs)
	return info, nil
}

// Restore replaces this device's data with one of its backups (a name, or
// <share>:<name> for one on the share), after the user typed the backup's
// name (confirm). The replaced database is kept next to it
// (RestoreResult.Kept). A paired device refuses.
func (s *BackupService) Restore(name, confirm string) (*client.RestoreResult, error) {
	if _, bare, ok := strings.Cut(name, ":"); confirm != name && (!ok || confirm != bare) {
		return nil, errors.New("type the backup's name to restore it")
	}
	res, err := s.a.c.Restore(context.Background(), name, false, s.a.opts.Now())
	if res != nil {
		s.a.log.Warn("restore", "name", res.Name, "files", res.Files, "kept", res.Kept)
		s.a.emit.Emit(EventDataChanged, nil)
	}
	if err != nil {
		s.a.log.Error("restore", "name", name, "error", err)
	}
	return res, err
}

// BackupIfDue makes the scheduled backup when it is due; nil when none
// was. The app's loop calls it, and so does the Android background job.
func (a *App) BackupIfDue(ctx context.Context) (*client.BackupInfo, error) {
	info, err := a.c.BackupIfDue(ctx, a.opts.Now().In(a.loc()))
	switch {
	case err != nil:
		a.log.Error("backup", "why", "scheduled", "error", err)
		a.Notify.backupFailed(err)
	case info != nil:
		a.log.Info("backup", "why", "scheduled", "name", info.Name, "files", info.Blobs)
	}
	return info, err
}

// run looks every minute whether the daily backup is due.
func (s *BackupService) run(ctx context.Context) {
	t := time.NewTicker(backupEvery)
	defer t.Stop()
	for {
		s.a.BackupIfDue(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// paired reports whether this device is paired with a server.
func (a *App) paired(ctx context.Context) (bool, error) {
	st, err := a.c.Status(ctx)
	if err != nil {
		return false, err
	}
	return st.Server != "", nil
}
