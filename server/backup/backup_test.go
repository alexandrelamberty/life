package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"life/core/blobs"
	"life/core/model"
	"life/core/store"
	"life/server/config"
)

var ctx = context.Background()

type env struct {
	t     *testing.T
	m     *Manager
	db    *store.DB
	blobs *blobs.Store
	now   time.Time
	owner string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	data := t.TempDir()
	cfgFile := filepath.Join(t.TempDir(), "lifed.toml")
	os.WriteFile(cfgFile, []byte("listen = \"127.0.0.1:5232\"\n"), 0o600)
	cfg := config.Default()
	cfg.DataDir, cfg.File = data, cfgFile
	db, err := store.Open(ctx, cfg.DBPath(), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	e := &env{t: t, db: db, blobs: blobs.New(cfg.BlobDir(), 0), now: time.Date(2026, 12, 13, 3, 0, 0, 0, time.UTC)}
	e.m = &Manager{DB: db, Blobs: e.blobs, Cfg: &cfg, Now: func() time.Time { return e.now }}

	nb := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "inbox", DisplayName: "Inbox",
		Created: model.Now(), Updated: model.Now()}
	m, _ := model.NewMeta(model.TypeNote)
	it := &model.Item{ID: model.NewID(), Type: model.TypeNote, Title: "Trip", CollectionID: nb.ID, Tags: []string{},
		Links: []model.Ref{}, Meta: m, Extra: map[string]any{}, SchemaVer: model.SchemaVersion, Created: model.Now(), Updated: model.Now()}
	if err := db.ServerUpdate(ctx, func(tx *store.Tx) error {
		if err := tx.PutCollection(nb); err != nil {
			return err
		}
		return tx.PutItem(it)
	}); err != nil {
		t.Fatal(err)
	}
	e.owner = it.ID
	return e
}

// attach stores a file on the server and an attachment row naming it;
// stored false leaves the file out (an upload still on its way).
func (e *env) attach(content string, stored bool) string {
	e.t.Helper()
	sum := blobs.Sum([]byte(content))
	if stored {
		if _, _, err := e.blobs.Put(strings.NewReader(content), sum); err != nil {
			e.t.Fatal(err)
		}
	}
	a := &model.Attachment{ID: model.NewID(), OwnerID: e.owner, Filename: content + ".txt", MIME: "text/plain",
		Size: int64(len(content)), SHA256: sum, Created: model.Now()}
	if err := e.db.ServerUpdate(ctx, func(tx *store.Tx) error { return tx.PutAttachment(a) }); err != nil {
		e.t.Fatal(err)
	}
	return sum
}

func TestBackupLayout(t *testing.T) {
	e := newEnv(t)
	a := e.attach("alpha", true)
	e.attach("missing", false)
	info, err := e.m.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.m.DefaultDir(), "20261213T030000Z")
	if info.Name != "20261213T030000Z" || info.Blobs != 1 || info.MissingBlob != 1 || !info.Config || info.DBBytes == 0 {
		t.Errorf("info %+v", info)
	}
	for _, f := range []string{"lifed.db", "lifed.toml", "blobs.txt", "manifest.json"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "blobs.txt")); string(b) != a+"\n" {
		t.Errorf("blobs.txt %q", b)
	}
	if _, err := blobs.New(filepath.Join(e.m.DefaultDir(), "blobs"), 0).Has(a); err != nil {
		t.Error(err)
	}
	// The copy is a server database with the item.
	db, err := store.Open(ctx, filepath.Join(dir, "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Item(ctx, e.owner); err != nil {
		t.Errorf("item in the copy: %v", err)
	}
	s, _ := e.m.Settings(ctx)
	if s.Last != info.Name || s.LastError != "" {
		t.Errorf("settings after a backup: %+v", s)
	}
	ls, err := e.m.List(ctx)
	if err != nil || len(ls) != 1 || ls[0].Name != info.Name || ls[0].Blobs != 1 {
		t.Errorf("List = %+v, %v", ls, err)
	}
	if _, _, err := e.m.Find(ctx, "../etc"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Find(../etc): %v", err)
	}
}

// Attachment files are copied once, shared by the backups, and removed with
// the last backup that names them.
func TestBackupsShareFilesAndPrune(t *testing.T) {
	e := newEnv(t)
	if err := e.m.DB.SetMeta(ctx, map[string]string{keyKeepDays: "2"}); err != nil {
		t.Fatal(err)
	}
	a := e.attach("alpha", true)
	if _, err := e.m.Run(ctx); err != nil {
		t.Fatal(err)
	}
	shared := blobs.New(filepath.Join(e.m.DefaultDir(), "blobs"), 0)
	fi1, _ := os.Stat(shared.Path(a))

	e.now = e.now.Add(24 * time.Hour)
	b := e.attach("beta", true)
	second, err := e.m.Run(ctx)
	if err != nil || second.Blobs != 2 {
		t.Fatalf("second: %+v %v", second, err)
	}
	if fi2, _ := os.Stat(shared.Path(a)); !os.SameFile(fi1, fi2) {
		t.Error("alpha copied again")
	}

	// Alpha's attachment is deleted on the server and its tombstone purged
	// (a tombstone keeps its file: it can be revived); four days later only
	// the newest backup stays, and alpha's file goes with the last one
	// naming it.
	as, err := e.db.AttachmentsOf(ctx, e.owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range as {
		if x.SHA256 == a {
			if err := e.db.ServerUpdate(ctx, func(tx *store.Tx) error { return tx.DeleteAttachment(x.ID) }); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := e.db.Purge(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(3 * 24 * time.Hour)
	third, err := e.m.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ls, _ := e.m.List(ctx)
	if len(ls) != 1 || ls[0].Name != third.Name {
		t.Fatalf("after prune: %+v", ls)
	}
	if has, _ := shared.Has(a); has {
		t.Error("alpha's file kept with no backup naming it")
	}
	if has, _ := shared.Has(b); !has {
		t.Error("beta's file removed")
	}

	// The newest backup stays, however old.
	e.now = e.now.AddDate(1, 0, 0)
	if n, err := e.m.Prune(ctx); err != nil || n != 0 {
		t.Errorf("prune of the only backup: %d %v", n, err)
	}
}

func TestSetSettings(t *testing.T) {
	e := newEnv(t)
	other := t.TempDir()
	for _, tc := range []struct {
		name string
		in   Settings
		ok   bool
	}{
		{"defaults", Settings{KeepDays: 14}, true},
		{"daily", Settings{Dir: filepath.Join(other, "lifed"), At: "03:30", KeepDays: 30}, true},
		{"relative dir", Settings{Dir: "backups", KeepDays: 14}, false},
		{"into the data", Settings{Dir: e.m.Cfg.DataDir, KeepDays: 14}, false},
		{"into the blobs", Settings{Dir: filepath.Join(e.m.Cfg.BlobDir(), "x"), KeepDays: 14}, false},
		{"bad time", Settings{At: "25:00", KeepDays: 14}, false},
		{"keep 0", Settings{KeepDays: 0}, false},
	} {
		got, err := e.m.SetSettings(ctx, tc.in)
		if (err == nil) != tc.ok {
			t.Errorf("%s: err %v", tc.name, err)
			continue
		}
		if err != nil && !errors.Is(err, ErrSettings) {
			t.Errorf("%s: %v is not ErrSettings", tc.name, err)
		}
		if tc.ok && tc.in.Dir != "" && got.Dir != tc.in.Dir {
			t.Errorf("%s: dir %q", tc.name, got.Dir)
		}
	}
	s, _ := e.m.Settings(ctx)
	if s.At != "03:30" || s.KeepDays != 30 || !strings.HasPrefix(s.Dir, other) {
		t.Errorf("stored %+v", s)
	}
}

func TestDue(t *testing.T) {
	loc := time.UTC
	at := func(h, m int) time.Time { return time.Date(2026, 12, 13, h, m, 0, 0, loc) }
	for _, tc := range []struct {
		name     string
		schedule string
		last     time.Time
		now      time.Time
		want     bool
	}{
		{"no schedule", "", time.Time{}, at(4, 0), false},
		{"before the time", "03:00", time.Time{}, at(2, 59), false},
		{"at the time, never tried", "03:00", time.Time{}, at(3, 0), true},
		{"later that day, tried yesterday", "03:00", at(3, 0).AddDate(0, 0, -1), at(9, 0), true},
		{"tried today", "03:00", at(3, 0), at(9, 0), false},
		{"tried before the time today", "03:00", at(2, 0), at(3, 1), true},
		{"bad time", "3am", time.Time{}, at(9, 0), false},
	} {
		if got := Due(tc.schedule, tc.last, tc.now); got != tc.want {
			t.Errorf("%s: Due = %v", tc.name, got)
		}
	}
}

// The schedule runs one backup a day, and records a failure.
func TestTick(t *testing.T) {
	e := newEnv(t)
	e.m.Tick(ctx) // no schedule
	if ls, _ := e.m.List(ctx); len(ls) != 0 {
		t.Fatal("backup without a schedule")
	}
	e.m.DB.SetMeta(ctx, map[string]string{keyAt: "02:00"})
	e.m.Tick(ctx)
	e.now = e.now.Add(time.Minute)
	e.m.Tick(ctx)
	if ls, _ := e.m.List(ctx); len(ls) != 1 || !ls[0].Schedule {
		t.Fatalf("after two ticks: %+v", ls)
	}
	// The next day, the backup directory cannot be written.
	e.now = e.now.Add(24 * time.Hour)
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o600)
	e.m.DB.SetMeta(ctx, map[string]string{keyDir: file})
	e.m.Tick(ctx)
	if s, _ := e.m.Settings(ctx); s.LastError == "" {
		t.Error("failure not recorded")
	}
}
