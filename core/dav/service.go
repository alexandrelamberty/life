// Package dav is the service for events, tasks, journal entries and
// contacts on a client (spec section 11), shared by the CLI and the apps
// like core/items: choosing collections, resolving refs, creating, saving,
// completing and deleting objects, and the offline agenda. Objects are edited
// through core/davdoc, so only the properties the user changed are
// rewritten (D2).
package dav

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"life/core/collections"
	"life/core/davdoc"
	"life/core/ical"
	"life/core/model"
	"life/core/store"
)

// ErrNotFound is returned when a ref matches no live object.
var ErrNotFound = store.ErrNotFound

// AmbiguousError is returned when a ref matches several objects.
type AmbiguousError struct {
	Ref     string
	Matches []*model.DavObject
}

func (e *AmbiguousError) Error() string {
	return fmt.Sprintf("%q matches %d entries", e.Ref, len(e.Matches))
}

// Service works on the DAV objects of one client database.
type Service struct {
	DB *store.DB
	// Collections chooses the collection of new objects (defaults); nil =
	// no defaults: the only collection that fits.
	Collections *collections.Service
	// Zone is the IANA name of the local time zone, for times typed without
	// one ("" = UTC). Loc is that zone, for agenda days (nil = time.Local).
	Zone string
	Loc  *time.Location
	// Local, when set, is the zone instead of Zone and Loc, and may change
	// while the service runs (decision 0034).
	Local *Local
	Now   func() time.Time // nil = time.Now
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) loc() *time.Location {
	if s.Local != nil {
		return s.Local.Location()
	}
	if s.Loc != nil {
		return s.Loc
	}
	return time.Local
}

// Options are the davdoc options for writing now.
func (s *Service) Options() davdoc.Options {
	return davdoc.Options{Now: s.now(), Zone: s.zone()}
}

// Location is the local zone, for days and for showing times.
func (s *Service) Location() *time.Location { return s.loc() }

// ZoneName is the IANA name of the local zone, for times typed without one
// ("" = UTC).
func (s *Service) ZoneName() string { return s.zone() }

// zone is the IANA name of the local zone ("" = UTC).
func (s *Service) zone() string {
	if s.Local != nil {
		return s.Local.Name()
	}
	return s.Zone
}

// Collection returns the collection to put a new object of kind in: the
// one named by slug, else the default, else the only one that takes the
// kind. Without any, it creates "personal" (a calendar for events, tasks and
// journal entries) or "contacts" (decision 0026). With several and no
// default it returns a *collections.ChooseError (decision 0033).
func (s *Service) Collection(ctx context.Context, kind davdoc.Kind, slug string) (*model.Collection, error) {
	cs := s.Collections
	if cs == nil {
		cs = &collections.Service{DB: s.DB}
	}
	return cs.For(ctx, collections.Of(kind), slug)
}

// Resolve finds one live object of kind from a ref: a full ID, a unique ID
// prefix of 4 or more characters, a UID, or a summary (name) query.
func (s *Service) Resolve(ctx context.Context, kind davdoc.Kind, ref string) (*model.DavObject, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, &model.ValidationError{Field: "ref", Msg: "empty"}
	}
	comp := kind.Component()
	if up := strings.ToUpper(ref); model.IsID(up) {
		o, err := s.DB.DavByID(ctx, up)
		if err == nil && o.Component != comp {
			return nil, fmt.Errorf("%s is a %s, not a %s: %w", up, davdoc.KindOf(o.Component), kind, ErrNotFound)
		}
		if err == nil || !errors.Is(err, store.ErrNotFound) {
			return o, err
		}
	}
	one := func(f store.DavFilter) (*model.DavObject, bool, error) {
		f.Component = comp
		m, err := s.DB.FindDav(ctx, f)
		switch {
		case err != nil:
			return nil, false, err
		case len(m) == 1:
			return m[0], true, nil
		case len(m) > 1:
			return nil, false, &AmbiguousError{Ref: ref, Matches: m}
		}
		return nil, false, nil
	}
	if len(ref) >= 4 && isIDPrefix(ref) {
		if o, ok, err := one(store.DavFilter{IDPrefix: ref}); ok || err != nil {
			return o, err
		}
	}
	if o, ok, err := one(store.DavFilter{UID: ref}); ok || err != nil {
		return o, err
	}
	matches, err := s.DB.FindDav(ctx, store.DavFilter{Component: comp, SummaryLike: ref})
	if err != nil {
		return nil, err
	}
	var exact []*model.DavObject
	for _, o := range matches {
		if o.Summary != nil && strings.EqualFold(*o.Summary, ref) {
			exact = append(exact, o)
		}
	}
	switch {
	case len(exact) == 1:
		return exact[0], nil
	case len(matches) == 1:
		return matches[0], nil
	case len(matches) == 0:
		return nil, fmt.Errorf("no %s matches %q: %w", kind, ref, ErrNotFound)
	}
	return nil, &AmbiguousError{Ref: ref, Matches: matches}
}

func isIDPrefix(s string) bool {
	for _, r := range strings.ToUpper(s) {
		if !strings.ContainsRune("0123456789ABCDEFGHJKMNPQRSTVWXYZ", r) {
			return false
		}
	}
	return true
}

// Create builds a new object from fields in the collection named by slug
// (or the default one, see Collection) and saves it.
func (s *Service) Create(ctx context.Context, kind davdoc.Kind, slug string, f davdoc.Fields) (*model.DavObject, error) {
	return s.CreateID(ctx, model.NewID(), kind, slug, f)
}

// CreateID is Create with the object ID chosen by the caller (D7), such as
// an editor buffer's.
func (s *Service) CreateID(ctx context.Context, id string, kind davdoc.Kind, slug string, f davdoc.Fields) (*model.DavObject, error) {
	c, err := s.Collection(ctx, kind, slug)
	if err != nil {
		return nil, err
	}
	opt := s.Options()
	if kind == davdoc.Contact {
		opt.CardVersion = s.cardVersion(ctx, c)
	}
	raw, uid, err := davdoc.New(kind, f, opt)
	if err != nil {
		return nil, err
	}
	o := &model.DavObject{ID: id, CollectionID: c.ID, Href: davdoc.Href(kind, uid), Raw: raw,
		Created: model.Timestamp{Time: s.now()}}
	return o, s.save(ctx, o)
}

// cardVersion is the vCard version for new contacts in an address book:
// 3.0 when it holds only 3.0 cards, else 4.0 (section 5).
func (s *Service) cardVersion(ctx context.Context, c *model.Collection) string {
	objs, err := s.DB.FindDav(ctx, store.DavFilter{CollectionID: c.ID, Limit: 50})
	if err != nil || len(objs) == 0 {
		return "4.0"
	}
	for _, o := range objs {
		if !strings.Contains(o.Raw, "VERSION:3.0") {
			return "4.0"
		}
	}
	return "3.0"
}

func (s *Service) save(ctx context.Context, o *model.DavObject) error {
	return s.DB.Update(ctx, func(tx *store.Tx) error { return s.SaveTx(tx, o) })
}

// SaveRaw stores a new version of an object's raw text; a non-empty slug
// moves it to that collection of the same kind.
func (s *Service) SaveRaw(ctx context.Context, o *model.DavObject, raw, slug string) error {
	if err := s.SetCollection(ctx, o, slug); err != nil {
		return err
	}
	o.Raw = raw
	return s.save(ctx, o)
}

// Move moves objects to the collection named by slug, of their kind, in one
// transaction (decision 0078): each keeps its raw text byte for byte and
// gets its log row; one already there is left as it is. It returns the
// objects it moved. Objects of different kinds, or a collection that does
// not take them, are an error and nothing moves.
func (s *Service) Move(ctx context.Context, objs []*model.DavObject, slug string) ([]*model.DavObject, error) {
	if strings.TrimSpace(slug) == "" {
		return nil, &model.ValidationError{Field: "to", Msg: "no collection to move to"}
	}
	if len(objs) == 0 {
		return nil, nil
	}
	kind := davdoc.KindOf(objs[0].Component)
	for _, o := range objs[1:] {
		if k := davdoc.KindOf(o.Component); k != kind {
			return nil, &model.ValidationError{Field: "ref", Msg: fmt.Sprintf("objects of different kinds (%s and %s) do not move together", kind, k)}
		}
	}
	c, err := s.Collection(ctx, kind, slug)
	if err != nil {
		return nil, err
	}
	var moved []*model.DavObject
	seen := map[string]bool{}
	err = s.DB.Update(ctx, func(tx *store.Tx) error {
		moved = moved[:0]
		for _, o := range objs {
			if o.CollectionID == c.ID || seen[o.ID] {
				continue
			}
			seen[o.ID] = true
			m := *o
			m.CollectionID = c.ID
			if err := s.SaveTx(tx, &m); err != nil {
				if errors.Is(err, store.ErrUIDConflict) {
					return fmt.Errorf("%s %q: %s already holds one with its UID or file name: %w",
						kind, davTitleOf(o), c.Slug, err)
				}
				return err
			}
			moved = append(moved, &m)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, m := range moved {
		for _, o := range objs {
			if o.ID == m.ID {
				*o = *m
			}
		}
	}
	return moved, nil
}

func davTitleOf(o *model.DavObject) string {
	if o.Summary != nil && *o.Summary != "" {
		return *o.Summary
	}
	return o.ID
}

// SetCollection moves o (not yet saved) to the collection named by slug, of
// its kind; "" or its current one leaves it where it is.
func (s *Service) SetCollection(ctx context.Context, o *model.DavObject, slug string) error {
	if slug == "" {
		return nil
	}
	if cur, err := s.DB.Collection(ctx, o.CollectionID); err == nil && cur.Slug == slug {
		return nil
	}
	c, err := s.Collection(ctx, davdoc.KindOf(o.Component), slug)
	if err != nil {
		return err
	}
	o.CollectionID = c.ID
	return nil
}

// SaveTx saves o in tx, stamped as updated now.
func (s *Service) SaveTx(tx *store.Tx, o *model.DavObject) error {
	o.Updated = model.Timestamp{Time: s.now()}
	return tx.PutDavObject(o)
}

// Update applies changed fields to an object (old are the fields it had).
func (s *Service) Update(ctx context.Context, o *model.DavObject, old, f davdoc.Fields) error {
	raw, err := davdoc.Apply(o.Raw, davdoc.KindOf(o.Component), old, f, s.Options())
	if err != nil {
		return err
	}
	if raw == o.Raw {
		return nil
	}
	return s.SaveRaw(ctx, o, raw, "")
}

// Change is new fields for an object; Old are the fields it had.
type Change struct {
	Obj      *model.DavObject
	Old, New davdoc.Fields
}

// UpdateMany applies changes to several objects in one transaction, all or
// none, each with its log row (decision 0106). It returns how many objects
// changed: one whose text comes out the same is left as it is. On success
// each changed object holds its new text.
func (s *Service) UpdateMany(ctx context.Context, chs []Change) (int, error) {
	raws := make([]string, len(chs))
	for i, c := range chs {
		raw, err := davdoc.Apply(c.Obj.Raw, davdoc.KindOf(c.Obj.Component), c.Old, c.New, s.Options())
		if err != nil {
			return 0, fmt.Errorf("%s: %w", davTitleOf(c.Obj), err)
		}
		raws[i] = raw
	}
	var saved []model.DavObject
	err := s.DB.Update(ctx, func(tx *store.Tx) error {
		saved = saved[:0]
		for i, c := range chs {
			if raws[i] == c.Obj.Raw {
				continue
			}
			m := *c.Obj
			m.Raw = raws[i]
			if err := s.SaveTx(tx, &m); err != nil {
				return err
			}
			saved = append(saved, m)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for _, m := range saved {
		for _, c := range chs {
			if c.Obj.ID == m.ID {
				*c.Obj = m
			}
		}
	}
	return len(saved), nil
}

// Done marks a task completed. A recurring task is completed as a whole
// (decision 0026).
func (s *Service) Done(ctx context.Context, o *model.DavObject) (recurring bool, err error) {
	_, f, _, err := davdoc.Extract(o.Raw)
	if err != nil {
		return false, err
	}
	nf := f
	done := "COMPLETED"
	nf.Status = &done
	recurring = strings.Contains(o.Raw, "RRULE")
	return recurring, s.Update(ctx, o, f, nf)
}

// Delete deletes an object.
func (s *Service) Delete(ctx context.Context, id string) error {
	return s.DB.Update(ctx, func(tx *store.Tx) error { return tx.DeleteDav(id) })
}

// Document renders an object as Life Markdown, with the facts the user
// should know before editing it.
func (s *Service) Document(ctx context.Context, o *model.DavObject) ([]byte, davdoc.Notes, error) {
	kind, f, notes, err := davdoc.Extract(o.Raw)
	if err != nil {
		return nil, notes, err
	}
	slug := ""
	if c, err := s.DB.Collection(ctx, o.CollectionID); err == nil {
		slug = c.Slug
	}
	m := davdoc.Meta{ID: o.ID, Kind: kind, Collection: slug, UID: o.UID, Updated: o.Updated, Rev: o.Rev}
	b, err := davdoc.Render(m, f, s.loc())
	return b, notes, err
}

// Parse reads an object's fields from raw (a shorthand for davdoc.Extract).
func Parse(raw string) (davdoc.Fields, error) {
	_, f, _, err := davdoc.Extract(raw)
	return f, err
}

// parsed returns the core/ical form of an object for expansion.
func parsed(o *model.DavObject) (*ical.Object, error) {
	return ical.Parse([]byte(o.Raw), strings.TrimSuffix(strings.TrimSuffix(o.Href, ".vcf"), ".ics"))
}
