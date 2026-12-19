package services

import (
	"context"
	"errors"

	"life/core/shares"
)

// ShareService is Settings → Network shares (decision 0075): this device's
// SMB, WebDAV, SFTP and local folder shares.
type ShareService struct{ a *App }

// ShareView is a share as the page shows it.
type ShareView struct {
	shares.Share
	Kind          string `json:"kind"`
	NeedsPassword bool   `json:"needs_password"`
	// HostKeyFingerprint: the trusted SFTP host key's fingerprint.
	HostKeyFingerprint string `json:"host_key_fingerprint,omitempty"`
	// Backups: the backups are copied to this share.
	Backups bool `json:"backups"`
}

// HostKey is an SFTP server's key to trust: save the share again with
// Share.HostKey = Key once the user has compared Fingerprint.
type HostKey struct {
	Key         string `json:"key"`
	Fingerprint string `json:"fingerprint"`
	Changed     bool   `json:"changed"`
}

// SaveResult is what saving a share did: Entries in its folder, or a host
// key to trust first (nothing saved).
type SaveResult struct {
	Saved   bool     `json:"saved"`
	Entries int      `json:"entries"`
	HostKey *HostKey `json:"host_key,omitempty"`
}

// List returns the shares.
func (s *ShareService) List() ([]ShareView, error) {
	ctx := context.Background()
	ls, err := s.a.c.Shares(ctx)
	if err != nil {
		return nil, err
	}
	set, err := s.a.c.BackupSettings(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ShareView, 0, len(ls))
	for _, sh := range ls {
		v := ShareView{Share: sh, Kind: string(sh.Kind()), NeedsPassword: sh.NeedsPassword(), Backups: sh.Name == set.Share}
		if sh.HostKey != "" {
			v.HostKeyFingerprint = shares.Fingerprint(sh.HostKey)
		}
		out = append(out, v)
	}
	return out, nil
}

// Save adds a share (replace = change one; an empty password keeps the
// kept one) once it answers. An SFTP server not trusted yet comes back as
// HostKey, with nothing saved.
func (s *ShareService) Save(sh shares.Share, password string, replace bool) (*SaveResult, error) {
	ctx := context.Background()
	if replace && sh.HostKey == "" {
		if old, err := s.a.c.Share(ctx, sh.Name); err == nil && old.URL == sh.URL {
			sh.HostKey = old.HostKey
		}
	}
	ents, err := s.a.c.SaveShare(ctx, sh, password, replace)
	if err == nil {
		s.a.Files.forget(sh.Name) // Files connects again, with the new address or password
	}
	var ke *shares.HostKeyError
	if errors.As(err, &ke) {
		return &SaveResult{HostKey: &HostKey{Key: ke.Key, Fingerprint: ke.Fingerprint, Changed: ke.Changed}}, nil
	}
	if err != nil {
		return nil, err
	}
	s.a.log.Info("share saved", "name", sh.Name, "kind", sh.Kind())
	return &SaveResult{Saved: true, Entries: len(ents)}, nil
}

// Test connects to a share and returns the entries in its folder.
func (s *ShareService) Test(name string) (int, error) {
	ctx := context.Background()
	f, err := s.a.c.OpenShare(ctx, name)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	ents, err := f.List(ctx, "")
	return len(ents), err
}

// SetHidden keeps a share out of Files (hidden) or shows it there again;
// the backups and the CLI still use it.
func (s *ShareService) SetHidden(name string, hidden bool) error {
	if err := s.a.c.SetShareHidden(context.Background(), name, hidden); err != nil {
		return err
	}
	s.a.log.Info("share hidden in Files", "name", name, "hidden", hidden)
	return nil
}

// Remove forgets a share and its password.
func (s *ShareService) Remove(name string) error {
	err := s.a.c.RemoveShare(context.Background(), name)
	if err == nil {
		s.a.Files.forget(name)
	}
	return err
}
