package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"life/core/config"
	"life/core/model"
	"life/core/store"
	lsync "life/core/sync"
	"life/core/syncapi"
)

// Session is what a sync needs: the paired server, the device and its token.
type Session struct {
	URL, DeviceID, DeviceName string
	Transport                 *lsync.HTTP
}

// Auth is where a client finds its token and how it reaches the server.
type Auth struct {
	Tokens lsync.Tokens // nil = the OS keyring
	Token  string       // used instead of Tokens when set ($LIFE_TOKEN)
	HTTP   *http.Client // nil = a client with a 5-minute timeout
}

func (a Auth) tokens() lsync.Tokens {
	if a.Tokens != nil {
		return a.Tokens
	}
	return lsync.Keyring{}
}

func (a Auth) client() *http.Client {
	if a.HTTP != nil {
		return a.HTTP
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

// ErrNotLoggedIn: the device is not paired with a server.
var ErrNotLoggedIn = errors.New("not logged in")

// Session returns the paired server, or ErrNotLoggedIn.
func (c *Client) Session(ctx context.Context, a Auth) (*Session, error) {
	u, err := c.DB.SyncState(ctx, store.StateServerURL)
	if err != nil {
		return nil, err
	}
	if u == "" {
		return nil, ErrNotLoggedIn
	}
	s := &Session{URL: u}
	s.DeviceID, _ = c.DB.SyncState(ctx, store.StateDeviceID)
	s.DeviceName, _ = c.DB.SyncState(ctx, store.StateDeviceName)
	token := strings.TrimSpace(a.Token)
	if token == "" {
		if token, err = a.tokens().Get(u); err != nil {
			return nil, err
		}
	}
	s.Transport = &lsync.HTTP{BaseURL: u, Token: token, Client: a.client()}
	return s, nil
}

// LockPath is next to the database, so every process using the database
// (the CLI and the desktop app) shares the sync lock (section 12).
func (c *Client) LockPath() string { return c.Cfg.DBPath + ".lock" }

// Sync runs one sync cycle under the sync lock. It returns lsync.ErrLocked
// at once when another process is syncing this database.
func (c *Client) Sync(ctx context.Context, s *Session, full bool) (*lsync.Report, error) {
	l, err := lsync.TryLock(c.LockPath())
	if err != nil {
		return nil, err
	}
	defer l.Unlock()
	return c.Engine(s).Sync(ctx, full)
}

// Engine is the sync engine of a session.
func (c *Client) Engine(s *Session) *lsync.Engine {
	return &lsync.Engine{DB: c.DB, T: s.Transport, DeviceID: s.DeviceID, DeviceName: s.DeviceName,
		Blobs: c.Blobs, OpenDir: c.OpenDir(), DownloadAll: c.Config().Config.Sync.Attachments == config.AttachmentsAll}
}

// Fetch makes sure an attachment's bytes are on this device, downloading
// them when missing. It needs no sync lock: files are content-addressed and
// written atomically. lsync.ErrNoBlob: the server does not have them yet.
func (c *Client) Fetch(ctx context.Context, s *Session, sum string) error {
	return c.Engine(s).Fetch(ctx, sum)
}

// ServerURL checks a server URL typed by the user and normalises it.
func ServerURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", &model.ValidationError{Field: "server-url", Msg: fmt.Sprintf("%q: want an https:// URL (TLS is always on)", raw)}
	}
	return u.String(), nil
}

// PairedElsewhereError: the device is paired with another server; log out first.
type PairedElsewhereError struct{ URL string }

func (e *PairedElsewhereError) Error() string { return "this device is paired with " + e.URL }

// CheckLogin returns an error when the device is paired with a server other
// than serverURL (already normalised).
func (c *Client) CheckLogin(ctx context.Context, serverURL string) error {
	if cur, _ := c.DB.SyncState(ctx, store.StateServerURL); cur != "" && cur != serverURL {
		return &PairedElsewhereError{URL: cur}
	}
	return nil
}

// Login is a pairing request.
type Login struct {
	ServerURL string // normalised, see ServerURL
	Code      string // from `lifed pair`
	Name      string // device name; "" = the host name
	// KeepToken: store the token with Auth.Tokens. When false the caller
	// keeps the returned token itself (life login --print-token).
	KeepToken bool
}

// TokenStoreError: the device was paired but its token could not be stored.
type TokenStoreError struct {
	Err      error
	DeviceID string
}

func (e *TokenStoreError) Error() string { return e.Err.Error() }
func (e *TokenStoreError) Unwrap() error { return e.Err }

// PairError: the server refused the pairing or could not be reached.
type PairError struct {
	URL string
	Err error
}

func (e *PairError) Error() string { return fmt.Sprintf("pairing with %s: %v", e.URL, e.Err) }
func (e *PairError) Unwrap() error { return e.Err }

// Login pairs this device with a server (section 8): it trades the pairing
// code for a device token, stores the token, and records the server. A new
// server, or one restored from a backup, starts with a snapshot.
func (c *Client) Login(ctx context.Context, l Login, a Auth) (*syncapi.PairResponse, error) {
	if err := c.CheckLogin(ctx, l.ServerURL); err != nil {
		return nil, err
	}
	if l.Name == "" {
		l.Name, _ = os.Hostname()
		if l.Name == "" {
			l.Name = "life"
		}
	}
	tr := &lsync.HTTP{BaseURL: l.ServerURL, Client: a.client()}
	resp, err := tr.Pair(ctx, l.Code, l.Name)
	if err != nil {
		return nil, &PairError{URL: l.ServerURL, Err: err}
	}
	if l.KeepToken {
		if err := a.tokens().Set(l.ServerURL, resp.Token); err != nil {
			return nil, &TokenStoreError{Err: err, DeviceID: resp.DeviceID}
		}
	}
	err = c.DB.Update(ctx, func(tx *store.Tx) error {
		if epoch, _ := tx.SyncState(store.StateEpoch); epoch != resp.Epoch {
			tx.SetSyncState(store.StateEpoch, "")
			tx.SetSyncState(store.StateCursor, "")
		}
		for k, v := range map[string]string{store.StateServerURL: l.ServerURL, store.StateDeviceID: resp.DeviceID,
			store.StateDeviceName: l.Name} {
			if err := tx.SetSyncState(k, v); err != nil {
				return err
			}
		}
		return tx.SetSetting(SettingLocalOnly, "") // paired: no longer this device only
	})
	if err != nil {
		return nil, err
	}
	c.Flow.Device, c.Flow.DeviceID = l.Name, resp.DeviceID
	return resp, nil
}

// Logout forgets the server and deletes the token. Local data and the
// outbox stay. It returns the server it was paired with ("" = none) and the
// number of changes still waiting.
func (c *Client) Logout(ctx context.Context, a Auth) (server string, pending int, err error) {
	u, err := c.DB.SyncState(ctx, store.StateServerURL)
	if err != nil || u == "" {
		return "", 0, err
	}
	if err := a.tokens().Delete(u); err != nil {
		return "", 0, err
	}
	for _, k := range []string{store.StateServerURL, store.StateDeviceID} {
		if err := c.DB.SetSyncState(ctx, k, ""); err != nil {
			return "", 0, err
		}
	}
	n, _ := c.DB.OutboxStats(ctx)
	return u, n.Pending, nil
}
