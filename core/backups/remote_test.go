package backups

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"life/core/blobs"
	"life/core/shares"
	"life/core/store"
)

func TestPushPruneAndPull(t *testing.T) {
	db, bs, sum := client(t)
	dir := filepath.Join(t.TempDir(), "backups")
	now := time.Now().UTC().Truncate(time.Second)
	old, err := Make(ctx, Options{DB: db, Blobs: bs, Dir: dir, Layout: ClientLayout, Now: now.AddDate(0, 0, -20)})
	if err != nil {
		t.Fatal(err)
	}
	// A file only the old backup names.
	gone := blobs.Sum([]byte("only in the old backup"))
	os.MkdirAll(filepath.Dir(blobs.New(filepath.Join(dir, "blobs"), 0).Path(gone)), 0o700)
	os.WriteFile(blobs.New(filepath.Join(dir, "blobs"), 0).Path(gone), []byte("only in the old backup"), 0o600)
	f, _ := os.OpenFile(filepath.Join(dir, old.Name, "blobs.txt"), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(gone + "\n")
	f.Close()
	recent, err := Make(ctx, Options{DB: db, Blobs: bs, Dir: dir, Layout: ClientLayout, Now: now})
	if err != nil {
		t.Fatal(err)
	}

	share, err := shares.Open(ctx, shares.Share{Name: "nas", URL: t.TempDir()}, "")
	if err != nil {
		t.Fatal(err)
	}
	r := Remote{FS: share, Root: "life/laptop"}
	if n, err := Push(ctx, r, dir, old.Name); err != nil || n != 2 {
		t.Fatalf("push old: %d %v", n, err)
	}
	// The second backup's file is on the share already.
	if n, err := Push(ctx, r, dir, recent.Name); err != nil || n != 0 {
		t.Fatalf("push recent: %d %v", n, err)
	}
	if n, err := Push(ctx, r, dir, recent.Name); err != nil || n != 0 {
		t.Fatalf("push again: %d %v", n, err)
	}
	if _, err := Push(ctx, r, dir, "20200101T000000Z"); err == nil {
		t.Error("pushed a backup that is not there")
	}
	list, err := ListRemote(ctx, r)
	if err != nil || len(list) != 2 || list[0].Name != recent.Name {
		t.Fatalf("remote %+v %v", list, err)
	}
	if empty, err := ListRemote(ctx, Remote{FS: share, Root: "nobody"}); err != nil || len(empty) != 0 {
		t.Errorf("missing folder: %+v %v", empty, err)
	}

	// Pruning removes the old backup; its file is new, so it stays an hour.
	if n, err := PruneRemote(ctx, r, 7, now); err != nil || n != 1 {
		t.Fatalf("prune: %d %v", n, err)
	}
	if ok, _ := shares.Exists(ctx, share, r.p(remoteBlob(gone)...)); !ok {
		t.Error("a recent file removed")
	}
	if _, err := PruneRemote(ctx, r, 7, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if ok, _ := shares.Exists(ctx, share, r.p(remoteBlob(gone)...)); ok {
		t.Error("an unused file kept")
	}
	if ok, _ := shares.Exists(ctx, share, r.p(remoteBlob(sum)...)); !ok {
		t.Error("a used file removed")
	}

	// Pull brings it back to another device's folder, which restores it.
	other := filepath.Join(t.TempDir(), "backups")
	got, err := Pull(ctx, r, recent.Name, other)
	if err != nil || got != filepath.Join(other, recent.Name) {
		t.Fatalf("pull: %s %v", got, err)
	}
	if again, err := Pull(ctx, r, recent.Name, other); err != nil || again != got {
		t.Errorf("pull again: %v", err)
	}
	if _, err := Pull(ctx, r, old.Name, other); err == nil || !strings.Contains(err.Error(), "no backup") {
		t.Errorf("pruned backup pulled: %v", err)
	}
	src, err := Lookup(other, recent.Name, ClientLayout)
	if err != nil {
		t.Fatal(err)
	}
	staged := filepath.Join(t.TempDir(), "staged.db")
	if err := Stage(ctx, src, staged, store.RoleClient, false); err != nil {
		t.Fatal(err)
	}
	live := blobs.New(filepath.Join(t.TempDir(), "blobs"), 0)
	if n, err := RestoreBlobs(src, live); err != nil || n != 1 {
		t.Errorf("restore blobs %d %v", n, err)
	}
}
