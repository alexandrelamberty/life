package bookmarks

// The library as the app and the CLI read it (decision 0119): every
// bookmark with what this device knows of its address, and the views that
// do the chores.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"life/core/items"
	"life/core/model"
	"life/core/store"
)

// Views of the library.
const (
	ViewAll        = "all"
	ViewUnsorted   = "unsorted"
	ViewLater      = "later"
	ViewWeek       = "week"
	ViewDuplicates = "duplicates"
	ViewBroken     = "broken"
	ViewArchived   = "archived"
)

// Views lists the views in the order the app shows them (archived last,
// reached from the Status filter).
var Views = []string{ViewAll, ViewUnsorted, ViewLater, ViewWeek, ViewDuplicates, ViewBroken, ViewArchived}

// Week is how far back "Added this week" looks.
const Week = 7 * 24 * time.Hour

// Row is one bookmark of the library.
type Row struct {
	Saved
	Notebook   string // the collection's ID
	ReadStatus model.ReadStatus
	AddedVia   string
	Archived   bool
	Pinned     bool
	Body       string
	Key        string               // items.URLKey of the URL
	State      *store.BookmarkState // never nil; zero when nothing is known
	Duplicate  bool                 // another bookmark has the same Key
}

// Broken reports whether r's link counts as broken (Broken).
func (r *Row) Broken() bool { return Broken(LinkStatus(r.State.Status), r.State.Fails) }

// Library is every bookmark, archived ones too, with its address's state.
type Library struct {
	Rows []*Row
	byID map[string]*Row
}

// LoadLibrary reads the bookmarks and the client's bookmark state. The
// bookmarks under the browser roots in hide are left out (decision 0119:
// the library's sources), before duplicates are looked for.
func LoadLibrary(ctx context.Context, db *store.DB, hide ...string) (*Library, error) {
	its, err := db.Items(ctx, store.ItemFilter{Type: model.TypeBookmark, Archived: store.ArchivedInclude})
	if err != nil {
		return nil, err
	}
	if len(hide) > 0 {
		kept := its[:0]
		for _, it := range its {
			if m, _ := it.Meta.(*model.BookmarkMeta); m == nil || !slices.Contains(hide, RootOf(m.Category)) {
				kept = append(kept, it)
			}
		}
		its = kept
	}
	states, err := db.BookmarkStates(ctx)
	if err != nil {
		return nil, err
	}
	return NewLibrary(its, states), nil
}

// NewLibrary builds a library from bookmark items and the states by URL
// key. Duplicates are found among the live (not archived) bookmarks.
func NewLibrary(its []*model.Item, states map[string]*store.BookmarkState) *Library {
	l := &Library{byID: map[string]*Row{}}
	var live []Saved
	for _, it := range its {
		m, _ := it.Meta.(*model.BookmarkMeta)
		if m == nil {
			m = &model.BookmarkMeta{}
		}
		r := &Row{
			Saved:    Saved{ID: it.ID, Title: it.Title, URL: m.URL, Category: m.Category, Tags: it.Tags, Created: it.Created.Time},
			Notebook: it.CollectionID, ReadStatus: m.ReadStatus, AddedVia: m.AddedVia, Archived: it.Archived, Pinned: it.Pinned,
			Body: it.Body, Key: items.URLKey(m.URL),
		}
		if s := states[r.Key]; s != nil {
			r.State = s
		} else {
			r.State = &store.BookmarkState{URLKey: r.Key}
		}
		l.Rows = append(l.Rows, r)
		l.byID[r.ID] = r
		if !r.Archived {
			live = append(live, r.Saved)
		}
	}
	for _, g := range Duplicates(live) {
		for _, id := range g {
			l.byID[id].Duplicate = true
		}
	}
	return l
}

// Row returns the bookmark with id, or nil.
func (l *Library) Row(id string) *Row { return l.byID[id] }

// Saved lists every bookmark as Saved, archived ones left out: the corpus
// of suggestions.
func (l *Library) Saved() []Saved {
	out := make([]Saved, 0, len(l.Rows))
	for _, r := range l.Rows {
		if !r.Archived {
			out = append(out, r.Saved)
		}
	}
	return out
}

// InView reports whether r is in view at now. Every view but archived
// leaves archived bookmarks out.
func InView(r *Row, view string, now time.Time) bool {
	if view == ViewArchived {
		return r.Archived
	}
	if r.Archived {
		return false
	}
	switch view {
	case "", ViewAll:
		return true
	case ViewUnsorted:
		return Unsorted(r.Category)
	case ViewLater:
		return r.ReadStatus == model.ReadUnread
	case ViewWeek:
		return !r.Created.Before(now.Add(-Week))
	case ViewDuplicates:
		return r.Duplicate
	case ViewBroken:
		return r.Broken()
	}
	return false
}

// CheckView says whether view is one of Views ("" is all).
func CheckView(view string) error {
	if view == "" {
		return nil
	}
	for _, v := range Views {
		if v == view {
			return nil
		}
	}
	return &model.ValidationError{Field: "view", Msg: fmt.Sprintf("%q: want %s", view, strings.Join(Views, ", "))}
}

// View lists the bookmarks in view at now, in library order.
func (l *Library) View(view string, now time.Time) []*Row {
	var out []*Row
	for _, r := range l.Rows {
		if InView(r, view, now) {
			out = append(out, r)
		}
	}
	return out
}

// Counts is how many bookmarks each view holds.
func (l *Library) Counts(now time.Time) map[string]int {
	out := map[string]int{}
	for _, r := range l.Rows {
		for _, v := range Views {
			if InView(r, v, now) {
				out[v]++
			}
		}
	}
	return out
}

// MergeInto merges the bookmarks ids into keep (Merge) in one transaction:
// keep is saved with what they add, they are deleted. Each is a live
// bookmark with the same address as keep (items.URLKey): merging is for
// copies of one link.
func MergeInto(ctx context.Context, svc *items.Service, keepID string, ids []string) (*model.Item, error) {
	var out *model.Item
	err := svc.DB.Update(ctx, func(tx *store.Tx) error {
		keep, err := tx.Item(keepID)
		if err != nil {
			return err
		}
		if keep.Type != model.TypeBookmark {
			return &model.ValidationError{Field: "keep", Msg: keepID + " is not a bookmark"}
		}
		key := items.URLKey(model.URLOf(keep.Meta))
		var others []*model.Item
		for _, id := range ids {
			if id == keepID {
				continue
			}
			o, err := tx.Item(id)
			if err != nil {
				return err
			}
			if o.Type != model.TypeBookmark || items.URLKey(model.URLOf(o.Meta)) != key {
				return &model.ValidationError{Field: "merge", Msg: fmt.Sprintf("%s does not have the address of %s", id, keepID)}
			}
			others = append(others, o)
		}
		if len(others) == 0 {
			return &model.ValidationError{Field: "merge", Msg: "nothing to merge"}
		}
		out = Merge(keep, others)
		if err := svc.SaveTx(tx, out, ""); err != nil {
			return err
		}
		for _, o := range others {
			if err := tx.DeleteItem(o.ID, model.Now()); err != nil {
				return err
			}
		}
		return nil
	})
	return out, err
}
