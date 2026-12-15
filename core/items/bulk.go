package items

import (
	"context"
	"encoding/json"
	"fmt"

	"life/core/store"
)

// Actions on several items at once: the app's selection (decision 0082).

// SetMany applies `set` expressions (Apply) to several items in one
// transaction: all of them change or none. Items the expressions leave as
// they were are not saved. It returns how many changed.
func (s *Service) SetMany(ctx context.Context, ids []string, exprs []string) (int, error) {
	n := 0
	err := s.DB.Update(ctx, func(tx *store.Tx) error {
		for _, id := range ids {
			it, err := tx.Item(id)
			if err != nil {
				return fmt.Errorf("item %s: %w", id, err)
			}
			before, err := json.Marshal(it)
			if err != nil {
				return err
			}
			res, err := Apply(it, exprs)
			if err != nil {
				return err
			}
			slug := res.Collection
			if slug != "" {
				c, err := tx.Collection(it.CollectionID)
				if err != nil {
					return err
				}
				if c.Slug == slug {
					slug = ""
				}
			}
			after, err := json.Marshal(it)
			if err != nil {
				return err
			}
			if slug == "" && string(before) == string(after) {
				continue
			}
			if err := s.save(tx, it, slug); err != nil {
				return fmt.Errorf("%s %q: %w", it.Type, it.DisplayTitle(), err)
			}
			n++
		}
		return nil
	})
	return n, err
}

// DeleteMany deletes several items in one transaction.
func (s *Service) DeleteMany(ctx context.Context, ids []string) error {
	return s.DB.Update(ctx, func(tx *store.Tx) error {
		for _, id := range ids {
			if err := tx.DeleteItem(id, s.now()); err != nil {
				return fmt.Errorf("item %s: %w", id, err)
			}
		}
		return nil
	})
}
