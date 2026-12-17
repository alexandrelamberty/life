package dav

import (
	"context"
	"slices"
	"strings"
	"time"

	"life/core/davdoc"
	"life/core/ical"
	"life/core/model"
	"life/core/store"
)

// Occurrence is one occurrence of an event in the agenda.
type Occurrence struct {
	Object    *model.DavObject `json:"-"`
	ID        string           `json:"id"`
	Calendar  string           `json:"calendar"`
	Summary   string           `json:"summary"`
	Location  string           `json:"location,omitempty"`
	Start     time.Time        `json:"start"`
	End       time.Time        `json:"end"`
	AllDay    bool             `json:"all_day"`
	Recurring bool             `json:"recurring"`
	// Task is the UID of the task the event blocks time for: its
	// RELATED-TO naming a parent (decision 0103).
	Task string `json:"task,omitempty"`
}

// Agenda returns the event occurrences overlapping [from, to), recurrences
// expanded and exceptions applied, sorted by start. calendars limits it to
// those slugs (none = all calendars). Floating times are read in the local
// zone. It works offline on the local copy (section 7).
func (s *Service) Agenda(ctx context.Context, from, to time.Time, calendars []string) ([]Occurrence, error) {
	cals, err := s.DB.Collections(ctx, model.KindCalendar)
	if err != nil {
		return nil, err
	}
	r := ical.TimeRange{Start: from, End: to}
	out := []Occurrence{}
	for _, c := range cals {
		if len(calendars) > 0 && !slices.Contains(calendars, c.Slug) {
			continue
		}
		objs, err := s.DB.DavInRange(ctx, c.ID, model.CompEvent, from, to)
		if err != nil {
			return nil, err
		}
		for _, o := range objs {
			p, err := parsed(o)
			if err != nil {
				continue // stored by the server, so readable; skip rather than fail the agenda
			}
			p.Instances(s.loc(), to, func(in ical.Instance) bool {
				if !in.HasStart || !ical.InstanceInRange(in, r) {
					return true
				}
				occ := Occurrence{Object: o, ID: o.ID, Calendar: c.Slug, Start: in.Start, AllDay: in.AllDay,
					Recurring: in.Recurring, Summary: propText(in, "SUMMARY"), Location: propText(in, "LOCATION"), Task: relatedTask(in)}
				occ.End = in.End
				if in.EndKind == ical.EndNone {
					occ.End = in.Start
					if in.AllDay {
						occ.End = in.Start.AddDate(0, 0, 1)
					}
				}
				out = append(out, occ)
				return true
			})
		}
	}
	slices.SortStableFunc(out, func(a, b Occurrence) int {
		if c := a.Start.Compare(b.Start); c != 0 {
			return c
		}
		if a.AllDay != b.AllDay {
			if a.AllDay {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Summary, b.Summary)
	})
	return out, nil
}

// relatedTask is the UID the instance's first RELATED-TO naming a parent
// holds (RELTYPE=PARENT is the default), or "".
func relatedTask(in ical.Instance) string {
	for _, p := range in.Comp.Props["RELATED-TO"] {
		if rt := p.Params.Get("RELTYPE"); rt == "" || strings.EqualFold(rt, "PARENT") {
			return strings.TrimSpace(p.Value)
		}
	}
	return ""
}

func propText(in ical.Instance, name string) string {
	if p := in.Comp.Props.Get(name); p != nil {
		return ical.NewLine(name, "", p.Value).Text()
	}
	return ""
}

// TaskFilter selects tasks.
type TaskFilter struct {
	Show     string // "open" (default), "today", "overdue", "all"
	Lists    []string
	Category string
}

// Task is a task in a list.
type Task struct {
	Object    *model.DavObject `json:"-"`
	ID        string           `json:"id"`
	List      string           `json:"list"`
	Summary   string           `json:"summary"`
	Status    string           `json:"status"`
	Priority  *int             `json:"priority,omitempty"`
	Due       *time.Time       `json:"due,omitempty"`
	DueDate   bool             `json:"due_is_date,omitempty"`
	Completed *time.Time       `json:"completed,omitempty"`
	// UID is the task's iCalendar UID; Parent the UID its RELATED-TO
	// (RELTYPE=PARENT) names: a subtask (decision 0100).
	UID        string   `json:"uid"`
	Parent     string   `json:"parent,omitempty"`
	Categories []string `json:"categories,omitempty"`
	// Notes: the task has a description.
	Notes bool `json:"notes,omitempty"`
}

// Done reports whether the task is completed or cancelled.
func (t Task) Done() bool { return t.Status == "COMPLETED" || t.Status == "CANCELLED" }

// Tasks lists tasks by deadline (a date-only due date is the end of that
// day; none last), then priority (undefined last), then summary. "today" is open tasks due by the end of today, "overdue" those
// due before now (before today for date-only due dates).
func (s *Service) Tasks(ctx context.Context, f TaskFilter) ([]Task, error) {
	lists := map[string]string{}
	cals, err := s.DB.Collections(ctx, model.KindCalendar)
	if err != nil {
		return nil, err
	}
	for _, c := range cals {
		lists[c.ID] = c.Slug
	}
	df := store.DavFilter{Component: model.CompTodo, Order: "due"}
	if f.Category != "" {
		df.Category = f.Category
	}
	objs, err := s.DB.FindDav(ctx, df)
	if err != nil {
		return nil, err
	}
	now := s.now().In(s.loc())
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, s.loc())
	tomorrow := today.AddDate(0, 0, 1)
	out := []Task{}
	for _, o := range objs {
		slug := lists[o.CollectionID]
		if len(f.Lists) > 0 && !slices.Contains(f.Lists, slug) {
			continue
		}
		t := Task{Object: o, ID: o.ID, List: slug, Priority: o.Priority, Status: "NEEDS-ACTION", UID: o.UID, Categories: o.Categories}
		if o.Summary != nil {
			t.Summary = *o.Summary
		}
		if o.Status != nil {
			t.Status = strings.ToUpper(*o.Status)
		}
		if o.Completed != nil {
			c := o.Completed.Time
			t.Completed = &c
		}
		_, fields, _, err := davdoc.Extract(o.Raw)
		if err == nil {
			if fields.Due != nil {
				due, isDate := dueTime(*fields.Due, s.loc())
				t.Due, t.DueDate = &due, isDate
			}
			if fields.Parent != nil {
				t.Parent = *fields.Parent
			}
			t.Notes = strings.TrimSpace(fields.Body) != ""
		}
		if shown(t, f.Show, now, today, tomorrow) {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(a, b Task) int {
		if c := cmpDeadline(a, b); c != 0 {
			return c
		}
		if c := cmpPriority(a.Priority, b.Priority); c != 0 {
			return c
		}
		return strings.Compare(strings.ToLower(a.Summary), strings.ToLower(b.Summary))
	})
	return out, nil
}

// Shown reports whether a task is one of those show (open, today,
// overdue, all; "" is open) lists, now.
func (s *Service) Shown(t Task, show string) bool {
	now := s.now().In(s.loc())
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, s.loc())
	return shown(t, show, now, today, today.AddDate(0, 0, 1))
}

func shown(t Task, show string, now, today, tomorrow time.Time) bool {
	switch show {
	case "all":
		return true
	case "", "open":
		return !t.Done()
	case "today":
		return !t.Done() && t.Due != nil && t.Due.Before(tomorrow)
	case "overdue":
		if t.Done() || t.Due == nil {
			return false
		}
		return (t.DueDate && t.Due.Before(today)) || (!t.DueDate && t.Due.Before(now))
	}
	return true
}

// deadline is when a task is due: the end of the day for a due date.
func (t Task) deadline() time.Time {
	if t.DueDate {
		return t.Due.AddDate(0, 0, 1).Add(-time.Nanosecond)
	}
	return *t.Due
}

func cmpDeadline(a, b Task) int {
	switch {
	case a.Due == nil && b.Due == nil:
		return 0
	case a.Due == nil:
		return 1
	case b.Due == nil:
		return -1
	}
	return a.deadline().Compare(b.deadline())
}

// cmpPriority orders 1 (highest) to 9, then undefined.
func cmpPriority(a, b *int) int {
	pa, pb := 10, 10
	if a != nil && *a > 0 {
		pa = *a
	}
	if b != nil && *b > 0 {
		pb = *b
	}
	return pa - pb
}

// dueTime places a due date in time: a date is the start of that day in
// loc; a floating time is read in loc.
func dueTime(w davdoc.When, loc *time.Location) (time.Time, bool) {
	if !w.HasTime {
		return time.Date(w.Year, time.Month(w.Month), w.Day, 0, 0, 0, 0, loc), true
	}
	z := loc
	switch w.Zone {
	case "":
	case "UTC":
		z = time.UTC
	default:
		if l, err := time.LoadLocation(w.Zone); err == nil {
			z = l
		}
	}
	return time.Date(w.Year, time.Month(w.Month), w.Day, w.Hour, w.Minute, w.Second, 0, z), false
}

// Journals lists journal entries, newest first.
func (s *Service) Journals(ctx context.Context, limit int) ([]*model.DavObject, error) {
	objs, err := s.DB.FindDav(ctx, store.DavFilter{Component: model.CompJournal, Order: "dtstart"})
	if err != nil {
		return nil, err
	}
	slices.Reverse(objs)
	if limit > 0 && len(objs) > limit {
		objs = objs[:limit]
	}
	return objs, nil
}

// JournalOn returns the journal entry dated day (local), if there is one.
func (s *Service) JournalOn(ctx context.Context, day time.Time) (*model.DavObject, error) {
	objs, err := s.DB.FindDav(ctx, store.DavFilter{Component: model.CompJournal, Order: "dtstart"})
	if err != nil {
		return nil, err
	}
	y, m, d := day.Date()
	for _, o := range objs {
		_, f, _, err := davdoc.Extract(o.Raw)
		if err == nil && f.Date != nil && f.Date.Year == y && f.Date.Month == int(m) && f.Date.Day == d {
			return o, nil
		}
	}
	return nil, ErrNotFound
}

// FindContacts lists contacts whose name, e-mail, phone or company
// contains query ("" = all), by name. Names and companies match without
// accents (raphael finds Raphaël); phone numbers match on digits only.
func (s *Service) FindContacts(ctx context.Context, query string) ([]*model.DavObject, error) {
	objs, err := s.DB.FindDav(ctx, store.DavFilter{Component: model.CompCard})
	if err != nil || query == "" {
		return objs, err
	}
	q := strings.ToLower(query)
	folded := davdoc.Fold(query)
	// 0470 12 34 56 and +32 470 12 34 56 are the same number: drop the
	// national trunk prefix.
	digits := strings.TrimLeft(onlyDigits(query), "0")
	var out []*model.DavObject
	for _, o := range objs {
		hit := o.Summary != nil && strings.Contains(davdoc.Fold(*o.Summary), folded)
		for _, e := range o.Emails {
			hit = hit || strings.Contains(strings.ToLower(e), q)
		}
		for _, p := range o.Phones {
			hit = hit || (digits != "" && strings.Contains(onlyDigits(p), digits))
		}
		if !hit {
			if _, f, _, err := davdoc.Extract(o.Raw); err == nil && f.Org != nil {
				hit = strings.Contains(davdoc.Fold(*f.Org), folded)
			}
		}
		if hit {
			out = append(out, o)
		}
	}
	return out, nil
}

func onlyDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
