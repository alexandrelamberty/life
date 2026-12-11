package services

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	gosync "sync"
	"testing"
	"time"

	"life/core/blobs"
	"life/core/client"
	"life/core/config"
	"life/core/store"
	lsync "life/core/sync"
	"life/server/api"
	"life/server/auth"
)

var ctx = context.Background()

// eventData is the data type each event is registered with in
// wails/main.go: Wails drops an event whose data has another type, and the
// frontend never hears of it.
var eventData = map[string]reflect.Type{
	EventSyncFinished:   reflect.TypeFor[SyncResult](),
	EventSyncConflict:   reflect.TypeFor[int](),
	EventRunOutput:      reflect.TypeFor[RunOutput](),
	EventRunDone:        reflect.TypeFor[RunDone](),
	EventImportProgress: reflect.TypeFor[ImportProgress](),
	EventSiteServer:     reflect.TypeFor[string](),
}

// recorder is an Emitter that keeps every event. It notes events whose data
// does not have the registered type; newApp fails the test on them.
type recorder struct {
	mu     gosync.Mutex
	events []string
	data   []any
	wrong  []string
}

func (r *recorder) Emit(name string, data any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, name)
	r.data = append(r.data, data)
	if typ, ok := eventData[name]; ok && reflect.TypeOf(data) != typ {
		r.wrong = append(r.wrong, fmt.Sprintf("%s: data %T, registered %v", name, data, typ))
	}
}

func (r *recorder) names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.events...)
}

func (r *recorder) count(name string) int {
	n := 0
	for _, e := range r.names() {
		if e == name {
			n++
		}
	}
	return n
}

func (r *recorder) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events, r.data = nil, nil
}

// env is a home directory: config, data and state, as on one machine.
type env struct {
	dir  string
	vars map[string]string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	return &env{dir: dir, vars: map[string]string{"HOME": dir, "XDG_CONFIG_HOME": filepath.Join(dir, "config"),
		"XDG_DATA_HOME": filepath.Join(dir, "data"), "XDG_STATE_HOME": filepath.Join(dir, "state"), "TZ": "Europe/Brussels",
		"APPDATA": dir, "LOCALAPPDATA": dir}}
}

func (e *env) options() config.Options {
	return config.Options{Getenv: func(k string) string { return e.vars[k] }, GOOS: runtime.GOOS}
}

// writeConfig writes config.toml.
func (e *env) writeConfig(t *testing.T, body string) {
	t.Helper()
	p := filepath.Join(e.dir, "config", "life", "config.toml")
	os.MkdirAll(filepath.Dir(p), 0o700)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// clock is a settable clock.
type clock struct {
	mu gosync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) set(t time.Time) {
	c.mu.Lock()
	c.t = t
	c.mu.Unlock()
}

// newApp opens the app in e. Its clock is fixed at 2026-12-07 09:00 Brussels
// unless now is given.
func newApp(t *testing.T, e *env, mod func(*Options)) (*App, *recorder) {
	t.Helper()
	lsync.MockKeyring()
	rec := &recorder{}
	loc, _ := time.LoadLocation("Europe/Brussels")
	c := &clock{t: time.Date(2026, 12, 7, 9, 0, 0, 0, loc)}
	o := Options{Config: e.options(), Emitter: rec, Now: c.now, Program: "life-desktop-test"}
	e.writeConfigIfMissing(t)
	if mod != nil {
		mod(&o)
	}
	a, err := New(ctx, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.Close()
		rec.mu.Lock()
		defer rec.mu.Unlock()
		for _, w := range rec.wrong {
			t.Errorf("event %s", w)
		}
	})
	return a, rec
}

func (e *env) writeConfigIfMissing(t *testing.T) {
	p := filepath.Join(e.dir, "config", "life", "config.toml")
	if _, err := os.Stat(p); err != nil {
		e.writeConfig(t, "timezone = \"Europe/Brussels\"\n")
	}
}

// cli opens a second client on the same machine: the CLI next to the app.
func (e *env) cli(t *testing.T) *client.Client {
	t.Helper()
	cfg, err := config.Load(e.options())
	if err != nil {
		t.Fatal(err)
	}
	c, err := client.Open(ctx, cfg, client.Options{Program: "life"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// server is a lifed over TLS.
type server struct {
	db  *store.DB
	srv *httptest.Server
}

func newServer(t *testing.T) *server {
	t.Helper()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	bs := blobs.New(filepath.Join(t.TempDir(), "blobs"), 0)
	srv := httptest.NewTLSServer(api.New(db, api.Options{Version: "test", Blobs: bs}))
	t.Cleanup(srv.Close)
	return &server{db: db, srv: srv}
}

func (s *server) code(t *testing.T) string {
	t.Helper()
	code, hash := auth.NewPairingCode()
	if err := s.db.AddPairingCode(ctx, hash, auth.PairingTTL); err != nil {
		t.Fatal(err)
	}
	return code
}

// withServer makes the app trust s.
func (s *server) withServer(o *Options) { o.Auth = client.Auth{HTTP: s.srv.Client()} }

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// outboxSeq is the newest outbox row.
func outboxSeq(t *testing.T, a *App) int64 {
	t.Helper()
	n, err := a.c.OutboxSeq(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// waitFor polls cond for up to 10 s.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitQuiet waits until no event has come for quiet: the sync loop has
// handled what was still queued (a poke after a write is checked once the
// sync it started has ended, and its check sees that sync's own writes).
func waitQuiet(t *testing.T, rec *recorder, quiet time.Duration) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	n := len(rec.names())
	for {
		time.Sleep(quiet)
		m := len(rec.names())
		if m == n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("events kept coming: %v", rec.names())
		}
		n = m
	}
}
