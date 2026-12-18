package browsersync

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"life/core/store"
)

// Target is a browser profile that syncs with this database, as the CLI
// and the app show it.
type Target struct {
	ID        string `json:"id"`
	Browser   string `json:"browser"`
	Label     string `json:"label"`
	Created   string `json:"created"`
	LastSync  string `json:"last_sync"`
	LastError string `json:"last_error"`
	Stats     Stats  `json:"stats"`
	Paused    bool   `json:"paused"`
	Held      string `json:"held"`
	AllowOnce bool   `json:"allow_once"`
	Pairs     int    `json:"pairs"`
}

// Targets lists the browser profiles, oldest first.
func Targets(ctx context.Context, db *store.DB) ([]Target, error) {
	ts, err := db.BrowserTargets(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Target, 0, len(ts))
	for _, t := range ts {
		v := Target{ID: t.ID, Browser: t.Browser, Label: t.Label, Created: t.Created, LastSync: t.LastSync,
			LastError: t.LastError, Paused: t.Paused, Held: t.Held, AllowOnce: t.AllowOnce}
		_ = json.Unmarshal([]byte(t.Stats), &v.Stats)
		if v.Pairs, err = db.CountBrowserPairs(ctx, t.ID); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// FindTarget finds a profile by its ID, a prefix of it, or its browser's
// name when only one profile has that browser.
func FindTarget(ctx context.Context, db *store.DB, ref string) (*Target, error) {
	ts, err := Targets(ctx, db)
	if err != nil {
		return nil, err
	}
	var found []Target
	for _, t := range ts {
		if t.ID == ref {
			return &t, nil
		}
		if ref != "" && (strings.HasPrefix(t.ID, ref) || strings.EqualFold(t.Browser, ref)) {
			found = append(found, t)
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("browser %q: %w", ref, store.ErrNotFound)
	case 1:
		return &found[0], nil
	}
	return nil, fmt.Errorf("browser %q is ambiguous: %d profiles match; use its ID", ref, len(found))
}

// Change is what SetTarget does to a profile.
type Change string

const (
	Pause  Change = "pause"  // refuse its syncs
	Resume Change = "resume" // take them again
	Allow  Change = "allow"  // let the next sync remove what a held one would have
	Forget Change = "forget" // drop it and its pairs; a sync starts afresh, pairing by URL
)

// SetTarget pauses, resumes, allows or forgets a profile.
func SetTarget(ctx context.Context, db *store.DB, id string, c Change) error {
	return db.Update(ctx, func(tx *store.Tx) error {
		bt, err := tx.BrowserTarget(id)
		if err != nil {
			return err
		}
		switch c {
		case Pause:
			bt.Paused = true
		case Resume:
			bt.Paused = false
		case Allow:
			bt.AllowOnce = true
		case Forget:
			return tx.DeleteBrowserTarget(id)
		default:
			return fmt.Errorf("unknown change %q", c)
		}
		return tx.PutBrowserTarget(bt)
	})
}
