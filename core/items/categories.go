package items

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"life/core/model"
	"life/core/store"
)

// Category management (decision 0081). A category exists while an item has
// it; one made before any item has it is an empty category, kept in this
// device's settings and not synced. Renaming, moving and removing a
// category rewrite the category of every item in it and below it, each
// with its outbox row, in one transaction.

// CategoryNode is one level of a category tree.
type CategoryNode struct {
	Name     string          `json:"name"`            // this level: "Tools"
	Path     string          `json:"path"`            // the whole category: "Software / Tools"
	Count    int             `json:"count"`           // items in exactly this category
	Total    int             `json:"total"`           // items in it and below
	Empty    bool            `json:"empty,omitempty"` // made on this device and holding no item yet
	Children []*CategoryNode `json:"children"`
}

// CategoryTree builds the tree of categories from item counts and empty
// categories. Levels that differ only in case are one node, named as first
// seen; children are sorted case-insensitively.
func CategoryTree(counts []store.CategoryCount, empty []string) []*CategoryNode {
	root := &CategoryNode{}
	index := map[string]*CategoryNode{}
	node := func(path string) *CategoryNode {
		parent, levels := root, model.CategoryLevels(path)
		for i := range levels {
			key := strings.ToLower(strings.Join(levels[:i+1], " / "))
			n := index[key]
			if n == nil {
				n = &CategoryNode{Name: levels[i], Path: parent.Path + " / " + levels[i], Children: []*CategoryNode{}}
				if parent == root {
					n.Path = levels[i]
				}
				index[key] = n
				parent.Children = append(parent.Children, n)
			}
			parent = n
		}
		return parent
	}
	for _, c := range counts {
		if c.Category == "" {
			continue
		}
		n := node(c.Category)
		n.Count += c.Count
	}
	for _, e := range empty {
		if e != "" {
			node(e)
		}
	}
	var finish func(ns []*CategoryNode) int
	finish = func(ns []*CategoryNode) int {
		slices.SortFunc(ns, func(a, b *CategoryNode) int {
			if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
				return c
			}
			return strings.Compare(a.Name, b.Name)
		})
		sum := 0
		for _, n := range ns {
			n.Total = n.Count + finish(n.Children)
			n.Empty = n.Total == 0
			sum += n.Total
		}
		return sum
	}
	finish(root.Children)
	if root.Children == nil {
		return []*CategoryNode{}
	}
	return root.Children
}

// emptyKey is the setting that holds the empty categories of a type.
func emptyKey(t model.ItemType) string { return "categories.empty." + string(t) }

func categorized(t model.ItemType) error {
	if !model.Categorized(t) {
		return &model.ValidationError{Field: "type", Msg: fmt.Sprintf("%ss have no categories", t)}
	}
	return nil
}

// category normalizes and checks a category argument; "" is refused.
func category(field, c string) (string, error) {
	c = model.NormalizeCategory(c)
	if c == "" {
		return "", &model.ValidationError{Field: field, Msg: "empty category"}
	}
	if err := model.ValidateCategory(c); err != nil {
		return "", &model.ValidationError{Field: field, Msg: err.(*model.ValidationError).Msg}
	}
	return c, nil
}

// EmptyCategories returns the empty categories of type t kept on this
// device; a server database has none.
func (s *Service) EmptyCategories(ctx context.Context, t model.ItemType) ([]string, error) {
	if s.DB.Role() != store.RoleClient {
		return nil, nil
	}
	v, err := s.DB.Setting(ctx, emptyKey(t))
	return parseEmpty(v), err
}

func parseEmpty(v string) []string {
	var out []string
	if v != "" && json.Unmarshal([]byte(v), &out) != nil {
		return nil // a damaged setting is no categories, not an error
	}
	return out
}

func (s *Service) emptyTx(tx *store.Tx, t model.ItemType) ([]string, error) {
	if s.DB.Role() != store.RoleClient {
		return nil, nil
	}
	v, err := tx.Setting(emptyKey(t))
	return parseEmpty(v), err
}

func (s *Service) setEmptyTx(tx *store.Tx, t model.ItemType, cats []string) error {
	if s.DB.Role() != store.RoleClient {
		return nil
	}
	slices.SortFunc(cats, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	cats = slices.CompactFunc(cats, strings.EqualFold)
	if len(cats) == 0 {
		return tx.SetSetting(emptyKey(t), "")
	}
	b, err := json.Marshal(cats)
	if err != nil {
		return err
	}
	return tx.SetSetting(emptyKey(t), string(b))
}

// Categories returns the category tree of items of type t, with this
// device's empty categories.
func (s *Service) Categories(ctx context.Context, t model.ItemType) ([]*CategoryNode, error) {
	if err := categorized(t); err != nil {
		return nil, err
	}
	counts, err := s.DB.Categories(ctx, t)
	if err != nil {
		return nil, err
	}
	empty, err := s.EmptyCategories(ctx, t)
	if err != nil {
		return nil, err
	}
	return CategoryTree(counts, empty), nil
}

// AddCategory makes an empty category on this device. It reports false
// when the category exists already (case ignored).
func (s *Service) AddCategory(ctx context.Context, t model.ItemType, c string) (bool, error) {
	if err := categorized(t); err != nil {
		return false, err
	}
	if s.DB.Role() != store.RoleClient {
		return false, fmt.Errorf("empty categories are kept on a client")
	}
	c, err := category("category", c)
	if err != nil {
		return false, err
	}
	added := false
	err = s.DB.Update(ctx, func(tx *store.Tx) error {
		if ok, err := s.existsTx(tx, t, c, true); err != nil || ok {
			return err
		}
		empty, err := s.emptyTx(tx, t)
		if err != nil {
			return err
		}
		added = true
		return s.setEmptyTx(tx, t, append(empty, c))
	})
	return added, err
}

// existsTx reports whether category c exists: an item has it (or, unless
// exact, a lower level), or it is an empty category (or above one).
func (s *Service) existsTx(tx *store.Tx, t model.ItemType, c string, exact bool) (bool, error) {
	its, err := tx.Items(store.ItemFilter{Type: t, Category: c, Archived: store.ArchivedInclude})
	if err != nil {
		return false, err
	}
	for _, it := range its {
		if !exact || strings.EqualFold(model.CategoryOf(it.Meta), c) {
			return true, nil
		}
	}
	empty, err := s.emptyTx(tx, t)
	if err != nil {
		return false, err
	}
	for _, e := range empty {
		if strings.EqualFold(e, c) || (!exact && model.CategoryUnder(e, c)) {
			return true, nil
		}
	}
	return false, nil
}

// MoveCategory renames or moves category from, with its lower levels, to
// to: "Home" to "House" also makes "Home / Garden" "House / Garden"; a
// category that exists already is merged into. It returns how many items
// changed.
func (s *Service) MoveCategory(ctx context.Context, t model.ItemType, from, to string) (int, error) {
	if err := categorized(t); err != nil {
		return 0, err
	}
	from, err := category("from", from)
	if err != nil {
		return 0, err
	}
	if to, err = category("to", to); err != nil {
		return 0, err
	}
	if model.CategoryUnder(to, from) && !strings.EqualFold(to, from) {
		return 0, &model.ValidationError{Field: "to", Msg: fmt.Sprintf("%q is inside %q", to, from)}
	}
	return s.rewrite(ctx, t, from, to, false)
}

// RemoveCategory removes category c: its items go to category to ("" =
// none) and its lower levels move up under to, so removing "Home" from
// "Home / Garden" with to "" leaves "Garden". Callers that keep items in
// the parent pass model.CategoryParent(c). It returns how many items
// changed.
func (s *Service) RemoveCategory(ctx context.Context, t model.ItemType, c, to string) (int, error) {
	if err := categorized(t); err != nil {
		return 0, err
	}
	c, err := category("category", c)
	if err != nil {
		return 0, err
	}
	if to = model.NormalizeCategory(to); to != "" {
		if to, err = category("to", to); err != nil {
			return 0, err
		}
		if model.CategoryUnder(to, c) {
			return 0, &model.ValidationError{Field: "to", Msg: fmt.Sprintf("%q is inside %q", to, c)}
		}
	}
	return s.rewrite(ctx, t, c, to, true)
}

// rewrite moves the items and empty categories in from and below it to
// under to, in one transaction. On remove, the empty category from itself
// is dropped rather than moved.
func (s *Service) rewrite(ctx context.Context, t model.ItemType, from, to string, remove bool) (int, error) {
	n := 0
	err := s.DB.Update(ctx, func(tx *store.Tx) error {
		ok, err := s.existsTx(tx, t, from, false)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%s category %q: %w", t, from, ErrNotFound)
		}
		its, err := tx.Items(store.ItemFilter{Type: t, Category: from, Archived: store.ArchivedInclude})
		if err != nil {
			return err
		}
		for _, it := range its {
			c, ok := model.RewriteCategory(model.CategoryOf(it.Meta), from, to)
			if !ok || c == model.CategoryOf(it.Meta) {
				continue
			}
			model.SetCategory(it.Meta, c)
			if err := s.save(tx, it, ""); err != nil {
				return fmt.Errorf("%s %q: %w", it.Type, it.DisplayTitle(), err)
			}
			n++
		}
		empty, err := s.emptyTx(tx, t)
		if err != nil {
			return err
		}
		kept := empty[:0]
		for _, e := range empty {
			if remove && strings.EqualFold(e, from) {
				continue
			}
			if e, _ = model.RewriteCategory(e, from, to); e != "" {
				kept = append(kept, e)
			}
		}
		return s.setEmptyTx(tx, t, kept)
	})
	return n, err
}
