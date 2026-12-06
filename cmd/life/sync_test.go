package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"life/core/blobs"
	"life/core/client"
	"life/core/model"
	"life/core/store"
	lsync "life/core/sync"
	"life/server/api"
	"life/server/auth"
)

// testServer is a real lifed API behind a TLS test server.
type testServer struct {
	t   *testing.T
	db  *store.DB
	srv *httptest.Server
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	bs := blobs.New(filepath.Join(t.TempDir(), "blobs"), 0)
	srv := httptest.NewTLSServer(api.New(db, api.Options{Version: "test", Blobs: bs}))
	t.Cleanup(srv.Close)
	return &testServer{t: t, db: db, srv: srv}
}

// code makes a pairing code, as `lifed pair` does.
func (s *testServer) code() string {
	code, hash := auth.NewPairingCode()
	if err := s.db.AddPairingCode(context.Background(), hash, auth.PairingTTL); err != nil {
		s.t.Fatal(err)
	}
	return code
}

// machine is a CLI home that trusts the test server and uses an in-memory keyring.
func (s *testServer) machine(t *testing.T) *cli {
	lsync.MockKeyring()
	c := newCLI(t)
	c.httpClient = s.srv.Client()
	c.tokens = lsync.Keyring{}
	return c
}

func (s *testServer) login(c *cli, name string) {
	c.t.Helper()
	c.ok("login", s.srv.URL, "--code", s.code(), "--name", name)
}

func (s *testServer) items(t *testing.T) []*model.Item {
	its, err := s.db.Items(context.Background(), store.ItemFilter{Archived: store.ArchivedInclude})
	if err != nil {
		t.Fatal(err)
	}
	return its
}

func TestLoginAndAutoSync(t *testing.T) {
	s := newTestServer(t)
	a, b := s.machine(t), s.machine(t)
	memo := id(a.ok("memo", "Buy milk")) // before login: stays local
	if len(s.items(t)) != 0 {
		t.Fatal("pushed before login")
	}
	s.login(a, "laptop")
	if its := s.items(t); len(its) != 1 || its[0].ID != memo {
		t.Fatalf("server items after login: %d", len(its))
	}
	// A write command syncs on its own.
	note := id(a.ok("note", "new", "Plan", "--no-edit"))
	if len(s.items(t)) != 2 {
		t.Fatal("note not synced after the write")
	}
	// --no-sync skips it.
	a.ok("memo", "Offline", "--no-sync")
	if len(s.items(t)) != 2 {
		t.Fatal("--no-sync synced")
	}
	out := a.ok("sync")
	if !strings.Contains(out, "1 sent") {
		t.Errorf("sync: %q", out)
	}

	s.login(b, "desktop")
	if out := b.ok("note", "show", note, "--raw"); out != "\n" && out != "" {
		t.Errorf("show: %q", out)
	}
	if !strings.Contains(b.ok("memo", "list"), "Buy milk") {
		t.Error("b lacks a's memo")
	}
	// Offline edits on both machines, then sync: merged.
	a.ok("note", "set", note, "title=Plan A", "--no-sync")
	b.ok("note", "set", note, "tags+=work", "--no-sync")
	a.ok("sync")
	b.ok("sync")
	a.ok("sync")
	for _, c := range []*cli{a, b} {
		var got itemJSON
		json.Unmarshal([]byte(c.ok("note", "show", note, "--json")), &got)
		if got.Title != "Plan A" || len(got.Tags) != 1 || got.Tags[0] != "work" {
			t.Errorf("merged note: %+v", got)
		}
	}
	var st client.Status
	json.Unmarshal([]byte(a.ok("sync", "status", "--json")), &st)
	if st.Server != s.srv.URL || st.DeviceName != "laptop" || st.Pending != 0 || st.LastSync == "" {
		t.Errorf("status %+v", st)
	}
	if out := a.ok("doctor"); !strings.Contains(out, "lifed test") || !strings.Contains(out, "accepted") {
		t.Errorf("doctor: %s", out)
	}
}

func TestSyncErrorsExitSix(t *testing.T) {
	s := newTestServer(t)
	a := s.machine(t)
	if msg := a.fails(exitSync, "sync"); !strings.Contains(msg, "not logged in") {
		t.Errorf("sync before login: %q", msg)
	}
	a.fails(exitInvalid, "login", "http://lifed.lan", "--code", "x")
	a.fails(exitUsage, "login")
	if msg := a.fails(exitSync, "login", s.srv.URL, "--code", "WRONG-CODE0"); !strings.Contains(msg, "pairing code") {
		t.Errorf("bad code: %q", msg)
	}
	s.login(a, "laptop")
	a.fails(1, "login", "https://other.example", "--code", "x") // paired elsewhere: log out first

	s.srv.Close() // the server goes away
	memo := id(a.ok("memo", "Saved anyway"))
	if memo == "" {
		t.Fatal("no id")
	}
	a.fails(exitSync, "sync")
	out := a.ok("sync", "status")
	if !strings.Contains(out, "Last error:") || !strings.Contains(out, "Waiting:    2 changes") { // the memo and its new default notebook
		t.Errorf("status: %s", out)
	}
	if out, _, _ := a.runIn("", "doctor"); !strings.Contains(out, "server") || !strings.Contains(out, "fail") {
		t.Errorf("doctor: %s", out)
	}
}

func TestConflictsCommands(t *testing.T) {
	s := newTestServer(t)
	a, b := s.machine(t), s.machine(t)
	s.login(a, "a")
	note := id(a.ok("note", "new", "Old", "--no-edit"))
	s.login(b, "b")
	a.ok("note", "set", note, "title=From A", "--no-sync")
	b.ok("note", "set", note, "title=From B", "--no-sync")
	a.ok("sync")
	if out := b.ok("sync"); !strings.Contains(out, "1 with conflicts") {
		t.Errorf("sync: %q", out)
	}
	var cs []client.Conflict
	json.Unmarshal([]byte(b.ok("conflicts", "--json")), &cs)
	if len(cs) != 1 || cs[0].Kind != "field" || cs[0].ObjectID != note || cs[0].Fields[0].Field != "title" {
		t.Fatalf("conflicts %+v", cs)
	}
	if out := b.ok("conflicts", "show", cs[0].ID[:10]); !strings.Contains(out, `replaced: "From B"`) || !strings.Contains(out, `kept:     "From A"`) {
		t.Errorf("show: %s", out)
	}
	b.ok("conflicts", "resolve", cs[0].ID)
	if out := b.ok("conflicts"); !strings.Contains(out, "No open conflicts") {
		t.Errorf("after resolve: %q", out)
	}
	b.fails(exitNotFound, "conflicts", "resolve", "ZZZZ")
}

func TestLogout(t *testing.T) {
	s := newTestServer(t)
	a := s.machine(t)
	s.login(a, "a")
	a.ok("logout")
	if _, err := (lsync.Keyring{}).Get(s.srv.URL); err != lsync.ErrNoToken {
		t.Errorf("token kept: %v", err)
	}
	a.ok("memo", "local only") // no sync, no error
	a.fails(exitSync, "sync")
	s.login(a, "a") // the same server again: the cursor is kept
	if len(s.items(t)) != 1 {
		t.Error("memo not pushed after the new login")
	}
}

func TestLifeTokenEnv(t *testing.T) {
	s := newTestServer(t)
	a := s.machine(t)
	token := a.ok("login", s.srv.URL, "--code", s.code(), "--print-token")
	if len(token) != 44 || !strings.HasSuffix(token, "\n") {
		t.Fatalf("stdout must hold only the token: %q", token)
	}
	a.tokens = staticToken("") // no keyring entry
	a.fails(exitSync, "sync")
	a.vars["LIFE_TOKEN"] = token
	a.ok("sync")
}

// Both devices edit the same event offline: the second to sync keeps the
// first one's summary and records its own version.
func TestDavConflictCLI(t *testing.T) {
	s := newTestServer(t)
	a, b := s.machine(t), s.machine(t)
	s.login(a, "a")
	ev := id(a.ok("cal", "add", "Talk", "--start", "2026-12-08 10:00", "--location", "Room 1"))
	s.login(b, "b")
	if got := b.ok("cal", "show", ev); !strings.Contains(got, "summary: Talk") {
		t.Fatalf("b did not receive the event:\n%s", got)
	}
	editor(t, "summary: Talk", "summary: From A")
	a.ok("cal", "edit", ev, "--no-sync")
	editor(t, "summary: Talk", "summary: From B")
	b.ok("cal", "edit", ev, "--no-sync")
	editor(t, "location: Room 1", "location: Room 2") // a change only B makes: merged
	b.ok("cal", "edit", ev, "--no-sync")
	a.ok("sync")
	if out := b.ok("sync"); !strings.Contains(out, "1 with conflicts") {
		t.Errorf("sync: %q", out)
	}
	raw := b.ok("cal", "show", ev, "--raw")
	if !strings.Contains(raw, "SUMMARY:From A") || !strings.Contains(raw, "LOCATION:Room 2") {
		t.Errorf("merged:\n%s", raw)
	}
	var cs []client.Conflict
	json.Unmarshal([]byte(b.ok("conflicts", "--json")), &cs)
	if len(cs) != 1 || cs[0].Kind != "dav" || cs[0].ObjectID != ev || len(cs[0].Properties) != 1 || cs[0].Properties[0] != "VEVENT SUMMARY" {
		t.Fatalf("conflicts %+v", cs)
	}
	if out := b.ok("conflicts", "show", cs[0].ID); !strings.Contains(out, "VEVENT SUMMARY") || !strings.Contains(out, "SUMMARY:From B") {
		t.Errorf("show:\n%s", out)
	}
	a.ok("sync")
	if raw := a.ok("cal", "show", ev, "--raw"); !strings.Contains(raw, "LOCATION:Room 2") {
		t.Errorf("a did not get B's location:\n%s", raw)
	}
}
