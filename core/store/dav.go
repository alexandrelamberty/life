package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"life/core/doc"
	"life/core/ical"
	"life/core/model"
)

var (
	// ErrUIDConflict: another live resource of the collection holds the UID
	// (CalDAV/CardDAV precondition no-uid-conflict).
	ErrUIDConflict = errors.New("UID already in use in this collection")
	// ErrComponentNotAllowed: the collection does not take this component
	// (supported-calendar-component, or a calendar object in an address book).
	ErrComponentNotAllowed = errors.New("component not allowed in this collection")
)

// UIDConflictError names the resource that already holds the UID.
type UIDConflictError struct{ Href string }

func (e *UIDConflictError) Error() string {
	return fmt.Sprintf("%v (held by %s)", ErrUIDConflict, e.Href)
}
func (e *UIDConflictError) Unwrap() error { return ErrUIDConflict }

const davColumns = `id, collection_id, href, uid, component, raw, etag, summary, dtstart_utc, dtend_utc, all_day,
	has_rrule, rrule_until_utc, due_utc, status, priority, completed_utc, categories, emails, phones,
	created, updated, rev, deleted`

func scanDav(row interface{ Scan(...any) error }) (*model.DavObject, error) {
	var o model.DavObject
	var summary, status, cats, emails, phones sql.NullString
	var dtstart, dtend, until, due, completed nullTime
	var allDay sql.NullBool
	var priority sql.NullInt64
	err := row.Scan(&o.ID, &o.CollectionID, &o.Href, &o.UID, &o.Component, &o.Raw, &o.ETag, &summary,
		&dtstart, &dtend, &allDay, &o.HasRRule, &until, &due, &status, &priority, &completed, &cats, &emails, &phones,
		&o.Created, &o.Updated, &o.Rev, &o.Deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if summary.Valid {
		o.Summary = &summary.String
	}
	if status.Valid {
		o.Status = &status.String
	}
	if allDay.Valid {
		o.AllDay = &allDay.Bool
	}
	if priority.Valid {
		p := int(priority.Int64)
		o.Priority = &p
	}
	o.DTStart, o.DTEnd, o.RRuleUntil, o.Due, o.Completed = dtstart.ptr(), dtend.ptr(), until.ptr(), due.ptr(), completed.ptr()
	for _, f := range []struct {
		s   sql.NullString
		dst *[]string
	}{{cats, &o.Categories}, {emails, &o.Emails}, {phones, &o.Phones}} {
		if f.s.Valid && f.s.String != "" && f.s.String != "[]" {
			if err := json.Unmarshal([]byte(f.s.String), f.dst); err != nil {
				return nil, fmt.Errorf("dav object %s: %w", o.ID, err)
			}
		}
	}
	return &o, nil
}

// nullTime scans a nullable timestamp column.
type nullTime struct {
	t     model.Timestamp
	valid bool
}

func (n *nullTime) Scan(src any) error {
	if src == nil {
		n.valid = false
		return nil
	}
	n.valid = true
	return n.t.Scan(src)
}

func (n nullTime) ptr() *model.Timestamp {
	if !n.valid {
		return nil
	}
	t := n.t
	return &t
}

func getDav(ctx context.Context, q querier, where string, args ...any) (*model.DavObject, error) {
	return scanDav(q.QueryRowContext(ctx, `SELECT `+davColumns+` FROM dav_objects WHERE `+where, args...))
}

func listDav(ctx context.Context, q querier, where string, args ...any) ([]*model.DavObject, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+davColumns+` FROM dav_objects WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.DavObject
	for rows.Next() {
		o, err := scanDav(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// DavObject returns the live resource at href in a collection.
func (db *DB) DavObject(ctx context.Context, collectionID, href string) (*model.DavObject, error) {
	return getDav(ctx, db, `collection_id = ? AND href = ? AND deleted = 0`, collectionID, href)
}

// DavObject returns the live resource at href in a collection.
func (t *Tx) DavObject(collectionID, href string) (*model.DavObject, error) {
	return getDav(t.ctx, t.q(), `collection_id = ? AND href = ? AND deleted = 0`, collectionID, href)
}

// DavObjects lists the live resources of a collection, by href.
func (db *DB) DavObjects(ctx context.Context, collectionID string) ([]*model.DavObject, error) {
	return listDav(ctx, db, `collection_id = ? AND deleted = 0 ORDER BY href`, collectionID)
}

// DavObjects lists the live resources of a collection, by href.
func (t *Tx) DavObjects(collectionID string) ([]*model.DavObject, error) {
	return listDav(t.ctx, t.q(), `collection_id = ? AND deleted = 0 ORDER BY href`, collectionID)
}

// DavInRange returns the live resources of a collection holding comp whose
// index may overlap [start, end) (a zero bound is open). It is the coarse
// filter of section 7: callers check each object exactly with core/ical.
func (db *DB) DavInRange(ctx context.Context, collectionID string, comp model.Component, start, end time.Time) ([]*model.DavObject, error) {
	where := []string{`collection_id = ?`, `deleted = 0`, `component = ?`}
	args := []any{collectionID, comp}
	if !end.IsZero() {
		where = append(where, `(dtstart_utc IS NULL OR dtstart_utc <= ?)`)
		args = append(args, model.FormatTime(end))
	}
	if !start.IsZero() {
		s := model.FormatTime(start)
		where = append(where, `(dtend_utc IS NULL OR dtend_utc >= ? OR (has_rrule = 1 AND (rrule_until_utc IS NULL OR rrule_until_utc >= ?)))`)
		args = append(args, s, s)
	}
	return listDav(ctx, db, strings.Join(where, " AND ")+" ORDER BY href", args...)
}

// CollectionSyncRev is the rev of a collection's latest change, its own or
// one of its resources': the number in its sync-token and its getctag
// (section 7). Change rows are never deleted, so it never goes back.
func (db *DB) CollectionSyncRev(ctx context.Context, collectionID string) (int64, error) {
	if err := db.mustBeServer("CollectionSyncRev"); err != nil {
		return 0, err
	}
	var rev sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT max(rev) FROM changes WHERE collection_id = ?`, collectionID).Scan(&rev)
	return rev.Int64, err
}

// DavChanges returns the resources of a collection changed after rev since,
// tombstones included, oldest change first, with the collection's current
// sync rev. It is ErrGone when since is older than the purge horizon (a
// deletion may be missing) or newer than any change.
func (db *DB) DavChanges(ctx context.Context, collectionID string, since int64) (objs []*model.DavObject, rev int64, err error) {
	if err := db.mustBeServer("DavChanges"); err != nil {
		return nil, 0, err
	}
	err = db.readTx(ctx, func(tx *sql.Tx) error {
		h, err := purgeHorizon(ctx, tx)
		if err != nil {
			return err
		}
		max, err := maxRev(ctx, tx)
		if err != nil {
			return err
		}
		if since < h || since > max {
			return ErrGone
		}
		var r sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT max(rev) FROM changes WHERE collection_id = ?`, collectionID).Scan(&r); err != nil {
			return err
		}
		rev = r.Int64
		objs, err = listDav(ctx, tx, `collection_id = ? AND rev > ? ORDER BY rev`, collectionID, since)
		return err
	})
	return objs, rev, err
}

// PutDavObject stores a resource from o.Raw in collection o.CollectionID,
// applying the write rules of section 7: the object must parse, hold one UID
// that no other live resource of the collection uses, and a component the
// collection takes. Raw is stored byte for byte; the ETag and the index
// columns are derived from it. Updated is kept when set (a push, a client
// write), else it is now.
//
// Without an ID (a DAV PUT, the importer) the resource is the one at o.Href:
// its ID and Created are kept when the href already holds one (or its
// tombstone). With an ID (a push, or a client's own write) the resource is
// that object, wherever it was; o.Href must not be held by another live
// resource.
//
// On the server the change is logged and gets a new rev. On a client the
// object keeps its Rev (the base the change was made on) and an outbox row is
// written (decision 0025).
func (t *Tx) PutDavObject(o *model.DavObject) error {
	c, err := t.Collection(o.CollectionID)
	if errors.Is(err, ErrNotFound) {
		return &model.ValidationError{Field: "collection_id", Msg: fmt.Sprintf("no calendar or address book %s", o.CollectionID)}
	}
	if err != nil {
		return err
	}
	if err := model.ValidateSlug(o.Href); err != nil {
		return &model.ValidationError{Field: "href", Msg: err.Error()}
	}
	if len(o.Raw) > model.MaxDavObjectSize {
		return &model.ValidationError{Field: "raw", Msg: fmt.Sprintf("larger than %d bytes", model.MaxDavObjectSize)}
	}
	parsed, err := ical.Parse([]byte(o.Raw), hrefUID(o.Href))
	if err != nil {
		return err
	}
	if err := allowed(c, parsed.Component); err != nil {
		// What a calendar holds limits what is added to it; an object it
		// already holds stays editable after that kind was taken away
		// (decision 0033).
		if held, herr := t.holds(c.ID, o, parsed.Component); herr != nil || !held {
			return err
		}
	}
	parsed.Index(o)
	o.ETag = ical.ETag([]byte(o.Raw))

	atHref, err := getDav(t.ctx, t.q(), `collection_id = ? AND href = ?`, c.ID, o.Href)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	if o.ID == "" {
		if atHref != nil {
			o.ID, o.Created = atHref.ID, atHref.Created
		} else {
			o.ID, o.Created = model.NewID(), model.Now()
		}
	} else {
		cur, err := getDav(t.ctx, t.q(), `id = ?`, o.ID)
		switch {
		case errors.Is(err, ErrNotFound):
			if o.Created.IsZero() {
				o.Created = model.Now()
			}
		case err != nil:
			return err
		default:
			o.Created = cur.Created
		}
		if atHref != nil && atHref.ID != o.ID {
			if !atHref.Deleted {
				return &HrefTakenError{Href: o.Href}
			}
			if err := t.releaseDav(atHref); err != nil {
				return err
			}
		}
	}
	holder, err := getDav(t.ctx, t.q(), `collection_id = ? AND uid = ? AND id != ?`, c.ID, o.UID, o.ID)
	switch {
	case errors.Is(err, ErrNotFound):
	case err != nil:
		return err
	case !holder.Deleted:
		return &UIDConflictError{Href: holder.Href}
	default:
		// A tombstone gives up its UID; it keeps its href, which is what
		// sync-collection reports.
		if err := t.exec(`UPDATE dav_objects SET uid = ? WHERE id = ?`, holder.UID+"~"+holder.ID, holder.ID); err != nil {
			return err
		}
	}
	if err := o.Validate(); err != nil {
		return err
	}
	if o.Updated.IsZero() {
		o.Updated = model.Now() // a DAV PUT; a pushed object keeps its own
	}
	o.Deleted = false
	if t.role == RoleServer {
		if o.Rev, err = t.logChange(model.EntityDav, o.ID, c.ID, model.OpPut); err != nil {
			return err
		}
	}
	if err := t.writeDav(o); err != nil {
		return err
	}
	if err := t.indexDav(o, parsed); err != nil {
		return err
	}
	if t.role == RoleServer {
		return nil
	}
	return t.enqueue(model.EntityDav, o.ID, model.OpPut, o.Rev, o)
}

// HrefTakenError: another live resource of the collection has the href.
type HrefTakenError struct{ Href string }

func (e *HrefTakenError) Error() string { return fmt.Sprintf("%v (href %s)", ErrUIDConflict, e.Href) }
func (e *HrefTakenError) Unwrap() error { return ErrUIDConflict }

// releaseDav moves a resource out of the way of another one with the same
// href or UID: its href and UID get the suffix "~<id>". It writes no log
// row: it is used for tombstones, and on clients for rows whose own remote
// change follows.
func (t *Tx) releaseDav(o *model.DavObject) error {
	return t.exec(`UPDATE dav_objects SET href = ?, uid = ? WHERE id = ?`, o.Href+"~"+o.ID, o.UID+"~"+o.ID, o.ID)
}

// DavByID returns a live resource by ID.
func (t *Tx) DavByID(id string) (*model.DavObject, error) {
	return getDav(t.ctx, t.q(), `id = ? AND deleted = 0`, id)
}

// DavByID returns a live resource by ID.
func (db *DB) DavByID(ctx context.Context, id string) (*model.DavObject, error) {
	return getDav(ctx, db, `id = ? AND deleted = 0`, id)
}

// DavAny returns a resource by ID, tombstones included.
func (t *Tx) DavAny(id string) (*model.DavObject, error) { return getDav(t.ctx, t.q(), `id = ?`, id) }

// DavAny returns a resource by ID, tombstones included.
func (db *DB) DavAny(ctx context.Context, id string) (*model.DavObject, error) {
	return getDav(ctx, db, `id = ?`, id)
}

// ApplyDav writes a resource received from the server (live or tombstone)
// and stores it as the base. It writes no outbox row and trusts the server's
// index columns; the object is parsed only for its search entry and links.
// Another local resource holding its href or UID (a tombstone, or a local
// object whose own change follows) moves out of the way.
func (t *Tx) ApplyDav(o *model.DavObject) error {
	if err := t.mustBeClient("ApplyDav"); err != nil {
		return err
	}
	others, err := listDav(t.ctx, t.q(), `collection_id = ? AND (href = ? OR uid = ?) AND id != ?`, o.CollectionID, o.Href, o.UID, o.ID)
	if err != nil {
		return err
	}
	for _, other := range others {
		if err := t.releaseDav(other); err != nil {
			return err
		}
	}
	if err := t.writeDav(o); err != nil {
		return fmt.Errorf("store: apply dav object %s: %w", o.ID, err)
	}
	if o.Deleted {
		if err := t.unindex(o.ID); err != nil {
			return err
		}
	} else {
		parsed, perr := ical.Parse([]byte(o.Raw), hrefUID(o.Href))
		if perr != nil {
			parsed = nil
		}
		if err := t.indexDav(o, parsed); err != nil {
			return err
		}
	}
	return t.SetBase(model.EntityDav, o.ID, o.Rev, o)
}

// hrefUID is the UID a vCard 3.0 without one gets: its resource name
// without the extension.
func hrefUID(href string) string {
	return strings.TrimSuffix(strings.TrimSuffix(href, ".vcf"), ".ics")
}

// holds reports whether the live object o names (by ID, else by href) is
// already in collection id with component comp.
func (t *Tx) holds(id string, o *model.DavObject, comp model.Component) (bool, error) {
	where, arg := `href = ?`, o.Href
	if o.ID != "" {
		where, arg = `id = ?`, o.ID
	}
	var n int
	err := t.tx.QueryRowContext(t.ctx, `SELECT count(*) FROM dav_objects WHERE `+where+
		` AND collection_id = ? AND component = ? AND deleted = 0`, arg, id, comp).Scan(&n)
	return n > 0, err
}

func allowed(c *model.Collection, comp model.Component) error {
	switch c.Kind {
	case model.KindAddressbook:
		if comp == model.CompCard {
			return nil
		}
	case model.KindCalendar:
		if slices.Contains(c.Components, comp) {
			return nil
		}
	}
	return fmt.Errorf("%w: %s in %s %q", ErrComponentNotAllowed, comp, c.Kind, c.Slug)
}

func (t *Tx) writeDav(o *model.DavObject) error {
	list := func(v []string) (any, error) {
		if v == nil {
			return nil, nil
		}
		return jsonText(v)
	}
	cats := "[]"
	if len(o.Categories) > 0 {
		var err error
		if cats, err = jsonText(o.Categories); err != nil {
			return err
		}
	}
	emails, err := list(o.Emails)
	if err != nil {
		return err
	}
	phones, err := list(o.Phones)
	if err != nil {
		return err
	}
	return t.exec(`INSERT INTO dav_objects(`+davColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET collection_id = excluded.collection_id, href = excluded.href, uid = excluded.uid, component = excluded.component,
			raw = excluded.raw, etag = excluded.etag, summary = excluded.summary, dtstart_utc = excluded.dtstart_utc,
			dtend_utc = excluded.dtend_utc, all_day = excluded.all_day, has_rrule = excluded.has_rrule,
			rrule_until_utc = excluded.rrule_until_utc, due_utc = excluded.due_utc, status = excluded.status,
			priority = excluded.priority, completed_utc = excluded.completed_utc, categories = excluded.categories,
			emails = excluded.emails, phones = excluded.phones, updated = excluded.updated, rev = excluded.rev,
			deleted = excluded.deleted`,
		o.ID, o.CollectionID, o.Href, o.UID, o.Component, o.Raw, o.ETag, o.Summary, o.DTStart, o.DTEnd, o.AllDay,
		o.HasRRule, o.RRuleUntil, o.Due, o.Status, o.Priority, o.Completed, cats, emails, phones,
		o.Created, o.Updated, o.Rev, o.Deleted)
}

// indexDav rebuilds a resource's search entry and links: [[id]] links in a
// journal's Markdown body (section 5). A task's project:<id> category is no
// link since decision 0077.
func (t *Tx) indexDav(o *model.DavObject, parsed *ical.Object) error {
	if err := t.unindex(o.ID); err != nil {
		return err
	}
	ins := func(dst, kind string) error {
		return t.exec(`INSERT OR IGNORE INTO links(src_id, dst_ref, kind) VALUES (?, ?, ?)`, o.ID, dst, kind)
	}
	body := ""
	if parsed != nil {
		body = parsed.Description()
	}
	if o.Component == model.CompJournal {
		for _, l := range doc.WikiLinks(body) {
			if err := ins(l.String(), LinkWiki); err != nil {
				return err
			}
		}
	}
	if o.Component == model.CompCard {
		body = strings.Join(append(append([]string{}, o.Emails...), o.Phones...), " ")
	}
	title := ""
	if o.Summary != nil {
		title = *o.Summary
	}
	return t.exec(`INSERT INTO search_fts(ref, kind, title, body, tags) VALUES (?, ?, ?, ?, ?)`,
		o.ID, davSearchKind[o.Component], title, body, strings.Join(o.Categories, " "))
}

// davSearchKind is the search_fts kind of each component.
var davSearchKind = map[model.Component]string{
	model.CompEvent: "event", model.CompTodo: "task", model.CompJournal: "journal", model.CompCard: "contact",
}

// DeleteDavObject turns the resource at href into a tombstone.
func (t *Tx) DeleteDavObject(collectionID, href string) error {
	o, err := t.DavObject(collectionID, href)
	if err != nil {
		return err
	}
	return t.tombstoneDav(o)
}

// DeleteDav turns the resource with that ID into a tombstone.
func (t *Tx) DeleteDav(id string) error {
	o, err := t.DavByID(id)
	if err != nil {
		return err
	}
	return t.tombstoneDav(o)
}

// tombstoneDav deletes a resource: a changes row and a new rev on the server,
// an outbox row on a client (where the tombstone keeps its base rev).
func (t *Tx) tombstoneDav(o *model.DavObject) error {
	rev := o.Rev
	if t.role == RoleServer {
		var err error
		if rev, err = t.logChange(model.EntityDav, o.ID, o.CollectionID, model.OpDelete); err != nil {
			return err
		}
	}
	o.Deleted, o.Updated, o.Rev = true, model.Now(), rev
	if err := t.exec(`UPDATE dav_objects SET deleted = 1, updated = ?, rev = ? WHERE id = ?`, o.Updated, rev, o.ID); err != nil {
		return err
	}
	if err := t.unindex(o.ID); err != nil {
		return err
	}
	if t.role == RoleServer {
		return nil
	}
	return t.enqueue(model.EntityDav, o.ID, model.OpDelete, rev, o)
}

// LiveDavIn counts the live resources in a collection.
func (t *Tx) LiveDavIn(collectionID string) (int, error) {
	var n int
	err := t.tx.QueryRowContext(t.ctx, `SELECT count(*) FROM dav_objects WHERE collection_id = ? AND deleted = 0`, collectionID).Scan(&n)
	return n, err
}

// deleteDavIn tombstones every live resource of a collection, before the
// collection itself is deleted.
func (t *Tx) deleteDavIn(collectionID string) error {
	objs, err := listDav(t.ctx, t.q(), `collection_id = ? AND deleted = 0`, collectionID)
	if err != nil {
		return err
	}
	for _, o := range objs {
		if err := t.tombstoneDav(o); err != nil {
			return err
		}
	}
	return nil
}

// DavFilter selects live DAV objects for FindDav. Zero fields do not filter.
type DavFilter struct {
	Component    model.Component
	CollectionID string
	IDPrefix     string // case-insensitive
	UID          string
	SummaryLike  string // case-insensitive substring of SUMMARY or FN
	Category     string // exact category
	Order        string // "summary" (default), "dtstart", "due", "updated"
	Limit        int
}

// CountDav is how many live DAV objects of a component there are: the
// menu's count of contacts (decision 0099).
func (db *DB) CountDav(ctx context.Context, c model.Component) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT count(*) FROM dav_objects WHERE deleted = 0 AND component = ?`, c).Scan(&n)
	return n, err
}

// FindDav lists live DAV objects matching f.
func (db *DB) FindDav(ctx context.Context, f DavFilter) ([]*model.DavObject, error) {
	where := []string{`deleted = 0`}
	var args []any
	if f.Component != "" {
		where, args = append(where, `component = ?`), append(args, f.Component)
	}
	if f.CollectionID != "" {
		where, args = append(where, `collection_id = ?`), append(args, f.CollectionID)
	}
	if f.IDPrefix != "" {
		where, args = append(where, `id LIKE ? ESCAPE '\'`), append(args, likeEscape(strings.ToUpper(f.IDPrefix))+"%")
	}
	if f.UID != "" {
		where, args = append(where, `uid = ?`), append(args, f.UID)
	}
	if f.SummaryLike != "" {
		where, args = append(where, `lower(coalesce(summary, '')) LIKE ? ESCAPE '\'`), append(args, "%"+likeEscape(strings.ToLower(f.SummaryLike))+"%")
	}
	if f.Category != "" {
		where, args = append(where, `EXISTS (SELECT 1 FROM json_each(dav_objects.categories) WHERE value = ?)`), append(args, f.Category)
	}
	order := map[string]string{"": `lower(coalesce(summary, '')), id`, "summary": `lower(coalesce(summary, '')), id`,
		"dtstart": `dtstart_utc IS NULL, dtstart_utc, id`, "due": `due_utc IS NULL, due_utc, priority IS NULL, priority, id`,
		"updated": `updated DESC, id`}[f.Order]
	if order == "" {
		return nil, fmt.Errorf("store: unknown order %q", f.Order)
	}
	q := strings.Join(where, " AND ") + " ORDER BY " + order
	if f.Limit > 0 {
		q += fmt.Sprintf(" LIMIT %d", f.Limit)
	}
	return listDav(ctx, db, q, args...)
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
