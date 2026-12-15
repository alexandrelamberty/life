package services

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"life/core/client"
	"life/core/items"
	"life/core/model"
	lsync "life/core/sync"
)

// fast is a schedule for tests.
var fast = Schedule{Debounce: 50 * time.Millisecond, Every: time.Hour, Retry: 100 * time.Millisecond}

func TestPairAndSyncNow(t *testing.T) {
	srv := newServer(t)
	a, rec := newApp(t, newEnv(t), srv.withServer)
	s := a.Sync

	st := must[*SyncStatus](t)(s.Status())
	if st.State != StateNotPaired {
		t.Errorf("state %q", st.State)
	}
	if res, err := s.SyncNow(false); err == nil || res.State != StateNotPaired {
		t.Errorf("sync unpaired: %+v %v", res, err)
	}
	if _, err := a.Settings.Pair("http://insecure.example", "x", ""); err == nil {
		t.Error("http accepted")
	}
	must[*Item](t)(a.Items.Create(NewItem{Type: "memo", Title: "before pairing"}))
	rec.reset()
	res := must[*SyncResult](t)(a.Settings.Pair(srv.srv.URL, srv.code(t), "desk"))
	if res.State != StateIdle || res.Pushed == 0 {
		t.Errorf("first sync %+v", res)
	}
	if got := rec.names(); !slices.Equal(got[:2], []string{EventSyncStarted, EventSyncFinished}) {
		t.Errorf("events %v", got)
	}
	set := must[*Settings](t)(a.Settings.Get())
	if set.Server != srv.srv.URL || set.DeviceName != "desk" || set.DeviceID == "" {
		t.Errorf("settings %+v", set)
	}
	st = must[*SyncStatus](t)(s.Status())
	if st.State != StateIdle || st.Pending != 0 || st.LastSync == "" || st.Last == nil {
		t.Errorf("status %+v", st)
	}
	n, err := a.Settings.Unpair()
	if err != nil || n != 0 {
		t.Errorf("unpair %d %v", n, err)
	}
	if st := must[*SyncStatus](t)(s.Status()); st.State != StateNotPaired {
		t.Errorf("after unpair %q", st.State)
	}
}

// Pairing without a name uses the platform's device name (Android: the
// phone's model instead of "localhost").
func TestPairDefaultDeviceName(t *testing.T) {
	srv := newServer(t)
	a, _ := newApp(t, newEnv(t), func(o *Options) { srv.withServer(o); o.DeviceName = "Redmi Note 14 Pro+ 5G" })
	must[*SyncResult](t)(a.Settings.Pair(srv.srv.URL, srv.code(t), " "))
	if set := must[*Settings](t)(a.Settings.Get()); set.DeviceName != "Redmi Note 14 Pro+ 5G" {
		t.Errorf("device name %q", set.DeviceName)
	}
}

func TestSyncLocked(t *testing.T) {
	srv := newServer(t)
	a, _ := newApp(t, newEnv(t), srv.withServer)
	must[*SyncResult](t)(a.Settings.Pair(srv.srv.URL, srv.code(t), "desk"))
	l, err := lsync.TryLock(a.c.LockPath()) // the CLI is syncing
	if err != nil {
		t.Fatal(err)
	}
	res, err := a.Sync.SyncNow(false)
	if err == nil || res.State != StateLocked {
		t.Errorf("locked: %+v %v", res, err)
	}
	l.Unlock()
	if res := must[*SyncResult](t)(a.Sync.SyncNow(false)); res.State != StateIdle {
		t.Errorf("after unlock %+v", res)
	}
}

// The app and the CLI share one database (section 12): a CLI write shows up
// in the app (data:changed) and the app syncs it after the debounce; while
// the CLI holds the sync lock, the app retries.
func TestBackgroundSyncWithCLI(t *testing.T) {
	srv := newServer(t)
	e := newEnv(t)
	a, rec := newApp(t, e, func(o *Options) {
		srv.withServer(o)
		o.Schedule, o.Poll, o.Now = fast, 10*time.Millisecond, time.Now
	})
	must[*SyncResult](t)(a.Settings.Pair(srv.srv.URL, srv.code(t), "desk"))
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the sync on start", func() bool { return rec.count(EventSyncFinished) >= 1 })

	cli := e.cli(t)
	rec.reset()
	it, _ := cli.Items.NewItem(model.TypeMemo)
	it.Body = "written by the CLI"
	if err := cli.Items.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "data:changed", func() bool { return rec.count(EventDataChanged) >= 1 })
	waitFor(t, "the item on the server", func() bool {
		_, err := srv.db.Item(ctx, it.ID)
		return err == nil
	})
	if got := must[*Item](t)(a.Items.Get(it.ID)); got.Body != "written by the CLI" {
		t.Errorf("app reads %+v", got)
	}

	// The CLI holds the lock: the app's sync is refused, then retried. The
	// app's own sync may still hold it while it records the server's answer.
	var l *lsync.Lock
	waitFor(t, "the sync lock", func() bool {
		var err error
		l, err = lsync.TryLock(cli.LockPath())
		return err == nil
	})
	rec.reset()
	memo := must[*Item](t)(a.Items.Create(NewItem{Type: "memo", Title: "from the app"}))
	waitFor(t, "a locked attempt", func() bool {
		st, _ := a.Sync.Status()
		return st.State == StateLocked
	})
	l.Unlock()
	waitFor(t, "the retry", func() bool {
		_, err := srv.db.Item(ctx, memo.ID)
		return err == nil
	})
	// The server has it before the app has recorded the answer.
	waitFor(t, "an empty outbox", func() bool {
		st, err := a.Sync.Status()
		return err == nil && st.Pending == 0
	})
}

// A conflict found by a sync reaches the frontend as sync:conflict and is
// listed by the conflicts screen.
func TestSyncConflictEvent(t *testing.T) {
	srv := newServer(t)
	a, rec := newApp(t, newEnv(t), srv.withServer)
	must[*SyncResult](t)(a.Settings.Pair(srv.srv.URL, srv.code(t), "desk"))
	n := must[*Item](t)(a.Items.Create(NewItem{Type: "project", Title: "Shared"}))
	must[*SyncResult](t)(a.Sync.SyncNow(false))

	// Another device changes the status and syncs first.
	other := newEnv(t)
	lsync.MockKeyring()
	ob := other.cli(t)
	if _, err := ob.Login(ctx, client.Login{ServerURL: srv.srv.URL, Code: srv.code(t), Name: "phone", KeepToken: true},
		client.Auth{HTTP: srv.srv.Client()}); err != nil {
		t.Fatal(err)
	}
	sess, err := ob.Session(ctx, client.Auth{HTTP: srv.srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ob.Sync(ctx, sess, false); err != nil {
		t.Fatal(err)
	}
	it, _ := ob.Items.Get(ctx, n.ID)
	if _, err := setField(it, "status=active"); err != nil {
		t.Fatal(err)
	}
	if err := ob.Items.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := ob.Sync(ctx, sess, false); err != nil {
		t.Fatal(err)
	}

	must[*Item](t)(a.Items.Set(n.ID, []string{"status=done"}))
	rec.reset()
	res := must[*SyncResult](t)(a.Sync.SyncNow(false))
	if res.Conflicts != 1 {
		t.Fatalf("sync %+v", res)
	}
	if rec.count(EventSyncConflict) != 1 {
		t.Errorf("events %v", rec.names())
	}
	cs := must[[]client.Conflict](t)(a.Conflicts.List(false))
	if len(cs) != 1 || cs[0].ObjectID != n.ID || len(cs[0].Fields) != 1 || cs[0].Fields[0].Field != "meta.status" {
		t.Fatalf("conflicts %+v", cs)
	}
	if err := a.Conflicts.Resolve(cs[0].ID); err != nil {
		t.Fatal(err)
	}
	if cs := must[[]client.Conflict](t)(a.Conflicts.List(false)); len(cs) != 0 {
		t.Errorf("after resolve %+v", cs)
	}
}

func TestPrefs(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	if s := must[*Settings](t)(a.Settings.Get()); s.Prefs.Theme != "system" || s.Editor == "" {
		t.Errorf("defaults %+v", s)
	}
	if err := a.Settings.SetPrefs(Prefs{Theme: "dark"}); err != nil {
		t.Fatal(err)
	}
	if s := must[*Settings](t)(a.Settings.Get()); s.Prefs.Theme != "dark" {
		t.Errorf("theme %q", s.Prefs.Theme)
	}
	if p := must[Prefs](t)(a.Settings.Prefs()); p.Theme != "dark" || p.KeepQuickList || p.PaletteOpen != "here" {
		t.Errorf("Prefs() = %+v", p)
	}
	for _, c := range []struct{ in, want string }{{"viewer", "viewer"}, {"here", "here"}, {"", "here"}, {"window", "here"}} {
		must[struct{}](t)(struct{}{}, a.Settings.SetPrefs(Prefs{Theme: "dark", PaletteOpen: c.in}))
		if p := must[Prefs](t)(a.Settings.Prefs()); p.PaletteOpen != c.want {
			t.Errorf("palette_open %q: %q, want %q", c.in, p.PaletteOpen, c.want)
		}
	}
	must[struct{}](t)(struct{}{}, a.Settings.SetPrefs(Prefs{Theme: "dark", KeepQuickList: true, KeepViewers: true}))
	if p := must[Prefs](t)(a.Settings.Prefs()); !p.KeepQuickList || !p.KeepViewers {
		t.Errorf("keep_quick_list or keep_viewers not kept: %+v", p)
	}
	a.Settings.SetPrefs(Prefs{Theme: "neon"})
	if s := must[*Settings](t)(a.Settings.Get()); s.Prefs.Theme != "system" {
		t.Errorf("unknown theme kept: %q", s.Prefs.Theme)
	}
}

func TestAppEditorSetting(t *testing.T) {
	e := newEnv(t)
	e.writeConfig(t, "editor = \"nvim\"\n[app]\neditor = \"foot -e nvim\"\n")
	a, _ := newApp(t, e, nil)
	if a.c.Flow.Editor != "foot -e nvim" {
		t.Errorf("flow editor %q", a.c.Flow.Editor)
	}
}

func setField(it *model.Item, expr string) (items.SetResult, error) {
	return items.Apply(it, []string{expr})
}

// The phone (decision 0034): leaving the screen stops polling and periodic
// syncs but sends a change at once; coming back syncs at once.
func TestForegroundLifecycle(t *testing.T) {
	srv := newServer(t)
	e := newEnv(t)
	// Debounce and period an hour: every sync below comes from the lifecycle.
	slow := Schedule{Debounce: time.Hour, Every: time.Hour, Retry: time.Hour}
	a, rec := newApp(t, e, func(o *Options) {
		srv.withServer(o)
		o.Schedule, o.Poll, o.Now, o.Platform = slow, 10*time.Millisecond, time.Now, AndroidPlatform
	})
	must[*SyncResult](t)(a.Settings.Pair(srv.srv.URL, srv.code(t), "phone"))
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the sync on start", func() bool { return rec.count(EventSyncFinished) >= 1 })
	onServer := func(id string) func() bool {
		return func() bool { _, err := srv.db.Item(ctx, id); return err == nil }
	}

	// Written, then the app leaves the screen at once: synced without the
	// hour of debounce.
	memo := must[*Item](t)(a.Items.Create(NewItem{Type: "memo", Title: "just before leaving"}))
	a.Foreground(false)
	waitFor(t, "the change synced on pause", onServer(memo.ID))

	// Paused: another writer (the background job) is not noticed and
	// nothing syncs.
	waitFor(t, "the sync to finish", func() bool { st, _ := a.Sync.Status(); return st.State == StateIdle })
	waitQuiet(t, rec, 150*time.Millisecond) // slow runners: the write's poke is handled after the sync
	rec.reset()
	other := e.cli(t)
	it, _ := other.Items.NewItem(model.TypeMemo)
	it.Body = "written while paused"
	if err := other.Items.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond) // 20 polls if it were polling
	if n := rec.count(EventDataChanged) + rec.count(EventSyncStarted); n != 0 {
		t.Fatalf("paused app reacted: %v", rec.names())
	}
	if onServer(it.ID)() {
		t.Fatal("synced while paused")
	}

	// Back on the screen: sync at once, and the screens refresh.
	a.Foreground(true)
	waitFor(t, "the sync on resume", onServer(it.ID))
	waitFor(t, "data:changed", func() bool { return rec.count(EventDataChanged) >= 1 })
}

// A change written before the loop starts, by an app paused at once, syncs
// at once: the sync on start waits for resume, the change does not.
func TestPausedBeforeStart(t *testing.T) {
	srv := newServer(t)
	e := newEnv(t)
	slow := Schedule{Debounce: time.Hour, Every: time.Hour, Retry: time.Hour}
	a, _ := newApp(t, e, func(o *Options) {
		srv.withServer(o)
		o.Schedule, o.Poll, o.Now, o.Platform = slow, 10*time.Millisecond, time.Now, AndroidPlatform
	})
	must[*SyncResult](t)(a.Settings.Pair(srv.srv.URL, srv.code(t), "phone"))
	memo := must[*Item](t)(a.Items.Create(NewItem{Type: "memo", Title: "written at once"}))
	a.Foreground(false)
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the change synced while paused", func() bool { _, err := srv.db.Item(ctx, memo.ID); return err == nil })
}

// After a failed sync, a network change tries again at once.
func TestNetworkChangedRetries(t *testing.T) {
	srv := newServer(t)
	slow := Schedule{Debounce: time.Hour, Every: time.Hour, Retry: time.Hour}
	a, rec := newApp(t, newEnv(t), func(o *Options) {
		srv.withServer(o)
		o.Schedule, o.Poll, o.Now = slow, 10*time.Millisecond, time.Now
	})
	must[*SyncResult](t)(a.Settings.Pair(srv.srv.URL, srv.code(t), "phone"))
	srv.srv.Config.Handler = failing{} // the network is gone
	if err := a.Start(ctx); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a failed sync", func() bool { st, _ := a.Sync.Status(); return st.State == StateError })
	rec.reset()
	a.NetworkChanged()
	waitFor(t, "a new attempt", func() bool { return rec.count(EventSyncStarted) >= 1 })
}

type failing struct{}

func (failing) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, `{"error":"down"}`, http.StatusServiceUnavailable)
}

func TestSetZone(t *testing.T) {
	e := newEnv(t)
	e.writeConfig(t, "") // no timezone in config.toml: the device's zone
	a, rec := newApp(t, e, func(o *Options) { o.Zone = "Europe/Brussels" })
	if a.loc().String() != "Europe/Brussels" {
		t.Fatalf("zone %s", a.loc())
	}
	if err := a.SetZone("Asia/Tokyo"); err != nil {
		t.Fatal(err)
	}
	if a.loc().String() != "Asia/Tokyo" || rec.count(EventDataChanged) != 1 {
		t.Fatalf("zone %s, events %v", a.loc(), rec.names())
	}
	if err := a.SetZone("Asia/Tokyo"); err != nil || rec.count(EventDataChanged) != 1 {
		t.Fatalf("same zone again: %v, events %v", err, rec.names())
	}
	if s := must[*Settings](t)(a.Settings.Get()); s.Timezone != "Asia/Tokyo" {
		t.Errorf("settings show %q", s.Timezone)
	}
}
