package radicale

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"life/core/model"
	"life/core/store"
)

var ctx = context.Background()

const fixture = "../../../testdata/radicale/collection-root/me"

func openDB(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// copyFixture copies the fixture so a test can change it.
func copyFixture(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "me")
	err := filepath.WalkDir(fixture, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(fixture, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func changes(t *testing.T, db *store.DB) (dav, coll int) {
	t.Helper()
	db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE entity = 'dav'), count(*) FILTER (WHERE entity = 'collection') FROM changes`).
		Scan(&dav, &coll)
	return
}

func byslug(rep *Report) map[string]*CollectionReport {
	m := map[string]*CollectionReport{}
	for _, c := range rep.Collections {
		m[c.Slug] = c
	}
	return m
}

func TestImport(t *testing.T) {
	db := openDB(t)
	rejects := filepath.Join(t.TempDir(), "import-rejects")
	rep, err := Import(ctx, db, fixture, Options{RejectsDir: rejects})
	if err != nil {
		t.Fatal(err)
	}
	cs := byslug(rep)
	if len(rep.Skipped) != 1 || !strings.HasPrefix(rep.Skipped[0], "README") {
		t.Errorf("skipped: %v", rep.Skipped)
	}
	if c := cs["notes"]; c.Action != "skipped" || !strings.Contains(c.Reason, "1 files") {
		t.Errorf("notes: %+v", c)
	}
	p := cs["personal"]
	if p.Action != "created" || p.Added != 3 || len(p.Rejected) != 3 {
		t.Fatalf("personal: %+v", p)
	}
	reasons := map[string]string{}
	for _, r := range p.Rejected {
		reasons[r.File] = r.Reason
	}
	for file, want := range map[string]string{
		"broken.ics":  "invalid object",
		"event2.ics":  "already used by event.ics",
		"journal.ics": "takes VEVENT, VTODO",
	} {
		if !strings.Contains(reasons[file], want) {
			t.Errorf("%s: reason %q, want %q", file, reasons[file], want)
		}
		// Rejects are copied with their reason, never dropped.
		orig, _ := os.ReadFile(filepath.Join(fixture, "personal", file))
		copied, err := os.ReadFile(filepath.Join(rejects, "personal", file))
		if err != nil || string(copied) != string(orig) {
			t.Errorf("%s: copy %v", file, err)
		}
		if r, _ := os.ReadFile(filepath.Join(rejects, "personal", file+".reason.txt")); !strings.Contains(string(r), want) {
			t.Errorf("%s: reason file %q", file, r)
		}
	}
	if rep.Rejects() != 3 || rep.RejectsDir != rejects {
		t.Errorf("rejects %d in %q", rep.Rejects(), rep.RejectsDir)
	}
	if c := cs["contacts"]; c.Action != "created" || c.Added != 2 || len(c.Rejected) != 0 {
		t.Errorf("contacts: %+v", c)
	}
	if c := cs["jtx"]; c.Action != "created" || c.Added != 1 {
		t.Errorf("jtx: %+v", c)
	}

	// Collections and their properties.
	pc, err := db.CollectionBySlug(ctx, model.KindCalendar, "personal")
	if err != nil {
		t.Fatal(err)
	}
	if pc.DisplayName != "Personal" || pc.Description != "Mine" || pc.Color != "#ff0000ff" ||
		len(pc.Components) != 2 || pc.Props["{http://apple.com/ns/ical/}calendar-order"] != "1" {
		t.Errorf("personal collection %+v", pc)
	}
	jc, _ := db.CollectionBySlug(ctx, model.KindCalendar, "jtx")
	if jc.Color != "" || jc.Props["{http://apple.com/ns/ical/}calendar-color"] != "purple" || jc.Props["X:unknown-prefix"] != "kept" {
		t.Errorf("jtx collection %+v", jc)
	}
	if _, err := db.CollectionBySlug(ctx, model.KindAddressbook, "contacts"); err != nil {
		t.Error(err)
	}

	// Raw byte for byte, one change row per object, vCard without UID.
	for _, f := range []string{"event.ics", "recurring.ics", "task.ics"} {
		o, err := db.DavObject(ctx, pc.ID, f)
		if err != nil {
			t.Fatal(err)
		}
		want, _ := os.ReadFile(filepath.Join(fixture, "personal", f))
		if o.Raw != string(want) {
			t.Errorf("%s changed on import", f)
		}
	}
	book, _ := db.CollectionBySlug(ctx, model.KindAddressbook, "contacts")
	if ann, err := db.DavObject(ctx, book.ID, "ann.vcf"); err != nil || ann.UID != "ann" {
		t.Errorf("vCard without UID: %v %+v", err, ann)
	}
	dav, coll := changes(t, db)
	if dav != 6 || coll != 3 {
		t.Errorf("changes: %d dav, %d collection; want 6, 3", dav, coll)
	}

	// Idempotent: a second run changes nothing.
	rep2, err := Import(ctx, db, fixture, Options{RejectsDir: filepath.Join(t.TempDir(), "r2")})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range rep2.Collections {
		if c.Action == "skipped" {
			continue
		}
		if c.Action != "unchanged" || c.Added+c.Updated != 0 {
			t.Errorf("second run, %s: %+v", c.Slug, c)
		}
	}
	if d2, c2 := changes(t, db); d2 != dav || c2 != coll {
		t.Errorf("second run wrote changes: %d %d", d2, c2)
	}
}

func TestImportReportsDifferences(t *testing.T) {
	db := openDB(t)
	dir := copyFixture(t)
	if _, err := Import(ctx, db, dir, Options{RejectsDir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	// Radicale changed one object, lost another, and the calendar's name.
	task := filepath.Join(dir, "personal", "task.ics")
	b, _ := os.ReadFile(task)
	os.WriteFile(task, []byte(strings.Replace(string(b), "Pay rent", "Pay the rent", 1)), 0o644)
	os.Remove(filepath.Join(dir, "personal", "recurring.ics"))
	props := filepath.Join(dir, "personal", ".Radicale.props")
	b, _ = os.ReadFile(props)
	os.WriteFile(props, []byte(strings.Replace(string(b), `"Personal"`, `"Private"`, 1)), 0o644)

	rep, err := Import(ctx, db, dir, Options{RejectsDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	p := byslug(rep)["personal"]
	if p.Action != "updated" || p.Updated != 1 || p.UpdatedHrefs[0] != "task.ics" || p.Unchanged != 1 {
		t.Errorf("personal: %+v", p)
	}
	if len(p.OnlyInLifed) != 1 || p.OnlyInLifed[0] != "recurring.ics" {
		t.Errorf("only in lifed: %v", p.OnlyInLifed)
	}
	c, _ := db.CollectionBySlug(ctx, model.KindCalendar, "personal")
	o, _ := db.DavObject(ctx, c.ID, "task.ics")
	if c.DisplayName != "Private" || !strings.Contains(o.Raw, "Pay the rent") {
		t.Errorf("not updated: %q %q", c.DisplayName, o.Raw)
	}
	// Objects missing from Radicale are kept, not deleted.
	if _, err := db.DavObject(ctx, c.ID, "recurring.ics"); err != nil {
		t.Errorf("recurring.ics: %v", err)
	}
}

func TestImportDryRunWritesNothing(t *testing.T) {
	db := openDB(t)
	rejects := filepath.Join(t.TempDir(), "rejects")
	rep, err := Import(ctx, db, fixture, Options{DryRun: true, RejectsDir: rejects})
	if err != nil {
		t.Fatal(err)
	}
	p := byslug(rep)["personal"]
	if !rep.DryRun || p.Added != 3 || len(p.Rejected) != 3 || rep.RejectsDir != "" {
		t.Errorf("dry run report: %+v %+v", rep, p)
	}
	if dav, coll := changes(t, db); dav+coll != 0 {
		t.Errorf("dry run wrote %d changes", dav+coll)
	}
	if _, err := os.Stat(rejects); !os.IsNotExist(err) {
		t.Errorf("dry run copied rejects: %v", err)
	}
}

func TestReadUserIgnoresRadicaleFiles(t *testing.T) {
	folders, _, err := ReadUser(fixture)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range folders {
		if f.Name == "personal" {
			names = f.Files
		}
	}
	sort.Strings(names)
	if strings.Join(names, " ") != "broken.ics event.ics event2.ics journal.ics recurring.ics task.ics" {
		t.Errorf("files: %v", names)
	}
}
