package collections

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"life/core/davdoc"
	"life/core/doc"
	"life/core/model"
	"life/core/store"
)

// Info is a collection with what it holds and what it is the default for.
type Info struct {
	*model.Collection
	Count      int       `json:"count"`                 // live items, or live events, tasks, journal entries and contacts
	Holding    []Holding `json:"holding,omitempty"`     // calendars: per kind it takes or holds
	DefaultFor []Purpose `json:"default_for,omitempty"` // purposes it is the default for, from any source
}

// Holding counts one kind of object in a calendar.
type Holding struct {
	Purpose Purpose `json:"purpose"`
	Takes   bool    `json:"takes"` // new ones may be added
	Count   int     `json:"count"`
}

// List lists the live collections of a kind ("" = all), ordered by kind
// and slug.
func (s *Service) List(ctx context.Context, kind model.CollectionKind) ([]Info, error) {
	cs, err := s.DB.Collections(ctx, kind)
	if err != nil {
		return nil, err
	}
	counts, err := s.DB.Contents(ctx)
	if err != nil {
		return nil, err
	}
	defaults, err := s.Defaults(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Info, 0, len(cs))
	for _, c := range cs {
		in := Info{Collection: c}
		for _, n := range counts[c.ID] {
			in.Count += n
		}
		if c.Kind == model.KindCalendar {
			for _, p := range []Purpose{Event, Task, Journal} {
				h := Holding{Purpose: p, Takes: Takes(c, p), Count: counts[c.ID][p.Component()]}
				if h.Takes || h.Count > 0 {
					in.Holding = append(in.Holding, h)
				}
			}
		}
		for _, d := range defaults {
			if d.Collection != nil && d.Collection.ID == c.ID {
				in.DefaultFor = append(in.DefaultFor, d.Purpose)
			}
		}
		out = append(out, in)
	}
	return out, nil
}

// New describes a collection to create.
type New struct {
	Kind        model.CollectionKind
	Slug        string // "" = made from Name, unique among its kind
	Name        string // "" = the slug
	Description string
	Color       string
	Components  []model.Component // calendars; none = events, tasks and journal entries
}

// Create creates a collection.
func (s *Service) Create(ctx context.Context, n New) (*model.Collection, error) {
	if !n.Kind.Valid() {
		return nil, &model.ValidationError{Field: "kind", Msg: fmt.Sprintf("%q: want notebook, calendar or addressbook", n.Kind)}
	}
	if len(n.Components) > 0 && n.Kind != model.KindCalendar {
		return nil, &model.ValidationError{Field: "components", Msg: "only calendars hold events, tasks or journal entries"}
	}
	if n.Kind == model.KindCalendar && len(n.Components) == 0 {
		n.Components = []model.Component{model.CompEvent, model.CompTodo, model.CompJournal}
	}
	name, slug := strings.TrimSpace(n.Name), strings.TrimSpace(n.Slug)
	if name == "" && slug == "" {
		return nil, &model.ValidationError{Field: "name", Msg: "empty"}
	}
	now := s.now()
	c := &model.Collection{ID: model.NewID(), Kind: n.Kind, Slug: slug, DisplayName: name,
		Description: strings.TrimSpace(n.Description), Color: n.Color, Components: n.Components, Created: now, Updated: now}
	if c.DisplayName == "" {
		c.DisplayName = slug
	}
	err := s.DB.Update(ctx, func(tx *store.Tx) error {
		if c.Slug == "" {
			var err error
			if c.Slug, err = freeSlug(tx, n.Kind, doc.Slug(name)); err != nil {
				return err
			}
		}
		return tx.PutCollection(c)
	})
	if errors.Is(err, store.ErrSlugTaken) {
		return nil, &model.ValidationError{Field: "slug", Msg: err.Error()}
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}

// freeSlug returns base, or base-2, base-3… when a live collection of kind
// has it.
func freeSlug(tx *store.Tx, kind model.CollectionKind, base string) (string, error) {
	for i := 1; ; i++ {
		slug := base
		if i > 1 {
			slug = fmt.Sprintf("%s-%d", base, i)
		}
		_, err := tx.CollectionBySlug(kind, slug)
		if errors.Is(err, ErrNotFound) {
			return slug, nil
		}
		if err != nil {
			return "", err
		}
	}
}

// Changes are the fields Update changes; nil keeps a field.
type Changes struct {
	Name        *string
	Description *string
	Color       *string           // "" removes the colour
	Components  []model.Component // calendars; nil keeps them
}

// Update changes a collection's name, description, colour or, for a
// calendar, what it takes. A kind it holds live objects of cannot be taken
// away. The slug never changes here: it is part of the DAV URL (use Rename).
func (s *Service) Update(ctx context.Context, id string, ch Changes) (*model.Collection, error) {
	var out *model.Collection
	err := s.DB.Update(ctx, func(tx *store.Tx) error {
		c, err := tx.Collection(id)
		if err != nil {
			return err
		}
		if ch.Name != nil {
			c.DisplayName = strings.TrimSpace(*ch.Name)
			if c.DisplayName == "" {
				c.DisplayName = c.Slug
			}
		}
		if ch.Description != nil {
			c.Description = strings.TrimSpace(*ch.Description)
		}
		if ch.Color != nil {
			c.Color = *ch.Color
		}
		if ch.Components != nil {
			if c.Kind != model.KindCalendar {
				return &model.ValidationError{Field: "components", Msg: "only calendars hold events, tasks or journal entries"}
			}
			for _, old := range c.Components {
				if slices.Contains(ch.Components, old) {
					continue
				}
				n, err := tx.LiveDavOfComponent(c.ID, old)
				if err != nil {
					return err
				}
				if n > 0 {
					p := Of(davdoc.KindOf(old))
					return &model.ValidationError{Field: "components", Msg: fmt.Sprintf(
						"%s holds %d %s: move or delete them before it stops taking %s", Label(c), n, p.Plural(), p.Plural())}
				}
			}
			c.Components = slices.Clone(ch.Components)
		}
		c.Updated = s.now()
		if err := tx.PutCollection(c); err != nil {
			return err
		}
		out = c
		return s.dropStaleDefaults(tx)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Rename gives a collection a new slug and, when name is not empty, a new
// display name; a display name equal to the old slug follows the slug. A
// calendar's or address book's slug is part of its DAV URL: DAV clients see
// it as removed and a new one added. Defaults kept on this device follow
// (they name the ID); config.toml's do not.
func (s *Service) Rename(ctx context.Context, id, slug, name string) (*model.Collection, error) {
	var out *model.Collection
	err := s.DB.Update(ctx, func(tx *store.Tx) error {
		c, err := tx.Collection(id)
		if err != nil {
			return err
		}
		if c.DisplayName == c.Slug {
			c.DisplayName = slug
		}
		if name != "" {
			c.DisplayName = name
		}
		c.Slug, c.Updated = slug, s.now()
		if err := tx.PutCollection(c); err != nil {
			return err
		}
		out = c
		return nil
	})
	if errors.Is(err, store.ErrSlugTaken) {
		return nil, &model.ValidationError{Field: "slug", Msg: err.Error()}
	}
	return out, err
}

// Delete deletes an empty collection (store.ErrNotEmpty otherwise) and the
// defaults kept on this device that name it.
func (s *Service) Delete(ctx context.Context, id string) error {
	return s.DB.Update(ctx, func(tx *store.Tx) error {
		if err := tx.DeleteCollection(id, s.now()); err != nil {
			return err
		}
		return s.dropStaleDefaults(tx)
	})
}

// dropStaleDefaults clears stored defaults whose collection is gone or no
// longer takes their purpose.
func (s *Service) dropStaleDefaults(tx *store.Tx) error {
	for _, p := range Purposes {
		id, err := tx.Setting(settingKey(p))
		if err != nil || id == "" {
			if err != nil {
				return err
			}
			continue
		}
		c, err := tx.Collection(id)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if err != nil || !Takes(c, p) {
			if err := tx.SetSetting(settingKey(p), ""); err != nil {
				return err
			}
		}
	}
	return nil
}
