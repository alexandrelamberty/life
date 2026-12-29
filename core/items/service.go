// Package items is the item service shared by the CLI and the apps
// (decision 0011): creating, saving, resolving, converting and promoting
// items on top of core/store. Every write goes through store.Tx, so its
// outbox row, links and search entry are written in the same transaction.
package items

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"life/core/blobs"
	"life/core/collections"
	"life/core/model"
	"life/core/store"
)

// ErrNotFound is returned when a ref matches no live item.
var ErrNotFound = store.ErrNotFound

// AmbiguousError is returned when a ref matches several items. The CLI
// offers a picker, or exits with code 4 without a terminal.
type AmbiguousError struct {
	Ref     string
	Matches []*model.Item
}

func (e *AmbiguousError) Error() string {
	return fmt.Sprintf("%q matches %d items", e.Ref, len(e.Matches))
}

// Service works on the items of one client database.
type Service struct {
	DB              *store.DB
	DefaultNotebook string                 // slug, created on first use (decision 0012); used without Collections
	Collections     *collections.Service   // the default notebook (decision 0033); nil = DefaultNotebook
	Now             func() model.Timestamp // nil = model.Now
	Blobs           *blobs.Store           // attachment files; nil = no attachments
	OpenDir         string                 // copies of attachments opened in other programs; "" = none
}

// New returns a service. defaultNotebook is the `defaults.notebook` slug.
func New(db *store.DB, defaultNotebook string) *Service {
	return &Service{DB: db, DefaultNotebook: defaultNotebook}
}

func (s *Service) now() model.Timestamp {
	if s.Now != nil {
		return s.Now()
	}
	return model.Now()
}

// NewItem returns an unsaved item of type t with default fields, a new ID
// and the current time. Its collection is the default notebook, named by
// slug when it is saved.
func (s *Service) NewItem(t model.ItemType) (*model.Item, error) {
	m, err := model.NewMeta(t)
	if err != nil {
		return nil, err
	}
	now := s.now()
	return &model.Item{
		ID: model.NewID(), Type: t, Tags: []string{}, Links: []model.Ref{}, Meta: m,
		Extra: map[string]any{}, SchemaVer: model.SchemaVersion, Created: now, Updated: now,
	}, nil
}

// Get returns a live item.
func (s *Service) Get(ctx context.Context, id string) (*model.Item, error) { return s.DB.Item(ctx, id) }

// CollectionSlug returns the slug of a collection, for rendering.
func (s *Service) CollectionSlug(ctx context.Context, id string) (string, error) {
	c, err := s.DB.Collection(ctx, id)
	if err != nil {
		return "", fmt.Errorf("collection %s: %w", id, err)
	}
	return c.Slug, nil
}

// Save validates and writes it, placing it in the notebook called slug (""
// keeps its current notebook, or uses the default for a new item). It sets
// Updated to now, keeps Created, and writes the outbox row in the same
// transaction.
func (s *Service) Save(ctx context.Context, it *model.Item, slug string) error {
	return s.DB.Update(ctx, func(tx *store.Tx) error { return s.save(tx, it, slug) })
}

// SaveTx is Save inside a caller's transaction.
func (s *Service) SaveTx(tx *store.Tx, it *model.Item, slug string) error {
	return s.save(tx, it, slug)
}

func (s *Service) save(tx *store.Tx, it *model.Item, slug string) error {
	if slug != "" || it.CollectionID == "" {
		id, err := s.notebook(tx, slug)
		if err != nil {
			return err
		}
		it.CollectionID = id
	}
	old, err := tx.Item(it.ID)
	if err == nil {
		it.Created = old.Created // read-only
	} else if !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if err := workProject(tx, it, old); err != nil {
		return err
	}
	if it.Created.IsZero() {
		it.Created = s.now()
	}
	it.Updated = s.now()
	if it.Updated.Before(it.Created.Time) {
		it.Updated = it.Created
	}
	return tx.PutItem(it)
}

// notebook resolves a notebook slug ("" = default) to its ID. The default
// notebook is created on first use; any other unknown slug is a validation
// error.
func (s *Service) notebook(tx *store.Tx, slug string) (string, error) {
	def := s.DefaultNotebook
	if s.Collections != nil {
		var err error
		if def, err = s.Collections.NotebookSlugTx(tx); err != nil {
			return "", err
		}
	}
	if slug == "" {
		slug = def
	}
	c, err := tx.CollectionBySlug(model.KindNotebook, slug)
	if err == nil {
		return c.ID, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return "", err
	}
	if slug != def {
		return "", &model.ValidationError{Field: "collection",
			Msg: fmt.Sprintf("no notebook %q; create it with: life collections new %s", slug, slug)}
	}
	now := s.now()
	c = &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: slug, DisplayName: slug, Created: now, Updated: now}
	if err := tx.PutCollection(c); err != nil {
		return "", err
	}
	return c.ID, nil
}

// DefaultNotebookSlug is the notebook a new item goes to when none is
// named.
func (s *Service) DefaultNotebookSlug(ctx context.Context) (string, error) {
	if s.Collections != nil {
		return s.Collections.NotebookSlug(ctx)
	}
	return s.DefaultNotebook, nil
}

// Delete soft-deletes a live item.
func (s *Service) Delete(ctx context.Context, id string) error {
	return s.DB.Update(ctx, func(tx *store.Tx) error { return tx.DeleteItem(id, s.now()) })
}

// SetArchived archives or unarchives an item. It reports whether anything
// changed.
func (s *Service) SetArchived(ctx context.Context, it *model.Item, archived bool) (bool, error) {
	if it.Archived == archived {
		return false, nil
	}
	it.Archived = archived
	return true, s.Save(ctx, it, "")
}

// Resolve finds one live item of type t ("" = any type) from a ref: a full
// ID, a unique ID prefix of 4 or more characters, or a title query (section
// 11). Archived items are included. Several matches give *AmbiguousError.
func (s *Service) Resolve(ctx context.Context, t model.ItemType, ref string) (*model.Item, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, &model.ValidationError{Field: "ref", Msg: "empty"}
	}
	if up := strings.ToUpper(ref); model.IsID(up) {
		it, err := s.DB.Item(ctx, up)
		if err == nil && t != "" && it.Type != t {
			return nil, fmt.Errorf("%s is a %s, not a %s: %w", up, it.Type, t, ErrNotFound)
		}
		if err == nil || !errors.Is(err, store.ErrNotFound) {
			return it, err
		}
	}
	if len(ref) >= 4 && isIDPrefix(ref) {
		matches, err := s.DB.Items(ctx, store.ItemFilter{Type: t, IDPrefix: ref, Archived: store.ArchivedInclude})
		if err != nil {
			return nil, err
		}
		switch len(matches) {
		case 1:
			return matches[0], nil
		case 0:
		default:
			return nil, &AmbiguousError{Ref: ref, Matches: matches}
		}
	}
	matches, err := s.DB.Items(ctx, store.ItemFilter{Type: t, TitleLike: ref, Archived: store.ArchivedInclude})
	if err != nil {
		return nil, err
	}
	var exact []*model.Item
	for _, it := range matches {
		if strings.EqualFold(it.DisplayTitle(), ref) {
			exact = append(exact, it)
		}
	}
	switch {
	case len(exact) == 1:
		return exact[0], nil
	case len(matches) == 1:
		return matches[0], nil
	case len(matches) == 0:
		what := "item"
		if t != "" {
			what = string(t)
		}
		return nil, fmt.Errorf("no %s matches %q: %w", what, ref, ErrNotFound)
	}
	return nil, &AmbiguousError{Ref: ref, Matches: matches}
}

// isIDPrefix reports whether s only holds Crockford base32 characters, as a
// ULID does.
func isIDPrefix(s string) bool {
	for _, r := range strings.ToUpper(s) {
		if !strings.ContainsRune("0123456789ABCDEFGHJKMNPQRSTVWXYZ", r) {
			return false
		}
	}
	return true
}
