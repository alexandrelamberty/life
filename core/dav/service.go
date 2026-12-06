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
	"slices"
	"strings"
	"time"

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

// Defaults are the default collection slugs of config.toml.
type Defaults struct {
	Calendar, TaskList, Journal, Addressbook string
}

// Service works on the DAV objects of one client database.
type Service struct {
	DB       *store.DB
	Defaults Defaults
	// Zone is the IANA name of the local time zone, for times typed without
	// one ("" = UTC). Loc is that zone, for agenda days (nil = time.Local).
	Zone string
	Loc  *time.Location
	Now  func() time.Time // nil = time.Now
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) loc() *time.Location {
	if s.Loc != nil {
		return s.Loc
	}
	return time.Local
}

// Options are the davdoc options for writing now.
func (s *Service) Options() davdoc.Options {
	return davdoc.Options{Now: s.now(), Zone: s.Zone}
}

func (s *Service) defaultSlug(kind davdoc.Kind) string {
	switch kind {
	case davdoc.Task:
		return s.Defaults.TaskList
	case davdoc.Journal:
		return s.Defaults.Journal
	case davdoc.Contact:
		return s.Defaults.Addressbook
	}
	return s.Defaults.Calendar
}

// takes reports whether a collection can hold objects of kind.
func takes(c *model.Collection, kind davdoc.Kind) bool {
	if kind == davdoc.Contact {
		return c.Kind == model.KindAddressbook
	}
	return c.Kind == model.KindCalendar && slices.Contains(c.Components, kind.Component())
}

// collectionKind is the collection kind that holds objects of kind.
func collectionKind(kind davdoc.Kind) model.CollectionKind {
	if kind == davdoc.Contact {
		return model.KindAddressbook
	}
	return model.KindCalendar
}

// Collection returns the collection to put a new object of kind in: the
// one named by slug, else the configured default, else the only one that
// takes the kind. Without any, it creates "personal" (a calendar for events,
// tasks and journal entries) or "contacts" (decision 0026).
func (s *Service) Collection(ctx context.Context, kind davdoc.Kind, slug string) (*model.Collection, error) {
	if slug == "" {
		slug = s.defaultSlug(kind)
	}
	ck := collectionKind(kind)
	if slug != "" {
		c, err := s.DB.CollectionBySlug(ctx, ck, slug)
		if errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("no %s %q (see: life collections list): %w", ck, slug, ErrNotFound)
		}
		if err != nil {
			return nil, err
		}
		if !takes(c, kind) {
			return nil, &model.ValidationError{Field: string(ck), Msg: fmt.Sprintf("%q does not take %ss (it takes %s)", slug, kind, components(c))}
		}
		return c, nil
	}
	all, err := s.DB.Collections(ctx, ck)
	if err != nil {
		return nil, err
	}
	var fit []*model.Collection
	for _, c := range all {
		if takes(c, kind) {
			fit = append(fit, c)
		}
	}
	switch len(fit) {
	case 1:
		return fit[0], nil
	case 0:
		return s.createDefault(ctx, kind)
	}
	names := make([]string, len(fit))
	for i, c := range fit {
		names[i] = c.Slug
	}
	key := map[davdoc.Kind]string{davdoc.Event: "calendar", davdoc.Task: "task_list", davdoc.Journal: "journal",
		davdoc.Contact: "addressbook"}[kind]
	return nil, &model.ValidationError{Field: string(ck), Msg: fmt.Sprintf(
		"%d %ss take %ss (%s): choose one with --%s, or set defaults.%s in config.toml",
		len(fit), ck, kind, strings.Join(names, ", "), flagName(kind), key)}
}

func flagName(kind davdoc.Kind) string {
	switch kind {
	case davdoc.Task:
		return "list"
	case davdoc.Contact:
		return "addressbook"
	}
	return "calendar"
}

func components(c *model.Collection) string {
	if c.Kind == model.KindAddressbook {
		return "contacts"
	}
	var out []string
	for _, comp := range c.Components {
		out = append(out, string(davdoc.KindOf(comp))+"s")
	}
	return strings.Join(out, ", ")
}

func (s *Service) createDefault(ctx context.Context, kind davdoc.Kind) (*model.Collection, error) {
	now := model.Timestamp{Time: s.now()}
	c := &model.Collection{ID: model.NewID(), Kind: collectionKind(kind), Created: now, Updated: now}
	if kind == davdoc.Contact {
		c.Slug, c.DisplayName = "contacts", "Contacts"
	} else {
		c.Slug, c.DisplayName = "personal", "Personal"
		c.Components = []model.Component{model.CompEvent, model.CompTodo, model.CompJournal}
	}
	// A deleted one may hold the slug: PutCollection revives it.
	if err := s.DB.Update(ctx, func(tx *store.Tx) error { return tx.PutCollection(c) }); err != nil {
		return nil, err
	}
	if !takes(c, kind) {
		return nil, fmt.Errorf("%s %q does not take %ss", c.Kind, c.Slug, kind)
	}
	return c, nil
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
