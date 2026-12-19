package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"life/core/shares"
)

// This device's network shares (decision 0075): kept in the settings
// table as share.<name> (the share as JSON, without its password), so the
// CLI and the app share them; they do not sync. Passwords are in Secrets.

const settingSharePrefix = "share."

// ErrNoShare: no share by that name.
var ErrNoShare = errors.New("no such share")

// Shares returns this device's shares, by name.
func (c *Client) Shares(ctx context.Context) ([]shares.Share, error) {
	kv, err := c.DB.SettingsPrefix(ctx, settingSharePrefix)
	if err != nil {
		return nil, err
	}
	out := []shares.Share{}
	for k, v := range kv {
		var s shares.Share
		if json.Unmarshal([]byte(v), &s) != nil {
			continue
		}
		s.Name = strings.TrimPrefix(k, settingSharePrefix)
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Share returns the share name.
func (c *Client) Share(ctx context.Context, name string) (shares.Share, error) {
	v, err := c.DB.Setting(ctx, settingSharePrefix+name)
	if err != nil {
		return shares.Share{}, err
	}
	if v == "" {
		return shares.Share{}, fmt.Errorf("%w: %q", ErrNoShare, name)
	}
	var s shares.Share
	if err := json.Unmarshal([]byte(v), &s); err != nil {
		return shares.Share{}, fmt.Errorf("share %s: %w", name, err)
	}
	s.Name = name
	return s, nil
}

// SaveShare connects to s with password and, when that works, keeps it:
// a new share, or a changed one when replace. An empty password keeps the
// one already kept. An SFTP server not trusted yet gives a
// *shares.HostKeyError: once the user trusts its key, set s.HostKey to
// HostKeyError.Key and save again. It returns the share's entries, to
// show that it works.
func (c *Client) SaveShare(ctx context.Context, s shares.Share, password string, replace bool) ([]shares.Entry, error) {
	if err := s.Check(); err != nil {
		return nil, err
	}
	old, err := c.Share(ctx, s.Name)
	switch {
	case err == nil && !replace:
		return nil, fmt.Errorf("%w: share %q exists", shares.ErrInvalid, s.Name)
	case err != nil && !errors.Is(err, ErrNoShare):
		return nil, err
	}
	if old.Name != "" {
		s.Hidden = old.Hidden // set apart, by SetShareHidden
	}
	if password == "" && s.NeedsPassword() && old.Name != "" {
		password, _ = c.Secrets.Get(s.Name)
	}
	f, err := shares.Open(ctx, s, password)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	ents, err := f.List(ctx, "")
	if err != nil {
		return nil, err
	}
	if s.NeedsPassword() && password != "" {
		if err := c.Secrets.Set(s.Name, password); err != nil {
			return nil, err
		}
	} else if !s.NeedsPassword() {
		c.Secrets.Delete(s.Name)
	}
	keep := s
	keep.Name = ""
	b, _ := json.Marshal(keep)
	if err := c.DB.SetSettings(ctx, map[string]string{settingSharePrefix + s.Name: string(b)}); err != nil {
		return nil, err
	}
	return ents, nil
}

// RemoveShare forgets a share and its password. The share the backups are
// copied to cannot be removed.
func (c *Client) RemoveShare(ctx context.Context, name string) error {
	if _, err := c.Share(ctx, name); err != nil {
		return err
	}
	if v, err := c.DB.Setting(ctx, SettingBackupShare); err != nil || v == name {
		if err != nil {
			return err
		}
		return fmt.Errorf("the backups are copied to share %s: choose another or none first (life backups schedule --no-share)", name)
	}
	if err := c.Secrets.Delete(name); err != nil {
		return err
	}
	if err := c.forgetShareFiles(ctx, name); err != nil {
		return err
	}
	return c.DB.SetSettings(ctx, map[string]string{settingSharePrefix + name: ""})
}

// SetShareHidden keeps the share name out of the app's Files (hidden) or
// shows it there again, without connecting to it.
func (c *Client) SetShareHidden(ctx context.Context, name string, hidden bool) error {
	s, err := c.Share(ctx, name)
	if err != nil {
		return err
	}
	s.Hidden = hidden
	s.Name = ""
	b, _ := json.Marshal(s)
	return c.DB.SetSettings(ctx, map[string]string{settingSharePrefix + name: string(b)})
}

// OpenShare connects to the share name.
func (c *Client) OpenShare(ctx context.Context, name string) (shares.FS, error) {
	s, err := c.Share(ctx, name)
	if err != nil {
		return nil, err
	}
	pw := ""
	if s.NeedsPassword() {
		if pw, err = c.Secrets.Get(name); err != nil {
			if errors.Is(err, shares.ErrPassword) {
				return nil, fmt.Errorf("share %s: no password on this device: save the share again with its password", name)
			}
			return nil, err
		}
	}
	f, err := shares.Open(ctx, s, pw)
	if err != nil {
		return nil, fmt.Errorf("share %s: %w", name, err)
	}
	return f, nil
}
