package services

import (
	"context"
	"errors"
	"slices"

	"life/core/collections"
	"life/core/model"
)

// Collections in the app (decision 0033): the Collections page lists,
// creates, changes and deletes notebooks, calendars and address books, and
// sets this device's default ones. Slugs are not renamed here: they are part
// of the DAV address phones use.

// CollectionService manages collections and their defaults.
type CollectionService struct{ a *App }

// CollectionInfo is a collection for the Collections page.
type CollectionInfo struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"` // notebook, calendar, addressbook
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Color       string    `json:"color"`
	Count       int       `json:"count"`       // items, or events, tasks, journal entries and contacts
	Holding     []Holding `json:"holding"`     // calendars: per kind it takes or still holds
	DefaultFor  []string  `json:"default_for"` // purposes: notebook, event, task, journal, contact
}

// Holding is one kind of object in a calendar.
type Holding struct {
	Purpose string `json:"purpose"` // event, task, journal
	Takes   bool   `json:"takes"`   // new ones may be added
	Count   int    `json:"count"`
}

// CollectionInput creates or changes a collection. Holds is what a
// calendar takes: event, task, journal.
type CollectionInput struct {
	Kind        string   `json:"kind"` // creating only
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Color       string   `json:"color"` // "" = none
	Holds       []string `json:"holds"`
}

// DefaultInfo is the default collection for one purpose.
type DefaultInfo struct {
	Purpose    string      `json:"purpose"` // notebook, event, task, journal, contact
	Collection *Collection `json:"collection"`
	// Source: config (config.toml, which the app does not change), stored
	// (set on this device), only (the only one that fits), "" (none).
	Source     string `json:"source"`
	ConfigSlug string `json:"config_slug"` // config.toml's slug, also when missing
}

func infoOf(in collections.Info) CollectionInfo {
	c := in.Collection
	out := CollectionInfo{ID: c.ID, Kind: string(c.Kind), Slug: c.Slug, Name: collectionOf(c).Name,
		Description: c.Description, Color: c.Color, Count: in.Count, Holding: []Holding{}, DefaultFor: []string{}}
	for _, h := range in.Holding {
		out.Holding = append(out.Holding, Holding{Purpose: string(h.Purpose), Takes: h.Takes, Count: h.Count})
	}
	for _, p := range in.DefaultFor {
		out.DefaultFor = append(out.DefaultFor, string(p))
	}
	return out
}

// List lists every collection: notebooks, calendars, then address books,
// each by slug.
func (s *CollectionService) List() ([]CollectionInfo, error) {
	list, err := s.a.c.Collections.List(context.Background(), "")
	if err != nil {
		return nil, err
	}
	order := map[model.CollectionKind]int{model.KindNotebook: 0, model.KindCalendar: 1, model.KindAddressbook: 2}
	slices.SortStableFunc(list, func(x, y collections.Info) int { return order[x.Kind] - order[y.Kind] })
	out := make([]CollectionInfo, 0, len(list))
	for _, in := range list {
		out = append(out, infoOf(in))
	}
	return out, nil
}

// Defaults returns the default collection of every purpose.
func (s *CollectionService) Defaults() ([]DefaultInfo, error) {
	ds, err := s.a.c.Collections.Defaults(context.Background())
	if err != nil {
		return nil, err
	}
	out := make([]DefaultInfo, 0, len(ds))
	for _, d := range ds {
		di := DefaultInfo{Purpose: string(d.Purpose), Source: string(d.Source), ConfigSlug: d.ConfigSlug}
		if d.Collection != nil {
			c := collectionOf(d.Collection)
			di.Collection = &c
		}
		out = append(out, di)
	}
	return out, nil
}

// SetDefault makes collection id this device's default for purpose; ""
// clears it.
func (s *CollectionService) SetDefault(purpose, id string) error {
	p, err := collections.ParsePurpose(purpose)
	if err != nil {
		return err
	}
	if err := s.a.c.Collections.SetDefault(context.Background(), p, id); err != nil {
		return err
	}
	s.a.changed()
	return nil
}

func holds(in []string) ([]model.Component, error) {
	out := []model.Component{}
	for _, h := range in {
		p, err := collections.ParsePurpose(h)
		if err != nil {
			return nil, err
		}
		if p.Kind() != model.KindCalendar {
			return nil, &model.ValidationError{Field: "holds", Msg: "a calendar holds events, tasks and journal entries"}
		}
		if c := p.Component(); !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out, nil
}

// Create creates a collection; its slug is made from the name.
func (s *CollectionService) Create(in CollectionInput) (*CollectionInfo, error) {
	n := collections.New{Kind: model.CollectionKind(in.Kind), Name: in.Name, Description: in.Description, Color: in.Color}
	if n.Kind == model.KindCalendar {
		comps, err := holds(in.Holds)
		if err != nil {
			return nil, err
		}
		if len(comps) == 0 {
			return nil, &model.ValidationError{Field: "holds", Msg: "a calendar must hold events, tasks or journal entries"}
		}
		n.Components = comps
	}
	c, err := s.a.c.Collections.Create(context.Background(), n)
	if err != nil {
		return nil, err
	}
	s.a.changed()
	return s.get(c.ID)
}

// Update changes a collection's name, description, colour and, for a
// calendar, what it holds.
func (s *CollectionService) Update(id string, in CollectionInput) (*CollectionInfo, error) {
	ch := collections.Changes{Name: &in.Name, Description: &in.Description, Color: &in.Color}
	cur, err := s.a.c.DB.Collection(context.Background(), id)
	if err != nil {
		return nil, err
	}
	if cur.Kind == model.KindCalendar {
		if ch.Components, err = holds(in.Holds); err != nil {
			return nil, err
		}
	}
	if _, err := s.a.c.Collections.Update(context.Background(), id, ch); err != nil {
		return nil, err
	}
	s.a.changed()
	return s.get(id)
}

// Delete deletes an empty collection.
func (s *CollectionService) Delete(id string) error {
	if err := s.a.c.Collections.Delete(context.Background(), id); err != nil {
		return err
	}
	s.a.changed()
	return nil
}

func (s *CollectionService) get(id string) (*CollectionInfo, error) {
	list, err := s.List()
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if c.ID == id {
			return &c, nil
		}
	}
	return nil, collections.ErrNotFound
}

// ChooseCollectionError: a new event, task, journal entry or contact needs
// a collection and several fit with none the default. The frontend reads
// it from the error's cause (Code "choose_collection"), asks which one,
// and calls again with its slug, optionally making it the default.
type ChooseCollectionError struct {
	Code       string       `json:"code"`
	Purpose    string       `json:"purpose"` // event, task, journal, contact
	Message    string       `json:"message"`
	Candidates []Collection `json:"candidates"`
}

func (e *ChooseCollectionError) Error() string { return e.Message }

// chooseErr turns a *collections.ChooseError into a *ChooseCollectionError.
func chooseErr(err error) error {
	var ce *collections.ChooseError
	if !errors.As(err, &ce) {
		return err
	}
	out := &ChooseCollectionError{Code: "choose_collection", Purpose: string(ce.Purpose), Candidates: []Collection{},
		Message: "Which " + string(ce.Purpose.Kind()) + " for " + ce.Purpose.Plural() + "? " +
			"Several take them and none is the default."}
	for _, c := range ce.Candidates {
		out.Candidates = append(out.Candidates, collectionOf(c))
	}
	return out
}

// collectionsFor lists the collections that take what p is about, marking
// the default.
func (a *App) collectionsFor(p collections.Purpose) ([]Collection, error) {
	ctx := context.Background()
	cs, err := a.c.DB.Collections(ctx, p.Kind())
	if err != nil {
		return nil, err
	}
	d, err := a.c.Collections.Default(ctx, p)
	if err != nil {
		return nil, err
	}
	def := ""
	if d.Collection != nil {
		def = d.Collection.Slug
	}
	if p == collections.Notebook {
		if def, err = a.c.Collections.NotebookSlug(ctx); err != nil {
			return nil, err
		}
	}
	out := []Collection{}
	for _, c := range cs {
		if !collections.Takes(c, p) {
			continue
		}
		col := collectionOf(c)
		col.Default = c.Slug == def
		out = append(out, col)
	}
	return out, nil
}
