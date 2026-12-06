package exportfmt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"life/core/dav"
	"life/core/davdoc"
	"life/core/internal/itemgen"
	"life/core/model"
	"life/core/store"
)

var ctx = context.Background()

func openDB(t testing.TB, dir string) *store.DB {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(ctx, filepath.Join(dir, "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// readTree returns every file under dir (except .git) by relative path, with
// exported_at blanked in the manifest (decision 0009).
func readTree(t testing.TB, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel := relPath(dir, p)
		if rel == manifestName {
			var m Manifest
			if err := json.Unmarshal(b, &m); err != nil {
				return err
			}
			m.ExportedAt = ""
			b, _ = json.Marshal(m)
		}
		out[rel] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func diffTrees(a, b map[string]string) []string {
	var d []string
	for k, v := range a {
		if w, ok := b[k]; !ok {
			d = append(d, "only in first: "+k)
		} else if v != w {
			d = append(d, "differs: "+k+"\n--- first\n"+v+"\n--- second\n"+w)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			d = append(d, "only in second: "+k)
		}
	}
	return d
}

func notebookGen() *rapid.Generator[*model.Collection] {
	return rapid.Custom(func(t *rapid.T) *model.Collection {
		ts := itemgen.Timestamp().Draw(t, "created")
		return &model.Collection{
			ID: itemgen.ID().Draw(t, "id"), Kind: model.KindNotebook,
			Slug:        rapid.StringMatching(`[a-z][a-z0-9-]{0,10}`).Draw(t, "slug"),
			DisplayName: "N " + itemgen.Text(15).Draw(t, "name"),
			Description: rapid.SampledFrom([]string{"", "work notes", "Été"}).Draw(t, "desc"),
			Color:       rapid.SampledFrom([]string{"", "#AA00ff"}).Draw(t, "color"),
			Created:     ts, Updated: ts, Rev: rapid.Int64Range(0, 100).Draw(t, "rev"),
		}
	})
}

// The Done-when test of M1: database → export → import into an empty
// database → export again gives identical files (section 10).
//
// Each case opens two databases; the race detector makes the pure-Go SQLite
// about ten times slower, so a -race run tries 20 cases (a new random seed
// every run) unless -rapid.checks is given.
func TestExportImportRoundTrip(t *testing.T) {
	if f := flag.Lookup("rapid.checks"); raceEnabled && f != nil && f.Value.String() == f.DefValue {
		f.Value.Set("20")
		defer f.Value.Set(f.DefValue)
	}
	base := t.TempDir()
	n := 0
	rapid.Check(t, func(rt *rapid.T) {
		n++
		dir := filepath.Join(base, "run", string(rune('a'+n%26))+time.Now().Format("150405.000000000"))
		db1 := openDB(t, filepath.Join(dir, "db1"))
		db2 := openDB(t, filepath.Join(dir, "db2"))

		var nbs []*model.Collection
		slugs := map[string]bool{}
		for _, nb := range rapid.SliceOfN(notebookGen(), 1, 3).Draw(rt, "notebooks") {
			if !slugs[nb.Slug] {
				slugs[nb.Slug] = true
				nbs = append(nbs, nb)
			}
		}
		var items []*model.Item
		for i := rapid.IntRange(0, 12).Draw(rt, "n"); i > 0; i-- {
			nb := rapid.SampledFrom(nbs).Draw(rt, "nb")
			items = append(items, itemgen.Item(nb.ID).Draw(rt, "item"))
		}
		err := db1.Update(ctx, func(tx *store.Tx) error {
			for _, nb := range nbs {
				if err := tx.PutCollection(nb); err != nil {
					return err
				}
			}
			for _, it := range items {
				if err := tx.PutItem(it); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			rt.Fatal(err)
		}

		exp1, exp2 := filepath.Join(dir, "exp1"), filepath.Join(dir, "exp2")
		m1, err := Export(ctx, db1, exp1, time.Now(), Files{})
		if err != nil {
			rt.Fatal(err)
		}
		if m1.Counts["items"] != len(items) || m1.Counts["notebooks"] != len(nbs) {
			rt.Fatalf("counts %v, want %d items %d notebooks", m1.Counts, len(items), len(nbs))
		}
		rep, err := Import(ctx, db2, exp1, false, nil)
		if err != nil {
			rt.Fatal(err)
		}
		if rep.Counts[ActAdd] != len(items)+len(nbs) || rep.Conflicts() {
			rt.Fatalf("import report %v", rep.Counts)
		}
		if _, err := Export(ctx, db2, exp2, time.Now().Add(time.Hour), Files{}); err != nil {
			rt.Fatal(err)
		}
		if d := diffTrees(readTree(t, exp1), readTree(t, exp2)); len(d) > 0 {
			rt.Fatalf("exports differ:\n%s", strings.Join(d, "\n"))
		}
		// Importing the same archive again changes nothing.
		rep, err = Import(ctx, db2, exp1, false, nil)
		if err != nil || rep.Counts[ActSame] != len(items)+len(nbs) || rep.Conflicts() {
			rt.Fatalf("second import: %v %v", rep.Counts, err)
		}
		os.RemoveAll(dir)
	})
}

func seed(t *testing.T, db *store.DB) (*model.Collection, *model.Item) {
	t.Helper()
	now := model.Timestamp{Time: time.Date(2026, 11, 23, 18, 20, 0, 0, time.UTC)}
	nb := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: "inbox", DisplayName: "Inbox", Created: now, Updated: now}
	it := &model.Item{ID: model.NewID(), Type: model.TypeNote, Title: "Été à Paris", CollectionID: nb.ID, Tags: []string{}, Links: []model.Ref{},
		Meta: &model.NoteMeta{}, Extra: map[string]any{}, Body: "text", SchemaVer: 1, Created: now, Updated: now}
	err := db.Update(ctx, func(tx *store.Tx) error {
		if err := tx.PutCollection(nb); err != nil {
			return err
		}
		return tx.PutItem(it)
	})
	if err != nil {
		t.Fatal(err)
	}
	return nb, it
}

func TestExportLayout(t *testing.T) {
	dir := t.TempDir()
	db := openDB(t, dir)
	_, it := seed(t, db)
	if _, err := db.Exec(`INSERT INTO collections(id, kind, slug, display_name, components, created, updated)
		VALUES (?, 'calendar', 'work', 'Work', '["VEVENT"]', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z')`, model.NewID()); err != nil {
		t.Fatal(err)
	}
	raw := "BEGIN:VCALENDAR\r\nX-ODD:kept\r\nEND:VCALENDAR\r\n"
	if _, err := db.Exec(`INSERT INTO dav_objects(id, collection_id, href, uid, component, raw, etag, created, updated)
		SELECT ?, id, 'u1.ics', 'u1', 'VEVENT', ?, '"x"', created, updated FROM collections WHERE slug = 'work'`, model.NewID(), raw); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "export")
	if _, err := Export(ctx, db, out, time.Now(), Files{}); err != nil {
		t.Fatal(err)
	}
	tree := readTree(t, out)
	itemPath := "items/note/2026/" + it.ID + "--ete-a-paris.md"
	for _, p := range []string{manifestName, "notebooks/inbox/collection.json", itemPath, "calendars/work/collection.json", "calendars/work/u1.ics"} {
		if _, ok := tree[p]; !ok {
			t.Errorf("missing %s; have %v", p, keys(tree))
		}
	}
	if tree["calendars/work/u1.ics"] != raw {
		t.Error("DAV object not byte for byte")
	}
	if !strings.Contains(tree[itemPath], "created: 2026-11-23T18:20:00.000Z\n") {
		t.Errorf("item not in UTC:\n%s", tree[itemPath])
	}
	// This DAV object has no component: it is reported, not imported.
	rep, err := Import(ctx, openDB(t, t.TempDir()), out, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Counts[ActSkip] != 1 || !rep.Conflicts() || !strings.Contains(rep.Actions[len(rep.Actions)-1].Detail, "not a valid object") {
		t.Errorf("counts %v %+v", rep.Counts, rep.Actions)
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestImportDryRunAndConflicts(t *testing.T) {
	dir := t.TempDir()
	src := openDB(t, filepath.Join(dir, "a"))
	_, it := seed(t, src)
	out := filepath.Join(dir, "export")
	if _, err := Export(ctx, src, out, time.Now(), Files{}); err != nil {
		t.Fatal(err)
	}

	dst := openDB(t, filepath.Join(dir, "b"))
	rep, err := Import(ctx, dst, out, true, nil)
	if err != nil || rep.Counts[ActAdd] != 2 {
		t.Fatalf("dry run: %v %v", rep.Counts, err)
	}
	if _, err := dst.Item(ctx, it.ID); !errors.Is(err, store.ErrNotFound) {
		t.Error("dry run wrote the item")
	}
	if ob, _ := dst.Outbox(ctx); len(ob) != 0 {
		t.Error("dry run wrote the outbox")
	}

	if _, err := Import(ctx, dst, out, false, nil); err != nil {
		t.Fatal(err)
	}
	if ob, _ := dst.Outbox(ctx); len(ob) != 2 {
		t.Errorf("outbox rows = %d, want notebook + item", len(ob))
	}
	// Change the local copy: the archive's version is reported, not applied.
	local, _ := dst.Item(ctx, it.ID)
	local.Body = "edited locally"
	local.Updated = model.Now()
	if err := dst.Update(ctx, func(tx *store.Tx) error { return tx.PutItem(local) }); err != nil {
		t.Fatal(err)
	}
	rep, err = Import(ctx, dst, out, false, nil)
	if err != nil || rep.Counts[ActConflict] != 1 || !rep.Conflicts() {
		t.Fatalf("conflict import: %v %v", rep.Counts, err)
	}
	if got, _ := dst.Item(ctx, it.ID); got.Body != "edited locally" {
		t.Error("local change overwritten")
	}
	// A locally deleted item is a conflict too.
	if err := dst.Update(ctx, func(tx *store.Tx) error { return tx.DeleteItem(it.ID, model.Now()) }); err != nil {
		t.Fatal(err)
	}
	rep, _ = Import(ctx, dst, out, false, nil)
	if rep.Counts[ActConflict] != 1 {
		t.Errorf("deleted: %v", rep.Actions)
	}
}

func TestExportDirRules(t *testing.T) {
	dir := t.TempDir()
	db := openDB(t, dir)
	seed(t, db)
	other := filepath.Join(dir, "other")
	os.MkdirAll(other, 0o700)
	os.WriteFile(filepath.Join(other, "keep.txt"), []byte("x"), 0o600)
	if _, err := Export(ctx, db, other, time.Now(), Files{}); !errors.Is(err, ErrNotExportDir) {
		t.Errorf("non-export dir: %v", err)
	}
	out := filepath.Join(dir, "export")
	if _, err := Export(ctx, db, out, time.Now(), Files{}); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(out, "items", "note", "1999", "stale.md")
	os.MkdirAll(filepath.Dir(stale), 0o700)
	os.WriteFile(stale, []byte("old"), 0o600)
	os.MkdirAll(filepath.Join(out, ".git"), 0o700)
	os.WriteFile(filepath.Join(out, ".git", "HEAD"), []byte("ref"), 0o600)
	if _, err := Export(ctx, db, out, time.Now(), Files{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("stale file kept")
	}
	if _, err := os.Stat(filepath.Join(out, ".git", "HEAD")); err != nil {
		t.Error(".git removed")
	}
	if _, err := Import(ctx, db, other, true, nil); err == nil {
		t.Error("import of a non-export accepted")
	}
	os.WriteFile(filepath.Join(other, manifestName), []byte(`{"format": 3}`), 0o600)
	if _, err := Import(ctx, db, other, true, nil); err == nil || !strings.Contains(err.Error(), "format 3") {
		t.Errorf("newer format: %v", err)
	}
}

func TestGitCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	t.Setenv("GIT_AUTHOR_NAME", "test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	db := openDB(t, dir)
	_, it := seed(t, db)
	out := filepath.Join(dir, "export")
	export := func() bool {
		t.Helper()
		m, err := Export(ctx, db, out, time.Now(), Files{})
		if err != nil {
			t.Fatal(err)
		}
		done, err := Commit(ctx, out, m)
		if err != nil {
			t.Fatal(err)
		}
		return done
	}
	if !export() {
		t.Error("first export not committed")
	}
	time.Sleep(2 * time.Millisecond)
	if export() {
		t.Error("export without changes committed")
	}
	it.Body = "changed"
	if err := db.Update(ctx, func(tx *store.Tx) error { return tx.PutItem(it) }); err != nil {
		t.Fatal(err)
	}
	if !export() {
		t.Error("changed export not committed")
	}
	log, err := exec.Command("git", "-C", out, "log", "--oneline").Output()
	if err != nil || bytes.Count(log, []byte("\n")) != 2 {
		t.Errorf("git log: %s %v", log, err)
	}
}

// Events and contacts survive export → import into an empty database →
// export byte for byte; a second import finds them all the same, and a local
// edit is a conflict.
func TestImportDav(t *testing.T) {
	dir := t.TempDir()
	src := openDB(t, filepath.Join(dir, "a"))
	seed(t, src)
	ds := &dav.Service{DB: src, Zone: "Europe/Brussels"}
	summary, name := "Dentist", "Ann Lee"
	ev, err := ds.Create(ctx, davdoc.Event, "", davdoc.Fields{Summary: &summary,
		Start: &davdoc.When{Year: 2026, Month: 12, Day: 8, Hour: 14, HasTime: true, Zone: "Europe/Brussels"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ds.Create(ctx, davdoc.Contact, "", davdoc.Fields{Summary: &name}); err != nil {
		t.Fatal(err)
	}
	out1 := filepath.Join(dir, "export1")
	if _, err := Export(ctx, src, out1, time.Now(), Files{}); err != nil {
		t.Fatal(err)
	}

	dst := openDB(t, filepath.Join(dir, "b"))
	rep, err := Import(ctx, dst, out1, false, nil)
	if err != nil || rep.Conflicts() || rep.Counts[ActAdd] != 6 { // 3 collections, 1 item, 2 objects
		t.Fatalf("import: %v %+v", err, rep)
	}
	out2 := filepath.Join(dir, "export2")
	if _, err := Export(ctx, dst, out2, time.Now(), Files{}); err != nil {
		t.Fatal(err)
	}
	if d := diffTrees(readTree(t, out1), readTree(t, out2)); len(d) > 0 {
		t.Errorf("round trip differs: %v", d)
	}
	if ob, _ := dst.Outbox(ctx); len(ob) != 6 {
		t.Errorf("outbox rows = %d, want 6", len(ob))
	}

	rep, _ = Import(ctx, dst, out1, false, nil)
	if rep.Counts[ActSame] != 6 || rep.Conflicts() {
		t.Errorf("second import: %v", rep.Counts)
	}
	cals, _ := dst.Collections(ctx, model.KindCalendar)
	local, err := dst.DavObject(ctx, cals[0].ID, ev.Href)
	if err != nil {
		t.Fatal(err)
	}
	local.Raw = strings.Replace(local.Raw, "SUMMARY:Dentist", "SUMMARY:Moved", 1)
	if err := dst.Update(ctx, func(tx *store.Tx) error { return tx.PutDavObject(local) }); err != nil {
		t.Fatal(err)
	}
	rep, _ = Import(ctx, dst, out1, false, nil)
	if rep.Counts[ActConflict] != 1 {
		t.Errorf("edited: %+v", rep.Actions)
	}

	// Same UID at another href: a conflict, not a second copy.
	ics, _ := os.ReadFile(filepath.Join(out1, "calendars", "personal", ev.Href))
	os.WriteFile(filepath.Join(out1, "calendars", "personal", "copy.ics"), ics, 0o600)
	rep, _ = Import(ctx, dst, out1, true, nil)
	var copyAct Action
	for _, a := range rep.Actions {
		if strings.HasSuffix(a.Path, "copy.ics") {
			copyAct = a
		}
	}
	if copyAct.Kind != ActConflict || !strings.Contains(copyAct.Detail, "UID") {
		t.Errorf("copy: %+v", copyAct)
	}
}
