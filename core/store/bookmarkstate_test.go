package store

import (
	"context"
	"testing"
	"time"
)

func TestMigration0010FromVersion9(t *testing.T) {
	ctx := context.Background()
	path := tempPath(t)
	old, err := open(ctx, path, RoleClient, firstMigrations(t, RoleClient, 9))
	if err != nil {
		t.Fatal(err)
	}
	old.Close()
	db := mustOpen(t, path, RoleClient)
	s, err := db.BookmarkState(ctx, "web://a.org")
	if err != nil || s.URLKey != "web://a.org" || s.Status != "" || s.Checked != "" {
		t.Fatalf("after 0010: %+v, %v", s, err)
	}
}

func TestBookmarkState(t *testing.T) {
	ctx := context.Background()
	db := mustOpen(t, tempPath(t), RoleClient)
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.FixedZone("CET", 3600))
	key := "web://a.org/x"

	steps := []struct {
		name  string
		check LinkCheck
		fails int
		desc  string
		image string
	}{
		{"ok with page info", LinkCheck{Status: "ok", Code: 200, Description: "A page", Image: "https://a.org/i.png"}, 0, "A page", "https://a.org/i.png"},
		{"first error keeps page info", LinkCheck{Status: "error", Error: "timeout"}, 1, "A page", "https://a.org/i.png"},
		{"second error in a row", LinkCheck{Status: "error", Code: 503, Error: "Service Unavailable"}, 2, "A page", "https://a.org/i.png"},
		{"gone resets failures and info", LinkCheck{Status: "gone", Code: 404}, 0, "", ""},
		{"moved", LinkCheck{Status: "moved", Code: 200, FinalURL: "https://b.org/", Description: "B"}, 0, "B", ""},
	}
	for i, s := range steps {
		now := t0.Add(time.Duration(i) * time.Hour)
		if err := db.PutLinkCheck(ctx, key, s.check, now); err != nil {
			t.Fatal(err)
		}
		got, err := db.BookmarkState(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != s.check.Status || got.Code != s.check.Code || got.FinalURL != s.check.FinalURL || got.Error != s.check.Error ||
			got.Fails != s.fails || got.Description != s.desc || got.Image != s.image || got.Checked != now.UTC().Format(time.RFC3339) {
			t.Errorf("%s: %+v", s.name, got)
		}
	}

	// Opened is its own column: a check keeps it, and opening keeps the check.
	if err := db.MarkOpened(ctx, key, t0); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkOpened(ctx, "web://new.org", t0); err != nil {
		t.Fatal(err)
	}
	if err := db.PutLinkCheck(ctx, key, LinkCheck{Status: "ok", Code: 200}, t0); err != nil {
		t.Fatal(err)
	}
	all, err := db.BookmarkStates(ctx)
	if err != nil || len(all) != 2 {
		t.Fatalf("%d states, %v", len(all), err)
	}
	if a := all[key]; a.Opened != "2026-12-01T09:00:00Z" || a.Status != "ok" {
		t.Errorf("opened then checked: %+v", a)
	}
	if n := all["web://new.org"]; n.Opened == "" || n.Status != "" || n.Checked != "" {
		t.Errorf("opened, never checked: %+v", n)
	}

	n, err := db.PruneBookmarkState(ctx, map[string]bool{key: true})
	if err != nil || n != 1 {
		t.Fatalf("pruned %d, %v", n, err)
	}
	if all, _ = db.BookmarkStates(ctx); len(all) != 1 || all[key] == nil {
		t.Errorf("after prune: %v", all)
	}

	srv := mustOpen(t, tempPath(t), RoleServer)
	if _, err := srv.BookmarkStates(ctx); err == nil {
		t.Error("server: want an error")
	}
	if err := srv.MarkOpened(ctx, key, t0); err == nil {
		t.Error("server MarkOpened: want an error")
	}
}
