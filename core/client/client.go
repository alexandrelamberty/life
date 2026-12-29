// Package client opens what a Life Suite client works with: the
// configuration, the local database and the services over it, and the sync
// session with lifed. The CLI and the desktop app (and later the Android
// app) open it the same way, so they share one database on one machine
// (section 12, decision 0029).
package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"life/core/attachfiles"
	"life/core/blobs"
	"life/core/collections"
	"life/core/config"
	"life/core/dav"
	"life/core/doc"
	"life/core/editflow"
	"life/core/items"
	"life/core/model"
	"life/core/shares"
	"life/core/store"
)

// Options are the process-specific parts of a client.
type Options struct {
	Now     func() model.Timestamp // nil = model.Now
	Program string                 // names this process in edit buffers it has open; "" = "life"
	// For the external editor (editflow.Flow); nil = the process's own.
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Warn           func(string) // warnings for the user; nil = ignored
	// Zone is the device's time zone (IANA name) when the platform cannot
	// tell Go: Go on Android keeps time.Local at UTC (decision 0034).
	// timezone in config.toml wins over it. "" = TZ and /etc/localtime.
	Zone string
}

// Client is an opened configuration and database.
type Client struct {
	// Cfg is the configuration the client was opened with: its paths and
	// database stay. Config is the current one (Reconfigure).
	Cfg   *config.Loaded
	DB    *store.DB
	Blobs *blobs.Store // attachment files, in blobs/ next to the database
	Items *items.Service
	Dav   *dav.Service
	// Collections manages notebooks, calendars and address books and the
	// default ones (decision 0033).
	Collections *collections.Service
	Flow        *editflow.Flow
	// Local is the zone dates are shown and typed in; SetZone changes it.
	Local *dav.Local
	// Secrets keeps the network shares' passwords (decision 0075): the OS
	// keyring unless the platform sets another store.
	Secrets shares.Secrets
	cur     atomic.Pointer[config.Loaded]

	mu sync.Mutex // guards the zone fields
	// zoneFixed: timezone in config.toml names the zone; SetZone keeps it.
	zoneFixed bool
	// deviceZone: the device's zone, the last one SetZone was given; the
	// zone again when config.toml stops naming one.
	deviceZone string
}

// Open opens the database named by cfg, creating or migrating it, and the
// services over it.
func Open(ctx context.Context, cfg *config.Loaded, o Options) (*Client, error) {
	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0o700); err != nil {
		return nil, err
	}
	db, err := store.Open(ctx, cfg.DBPath, store.RoleClient)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", cfg.DBPath, err)
	}
	c := &Client{Cfg: cfg, DB: db, Blobs: blobs.New(BlobDir(cfg.DBPath), 0), Secrets: shares.Keyring{}}
	c.Collections = &collections.Service{DB: db, Now: o.Now, Config: fileDefaults(cfg)}
	c.Items = items.New(db, cfg.Config.Defaults.Notebook)
	c.Items.Collections = c.Collections
	c.Items.Now = o.Now
	c.Items.Blobs = c.Blobs
	c.Items.OpenDir = c.OpenDir()
	c.cur.Store(cfg)
	c.deviceZone = o.Zone
	c.Local, c.zoneFixed = openZone(cfg.Config.Timezone, o.Zone)
	c.Dav = &dav.Service{DB: db, Local: c.Local, Collections: c.Collections,
		Now: func() time.Time {
			if o.Now != nil {
				return o.Now().Time
			}
			return time.Now()
		}}
	c.Flow = &editflow.Flow{
		Items: c.Items, Dav: c.Dav, Local: c.Local, Buffers: editflow.Buffers{Dir: cfg.Paths.Edits()}, Editor: cfg.Editor,
		Stdin: o.Stdin, Stdout: o.Stdout, Stderr: o.Stderr, Warn: o.Warn, Program: o.Program,
	}
	c.Flow.Device, _ = db.SyncState(ctx, store.StateDeviceName)
	c.Flow.DeviceID, _ = db.SyncState(ctx, store.StateDeviceID)
	if c.Flow.Device == "" {
		c.Flow.Device, _ = os.Hostname()
	}
	return c, nil
}

// BlobDir is where the attachment files of the database at dbPath live:
// next to it (section 13), so --db and $LIFE_DB keep them apart too.
func BlobDir(dbPath string) string { return filepath.Join(filepath.Dir(dbPath), "blobs") }

// OpenDir is where attachments are copied to be opened in other programs.
func (c *Client) OpenDir() string {
	return filepath.Join(c.Cfg.Paths.StateDir, attachfiles.OpenDirName)
}

// NewItem returns a new item of type t filled from the user's template
// (templates/<type>.md, section 10) when there is one, and the notebook the
// template names ("" = the default).
func (c *Client) NewItem(t model.ItemType) (*model.Item, string, error) {
	it, err := c.Items.NewItem(t)
	if err != nil {
		return nil, "", err
	}
	path := filepath.Join(c.Cfg.Paths.Templates(), string(t)+".md")
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return it, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	slug, err := doc.ApplyTemplate(it, b)
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", path, err)
	}
	return it, slug, nil
}

// Close closes the database.
func (c *Client) Close() error { return c.DB.Close() }

// openZone picks the local zone: timezone in config.toml (fixed), else the
// device's zone, else what the system says (TZ, /etc/localtime).
func openZone(configured, device string) (*dav.Local, bool) {
	if name := dav.LocalZone(configured); name != "" && name == configured {
		return dav.NewLocal(name), true
	}
	l := &dav.Local{}
	if device != "" && l.Set(device) == nil {
		return l, false
	}
	return dav.NewLocal(dav.LocalZone("")), false
}

// Location is the zone dates are shown and typed in.
func (c *Client) Location() *time.Location { return c.Local.Location() }

// SetZone changes the zone to the device's new one (a phone that travels).
// It does nothing when config.toml names the zone, and reports whether the
// zone changed. An unknown name is an error.
func (c *Client) SetZone(name string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := time.LoadLocation(name); name != "" && err == nil {
		c.deviceZone = name
	}
	if c.zoneFixed || name == "" || name == c.Local.Name() {
		return false, nil
	}
	if err := c.Local.Set(name); err != nil {
		return false, err
	}
	return true, nil
}

func fileDefaults(cfg *config.Loaded) map[collections.Purpose]string {
	fd := cfg.FileDefaults
	return map[collections.Purpose]string{
		collections.Notebook: fd.Notebook, collections.Event: fd.Calendar, collections.Task: fd.TaskList,
		collections.Journal: fd.Journal, collections.Contact: fd.Addressbook}
}

// Config is the current configuration.
func (c *Client) Config() *config.Loaded { return c.cur.Load() }

// Reconfigure applies a configuration read again while the client runs
// (the desktop app's settings, decision 0040): the [defaults] the file
// sets, the editor, sync.attachments and the zone. Paths and the database
// stay those of Cfg. It reports whether the zone changed.
func (c *Client) Reconfigure(cfg *config.Loaded) bool {
	c.cur.Store(cfg)
	c.Collections.SetConfig(fileDefaults(cfg))
	c.Flow.SetEditor(cfg.Editor)

	c.mu.Lock()
	defer c.mu.Unlock()
	before := c.Local.Name()
	if tz := cfg.Config.Timezone; tz != "" && dav.LocalZone(tz) == tz {
		c.zoneFixed = c.Local.Set(tz) == nil
	} else {
		c.zoneFixed = false
		if c.deviceZone == "" || c.Local.Set(c.deviceZone) != nil {
			c.Local.Set(dav.LocalZone(""))
		}
	}
	return c.Local.Name() != before
}

// OutboxSeq is the newest outbox row: when it grows, something was written
// that the next sync sends.
func (c *Client) OutboxSeq(ctx context.Context) (int64, error) {
	var n int64
	err := c.DB.QueryRowContext(ctx, `SELECT coalesce(max(seq), 0) FROM outbox`).Scan(&n)
	return n, err
}
