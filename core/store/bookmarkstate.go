package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Bookmark state (migration 0010, decision 0119) is what a client knows of
// each bookmarked address: its last link check and when it was last opened
// from Life. Keyed by items.URLKey. A cache: not synced, no outbox.

// BookmarkState is one address's state; zero values are "not known".
type BookmarkState struct {
	URLKey      string `json:"url_key"`
	Status      string `json:"status"` // bookmarks.LinkStatus; "" = never checked
	Code        int    `json:"code"`
	FinalURL    string `json:"final_url"`
	Error       string `json:"error"`
	Fails       int    `json:"fails"`
	Description string `json:"description"`
	Image       string `json:"image"`
	Checked     string `json:"checked"` // RFC 3339, UTC
	Opened      string `json:"opened"`
}

// LinkCheck is what a link check found, to store with PutLinkCheck.
type LinkCheck struct {
	Status      string
	Code        int
	FinalURL    string
	Error       string
	Description string
	Image       string
}

const bookmarkStateCols = `url_key, status, code, final_url, error, fails, description, image, checked, opened`

func (db *DB) mustBeClientDB(what string) error {
	if db.role != RoleClient {
		return errors.New("store: " + what + " is client-only")
	}
	return nil
}

// BookmarkStates returns every address's state, by URL key.
func (db *DB) BookmarkStates(ctx context.Context) (map[string]*BookmarkState, error) {
	if err := db.mustBeClientDB("bookmark state"); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT `+bookmarkStateCols+` FROM bookmark_state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*BookmarkState{}
	for rows.Next() {
		var s BookmarkState
		if err := rows.Scan(&s.URLKey, &s.Status, &s.Code, &s.FinalURL, &s.Error, &s.Fails, &s.Description, &s.Image, &s.Checked, &s.Opened); err != nil {
			return nil, err
		}
		out[s.URLKey] = &s
	}
	return out, rows.Err()
}

// BookmarkState returns one address's state; a zero state (with the key)
// when nothing is known.
func (db *DB) BookmarkState(ctx context.Context, key string) (*BookmarkState, error) {
	if err := db.mustBeClientDB("bookmark state"); err != nil {
		return nil, err
	}
	s := BookmarkState{URLKey: key}
	err := db.QueryRowContext(ctx, `SELECT `+bookmarkStateCols+` FROM bookmark_state WHERE url_key = ?`, key).
		Scan(&s.URLKey, &s.Status, &s.Code, &s.FinalURL, &s.Error, &s.Fails, &s.Description, &s.Image, &s.Checked, &s.Opened)
	if errors.Is(err, sql.ErrNoRows) {
		return &s, nil
	}
	return &s, err
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// PutLinkCheck stores a link check of key made at now. An error adds one
// to the failures in a row; any other outcome sets them back to none. A
// failed check keeps the description and picture an earlier one found.
func (db *DB) PutLinkCheck(ctx context.Context, key string, c LinkCheck, now time.Time) error {
	if err := db.mustBeClientDB("bookmark state"); err != nil {
		return err
	}
	failed := 0
	if c.Status == "error" {
		failed = 1
	}
	_, err := db.ExecContext(ctx, `
		INSERT INTO bookmark_state (url_key, status, code, final_url, error, fails, description, image, checked)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (url_key) DO UPDATE SET
		  status = excluded.status, code = excluded.code, final_url = excluded.final_url, error = excluded.error,
		  fails = CASE WHEN excluded.fails = 1 THEN bookmark_state.fails + 1 ELSE 0 END,
		  description = CASE WHEN excluded.fails = 1 AND excluded.description = '' THEN bookmark_state.description ELSE excluded.description END,
		  image = CASE WHEN excluded.fails = 1 AND excluded.image = '' THEN bookmark_state.image ELSE excluded.image END,
		  checked = excluded.checked`,
		key, c.Status, c.Code, c.FinalURL, c.Error, failed, c.Description, c.Image, stamp(now))
	return err
}

// MarkOpened records that key was opened from Life at now.
func (db *DB) MarkOpened(ctx context.Context, key string, now time.Time) error {
	if err := db.mustBeClientDB("bookmark state"); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `
		INSERT INTO bookmark_state (url_key, opened) VALUES (?, ?)
		ON CONFLICT (url_key) DO UPDATE SET opened = excluded.opened`, key, stamp(now))
	return err
}

// PruneBookmarkState deletes the state of every address not in live (no
// bookmark has it any more) and returns how many went.
func (db *DB) PruneBookmarkState(ctx context.Context, live map[string]bool) (int, error) {
	if err := db.mustBeClientDB("bookmark state"); err != nil {
		return 0, err
	}
	n := 0
	err := db.Update(ctx, func(tx *Tx) error {
		rows, err := tx.q().QueryContext(ctx, `SELECT url_key FROM bookmark_state`)
		if err != nil {
			return err
		}
		var gone []string
		for rows.Next() {
			var k string
			if err := rows.Scan(&k); err != nil {
				rows.Close()
				return err
			}
			if !live[k] {
				gone = append(gone, k)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, k := range gone {
			if err := tx.exec(`DELETE FROM bookmark_state WHERE url_key = ?`, k); err != nil {
				return err
			}
		}
		n = len(gone)
		return nil
	})
	return n, err
}
