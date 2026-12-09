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
// device's choice (false: every collection that takes tasks). A chosen
// collection that was deleted or no longer takes tasks is skipped.
func (s *Service) TaskColumns(ctx context.Context) ([]*model.Collection, bool, error) {
	r := dbReader{ctx, s.DB}
	raw, err := r.setting(taskColumnsKey)
	if err != nil {
		return nil, false, err
	}
	var ids []string
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &ids); err != nil {
			return nil, false, fmt.Errorf("collections: setting %s: %w", taskColumnsKey, err)
		}
	}
	var out []*model.Collection
	for _, id := range ids {
		c, err := r.collection(id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		if Takes(c, Task) {
			out = append(out, c)
		}
	}
	if len(out) > 0 {
		return out, true, nil
	}
	fit, err := fitting(r, Task)
	if err != nil {
		return nil, false, err
	}
	slices.SortStableFunc(fit, func(a, b *model.Collection) int {
		return strings.Compare(strings.ToLower(name(a)), strings.ToLower(name(b)))
	})
	return fit, false, nil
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
	return s.DB.Update(ctx, func(tx *store.Tx) error {
		if len(ids) == 0 {
			return tx.SetSetting(taskColumnsKey, "")
		}
		for i, id := range ids {
			if slices.Contains(ids[:i], id) {
				return &model.ValidationError{Field: "columns", Msg: fmt.Sprintf("collection %s is chosen twice", id)}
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
		return tx.SetSetting(taskColumnsKey, string(b))
	})
}
