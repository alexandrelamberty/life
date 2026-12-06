package exportfmt

import (
	"bytes"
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

// attach stores bytes and an attachment row for an item.
func attach(t *testing.T, db *store.DB, bs *blobs.Store, owner, name, data string) *model.Attachment {
	t.Helper()
	sum, size, err := bs.Put(strings.NewReader(data), "")
	if err != nil {
		t.Fatal(err)
	}
	a := &model.Attachment{ID: model.NewID(), OwnerID: owner, Filename: name, MIME: "image/png", Size: size,
		SHA256: sum, Created: model.Timestamp{Time: time.Date(2026, 11, 23, 18, 0, 0, 0, time.UTC)}}
	if err := db.Update(ctx, func(tx *store.Tx) error { return tx.PutAttachment(a) }); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAttachmentsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	src, dst := openDB(t, filepath.Join(dir, "src")), openDB(t, filepath.Join(dir, "dst"))
	srcFiles, dstFiles := blobs.New(filepath.Join(dir, "src-blobs"), 0), blobs.New(filepath.Join(dir, "dst-blobs"), 0)
	_, it := seed(t, src)
	one := attach(t, src, srcFiles, it.ID, "map.png", "PNG map")
	attach(t, src, srcFiles, it.ID, "copy.png", "PNG map") // the same bytes: one file
	gone := attach(t, src, srcFiles, it.ID, "old.png", "old")
	if err := src.Update(ctx, func(tx *store.Tx) error { return tx.DeleteAttachment(gone.ID) }); err != nil {
		t.Fatal(err)
	}

	out1, out2 := filepath.Join(dir, "out1"), filepath.Join(dir, "out2")
	m, err := Export(ctx, src, out1, time.Now(), Files{Blobs: srcFiles})
	if err != nil {
		t.Fatal(err)
	}
	if m.Counts["attachments"] != 2 || len(m.MissingFiles) != 0 || m.Format != 2 {
		t.Fatalf("manifest %+v", m)
	}
	tree := readTree(t, out1)
	if tree["attachments/"+one.SHA256] != "PNG map" {
		t.Fatalf("file missing; have %v", keys(tree))
	}
	if _, ok := tree["attachments/"+gone.SHA256]; ok {
		t.Fatal("a deleted attachment's file was exported")
	}

	rep, err := Import(ctx, dst, out1, false, dstFiles)
	if err != nil || rep.Conflicts() || rep.Counts[ActAdd] != 4 { // notebook, item, 2 attachments
		t.Fatalf("import %v, %v", rep.Counts, err)
	}
	if err := dstFiles.Verify(one.SHA256); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, dst, `SELECT count(*) FROM outbox WHERE entity = 'attachment'`); n != 2 {
		t.Fatalf("outbox rows for attachments = %d", n)
	}
	if _, err := Export(ctx, dst, out2, time.Now().Add(time.Hour), Files{Blobs: dstFiles}); err != nil {
		t.Fatal(err)
	}
	if d := diffTrees(readTree(t, out1), readTree(t, out2)); len(d) > 0 {
		t.Fatalf("exports differ:\n%s", strings.Join(d, "\n"))
	}
	rep, err = Import(ctx, dst, out1, false, dstFiles)
	if err != nil || rep.Conflicts() || rep.Counts[ActSame] != 4 {
		t.Fatalf("second import %v, %v", rep.Counts, err)
	}
}

func countRows(t *testing.T, db *store.DB, q string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestExportReportsMissingFiles(t *testing.T) {
	dir := t.TempDir()
	db := openDB(t, dir)
	bs := blobs.New(filepath.Join(dir, "blobs"), 0)
	_, it := seed(t, db)
	here := attach(t, db, bs, it.ID, "here.png", "here")
	away := attach(t, db, bs, it.ID, "away.png", "away")
	os.Remove(bs.Path(away.SHA256)) // never downloaded

	var fetched []string
	fetch := func(_ context.Context, sum string) error {
		fetched = append(fetched, sum)
		return errors.New("offline")
	}
	m, err := Export(ctx, db, filepath.Join(dir, "out"), time.Now(), Files{Blobs: bs, Fetch: fetch})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.MissingFiles) != 1 || m.MissingFiles[0] != away.SHA256 || len(fetched) != 1 {
		t.Fatalf("missing %v, fetched %v", m.MissingFiles, fetched)
	}
	_ = here

	// A fetch that works fills the gap.
	fetch = func(_ context.Context, sum string) error {
		_, _, err := bs.Put(strings.NewReader("away"), sum)
		return err
	}
	m, err = Export(ctx, db, filepath.Join(dir, "out"), time.Now(), Files{Blobs: bs, Fetch: fetch})
	if err != nil || len(m.MissingFiles) != 0 {
		t.Fatalf("after fetch: %+v, %v", m, err)
	}
}

func TestImportAttachmentProblems(t *testing.T) {
	dir := t.TempDir()
	src := openDB(t, filepath.Join(dir, "src"))
	bs := blobs.New(filepath.Join(dir, "blobs"), 0)
	_, it := seed(t, src)
	a := attach(t, src, bs, it.ID, "map.png", "PNG map")
	out := filepath.Join(dir, "out")
	if _, err := Export(ctx, src, out, time.Now(), Files{Blobs: bs}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(out, attachmentsDir, a.SHA256)

	cases := []struct {
		name   string
		setup  func(t *testing.T, dst *store.DB, dstFiles *blobs.Store) *blobs.Store
		kind   string
		detail string
	}{
		{"no blob store", func(*testing.T, *store.DB, *blobs.Store) *blobs.Store { return nil }, ActSkip, "does not store"},
		{"file missing", func(t *testing.T, _ *store.DB, f *blobs.Store) *blobs.Store {
			b, _ := os.ReadFile(file)
			os.Remove(file)
			t.Cleanup(func() { os.WriteFile(file, b, 0o600) })
			return f
		}, ActSkip, "not in the archive"},
		{"file damaged", func(t *testing.T, _ *store.DB, f *blobs.Store) *blobs.Store {
			b, _ := os.ReadFile(file)
			os.WriteFile(file, bytes.ToUpper(b), 0o600)
			t.Cleanup(func() { os.WriteFile(file, b, 0o600) })
			return f
		}, ActSkip, "damaged"},
		{"different local row", func(t *testing.T, dst *store.DB, f *blobs.Store) *blobs.Store {
			other := *a
			other.Filename = "renamed.png"
			if err := dst.Update(ctx, func(tx *store.Tx) error { return tx.PutAttachment(&other) }); err != nil {
				t.Fatal(err)
			}
			return f
		}, ActConflict, "differs"},
		{"deleted locally", func(t *testing.T, dst *store.DB, f *blobs.Store) *blobs.Store {
			b := *a
			err := dst.Update(ctx, func(tx *store.Tx) error {
				if err := tx.PutAttachment(&b); err != nil {
					return err
				}
				return tx.DeleteAttachment(b.ID)
			})
			if err != nil {
				t.Fatal(err)
			}
			return f
		}, ActConflict, "deleted locally"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := t.TempDir()
			dst := openDB(t, d)
			files := c.setup(t, dst, blobs.New(filepath.Join(d, "blobs"), 0))
			rep, err := Import(ctx, dst, out, false, files)
			if err != nil {
				t.Fatal(err)
			}
			var got *Action
			for i := range rep.Actions {
				if rep.Actions[i].Entity == "attachment" {
					got = &rep.Actions[i]
				}
			}
			if got == nil || got.Kind != c.kind || !strings.Contains(got.Detail, c.detail) {
				t.Fatalf("action %+v, want %s …%s…", got, c.kind, c.detail)
			}
			if !rep.Conflicts() {
				t.Fatal("not reported as a conflict (exit code 1)")
			}
		})
	}
}
