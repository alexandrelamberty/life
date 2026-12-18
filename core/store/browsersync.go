package store

import (
	"context"
	"database/sql"
	"errors"
)

// Browser sync (migration 0008, decision 0115) keeps, on a client, the
// browser profiles that sync their bookmarks with this database and the
// pairs of a browser bookmark and a bookmark item. Not synced; no outbox.

// BrowserTarget is one browser profile with the Life extension.
type BrowserTarget struct {
	ID        string `json:"id"`
	Browser   string `json:"browser"`
	Label     string `json:"label"`
	Roots     string `json:"roots"` // JSON list
	Created   string `json:"created"`
	LastSync  string `json:"last_sync"`
	LastError string `json:"last_error"`
	Stats     string `json:"stats"` // JSON object
	Paused    bool   `json:"paused"`
	Held      string `json:"held"`
	AllowOnce bool   `json:"allow_once"`
}

// BrowserPair is a browser bookmark paired with a bookmark item, with the
// values each side had when they last agreed.
type BrowserPair struct {
	Target    string
	Node      string
	Item      string
	LTitle    string
	LURL      string
	LCategory string
	BTitle    string
	BURL      string
	BCategory string
}

const targetCols = `id, browser, label, roots, created, last_sync, last_error, stats, paused, held, allow_once`

func scanTarget(s interface{ Scan(...any) error }) (*BrowserTarget, error) {
	var t BrowserTarget
	err := s.Scan(&t.ID, &t.Browser, &t.Label, &t.Roots, &t.Created, &t.LastSync, &t.LastError, &t.Stats, &t.Paused, &t.Held, &t.AllowOnce)
	return &t, err
}

// BrowserTargets lists the browser profiles, oldest first.
func (db *DB) BrowserTargets(ctx context.Context) ([]*BrowserTarget, error) {
	if db.role != RoleClient {
		return nil, errors.New("store: browser sync is client-only")
	}
	return browserTargets(ctx, db)
}

func browserTargets(ctx context.Context, q querier) ([]*BrowserTarget, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+targetCols+` FROM browser_targets ORDER BY created, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*BrowserTarget{}
	for rows.Next() {
		t, err := scanTarget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// BrowserTargets lists the browser profiles inside the transaction.
func (t *Tx) BrowserTargets() ([]*BrowserTarget, error) {
	if err := t.mustBeClient("BrowserTargets"); err != nil {
		return nil, err
	}
	return browserTargets(t.ctx, t.q())
}

// BrowserTarget returns one browser profile, or ErrNotFound.
func (t *Tx) BrowserTarget(id string) (*BrowserTarget, error) {
	if err := t.mustBeClient("BrowserTarget"); err != nil {
		return nil, err
	}
	bt, err := scanTarget(t.q().QueryRowContext(t.ctx, `SELECT `+targetCols+` FROM browser_targets WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return bt, err
}

// PutBrowserTarget adds or replaces a browser profile.
func (t *Tx) PutBrowserTarget(bt *BrowserTarget) error {
	if err := t.mustBeClient("PutBrowserTarget"); err != nil {
		return err
	}
	if bt.Roots == "" {
		bt.Roots = "[]"
	}
	if bt.Stats == "" {
		bt.Stats = "{}"
	}
	return t.exec(`INSERT INTO browser_targets(`+targetCols+`) VALUES (?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET browser = excluded.browser, label = excluded.label, roots = excluded.roots,
		last_sync = excluded.last_sync, last_error = excluded.last_error, stats = excluded.stats,
		paused = excluded.paused, held = excluded.held, allow_once = excluded.allow_once`,
		bt.ID, bt.Browser, bt.Label, bt.Roots, bt.Created, bt.LastSync, bt.LastError, bt.Stats, bt.Paused, bt.Held, bt.AllowOnce)
}

// DeleteBrowserTarget forgets a browser profile and its pairs.
func (t *Tx) DeleteBrowserTarget(id string) error {
	if err := t.mustBeClient("DeleteBrowserTarget"); err != nil {
		return err
	}
	if err := t.exec(`DELETE FROM browser_pairs WHERE target = ?`, id); err != nil {
		return err
	}
	return t.exec(`DELETE FROM browser_targets WHERE id = ?`, id)
}

// BrowserPairs lists a browser profile's pairs, by node.
func (t *Tx) BrowserPairs(target string) ([]BrowserPair, error) {
	if err := t.mustBeClient("BrowserPairs"); err != nil {
		return nil, err
	}
	rows, err := t.q().QueryContext(t.ctx, `SELECT target, node, item, l_title, l_url, l_category, b_title, b_url, b_category
		FROM browser_pairs WHERE target = ? ORDER BY node`, target)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []BrowserPair{}
	for rows.Next() {
		var p BrowserPair
		if err := rows.Scan(&p.Target, &p.Node, &p.Item, &p.LTitle, &p.LURL, &p.LCategory, &p.BTitle, &p.BURL, &p.BCategory); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CountBrowserPairs counts a browser profile's pairs.
func (db *DB) CountBrowserPairs(ctx context.Context, target string) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM browser_pairs WHERE target = ?`, target).Scan(&n)
	return n, err
}

// PutBrowserPair writes a pair; an older pair of the same node or of the
// same item in that profile is replaced.
func (t *Tx) PutBrowserPair(p BrowserPair) error {
	if err := t.mustBeClient("PutBrowserPair"); err != nil {
		return err
	}
	// Two deletes: each uses its key's index, where an OR would scan.
	if err := t.exec(`DELETE FROM browser_pairs WHERE target = ? AND node = ?`, p.Target, p.Node); err != nil {
		return err
	}
	if err := t.exec(`DELETE FROM browser_pairs WHERE target = ? AND item = ?`, p.Target, p.Item); err != nil {
		return err
	}
	return t.exec(`INSERT INTO browser_pairs(target, node, item, l_title, l_url, l_category, b_title, b_url, b_category)
		VALUES (?,?,?,?,?,?,?,?,?)`, p.Target, p.Node, p.Item, p.LTitle, p.LURL, p.LCategory, p.BTitle, p.BURL, p.BCategory)
}

// DeleteBrowserPair forgets the pair of a node.
func (t *Tx) DeleteBrowserPair(target, node string) error {
	if err := t.mustBeClient("DeleteBrowserPair"); err != nil {
		return err
	}
	return t.exec(`DELETE FROM browser_pairs WHERE target = ? AND node = ?`, target, node)
}
