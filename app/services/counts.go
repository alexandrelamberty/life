package services

import (
	"context"

	"life/core/feeds"
	"life/core/model"
)

// Counts are the numbers of the desktop app's menu (decision 0099).
type Counts struct {
	// All is every live, unarchived item; Types by type (note, memo, …, and
	// board for whiteboards, which Notes leaves out); Notebooks by slug.
	All       int            `json:"all"`
	Types     map[string]int `json:"types"`
	Notebooks map[string]int `json:"notebooks"`
	// Tasks are the open tasks, Today those due by the end of today
	// (overdue ones too), shopping lists left out as in the task list
	// (decision 0066).
	Tasks int `json:"tasks"`
	Today int `json:"today"`
	// Contacts are the contacts of every address book.
	Contacts int `json:"contacts"`
	// Feeds are the unread feed entries (decision 0117).
	Feeds int `json:"feeds"`
	// Filters are the counts of the filters asked for, in their order.
	Filters []int `json:"filters"`
}

// Counts counts what the menu shows, and the items each of filters selects
// (the saved filters, decision 0099).
func (s *ItemService) Counts(filters []ItemFilter) (*Counts, error) {
	ctx := context.Background()
	ic, err := s.a.c.DB.ItemCounts(ctx)
	if err != nil {
		return nil, err
	}
	out := &Counts{All: ic.Total, Types: map[string]int{}, Notebooks: map[string]int{}, Filters: []int{}}
	for t, n := range ic.ByType {
		out.Types[string(t)] = n
	}
	out.Types["board"] = ic.Boards
	if n := out.Types["bookmark"]; n > 0 { // hidden roots left out, as in the library (decision 0119)
		if out.Types["bookmark"], err = s.a.Bookmarks.shownCount(ctx, n); err != nil {
			return nil, err
		}
	}
	for _, t := range model.SeparateTypes { // not in the list of all items (decision 0114)
		out.All -= ic.ByType[t]
	}
	nb := s.notebooks(ctx)
	for id, n := range ic.ByCollection {
		if slug, ok := nb[id]; ok {
			out.Notebooks[slug] = n
		}
	}
	open, err := s.a.Tasks.List(TaskFilter{Show: "open"})
	if err != nil {
		return nil, err
	}
	today, err := s.a.Tasks.List(TaskFilter{Show: "today"})
	if err != nil {
		return nil, err
	}
	out.Tasks, out.Today = len(open), len(today)
	if out.Contacts, err = s.a.c.DB.CountDav(ctx, model.CompCard); err != nil {
		return nil, err
	}
	subs, err := feeds.Subscriptions(ctx, s.a.c.DB, true)
	if err != nil {
		return nil, err
	}
	for _, f := range subs {
		if !f.Muted { // muted feeds are left out of the unread counts (decision 0118)
			out.Feeds += f.Unread
		}
	}
	for _, f := range filters {
		n, err := s.count(ctx, f)
		if err != nil {
			return nil, err
		}
		out.Filters = append(out.Filters, n)
	}
	return out, nil
}

// count is how many items f selects.
func (s *ItemService) count(ctx context.Context, f ItemFilter) (int, error) {
	sf, err := s.storeFilter(ctx, f)
	if err != nil {
		return 0, err
	}
	return s.a.c.DB.CountItems(ctx, sf)
}
