package services

import (
	"context"
	"slices"
	"strings"
	"time"

	"life/core/dav"
	"life/core/model"
	"life/core/store"
)

// davRef is the link to a calendar object (section 13).
func davRef(slug, uid string) string {
	return model.Ref{Kind: model.KindCalendar, Slug: slug, UID: uid}.String()
}

// cleanTags trims tags, drops a leading # and empty or repeated ones; nil
// when none is left.
func cleanTags(tags []string) []string {
	var out []string
	for _, t := range tags {
		if t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "#")); t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// words counts the words of a Markdown text: runs of characters between
// spaces that hold a letter or a digit (so "-", "##" and "[ ]" are none).
func words(body string) int {
	n := 0
	for _, w := range strings.Fields(body) {
		if strings.IndexFunc(w, func(r rune) bool { return r == '_' || isAlnum(r) }) >= 0 {
			n++
		}
	}
	return n
}

func isAlnum(r rune) bool {
	return r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r > 127
}

// matchesAll reports whether text holds every word of query, case ignored.
func matchesAll(text, query string) bool {
	text = strings.ToLower(text)
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// Search lists the entries whose title, text or tags hold every word of
// text (case ignored), newest first (decision 0101).
func (s *JournalService) Search(text string) ([]JournalSummary, error) {
	return s.find(func(sum JournalSummary, body string) bool {
		return matchesAll(sum.Summary+"\n"+body+"\n"+strings.Join(sum.Tags, " "), text)
	})
}

// DayRef is an object of a day's activity.
type DayRef struct {
	ID    string `json:"id"`
	Type  string `json:"type"` // an item type, or task, event
	Title string `json:"title"`
	// Ref is what a wikilink to it holds: the item's ID, or the task's or
	// event's dav:calendars/<slug>/<uid>.
	Ref string `json:"ref"`
	// Time is an event's start (HH:MM, "" all day) or when a task was done.
	Time string `json:"time,omitempty"`
}

// JournalDay is what the journal shows beside an entry ("This day",
// decision 0101).
type JournalDay struct {
	Date string `json:"date"`
	// Done are the tasks completed that day (shopping lists left out).
	Done []DayRef `json:"done"`
	// Edited are the items, memos aside, created that day or last changed
	// on it; Memos the memos.
	Edited []DayRef `json:"edited"`
	Memos  []DayRef `json:"memos"`
	Events []DayRef `json:"events"`
	// OnThisDay are the entries of the same day and month in earlier years,
	// newest first; Last is the latest entry before the day.
	OnThisDay []JournalSummary `json:"on_this_day"`
	Last      *JournalSummary  `json:"last"`
}

// Day gathers what happened on a day (YYYY-MM-DD) in the app.
func (s *JournalService) Day(date string) (*JournalDay, error) {
	ctx := context.Background()
	from, err := s.a.parseDay(date)
	if err != nil {
		return nil, err
	}
	to := from.AddDate(0, 0, 1)
	out := &JournalDay{Date: date, Done: []DayRef{}, Edited: []DayRef{}, Memos: []DayRef{}, Events: []DayRef{}, OnThisDay: []JournalSummary{}}

	lists, err := s.a.Tasks.notShopping(ctx)
	if err != nil {
		return nil, err
	}
	if lists == nil || len(lists) > 0 { // nil: no shopping list; empty: every list is one
		tasks, err := s.a.c.Dav.Tasks(ctx, dav.TaskFilter{Show: "all", Lists: lists})
		if err != nil {
			return nil, err
		}
		for _, t := range tasks {
			if t.Completed == nil || t.Completed.Before(from) || !t.Completed.Before(to) {
				continue
			}
			out.Done = append(out.Done, DayRef{ID: t.ID, Type: "task", Title: t.Summary, Ref: davRef(t.List, t.UID),
				Time: t.Completed.In(s.a.loc()).Format("15:04")})
		}
	}
	slices.SortFunc(out.Done, func(a, b DayRef) int { return strings.Compare(a.Time, b.Time) })

	if err := s.dayItems(ctx, from, to, out); err != nil {
		return nil, err
	}

	occ, err := s.a.c.Dav.Agenda(ctx, from, to, nil)
	if err != nil {
		return nil, err
	}
	for _, o := range occ {
		r := DayRef{ID: o.ID, Type: "event", Title: o.Summary}
		if o.Object != nil {
			r.Ref = davRef(o.Calendar, o.Object.UID)
		}
		if !o.AllDay {
			r.Time = o.Start.In(s.a.loc()).Format("15:04")
		}
		out.Events = append(out.Events, r)
	}

	md := date[4:] // -MM-DD
	all, err := s.List("", "")
	if err != nil {
		return nil, err
	}
	for i, e := range all {
		if e.Date < date && strings.HasSuffix(e.Date, md) {
			out.OnThisDay = append(out.OnThisDay, e)
		}
		if out.Last == nil && e.Date < date {
			out.Last = &all[i]
		}
	}
	return out, nil
}

// dayItems adds the items created on [from, to) or last changed in it,
// newest change first.
func (s *JournalService) dayItems(ctx context.Context, from, to time.Time, out *JournalDay) error {
	created, err := s.a.c.DB.Items(ctx, store.ItemFilter{CreatedFrom: from, CreatedBefore: to})
	if err != nil {
		return err
	}
	changed, err := s.a.c.DB.Items(ctx, store.ItemFilter{UpdatedFrom: from, UpdatedBefore: to})
	if err != nil {
		return err
	}
	all := append(changed, created...)
	slices.SortStableFunc(all, func(a, b *model.Item) int { return b.Updated.Compare(a.Updated.Time) })
	seen := map[string]bool{}
	for _, it := range all {
		if seen[it.ID] {
			continue
		}
		seen[it.ID] = true
		r := DayRef{ID: it.ID, Type: string(it.Type), Title: it.DisplayTitle(), Ref: it.ID}
		if it.Type == model.TypeMemo {
			out.Memos = append(out.Memos, r)
		} else {
			out.Edited = append(out.Edited, r)
		}
	}
	return nil
}
