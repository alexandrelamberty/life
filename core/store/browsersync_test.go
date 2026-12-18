package store

import (
	"context"
	"errors"
	"testing"
)

func TestBrowserSyncTables(t *testing.T) {
	ctx := context.Background()
	db := mustOpen(t, tempPath(t), RoleClient)
	err := db.Update(ctx, func(tx *Tx) error {
		if _, err := tx.BrowserTarget("a"); !errors.Is(err, ErrNotFound) {
			t.Errorf("missing target: %v", err)
		}
		if err := tx.PutBrowserTarget(&BrowserTarget{ID: "a", Browser: "firefox", Created: "2026-12-18T00:00:00Z"}); err != nil {
			return err
		}
		bt, err := tx.BrowserTarget("a")
		if err != nil || bt.Browser != "firefox" || bt.Roots != "[]" || bt.Paused {
			t.Errorf("target %+v, %v", bt, err)
		}
		bt.Paused, bt.Label = true, "Firefox"
		if err := tx.PutBrowserTarget(bt); err != nil {
			return err
		}
		if bt, _ = tx.BrowserTarget("a"); !bt.Paused || bt.Label != "Firefox" {
			t.Errorf("updated target %+v", bt)
		}
		p := BrowserPair{Target: "a", Node: "n1", Item: "i1", LTitle: "Go", LURL: "https://go.dev", BTitle: "Go", BURL: "https://go.dev/"}
		if err := tx.PutBrowserPair(p); err != nil {
			return err
		}
		// The same item with another node replaces the pair.
		p.Node = "n2"
		if err := tx.PutBrowserPair(p); err != nil {
			return err
		}
		ps, err := tx.BrowserPairs("a")
		if err != nil || len(ps) != 1 || ps[0].Node != "n2" || ps[0].BURL != "https://go.dev/" {
			t.Errorf("pairs %+v, %v", ps, err)
		}
		if err := tx.DeleteBrowserPair("a", "n2"); err != nil {
			return err
		}
		if err := tx.PutBrowserPair(p); err != nil {
			return err
		}
		return tx.DeleteBrowserTarget("a")
	})
	if err != nil {
		t.Fatal(err)
	}
	if ts, err := db.BrowserTargets(ctx); err != nil || len(ts) != 0 {
		t.Errorf("targets after delete %v, %v", ts, err)
	}
	if n, err := db.CountBrowserPairs(ctx, "a"); err != nil || n != 0 {
		t.Errorf("pairs after delete %d, %v", n, err)
	}
}
