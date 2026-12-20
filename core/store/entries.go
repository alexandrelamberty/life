package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"life/core/model"
)

// Feed entries (decision 0116). The server writes them (PutEntry,
// DeleteEntry); every role sets their read and starred state
// (SetEntryState): on the server with a changes row, on a client with an
// outbox row whose payload is the state only. Clients apply what the server
// sends with ApplyEntry, and drop the rows of deleted entries.

const entryCols = `id, feed_id, key, url, title, author, published, updated, summary, content, image, enclosure,
	read, starred, created, rev, deleted`

func scanEntry(row interface{ Scan(...any) error }) (*model.Entry, error) {
	var e model.Entry
	var enc string
	if err := row.Scan(&e.ID, &e.FeedID, &e.Key, &e.URL, &e.Title, &e.Author, &e.Published, &e.Updated, &e.Summary,
		&e.Content, &e.Image, &enc, &e.Read, &e.Starred, &e.Created, &e.Rev, &e.Deleted); err != nil {
		return nil, err
	}
	if enc != "" {
		var m model.EntryMedia
		if err := json.Unmarshal([]byte(enc), &m); err == nil && m.URL != "" {
			e.Enclosure = &m
		}
	}
	return &e, nil
}

func getEntry(ctx context.Context, q querier, where string, args ...any) (*model.Entry, error) {
	e, err := scanEntry(q.QueryRowContext(ctx, `SELECT `+entryCols+` FROM feed_entries WHERE `+where, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return e, err
}

// EntryAny returns an entry, tombstones included.
func (t *Tx) EntryAny(id string) (*model.Entry, error) { return getEntry(t.ctx, t.q(), `id = ?`, id) }

// EntryAny returns an entry, tombstones included.
func (db *DB) EntryAny(ctx context.Context, id string) (*model.Entry, error) {
	return getEntry(ctx, db, `id = ?`, id)
}

// Entry returns a live entry.
func (db *DB) Entry(ctx context.Context, id string) (*model.Entry, error) {
	return getEntry(ctx, db, `id = ? AND deleted = 0`, id)
}

// EntryByKey returns a feed's entry by the feed's key for it, tombstones
// included.
func (t *Tx) EntryByKey(feedID, key string) (*model.Entry, error) {
	return getEntry(t.ctx, t.q(), `feed_id = ? AND key = ?`, feedID, key)
}

// EntryFilter selects live entries for Entries.
type EntryFilter struct {
	FeedIDs []string // only these feeds; none = all
	IDs     []string // only these entries; none = any (decision 0118: the read-later view)
	Unread  bool     // only unread ones
	Starred bool     // only starred ones
	// Since and Until bound the published time: Since included, Until not
	// (a day's entries, today's). Zero = no bound.
	Since time.Time
	Until time.Time
	// Query keeps entries whose title or summary holds it (case ignored
	// for ASCII letters, as SQLite's LIKE).
	Query string
	// Oldest lists oldest first instead of newest first.
	Oldest bool
	// Before and BeforeID page through the list: only entries after the
	// last one shown in the list's order (published, then id), so older
	// ones when newest first and newer ones when Oldest. A zero Before
	// starts at the top; BeforeID "" compares by date only.
	Before   time.Time
	BeforeID string
	Limit    int // 0 = all
}

// where is the filter as SQL conditions and their arguments. The cursor
// (Before) and the state flags are left to the caller when page is false.
func (f EntryFilter) where(page bool) ([]string, []any) {
	where := []string{"deleted = 0"}
	var args []any
	// Many feeds (every one but the muted ones) and unread entries only: the
	// unread index, in the order of the list, beats looking into each feed
	// (the + keeps SQLite from picking the feeds' index).
	feed := "feed_id"
	if f.Unread && len(f.FeedIDs) > 8 {
		feed = "+feed_id"
	}
	in := func(col string, vals []string) {
		where = append(where, col+" IN (?"+strings.Repeat(",?", len(vals)-1)+")")
		for _, v := range vals {
			args = append(args, v)
		}
	}
	if len(f.FeedIDs) > 0 {
		in(feed, f.FeedIDs)
	}
	if len(f.IDs) > 0 {
		in("id", f.IDs)
	}
	if f.Starred {
		where = append(where, "starred = 1")
	}
	if !f.Since.IsZero() {
		where = append(where, "published >= ?")
		args = append(args, model.Timestamp{Time: f.Since})
	}
	if !f.Until.IsZero() {
		where = append(where, "published < ?")
		args = append(args, model.Timestamp{Time: f.Until})
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + likeEscape(q) + "%"
		where = append(where, `(title LIKE ? ESCAPE '\' OR summary LIKE ? ESCAPE '\')`)
		args = append(args, like, like)
	}
	if !page || f.Before.IsZero() {
		return where, args
	}
	b, op := model.Timestamp{Time: f.Before}, "<"
	if f.Oldest {
		op = ">"
	}
	if f.BeforeID != "" {
		where = append(where, "(published "+op+" ? OR (published = ? AND id "+op+" ?))")
		args = append(args, b, b, f.BeforeID)
	} else {
		where = append(where, "published "+op+" ?")
		args = append(args, b)
	}
	return where, args
}

// Entries lists live entries, newest first (oldest first with f.Oldest).
func (db *DB) Entries(ctx context.Context, f EntryFilter) ([]*model.Entry, error) {
	where, args := f.where(true)
	if f.Unread {
		where = append(where, "read = 0")
	}
	order := "published DESC, id DESC"
	if f.Oldest {
		order = "published ASC, id ASC"
	}
	q := `SELECT ` + entryCols + ` FROM feed_entries WHERE ` + strings.Join(where, " AND ") + ` ORDER BY ` + order
	if f.Limit > 0 {
		q += fmt.Sprintf(" LIMIT %d", f.Limit)
	}
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Entry
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// CountEntries counts the live entries f selects, its cursor and limit
// ignored.
func (db *DB) CountEntries(ctx context.Context, f EntryFilter) (int, error) {
	where, args := f.where(false)
	if f.Unread {
		where = append(where, "read = 0")
	}
	var n int
	err := db.QueryRowContext(ctx, `SELECT count(*) FROM feed_entries WHERE `+strings.Join(where, " AND "), args...).Scan(&n)
	return n, err
}

// EntryURL is a live entry's ID and address, for matching entries to
// bookmarks (decision 0118).
type EntryURL struct {
	ID     string
	FeedID string
	URL    string
}

// EntryURLs lists the live entries that have an address.
func (db *DB) EntryURLs(ctx context.Context) ([]EntryURL, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, feed_id, url FROM feed_entries WHERE deleted = 0 AND url != ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EntryURL
	for rows.Next() {
		var e EntryURL
		if err := rows.Scan(&e.ID, &e.FeedID, &e.URL); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// EntryDates returns the published times of each feed's live entries
// published at or after since, for how often a feed posts (decision 0118).
func (db *DB) EntryDates(ctx context.Context, since time.Time) (map[string][]time.Time, error) {
	rows, err := db.QueryContext(ctx, `SELECT feed_id, published FROM feed_entries WHERE deleted = 0 AND published >= ?`,
		model.Timestamp{Time: since})
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]time.Time{}
	for rows.Next() {
		var id string
		var at model.Timestamp
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		out[id] = append(out[id], at.Time)
	}
	return out, rows.Err()
}

// EntryOldestUnread returns the published time of the oldest unread live
// entry among feeds (none = all); zero when there is none.
func (db *DB) EntryOldestUnread(ctx context.Context, feedIDs []string) (time.Time, error) {
	where, args := EntryFilter{FeedIDs: feedIDs}.where(false)
	var at model.Timestamp
	err := db.QueryRowContext(ctx, `SELECT published FROM feed_entries WHERE `+strings.Join(where, " AND ")+
		` AND read = 0 ORDER BY published LIMIT 1`, args...).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	return at.Time, err
}

// EntryCount is how many live entries, and unread ones, a feed has.
type EntryCount struct {
	FeedID string `json:"feed_id"`
	Total  int    `json:"total"`
	Unread int    `json:"unread"`
}

// EntryCounts counts the live entries of every feed that has some.
func (db *DB) EntryCounts(ctx context.Context) (map[string]EntryCount, error) {
	rows, err := db.QueryContext(ctx, `SELECT feed_id, count(*), sum(read = 0) FROM feed_entries WHERE deleted = 0 GROUP BY feed_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]EntryCount{}
	for rows.Next() {
		var c EntryCount
		if err := rows.Scan(&c.FeedID, &c.Total, &c.Unread); err != nil {
			return nil, err
		}
		out[c.FeedID] = c
	}
	return out, rows.Err()
}

func (t *Tx) writeEntry(e *model.Entry) error {
	enc := ""
	if e.Enclosure != nil {
		b, err := json.Marshal(e.Enclosure)
		if err != nil {
			return err
		}
		enc = string(b)
	}
	return t.exec(`INSERT INTO feed_entries(`+entryCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET feed_id = excluded.feed_id, key = excluded.key, url = excluded.url,
			title = excluded.title, author = excluded.author, published = excluded.published, updated = excluded.updated,
			summary = excluded.summary, content = excluded.content, image = excluded.image, enclosure = excluded.enclosure,
			read = excluded.read, starred = excluded.starred, created = excluded.created, rev = excluded.rev,
			deleted = excluded.deleted`,
		e.ID, e.FeedID, e.Key, e.URL, e.Title, e.Author, e.Published, e.Updated, e.Summary, e.Content, e.Image, enc,
		e.Read, e.Starred, e.Created, e.Rev, e.Deleted)
}

// PutEntry writes a new or changed entry on the server, with its changes
// row and new rev. Its read and starred state are kept from the stored row:
// the server's reading of a feed never changes them.
func (t *Tx) PutEntry(e *model.Entry) error {
	if err := t.mustBeServer("PutEntry"); err != nil {
		return err
	}
	if err := e.Validate(); err != nil {
		return err
	}
	if cur, err := t.EntryAny(e.ID); err == nil {
		e.Read, e.Starred, e.Created = cur.Read, cur.Starred, cur.Created
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	rev, err := t.logChange(model.EntityEntry, e.ID, "", model.OpPut)
	if err != nil {
		return err
	}
	e.Rev, e.Deleted = rev, false
	return t.writeEntry(e)
}

// DeleteEntry makes an entry a tombstone on the server, with its changes
// row. Its text is dropped: a tombstone only has to keep its key, so the
// feed's next read does not add it again.
func (t *Tx) DeleteEntry(id string) error {
	if err := t.mustBeServer("DeleteEntry"); err != nil {
		return err
	}
	e, err := t.EntryAny(id)
	if err != nil {
		return err
	}
	if e.Deleted {
		return nil
	}
	rev, err := t.logChange(model.EntityEntry, id, "", model.OpDelete)
	if err != nil {
		return err
	}
	return t.exec(`UPDATE feed_entries SET deleted = 1, rev = ?, summary = '', content = '', image = '', enclosure = '',
		read = 0, starred = 0 WHERE id = ?`, rev, id)
}

// SetEntryState sets a live entry's read and starred state. On the server
// it logs a change and gives the entry a new rev; on a client it writes an
// outbox row with the state, made on top of the entry's rev.
func (t *Tx) SetEntryState(s model.EntryState) error {
	e, err := getEntry(t.ctx, t.q(), `id = ? AND deleted = 0`, s.ID)
	if err != nil {
		return err
	}
	if e.Read == s.Read && e.Starred == s.Starred {
		return nil
	}
	e.Read, e.Starred = s.Read, s.Starred
	if t.role == RoleServer {
		if e.Rev, err = t.logChange(model.EntityEntry, e.ID, "", model.OpPut); err != nil {
			return err
		}
	}
	if err := t.exec(`UPDATE feed_entries SET read = ?, starred = ?, rev = ? WHERE id = ?`, e.Read, e.Starred, e.Rev, e.ID); err != nil {
		return err
	}
	if t.role == RoleServer {
		return nil
	}
	return t.enqueue(model.EntityEntry, e.ID, model.OpPut, e.Rev, e.State())
}

// ApplyEntry writes an entry received from the server and stores its state
// as the base. A tombstone removes the row: clients keep no entry
// tombstones, as they never push an entry that is not there.
func (t *Tx) ApplyEntry(e *model.Entry) error {
	if err := t.mustBeClient("ApplyEntry"); err != nil {
		return err
	}
	if e.Deleted {
		return t.dropEntry(e.ID)
	}
	if err := t.writeEntry(e); err != nil {
		return fmt.Errorf("store: apply entry %s: %w", e.ID, err)
	}
	return t.SetBase(model.EntityEntry, e.ID, e.Rev, e.State())
}

func (t *Tx) dropEntry(id string) error {
	if err := t.exec(`DELETE FROM feed_entries WHERE id = ?`, id); err != nil {
		return err
	}
	if err := t.exec(`DELETE FROM bases WHERE entity = ? AND entity_id = ?`, model.EntityEntry, id); err != nil {
		return err
	}
	return t.DropOutboxFor(model.EntityEntry, id)
}

// FeedState is how the server last read a feed (decision 0116).
type FeedState struct {
	FeedID       string
	URL          string
	ETag         string
	LastModified string
	LastFetch    time.Time
	LastOK       time.Time
	NextFetch    time.Time // zero = at once
	LastError    string
	Errors       int
	Gone         bool
}

func scanFeedState(row interface{ Scan(...any) error }) (*FeedState, error) {
	var s FeedState
	var lf, lo, nf string
	if err := row.Scan(&s.FeedID, &s.URL, &s.ETag, &s.LastModified, &lf, &lo, &nf, &s.LastError, &s.Errors, &s.Gone); err != nil {
		return nil, err
	}
	s.LastFetch, s.LastOK, s.NextFetch = parseTimeOr(lf), parseTimeOr(lo), parseTimeOr(nf)
	return &s, nil
}

func parseTimeOr(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, _ := model.ParseTime(s)
	return t
}

func formatTimeOr(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return model.FormatTime(t)
}

const feedStateCols = `feed_id, url, etag, last_modified, last_fetch, last_ok, next_fetch, last_error, errors, gone`

// FeedStates returns the server's state of every feed it has read.
func (db *DB) FeedStates(ctx context.Context) (map[string]*FeedState, error) {
	if err := db.mustBeServer("FeedStates"); err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT `+feedStateCols+` FROM feed_state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*FeedState{}
	for rows.Next() {
		s, err := scanFeedState(rows)
		if err != nil {
			return nil, err
		}
		out[s.FeedID] = s
	}
	return out, rows.Err()
}

// PutFeedState writes a feed's state. It is server bookkeeping, not synced
// data: no changes row.
func (t *Tx) PutFeedState(s *FeedState) error {
	if err := t.mustBeServer("PutFeedState"); err != nil {
		return err
	}
	return t.exec(`INSERT INTO feed_state(`+feedStateCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(feed_id) DO UPDATE SET url = excluded.url, etag = excluded.etag, last_modified = excluded.last_modified,
			last_fetch = excluded.last_fetch, last_ok = excluded.last_ok, next_fetch = excluded.next_fetch,
			last_error = excluded.last_error, errors = excluded.errors, gone = excluded.gone`,
		s.FeedID, s.URL, s.ETag, s.LastModified, formatTimeOr(s.LastFetch), formatTimeOr(s.LastOK), formatTimeOr(s.NextFetch),
		s.LastError, s.Errors, s.Gone)
}

// FeedStateDue makes feeds due at once: one feed, or every feed when id is
// "". It returns how many it changed.
func (db *DB) FeedStateDue(ctx context.Context, id string) (int, error) {
	if err := db.mustBeServer("FeedStateDue"); err != nil {
		return 0, err
	}
	q, args := `UPDATE feed_state SET next_fetch = '' WHERE gone = 0`, []any{}
	if id != "" {
		q, args = q+` AND feed_id = ?`, append(args, id)
	}
	res, err := db.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// DeleteFeedState forgets the state of feeds that are no longer read.
func (t *Tx) DeleteFeedState(id string) error {
	if err := t.mustBeServer("DeleteFeedState"); err != nil {
		return err
	}
	return t.exec(`DELETE FROM feed_state WHERE feed_id = ?`, id)
}

// ExpiredEntries lists live entries to remove (decision 0116): those older
// than cutoff (both published and first read before it) and not starred,
// and every entry of a feed that is deleted or gone. At most limit.
func (db *DB) ExpiredEntries(ctx context.Context, cutoff time.Time, limit int) ([]string, error) {
	if err := db.mustBeServer("ExpiredEntries"); err != nil {
		return nil, err
	}
	at := model.Timestamp{Time: cutoff.UTC()}
	rows, err := db.QueryContext(ctx, `SELECT id FROM feed_entries WHERE deleted = 0 AND (
			(starred = 0 AND published < ?1 AND created < ?1)
			OR feed_id NOT IN (SELECT id FROM items WHERE type = 'feed' AND deleted = 0))
		ORDER BY published LIMIT ?2`, at, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// MarkEntriesRead marks the entries f selects read (or unread), each with
// SetEntryState, and returns how many changed. f.Limit is ignored; on a
// client every change is an outbox row (decision 0117).
func (t *Tx) MarkEntriesRead(f EntryFilter, read bool) (int, error) {
	if f.Until.IsZero() {
		f.Until = f.Before // older than: Before bounds the dates here
	}
	f.Before, f.BeforeID = time.Time{}, ""
	where, args := f.where(false)
	where = append(where, "read = ?")
	args = append(args, !read)
	rows, err := t.q().QueryContext(t.ctx, `SELECT id, starred FROM feed_entries WHERE `+strings.Join(where, " AND "), args...)
	if err != nil {
		return 0, err
	}
	var states []model.EntryState
	for rows.Next() {
		var s model.EntryState
		if err := rows.Scan(&s.ID, &s.Starred); err != nil {
			rows.Close()
			return 0, err
		}
		s.Read = read
		states = append(states, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, s := range states {
		if err := t.SetEntryState(s); err != nil {
			return 0, err
		}
	}
	return len(states), nil
}

// EntryByRef returns the live entry whose ID starts or ends with ref (at
// least 4 characters, case ignored): entries of one server read share the
// start of their IDs (the time), so lists show the end (decision 0117).
// ErrNotFound when none matches, ErrAmbiguous when several do.
func (db *DB) EntryByRef(ctx context.Context, ref string) (*model.Entry, error) {
	ref = strings.ToUpper(strings.TrimSpace(ref))
	if len(ref) < 4 || strings.ContainsAny(ref, "%_") {
		return nil, ErrNotFound
	}
	rows, err := db.QueryContext(ctx, `SELECT id FROM feed_entries WHERE deleted = 0 AND (id LIKE ? OR id LIKE ?) LIMIT 2`, ref+"%", "%"+ref)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	switch {
	case len(ids) == 0:
		return nil, ErrNotFound
	case len(ids) > 1:
		return nil, ErrAmbiguous
	}
	return db.Entry(ctx, ids[0])
}
