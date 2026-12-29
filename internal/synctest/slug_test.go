package synctest

import (
	"errors"
	"testing"

	"life/core/model"
	"life/core/store"
)

// putNotebook creates a notebook on one device.
func putNotebook(t *testing.T, c *Client, slug string) *model.Collection {
	t.Helper()
	now := model.Now()
	nb := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: slug, DisplayName: slug, Created: now, Updated: now}
	if err := c.DB.Update(ctx, func(tx *store.Tx) error { return tx.PutCollection(nb) }); err != nil {
		t.Fatal(err)
	}
	return nb
}

func deleteNotebook(t *testing.T, c *Client, id string) {
	t.Helper()
	if err := c.DB.Update(ctx, func(tx *store.Tx) error { return tx.DeleteCollection(id, model.Now()) }); err != nil {
		t.Fatal(err)
	}
}

// losePush stands for a push that never reached the server: the outbox rows
// count as sent, so later changes no longer collapse into them.
func losePush(t *testing.T, c *Client) {
	t.Helper()
	ob, err := c.DB.Outbox(ctx)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(ob))
	for i, o := range ob {
		ids[i] = o.OpID
	}
	if err := c.DB.MarkAttempt(ctx, ids); err != nil {
		t.Fatal(err)
	}
}

// A notebook whose first push was lost is deleted again, while another
// device's notebook took its slug on the server. Nothing stays in the outbox,
// and what happened to the entries that were in it still syncs (decision 0015).
func TestUnsyncedNotebookDeletedSlugTaken(t *testing.T) {
	for _, tc := range []struct {
		name string
		// fill puts an entry in the notebook before the lost push, empty takes
		// it out again after it.
		fill  func(t *testing.T, a *Client, synced *model.Item) string
		empty func(t *testing.T, a *Client, id string)
		live  bool // the entry is there in the end
	}{
		{name: "empty notebook"},
		{
			name: "new entry moved out",
			fill: func(t *testing.T, a *Client, _ *model.Item) string {
				it, err := a.Items.NewItem(model.TypeNote)
				if err != nil {
					t.Fatal(err)
				}
				it.Title = "Moved"
				saveIn(t, a, it, "ideas")
				return it.ID
			},
			empty: func(t *testing.T, a *Client, id string) { moveTo(t, a, id, "inbox") },
			live:  true,
		},
		{
			name: "new entry deleted",
			fill: func(t *testing.T, a *Client, _ *model.Item) string {
				it, err := a.Items.NewItem(model.TypeNote)
				if err != nil {
					t.Fatal(err)
				}
				it.Title = "Deleted"
				saveIn(t, a, it, "ideas")
				return it.ID
			},
			empty: deleteItem,
		},
		{
			name: "synced entry moved in and out",
			fill: func(t *testing.T, a *Client, synced *model.Item) string {
				moveTo(t, a, synced.ID, "ideas")
				return synced.ID
			},
			empty: func(t *testing.T, a *Client, id string) { moveTo(t, a, id, "inbox") },
			live:  true,
		},
		{
			name: "synced entry moved in and deleted",
			fill: func(t *testing.T, a *Client, synced *model.Item) string {
				moveTo(t, a, synced.ID, "ideas")
				return synced.ID
			},
			empty: deleteItem,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewServer(t)
			a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
			synced := a.NewItem(t, model.TypeNote, "Synced", "")
			syncAll(t, a, b)

			mine := putNotebook(t, a, "ideas")
			var id string
			if tc.fill != nil {
				id = tc.fill(t, a, synced)
			}
			losePush(t, a)
			if tc.empty != nil {
				tc.empty(t, a, id)
			}
			deleteNotebook(t, a, mine.ID)
			theirs := putNotebook(t, b, "ideas")
			b.Sync(t)

			syncAll(t, a, b)
			requireConverged(t, s, a, b)
			if c, err := a.DB.CollectionBySlug(ctx, model.KindNotebook, "ideas"); err != nil || c.ID != theirs.ID {
				t.Errorf("ideas on a: %+v %v, want b's", c, err)
			}
			if id == "" {
				return
			}
			_, err := s.DB.Item(ctx, id)
			if tc.live && err != nil {
				t.Errorf("entry on the server: %v", err)
			}
			if !tc.live && !errors.Is(err, store.ErrNotFound) {
				t.Errorf("deleted entry on the server: %v", err)
			}
		})
	}
}

// An entry moved into a new notebook and deleted there stays deleted when that
// notebook is merged into another device's with the same slug.
func TestDeleteInAdoptedNotebook(t *testing.T) {
	s := NewServer(t)
	a, b := s.NewClient(t, "a", nil), s.NewClient(t, "b", nil)
	it := a.NewItem(t, model.TypeNote, "Synced", "")
	syncAll(t, a, b)

	putNotebook(t, a, "ideas")
	moveTo(t, a, it.ID, "ideas")
	deleteItem(t, a, it.ID)
	putNotebook(t, b, "ideas")
	b.Sync(t)

	syncAll(t, a, b)
	requireConverged(t, s, a, b)
	if _, err := s.DB.Item(ctx, it.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("deleted entry on the server: %v", err)
	}
}

func saveIn(t *testing.T, c *Client, it *model.Item, slug string) {
	t.Helper()
	if err := c.Items.Save(ctx, it, slug); err != nil {
		t.Fatal(err)
	}
}

func moveTo(t *testing.T, c *Client, id, slug string) {
	t.Helper()
	it, err := c.DB.Item(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	saveIn(t, c, it, slug)
}

func deleteItem(t *testing.T, c *Client, id string) {
	t.Helper()
	if err := c.Items.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
}
