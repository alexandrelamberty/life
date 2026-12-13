package backups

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
)

var ctx = context.Background()

// client is a client database with a note and two attachments: one with
// its file, one whose file this device never downloaded.
func client(t *testing.T) (*store.DB, *blobs.Store, string) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(ctx, filepath.Join(dir, "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	bs := blobs.New(filepath.Join(dir, "blobs"), 0)
	nb := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "inbox", DisplayName: "Inbox",
		Created: model.Now(), Updated: model.Now()}
	m, _ := model.NewMeta(model.TypeNote)
	it := &model.Item{ID: model.NewID(), Type: model.TypeNote, Title: "Trip", CollectionID: nb.ID, Tags: []string{},
		Links: []model.Ref{}, Meta: m, Extra: map[string]any{}, SchemaVer: model.SchemaVersion, Created: model.Now(), Updated: model.Now()}
	var sum string
	err = db.Update(ctx, func(tx *store.Tx) error {
		if err := tx.PutCollection(nb); err != nil {
			return err
		}
		if err := tx.PutItem(it); err != nil {
			return err
		}
		for _, content := range []string{"here", "elsewhere"} {
			s := blobs.Sum([]byte(content))
			if content == "here" {
				sum = s
				if _, _, err := bs.Put(strings.NewReader(content), s); err != nil {
					return err
				}
			}
			a := &model.Attachment{ID: model.NewID(), OwnerID: it.ID, Filename: content + ".txt", MIME: "text/plain",
				Size: int64(len(content)), SHA256: s, Created: model.Now()}
			if err := tx.PutAttachment(a); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return db, bs, sum
}

func TestMakeClient(t *testing.T) {
	db, bs, sum := client(t)
	dir := filepath.Join(t.TempDir(), "backups")
	cfg := filepath.Join(t.TempDir(), "config.toml")
	now := time.Date(2026, 12, 13, 21, 0, 0, 0, time.UTC)

	// No config.toml: nothing to copy, not an error.
	info, err := Make(ctx, Options{DB: db, Blobs: bs, Dir: dir, Layout: ClientLayout, ConfigFile: cfg, Device: "laptop", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "20261213T210000Z" || info.Device != "laptop" || info.Blobs != 1 || info.MissingBlob != 1 || info.Config || info.Epoch != "" {
		t.Errorf("info %+v", info)
	}
	for _, f := range []string{"life.db", "blobs.txt", "manifest.json"} {
		if _, err := os.Stat(filepath.Join(dir, info.Name, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	if _, err := os.Stat(blobs.New(filepath.Join(dir, "blobs"), 0).Path(sum)); err != nil {
		t.Errorf("attachment file not copied: %v", err)
	}

	os.WriteFile(cfg, []byte("editor = \"vi\"\n"), 0o600)
	info2, err := Make(ctx, Options{DB: db, Blobs: bs, Dir: dir, Layout: ClientLayout, ConfigFile: cfg, Now: now.Add(time.Hour), Scheduled: true})
	if err != nil {
		t.Fatal(err)
	}
	if !info2.Config || !info2.Schedule {
		t.Errorf("second backup %+v", info2)
	}
	if all, err := List(dir); err != nil || len(all) != 2 || all[0].Name != info2.Name {
		t.Errorf("list %v %v", all, err)
	}

	// Lookup by name, by folder and by file.
	for _, ref := range []string{info.Name, filepath.Join(dir, info.Name), filepath.Join(dir, info.Name, "life.db")} {
		src, err := Lookup(dir, ref, ClientLayout)
		if err != nil || !strings.HasSuffix(src.DB, "life.db") {
			t.Errorf("lookup %s: %+v %v", ref, src, err)
		}
	}
	if _, err := Lookup(dir, "20990101T000000Z", ClientLayout); err == nil {
		t.Error("unknown name found")
	}

	// Stage: a client backup stages as a client; a server one is refused.
	src, _ := Lookup(dir, info.Name, ClientLayout)
	staged := filepath.Join(t.TempDir(), "life.db.restoring")
	if err := Stage(ctx, src, staged, store.RoleClient, false); err != nil {
		t.Fatal(err)
	}
	if err := Stage(ctx, src, staged, store.RoleServer, false); !errors.Is(err, store.ErrWrongRole) {
		t.Errorf("client backup staged as a server: %v", err)
	}
	if _, err := os.Stat(staged); !errors.Is(err, os.ErrNotExist) {
		t.Error("a failed stage left its copy")
	}
	bad := filepath.Join(t.TempDir(), "bad.db")
	os.WriteFile(bad, []byte("not a database"), 0o600)
	if err := Stage(ctx, Source{DB: bad}, staged, store.RoleClient, false); err == nil {
		t.Error("garbage staged")
	}

	// RestoreBlobs puts back what the live store lost.
	live := blobs.New(filepath.Join(t.TempDir(), "blobs"), 0)
	if n, err := RestoreBlobs(src, live); err != nil || n != 1 {
		t.Errorf("restore blobs: %d %v", n, err)
	}
}

func TestCheckSettings(t *testing.T) {
	data := t.TempDir()
	nas := filepath.Join(t.TempDir(), "nas") // absolute on every system
	for _, tc := range []struct {
		name, dir, at string
		keep          int
		ok            bool
	}{
		{"good", filepath.Join(nas, "life"), "03:30", 14, true},
		{"no schedule", filepath.Join(nas, "life"), "", 1, true},
		{"relative", "backups", "03:30", 14, false},
		{"inside the data", filepath.Join(data, "blobs", "x"), "", 14, false},
		{"the data itself", data, "", 14, false},
		{"bad time", nas, "3am", 14, false},
		{"keep 0", nas, "", 0, false},
		{"keep too long", nas, "", 3651, false},
	} {
		_, _, err := CheckSettings(tc.dir, tc.at, tc.keep, data+"/blobs", data)
		if (err == nil) != tc.ok || (err != nil && !errors.Is(err, ErrSettings)) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if dir, at, _ := CheckSettings(" "+nas+"/./life/ ", " 03:30 ", 7); dir != filepath.Join(nas, "life") || at != "03:30" {
		t.Errorf("cleaned: %q %q", dir, at)
	}
}

func TestValidName(t *testing.T) {
	for name, want := range map[string]bool{"20261213T210000Z": true, "2026-12-13": false, "../x": false, "": false} {
		if ValidName(name) != want {
			t.Errorf("%q", name)
		}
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
