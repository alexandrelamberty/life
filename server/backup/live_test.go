package backup

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"life/core/model"
	"life/core/store"
	"life/core/syncapi"
	"life/server/auth"
)

// swap is a backup.Swap over the env's database.
type swap struct {
	t       *testing.T
	db      *store.DB
	gate    chan struct{} // nil = Pause returns at once
	paused  int
	resumed int
}

func (s *swap) Pause() *store.DB {
	if s.gate != nil {
		<-s.gate
	}
	s.paused++
	return s.db
}

func (s *swap) Resume(db *store.DB) {
	s.resumed++
	s.db = db
	if db != nil {
		s.t.Cleanup(func() { db.Close() })
	}
}

func (e *env) note(title string) string {
	e.t.Helper()
	old, err := e.db.Item(ctx, e.owner)
	if err != nil {
		e.t.Fatal(err)
	}
	m, _ := model.NewMeta(model.TypeNote)
	it := &model.Item{ID: model.NewID(), Type: model.TypeNote, Title: title, CollectionID: old.CollectionID, Tags: []string{},
		Links: []model.Ref{}, Meta: m, Extra: map[string]any{}, SchemaVer: model.SchemaVersion, Created: model.Now(), Updated: model.Now()}
	if err := e.db.ServerUpdate(ctx, func(tx *store.Tx) error { return tx.PutItem(it) }); err != nil {
		e.t.Fatal(err)
	}
	return it.ID
}

func TestRestoreLive(t *testing.T) {
	e := newEnv(t)
	sum := e.attach("kept", true)
	info, err := e.m.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := e.db.Epoch(ctx)

	// After the backup: a note, a device, a revoked device, other settings,
	// and the attachment file lost.
	after := e.note("After")
	var tablet, phone *store.Device
	e.db.ServerUpdate(ctx, func(tx *store.Tx) error {
		_, h := auth.NewToken()
		tablet, _ = tx.CreateDevice("tablet", h, "app")
		_, h = auth.NewToken()
		phone, _ = tx.CreateDevice("phone", h, "app")
		return nil
	})
	if _, err := e.db.RevokeDevice(ctx, phone.ID); err != nil {
		t.Fatal(err)
	}
	set, _ := e.m.Settings(ctx)
	set.KeepDays = 30
	if _, err := e.m.SetSettings(ctx, set); err != nil {
		t.Fatal(err)
	}
	e.blobs.Remove(sum)

	sw := &swap{t: t, db: e.db}
	if err := e.m.StartRestore(ctx, info.Name, sw); err != nil {
		t.Fatal(err)
	}
	e.m.Wait()
	st := e.m.RestoreStatus()
	if st == nil || st.State != syncapi.RestoreDone || st.Error != "" || st.Files != 1 || st.Epoch == "" || st.Epoch == before || st.Finished == nil {
		t.Fatalf("status %+v", st)
	}
	if sw.paused != 1 || sw.resumed != 1 || sw.db == nil || e.m.db() != sw.db {
		t.Fatalf("swap paused %d resumed %d db %v", sw.paused, sw.resumed, sw.db)
	}
	db := sw.db
	if epoch, _ := db.Epoch(ctx); epoch != st.Epoch {
		t.Errorf("epoch %s, status says %s", epoch, st.Epoch)
	}
	if _, err := db.Item(ctx, e.owner); err != nil {
		t.Errorf("note from the backup: %v", err)
	}
	if _, err := db.Item(ctx, after); err == nil {
		t.Error("note made after the backup is still there")
	}
	ds, _ := db.Devices(ctx)
	got := map[string]bool{}
	for _, d := range ds {
		got[d.ID] = d.Revoked
	}
	if revoked, ok := got[tablet.ID]; !ok || revoked {
		t.Errorf("tablet paired after the backup: present %v revoked %v", ok, revoked)
	}
	if revoked, ok := got[phone.ID]; !ok || !revoked {
		t.Errorf("phone revoked after the backup: present %v revoked %v", ok, revoked)
	}
	if s, _ := e.m.Settings(ctx); s.KeepDays != 30 || s.Last != info.Name {
		t.Errorf("settings not kept: %+v", s)
	}
	if has, _ := e.blobs.Has(sum); !has {
		t.Error("attachment file not copied back")
	}
	matches, _ := filepath.Glob(e.m.Cfg.DBPath() + ".before-restore-*")
	if len(matches) == 0 {
		t.Error("previous database not kept")
	}
	if _, err := os.Stat(Staged(e.m.Cfg)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("staged copy left: %v", err)
	}
}

func TestRestoreLiveRefused(t *testing.T) {
	e := newEnv(t)
	info, err := e.m.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := e.db.Epoch(ctx)
	sw := &swap{t: t, db: e.db}

	if err := e.m.StartRestore(ctx, "20990101T000000Z", sw); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unknown backup: %v", err)
	}
	if err := e.m.StartRestore(ctx, "../x", sw); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("not a name: %v", err)
	}
	if e.m.RestoreStatus() != nil {
		t.Error("status after refused starts")
	}

	// A busy restore refuses a second one.
	sw.gate = make(chan struct{})
	if err := e.m.StartRestore(ctx, info.Name, sw); err != nil {
		t.Fatal(err)
	}
	if err := e.m.StartRestore(ctx, info.Name, sw); !errors.Is(err, ErrBusy) {
		t.Errorf("second restore: %v, want ErrBusy", err)
	}
	if st := e.m.RestoreStatus(); st == nil || st.State != syncapi.RestoreRunning {
		t.Errorf("status while running: %+v", st)
	}
	close(sw.gate)
	e.m.Wait()
	sw.gate = nil
	db := sw.db
	before, _ = db.Epoch(ctx)

	// A backup that fails to open changes nothing and never pauses the server.
	dir, _, _ := e.m.Find(ctx, info.Name)
	os.WriteFile(filepath.Join(dir, "lifed.db"), []byte("not a database"), 0o600)
	paused := sw.paused
	if err := e.m.StartRestore(ctx, info.Name, sw); err != nil {
		t.Fatal(err)
	}
	e.m.Wait()
	st := e.m.RestoreStatus()
	if st.State != syncapi.RestoreFailed || st.Error == "" || st.Epoch != "" {
		t.Errorf("status %+v", st)
	}
	if sw.paused != paused || sw.db != db {
		t.Error("a failed check paused the server")
	}
	if epoch, err := db.Epoch(ctx); err != nil || epoch != before {
		t.Errorf("epoch %s (%v), want %s", epoch, err, before)
	}
	if _, err := os.Stat(Staged(e.m.Cfg)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("staged copy left: %v", err)
	}
}

func TestWriteTar(t *testing.T) {
	e := newEnv(t)
	sum := e.attach("one", true)
	e.attach("lost", false)
	info, err := e.m.Run(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := e.m.WriteTar(ctx, info.Name, &buf); err != nil {
		t.Fatal(err)
	}
	var names []string
	tr := tar.NewReader(&buf)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, h.Name)
	}
	sort.Strings(names)
	want := []string{"blobs/" + sum[:2] + "/" + sum[2:4] + "/" + sum,
		info.Name + "/blobs.txt", info.Name + "/lifed.db", info.Name + "/lifed.toml", info.Name + "/manifest.json"}
	sort.Strings(want)
	if strings.Join(names, " ") != strings.Join(want, " ") {
		t.Errorf("tar holds\n%v\nwant\n%v", names, want)
	}
	if err := e.m.WriteTar(ctx, "20990101T000000Z", io.Discard); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unknown backup: %v", err)
	}
}
