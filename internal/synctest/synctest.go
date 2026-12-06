// Package synctest runs the real server and client sync engines together in
// one process, for scenario and simulation tests (section 16). Requests go
// through an in-memory HTTP transport that can lose them on the way to the
// server or lose the answer on the way back.
package synctest

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	gosync "sync"
	"testing"

	"life/core/ical"
	"life/core/items"
	"life/core/model"
	"life/core/store"
	lsync "life/core/sync"
	"life/server/api"
	"life/server/auth"
)

// Server is a lifed database and API.
type Server struct {
	DB  *store.DB
	API *api.Server
	dir string
}

// NewServer creates a server in a temp directory.
func NewServer(t testing.TB) *Server {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(context.Background(), filepath.Join(dir, "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &Server{DB: db, API: api.New(db, api.Options{Version: "test"}), dir: dir}
}

// Faults injects network failures. Rates are probabilities in [0, 1].
type Faults struct {
	mu           gosync.Mutex
	rng          *rand.Rand
	DropRequest  float64 // the request never reaches the server
	DropResponse float64 // the server handles it, the answer is lost
	Offline      bool    // every request fails
}

// NewFaults returns a fault injector with its own seeded generator.
func NewFaults(seed uint64) *Faults { return &Faults{rng: rand.New(rand.NewPCG(seed, 1))} }

func (f *Faults) roll(p float64) bool {
	if f == nil || p <= 0 {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.rng.Float64() < p
}

// ErrNetwork is the error of an injected failure.
var ErrNetwork = errors.New("synctest: network failure")

type roundTripper struct {
	h      http.Handler
	faults *Faults
}

func (rt *roundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	f := rt.faults
	if f != nil && (f.Offline || f.roll(f.DropRequest)) {
		return nil, ErrNetwork
	}
	req.RemoteAddr = "192.0.2.1:1234"
	rec := httptest.NewRecorder()
	rt.h.ServeHTTP(rec, req)
	if f != nil && f.roll(f.DropResponse) {
		return nil, ErrNetwork
	}
	return rec.Result(), nil
}

// Client is one device: its database, item service and sync engine.
type Client struct {
	Name   string
	DB     *store.DB
	Items  *items.Service
	Engine *lsync.Engine
	Faults *Faults
}

// NewClient pairs a new device with the server.
func (s *Server) NewClient(t testing.TB, name string, faults *Faults) *Client {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	token, hash := auth.NewToken()
	var dev *store.Device
	if err := s.DB.ServerUpdate(ctx, func(tx *store.Tx) error {
		dev, err = tx.CreateDevice(name, hash, "app")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	tr := &lsync.HTTP{BaseURL: "http://lifed.test", Token: token,
		Client: &http.Client{Transport: &roundTripper{h: s.API, faults: faults}}}
	return &Client{
		Name:   name,
		DB:     db,
		Items:  items.New(db, "inbox"),
		Engine: &lsync.Engine{DB: db, T: tr, DeviceID: dev.ID, DeviceName: name, PageSize: 50},
		Faults: faults,
	}
}

// Sync runs one sync cycle.
func (c *Client) Sync(t testing.TB) *lsync.Report {
	t.Helper()
	r, err := c.Engine.Sync(context.Background(), false)
	if err != nil {
		t.Fatalf("%s: sync: %v", c.Name, err)
	}
	return r
}

// NewItem creates and saves an item in the default notebook.
func (c *Client) NewItem(t testing.TB, typ model.ItemType, title, body string) *model.Item {
	t.Helper()
	it, err := c.Items.NewItem(typ)
	if err != nil {
		t.Fatal(err)
	}
	it.Title, it.Body = title, body
	if err := c.Items.Save(context.Background(), it, ""); err != nil {
		t.Fatal(err)
	}
	return it
}

// Edit loads a live item, changes it and saves it.
func (c *Client) Edit(t testing.TB, id string, fn func(*model.Item)) {
	t.Helper()
	it, err := c.DB.Item(context.Background(), id)
	if err != nil {
		t.Fatalf("%s: edit %s: %v", c.Name, id, err)
	}
	fn(it)
	if err := c.Items.Save(context.Background(), it, ""); err != nil {
		t.Fatalf("%s: save %s: %v", c.Name, id, err)
	}
}

// State is a comparable view of a database: every object by ID, without
// fields that legitimately differ between devices.
type State struct {
	Collections map[string]model.Collection
	Items       map[string]model.Item
	Dav         map[string]model.DavObject // live ones
}

// Snapshot reads the live and deleted objects of a database. Tombstones are
// compared by existence only, since a device may never have seen the live
// version.
func Snapshot(t testing.TB, db *store.DB) State {
	t.Helper()
	ctx := context.Background()
	st := State{Collections: map[string]model.Collection{}, Items: map[string]model.Item{}, Dav: map[string]model.DavObject{}}
	cs, err := db.Collections(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		st.Collections[c.ID] = *c
		objs, err := db.DavObjects(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range objs {
			st.Dav[o.ID] = *o
		}
	}
	its, err := db.Items(ctx, store.ItemFilter{Archived: store.ArchivedInclude})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range its {
		st.Items[it.ID] = *it
	}
	return st
}

// Calendar returns the client's live calendar with that slug, creating it
// (for events and tasks) when missing.
func (c *Client) Calendar(t testing.TB, slug string) *model.Collection {
	t.Helper()
	ctx := context.Background()
	cal, err := c.DB.CollectionBySlug(ctx, model.KindCalendar, slug)
	if err == nil {
		return cal
	}
	now := model.Now()
	cal = &model.Collection{ID: model.NewID(), Kind: model.KindCalendar, Slug: slug, DisplayName: slug,
		Components: []model.Component{model.CompEvent, model.CompTodo}, Created: now, Updated: now}
	if err := c.DB.Update(ctx, func(tx *store.Tx) error { return tx.PutCollection(cal) }); err != nil {
		t.Fatal(err)
	}
	return cal
}

// EventRaw is a minimal event with a summary.
func EventRaw(uid, summary string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//synctest//EN\r\nBEGIN:VEVENT\r\nUID:" + uid +
		"\r\nDTSTAMP:20240101T000000Z\r\nDTSTART:20240105T100000Z\r\nSUMMARY:" + summary +
		"\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
}

// NewEvent creates an event in the client's calendar.
func (c *Client) NewEvent(t testing.TB, cal *model.Collection, summary string) *model.DavObject {
	t.Helper()
	uid := uuid.NewString()
	o := &model.DavObject{ID: model.NewID(), CollectionID: cal.ID, Href: uid + ".ics", Raw: EventRaw(uid, summary), Updated: model.Now()}
	if err := c.DB.Update(context.Background(), func(tx *store.Tx) error { return tx.PutDavObject(o) }); err != nil {
		t.Fatal(err)
	}
	return o
}

// EditDav changes the first component of a live DAV object at line level.
func (c *Client) EditDav(t testing.TB, id string, fn func(n *ical.Node)) {
	t.Helper()
	ctx := context.Background()
	o, err := c.DB.DavByID(ctx, id)
	if err != nil {
		t.Fatalf("%s: edit %s: %v", c.Name, id, err)
	}
	o.Raw = EditRaw(t, o.Raw, fn)
	o.Updated = model.Now()
	if err := c.DB.Update(ctx, func(tx *store.Tx) error { return tx.PutDavObject(o) }); err != nil {
		t.Fatalf("%s: save %s: %v", c.Name, id, err)
	}
}

// EditRaw applies fn to the first component of raw.
func EditRaw(t testing.TB, raw string, fn func(n *ical.Node)) string {
	t.Helper()
	d, err := ical.ParseLines(raw)
	if err != nil {
		t.Fatal(err)
	}
	n := d.Root
	if cs := n.Children("VEVENT"); len(cs) > 0 {
		n = cs[0]
	}
	fn(n)
	return d.String()
}

// DeleteDav deletes a DAV object on the client.
func (c *Client) DeleteDav(t testing.TB, id string) {
	t.Helper()
	if err := c.DB.Update(context.Background(), func(tx *store.Tx) error { return tx.DeleteDav(id) }); err != nil {
		t.Fatal(err)
	}
}

// PhoneEdit is a third-party DAV client changing an object on the server
// (a PUT on its href).
func (s *Server) PhoneEdit(t testing.TB, id string, fn func(n *ical.Node)) {
	t.Helper()
	err := s.DB.ServerUpdate(context.Background(), func(tx *store.Tx) error {
		cur, err := tx.DavByID(id)
		if err != nil {
			return err
		}
		return tx.PutDavObject(&model.DavObject{CollectionID: cur.CollectionID, Href: cur.Href, Raw: EditRaw(t, cur.Raw, fn)})
	})
	if err != nil {
		t.Fatal(err)
	}
}
