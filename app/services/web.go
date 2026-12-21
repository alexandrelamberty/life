package services

import (
	"slices"
	"strings"

	"life/core/model"
	"life/core/store"
)

// WebTypeCount is how many items of a website type are in each state.
type WebTypeCount struct {
	Type      string `json:"type"`
	Draft     int    `json:"draft"`
	Scheduled int    `json:"scheduled"`
	Published int    `json:"published"`
}

// WebOverview is what the Website area shows on every device (decision
// 0128): the website types with their counts, and what is scheduled,
// soonest first. Building and previewing are SiteService's, on the
// desktop.
type WebOverview struct {
	Types     []WebTypeCount `json:"types"`
	Scheduled []ItemSummary  `json:"scheduled"`
	Drafts    []ItemSummary  `json:"drafts"` // the latest changed drafts, at most 10
	Today     string         `json:"today"`
}

// WebOverview counts the website items by status and lists the scheduled
// ones and the latest drafts; archived items are left out.
func (s *ItemService) WebOverview() (*WebOverview, error) {
	ctx := s.ctx()
	today := s.a.day()
	out := &WebOverview{Types: []WebTypeCount{}, Scheduled: []ItemSummary{}, Drafts: []ItemSummary{}, Today: string(today)}
	nb, title := s.notebooks(ctx), s.a.linkTitles(ctx)
	for _, t := range model.WebTypes {
		list, err := s.a.c.DB.Items(ctx, store.ItemFilter{Type: t})
		if err != nil {
			return nil, err
		}
		n := WebTypeCount{Type: string(t)}
		for _, it := range list { // newest change first
			w := it.Meta.(model.WebMeta).Web()
			switch {
			case w.IsScheduled(today):
				n.Scheduled++
				out.Scheduled = append(out.Scheduled, s.summary(it, nb, title))
			case w.Status == model.WebPublished:
				n.Published++
			default:
				n.Draft++
				if len(out.Drafts) < 10 {
					out.Drafts = append(out.Drafts, s.summary(it, nb, title))
				}
			}
		}
		out.Types = append(out.Types, n)
	}
	slices.SortStableFunc(out.Scheduled, func(a, b ItemSummary) int { return strings.Compare(a.Date, b.Date) })
	return out, nil
}
