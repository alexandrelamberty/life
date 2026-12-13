package collections

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"life/core/model"
	"life/core/store"
)

// The task board's columns (decision 0043): the app's Tasks view shows one
// column per task collection this device chose, in the chosen order. The
// choice is a device setting (a JSON list of collection IDs, so a rename
// keeps it), not synced. Nothing chosen, or nothing chosen still there,
// means every collection that takes tasks, by name.

const taskColumnsKey = "tasks.columns"

// TaskColumns returns the task board's columns, and whether they are the
// device's choice (false: every collection that takes tasks and is not a
// shopping list, decision 0066). A chosen collection that was deleted or no
// longer takes tasks is skipped.
func (s *Service) TaskColumns(ctx context.Context) ([]*model.Collection, bool, error) {
	r := dbReader{ctx, s.DB}
	out, err := chosenTaskLists(r, taskColumnsKey)
	if err != nil {
		return nil, false, err
	}
	if len(out) > 0 {
		return out, true, nil
	}
	shopping, err := chosenTaskLists(r, shoppingKey)
	if err != nil {
		return nil, false, err
	}
	fit, err := fitting(r, Task)
	if err != nil {
		return nil, false, err
	}
	fit = slices.DeleteFunc(fit, func(c *model.Collection) bool {
		return slices.ContainsFunc(shopping, func(x *model.Collection) bool { return x.ID == c.ID })
	})
	slices.SortStableFunc(fit, func(a, b *model.Collection) int {
		return strings.Compare(strings.ToLower(name(a)), strings.ToLower(name(b)))
	})
	return fit, false, nil
}

// chosenTaskLists reads a setting holding a list of collection IDs: the
// live collections that take tasks, in order.
func chosenTaskLists(r dbReader, key string) ([]*model.Collection, error) {
	raw, err := r.setting(key)
	if err != nil {
		return nil, err
	}
	var ids []string
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &ids); err != nil {
			return nil, fmt.Errorf("collections: setting %s: %w", key, err)
		}
	}
	var out []*model.Collection
	for _, id := range ids {
		c, err := r.collection(id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if Takes(c, Task) {
			out = append(out, c)
		}
	}
	return out, nil
}

func name(c *model.Collection) string {
	if c.DisplayName != "" {
		return c.DisplayName
	}
	return c.Slug
}

// SetTaskColumns chooses the task board's columns, in order: live
// collections that take tasks, each once. An empty list clears the choice.
func (s *Service) SetTaskColumns(ctx context.Context, ids []string) error {
	return s.setTaskLists(ctx, taskColumnsKey, "columns", ids)
}

// The shopping lists of Today (decision 0066): task lists this device shows
// on Today as shopping lists, in order; a device setting like the columns.
// None chosen means no shopping lists. They are left out of the board's
// default columns and of the app's lists of every task.
const shoppingKey = "today.shopping"

// ShoppingLists returns this device's shopping lists, in order; deleted
// ones and those that no longer take tasks are skipped.
func (s *Service) ShoppingLists(ctx context.Context) ([]*model.Collection, error) {
	return chosenTaskLists(dbReader{ctx, s.DB}, shoppingKey)
}

// SetShoppingLists chooses this device's shopping lists, in order: live
// collections that take tasks, each once. An empty list clears them.
func (s *Service) SetShoppingLists(ctx context.Context, ids []string) error {
	return s.setTaskLists(ctx, shoppingKey, "shopping", ids)
}

func (s *Service) setTaskLists(ctx context.Context, key, field string, ids []string) error {
	return s.DB.Update(ctx, func(tx *store.Tx) error {
		if len(ids) == 0 {
			return tx.SetSetting(key, "")
		}
		for i, id := range ids {
			if slices.Contains(ids[:i], id) {
				return &model.ValidationError{Field: field, Msg: fmt.Sprintf("collection %s is chosen twice", id)}
			}
			c, err := tx.Collection(id)
			if err != nil {
				return err
			}
			if !Takes(c, Task) {
				return notTaking(c, Task)
			}
		}
		b, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		return tx.SetSetting(key, string(b))
	})
}
