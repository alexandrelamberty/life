// Package collections manages notebooks, calendars and address books on a
// client, for the CLI and the apps (decision 0033): listing them with what
// they hold, creating, changing and deleting them, and the default
// collection for new items, events, tasks, journal entries and contacts.
//
// A default comes from config.toml's [defaults] when the file sets one,
// else from the device's database (the settings table, by collection ID, so
// a rename keeps it), else it is the only collection that fits. With several
// that fit and no default, For returns a *ChooseError: the CLI asks for a
// flag, the app shows a chooser.
package collections

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"life/core/davdoc"
	"life/core/model"
	"life/core/store"
)

// ErrNotFound: no live collection matches.
var ErrNotFound = store.ErrNotFound

// Purpose is what a default collection is for.
type Purpose string

// The purposes; the DAV ones are the davdoc kinds.
const (
	Notebook Purpose = "notebook"
	Event    Purpose = Purpose(davdoc.Event)
	Task     Purpose = Purpose(davdoc.Task)
	Journal  Purpose = Purpose(davdoc.Journal)
	Contact  Purpose = Purpose(davdoc.Contact)
)

// Purposes lists every purpose, in display order.
var Purposes = []Purpose{Notebook, Event, Task, Journal, Contact}

// FallbackNotebook is the notebook new items go to without any default; it
// is created on first use (decision 0012).
const FallbackNotebook = "inbox"

// Of returns the purpose of a DAV kind.
func Of(k davdoc.Kind) Purpose { return Purpose(k) }

// ParsePurpose reads a purpose as typed: notebook, event, task, journal or
// contact, singular or plural.
func ParsePurpose(s string) (Purpose, error) {
	p := Purpose(strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), "s"))
	if slices.Contains(Purposes, p) {
		return p, nil
	}
	return "", &model.ValidationError{Field: "purpose", Msg: fmt.Sprintf("%q: want notebook, event, task, journal or contact", s)}
}

// Kind is the kind of collection that serves p.
func (p Purpose) Kind() model.CollectionKind {
	switch p {
	case Notebook:
		return model.KindNotebook
	case Contact:
		return model.KindAddressbook
	}
	return model.KindCalendar
}

// Component is the DAV component p is about ("" for notebooks).
func (p Purpose) Component() model.Component {
	if p == Notebook {
		return ""
	}
	return davdoc.Kind(p).Component()
}

// Plural names what p is about in messages: "items", "tasks"…
func (p Purpose) Plural() string {
	switch p {
	case Notebook:
		return "items"
	case Journal:
		return "journal entries"
	}
	return string(p) + "s"
}

// ConfigKey is p's key in config.toml's [defaults].
func (p Purpose) ConfigKey() string {
	switch p {
	case Event:
		return "calendar"
	case Task:
		return "task_list"
	case Contact:
		return "addressbook"
	}
	return string(p)
}

func settingKey(p Purpose) string { return "default." + string(p) }

// Takes reports whether c can hold what p is about.
func Takes(c *model.Collection, p Purpose) bool {
	if c.Kind != p.Kind() {
		return false
	}
	return c.Kind != model.KindCalendar || slices.Contains(c.Components, p.Component())
}

// Source says where a default comes from.
type Source string

// The sources of a default, in order of precedence.
const (
	FromConfig Source = "config" // config.toml [defaults]
	FromStored Source = "stored" // set on this device (life collections default, the app)
	FromOnly   Source = "only"   // the only collection that fits
)

// Default is the default collection for a purpose.
type Default struct {
	Purpose    Purpose           `json:"purpose"`
	Collection *model.Collection `json:"collection,omitempty"` // nil when there is none
	Source     Source            `json:"source,omitempty"`
	// ConfigSlug is config.toml's slug when Source is FromConfig, also when
	// no such collection exists (Collection is then nil).
	ConfigSlug string `json:"config_slug,omitempty"`
}

// ChooseError: several collections fit and none is the default.
type ChooseError struct {
	Purpose    Purpose
	Candidates []*model.Collection
}

func (e *ChooseError) Error() string {
	names := make([]string, len(e.Candidates))
	for i, c := range e.Candidates {
		names[i] = Label(c)
	}
	return fmt.Sprintf("%d %ss take %s (%s) and none is the default for them",
		len(e.Candidates), e.Purpose.Kind(), e.Purpose.Plural(), strings.Join(names, ", "))
}

// Label names a collection for people: its display name, with the slug
// when they differ.
func Label(c *model.Collection) string {
	if c.DisplayName == "" || c.DisplayName == c.Slug {
		return c.Slug
	}
	return fmt.Sprintf("%s [%s]", c.DisplayName, c.Slug)
}

// Service manages the collections of one client database.
type Service struct {
	DB *store.DB
	// Config holds the slugs config.toml's [defaults] sets, by purpose;
	// SetConfig changes it later.
	Config map[Purpose]string
	Now    func() model.Timestamp // nil = model.Now

	mu sync.RWMutex // guards Config after SetConfig
}

// SetConfig replaces the slugs config.toml's [defaults] sets, while the
// service is in use (the desktop app's settings, decision 0040).
func (s *Service) SetConfig(m map[Purpose]string) {
	s.mu.Lock()
	s.Config = m
	s.mu.Unlock()
}

func (s *Service) configured(p Purpose) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Config[p]
}

func (s *Service) now() model.Timestamp {
	if s.Now != nil {
		return s.Now()
	}
	return model.Now()
}

// reader is what default resolution reads, from the database or inside a
// transaction.
type reader interface {
	collection(id string) (*model.Collection, error)
	bySlug(kind model.CollectionKind, slug string) (*model.Collection, error)
	list(kind model.CollectionKind) ([]*model.Collection, error)
	setting(key string) (string, error)
}

type dbReader struct {
	ctx context.Context
	db  *store.DB
}

func (r dbReader) collection(id string) (*model.Collection, error) { return r.db.Collection(r.ctx, id) }
func (r dbReader) bySlug(k model.CollectionKind, slug string) (*model.Collection, error) {
	return r.db.CollectionBySlug(r.ctx, k, slug)
}
func (r dbReader) list(k model.CollectionKind) ([]*model.Collection, error) {
	return r.db.Collections(r.ctx, k)
}
func (r dbReader) setting(key string) (string, error) { return r.db.Setting(r.ctx, key) }

type txReader struct{ tx *store.Tx }

func (r txReader) collection(id string) (*model.Collection, error) { return r.tx.Collection(id) }
func (r txReader) bySlug(k model.CollectionKind, slug string) (*model.Collection, error) {
	return r.tx.CollectionBySlug(k, slug)
}
func (r txReader) list(k model.CollectionKind) ([]*model.Collection, error) {
	return r.tx.Collections(k)
}
func (r txReader) setting(key string) (string, error) { return r.tx.Setting(key) }

// Default returns the default collection for p. Notebooks have no "only
// one" rule: without a default, items go to FallbackNotebook.
func (s *Service) Default(ctx context.Context, p Purpose) (Default, error) {
	return s.resolve(dbReader{ctx, s.DB}, p)
}

// DefaultTx is Default inside a transaction.
func (s *Service) DefaultTx(tx *store.Tx, p Purpose) (Default, error) {
	return s.resolve(txReader{tx}, p)
}

func (s *Service) resolve(r reader, p Purpose) (Default, error) {
	d := Default{Purpose: p}
	if slug := s.configured(p); slug != "" {
		d.Source, d.ConfigSlug = FromConfig, slug
		c, err := r.bySlug(p.Kind(), slug)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return d, err
		}
		d.Collection = c
		return d, nil
	}
	id, err := r.setting(settingKey(p))
	if err != nil {
		return d, err
	}
	if id != "" {
		c, err := r.collection(id)
		switch {
		case err == nil && Takes(c, p):
			d.Collection, d.Source = c, FromStored
			return d, nil
		case err != nil && !errors.Is(err, ErrNotFound):
			return d, err
		}
		// Deleted, or no longer takes p: ignored.
	}
	if p == Notebook {
		return d, nil
	}
	fit, err := fitting(r, p)
	if err != nil {
		return d, err
	}
	if len(fit) == 1 {
		d.Collection, d.Source = fit[0], FromOnly
	}
	return d, nil
}

func fitting(r reader, p Purpose) ([]*model.Collection, error) {
	all, err := r.list(p.Kind())
	if err != nil {
		return nil, err
	}
	var fit []*model.Collection
	for _, c := range all {
		if Takes(c, p) {
			fit = append(fit, c)
		}
	}
	return fit, nil
}

// Defaults returns the default of every purpose.
func (s *Service) Defaults(ctx context.Context) ([]Default, error) {
	out := make([]Default, 0, len(Purposes))
	for _, p := range Purposes {
		d, err := s.Default(ctx, p)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// SetDefault makes the live collection id this device's default for p; ""
// clears it. config.toml, when it sets p, still wins.
func (s *Service) SetDefault(ctx context.Context, p Purpose, id string) error {
	if !slices.Contains(Purposes, p) {
		return &model.ValidationError{Field: "purpose", Msg: fmt.Sprintf("unknown purpose %q", p)}
	}
	return s.DB.Update(ctx, func(tx *store.Tx) error {
		if id != "" {
			c, err := tx.Collection(id)
			if err != nil {
				return err
			}
			if !Takes(c, p) {
				return &model.ValidationError{Field: "collection",
					Msg: fmt.Sprintf("%s %s does not take %s", c.Kind, Label(c), p.Plural())}
			}
		}
		return tx.SetSetting(settingKey(p), id)
	})
}

// For returns the collection to put a new event, task, journal entry or
// contact in: the one named by slug, else the default, else the only one
// that fits. Without any it creates "personal" (a calendar for events,
// tasks and journal entries) or "contacts" (decision 0026). With several and
// no default it returns a *ChooseError.
func (s *Service) For(ctx context.Context, p Purpose, slug string) (*model.Collection, error) {
	if p == Notebook {
		return nil, fmt.Errorf("collections: For is for calendars and address books")
	}
	ck := p.Kind()
	if slug == "" {
		d, err := s.Default(ctx, p)
		if err != nil {
			return nil, err
		}
		if d.Collection != nil {
			if !Takes(d.Collection, p) {
				return nil, notTaking(d.Collection, p)
			}
			return d.Collection, nil
		}
		slug = d.ConfigSlug
	}
	if slug != "" {
		c, err := s.DB.CollectionBySlug(ctx, ck, slug)
		if errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("no %s %q (see: life collections list): %w", ck, slug, ErrNotFound)
		}
		if err != nil {
			return nil, err
		}
		if !Takes(c, p) {
			return nil, notTaking(c, p)
		}
		return c, nil
	}
	fit, err := fitting(dbReader{ctx, s.DB}, p)
	if err != nil {
		return nil, err
	}
	if len(fit) == 0 {
		return s.createDefault(ctx, p)
	}
	return nil, &ChooseError{Purpose: p, Candidates: fit}
}

func notTaking(c *model.Collection, p Purpose) error {
	return &model.ValidationError{Field: string(c.Kind),
		Msg: fmt.Sprintf("%q does not take %s (it takes %s)", c.Slug, p.Plural(), Holds(c))}
}

// Holds names what a collection takes: "events, tasks", "contacts", "items".
func Holds(c *model.Collection) string {
	switch c.Kind {
	case model.KindAddressbook:
		return "contacts"
	case model.KindNotebook:
		return "items"
	}
	var out []string
	for _, comp := range c.Components {
		out = append(out, Of(davdoc.KindOf(comp)).Plural())
	}
	return strings.Join(out, ", ")
}

func (s *Service) createDefault(ctx context.Context, p Purpose) (*model.Collection, error) {
	now := s.now()
	c := &model.Collection{ID: model.NewID(), Kind: p.Kind(), Created: now, Updated: now}
	if p == Contact {
		c.Slug, c.DisplayName = "contacts", "Contacts"
	} else {
		c.Slug, c.DisplayName = "personal", "Personal"
		c.Components = []model.Component{model.CompEvent, model.CompTodo, model.CompJournal}
	}
	// A deleted one may hold the slug: PutCollection revives it.
	if err := s.DB.Update(ctx, func(tx *store.Tx) error { return tx.PutCollection(c) }); err != nil {
		return nil, err
	}
	if !Takes(c, p) {
		return nil, notTaking(c, p)
	}
	return c, nil
}

// NotebookSlugTx is the notebook a new item goes to when none is named:
// config.toml's, else the device's default, else FallbackNotebook.
func (s *Service) NotebookSlugTx(tx *store.Tx) (string, error) {
	return notebookSlug(s.DefaultTx(tx, Notebook))
}

// NotebookSlug is NotebookSlugTx outside a transaction.
func (s *Service) NotebookSlug(ctx context.Context) (string, error) {
	return notebookSlug(s.Default(ctx, Notebook))
}

func notebookSlug(d Default, err error) (string, error) {
	switch {
	case err != nil:
		return "", err
	case d.ConfigSlug != "":
		return d.ConfigSlug, nil // created on first use when missing
	case d.Collection != nil:
		return d.Collection.Slug, nil
	}
	return FallbackNotebook, nil
}
