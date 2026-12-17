package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"life/core/collections"
	"life/core/dav"
	"life/core/davdoc"
	"life/core/editflow"
	"life/core/model"
)

// When is a date or a date-time as the forms show it.
type When struct {
	Date string `json:"date"`           // YYYY-MM-DD; "" = none
	Time string `json:"time"`           // HH:MM; "" = a date without a time
	Zone string `json:"zone,omitempty"` // IANA name or UTC; "" = floating (or the local zone for new times)
}

func whenOf(w *davdoc.When) When {
	if w == nil {
		return When{}
	}
	out := When{Date: fmt.Sprintf("%04d-%02d-%02d", w.Year, w.Month, w.Day), Zone: w.Zone}
	if w.HasTime {
		out.Time = fmt.Sprintf("%02d:%02d", w.Hour, w.Minute)
	}
	return out
}

// davWhen converts a form value; zone fills in a time without a zone.
func davWhen(field string, w When, zone string) (*davdoc.When, error) {
	if strings.TrimSpace(w.Date) == "" {
		return nil, nil
	}
	s := w.Date
	if w.Time != "" {
		s += " " + w.Time
		z := w.Zone
		if z == "" {
			z = zone
		}
		if z != "" {
			s += " " + z
		}
	}
	d, err := davdoc.ParseWhen(s)
	if err != nil {
		return nil, &model.ValidationError{Field: field, Msg: err.Error()}
	}
	return &d, nil
}

func strPtr(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return &s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// getDav returns a live object of kind.
func (a *App) getDav(ctx context.Context, kind davdoc.Kind, id string) (*model.DavObject, davdoc.Fields, error) {
	o, err := a.c.DB.DavByID(ctx, id)
	if err != nil {
		return nil, davdoc.Fields{}, err
	}
	if davdoc.KindOf(o.Component) != kind {
		return nil, davdoc.Fields{}, fmt.Errorf("%s is a %s, not a %s: %w", id, davdoc.KindOf(o.Component), kind, dav.ErrNotFound)
	}
	f, err := dav.Parse(o.Raw)
	return o, f, err
}

// slugOf names the collection of an object.
func (a *App) slugOf(ctx context.Context, o *model.DavObject) string {
	if c, err := a.c.DB.Collection(ctx, o.CollectionID); err == nil {
		return c.Slug
	}
	return ""
}

// saveDav creates an object (id "") or changes one. set fills in the
// fields from a form; for an existing object it starts from the object's
// fields, so only what the form changed is written (D2, decision 0026).
// slug moves the object to that collection ("" = keep, or the default for a
// new one).
func (a *App) saveDav(ctx context.Context, kind davdoc.Kind, id, slug string, set func(f *davdoc.Fields) error) (*model.DavObject, error) {
	if id == "" {
		var f davdoc.Fields
		if err := set(&f); err != nil {
			return nil, err
		}
		if err := davdoc.Validate(kind, f); err != nil {
			return nil, err
		}
		o, err := a.c.Dav.Create(ctx, kind, slug, f)
		if err != nil {
			return nil, chooseErr(err)
		}
		a.changed()
		return o, nil
	}
	o, old, err := a.getDav(ctx, kind, id)
	if err != nil {
		return nil, err
	}
	nf := old
	if err := set(&nf); err != nil {
		return nil, err
	}
	if err := davdoc.Validate(kind, nf); err != nil {
		return nil, err
	}
	if err := a.c.Dav.Update(ctx, o, old, nf); err != nil {
		return nil, err
	}
	// SetCollection alone only changes o in memory: SaveRaw stores the move.
	if slug != "" && slug != a.slugOf(ctx, o) {
		if err := a.c.Dav.SaveRaw(ctx, o, o.Raw, slug); err != nil {
			return nil, err
		}
	}
	a.changed()
	return a.c.DB.DavByID(ctx, id)
}

func (a *App) deleteDav(kind davdoc.Kind, id string) error {
	ctx := context.Background()
	if _, _, err := a.getDav(ctx, kind, id); err != nil {
		return err
	}
	if err := a.c.Dav.Delete(ctx, id); err != nil {
		return err
	}
	a.dropBuffer(id)
	a.changed()
	return nil
}

// moveDav moves the objects of kind with these IDs to the collection slug,
// all or none (dav.Service.Move, decision 0079). It returns how many moved:
// those already there are left as they are.
func (a *App) moveDav(kind davdoc.Kind, ids []string, slug string) (int, error) {
	ctx := context.Background()
	if slug == "" {
		return 0, &model.ValidationError{Field: "to", Msg: "no collection to move to"}
	}
	objs := make([]*model.DavObject, 0, len(ids))
	for _, id := range ids {
		o, _, err := a.getDav(ctx, kind, id)
		if err != nil {
			return 0, err
		}
		objs = append(objs, o)
	}
	moved, err := a.c.Dav.Move(ctx, objs, slug)
	if err != nil {
		return 0, err
	}
	if len(moved) > 0 {
		a.changed()
	}
	return len(moved), nil
}

// editDav opens an object of kind in the app's editor as Life Markdown.
func (a *App) editDav(kind davdoc.Kind, id string) (*editflow.Draft, error) {
	ctx := context.Background()
	o, _, err := a.getDav(ctx, kind, id)
	if err != nil {
		return nil, err
	}
	return a.begin(o.ID, func() (editflow.Draft, error) { return a.c.Flow.BeginDav(ctx, o) })
}

// CalendarService serves events (section 12).
type CalendarService struct{ a *App }

// Occurrence is one occurrence of an event in a range.
type Occurrence struct {
	ID        string `json:"id"`
	Calendar  string `json:"calendar"`
	Color     string `json:"color,omitempty"`
	Summary   string `json:"summary"`
	Location  string `json:"location,omitempty"`
	Start     string `json:"start"` // RFC 3339, local zone
	End       string `json:"end"`   // exclusive; all-day: midnight after the last day
	AllDay    bool   `json:"all_day"`
	Recurring bool   `json:"recurring"`
	// Task is the task the event blocks time for (decision 0103).
	Task *TaskRef `json:"task,omitempty"`
}

// TaskRef names a task an event blocks time for.
type TaskRef struct {
	ID      string `json:"id"`
	Summary string `json:"summary"`
	List    string `json:"list"`
	Done    bool   `json:"done"`
}

// tasksByUID maps the tasks of every list by UID, for the events that name one.
func (a *App) tasksByUID(ctx context.Context) map[string]*TaskRef {
	ts, err := a.c.Dav.Tasks(ctx, dav.TaskFilter{Show: "all"})
	if err != nil {
		return nil
	}
	out := map[string]*TaskRef{}
	for _, t := range ts {
		out[t.UID] = &TaskRef{ID: t.ID, Summary: t.Summary, List: t.List, Done: t.Done()}
	}
	return out
}

// Calendars lists calendars that take events.
func (s *CalendarService) Calendars() ([]Collection, error) {
	return s.a.collectionsFor(collections.Event)
}

// Agenda returns the occurrences from the day from up to, not including,
// the day to (YYYY-MM-DD, local), recurrences expanded. calendars limits it
// to those slugs (none = all).
func (s *CalendarService) Agenda(from, to string, calendars []string) ([]Occurrence, error) {
	f, err := s.a.parseDay(from)
	if err != nil {
		return nil, err
	}
	t, err := s.a.parseDay(to)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	occ, err := s.a.c.Dav.Agenda(ctx, f, t, calendars)
	if err != nil {
		return nil, err
	}
	colors := map[string]string{}
	if cs, err := s.Calendars(); err == nil {
		for _, c := range cs {
			colors[c.Slug] = c.Color
		}
	}
	var tasks map[string]*TaskRef
	if slices.ContainsFunc(occ, func(o dav.Occurrence) bool { return o.Task != "" }) {
		tasks = s.a.tasksByUID(ctx)
	}
	out := []Occurrence{}
	for _, o := range occ {
		out = append(out, Occurrence{ID: o.ID, Calendar: o.Calendar, Color: colors[o.Calendar], Summary: o.Summary,
			Location: o.Location, Start: s.a.ts(o.Start), End: s.a.ts(o.End), AllDay: o.AllDay, Recurring: o.Recurring,
			Task: tasks[o.Task]})
	}
	return out, nil
}

// Event is an event for the event form.
type Event struct {
	ID        string   `json:"id"`
	Calendar  string   `json:"calendar"`
	Summary   string   `json:"summary"`
	Location  string   `json:"location"`
	Start     When     `json:"start"`
	End       When     `json:"end"` // all-day: the last day, inclusive
	AllDay    bool     `json:"all_day"`
	RRule     string   `json:"rrule"`
	Body      string   `json:"body"`
	HTML      string   `json:"html"`      // the description rendered
	Overrides int      `json:"overrides"` // changed occurrences, kept but edited only in a calendar app
	Alarms    int      `json:"alarms"`    // reminders, kept as they are
	Updated   string   `json:"updated"`
	Task      *TaskRef `json:"task,omitempty"` // the task it blocks time for (decision 0103)
}

// GetEvent returns an event.
func (s *CalendarService) GetEvent(id string) (*Event, error) {
	ctx := context.Background()
	o, f, err := s.a.getDav(ctx, davdoc.Event, id)
	if err != nil {
		return nil, err
	}
	_, _, notes, _ := davdoc.Extract(o.Raw)
	e := &Event{ID: o.ID, Calendar: s.a.slugOf(ctx, o), Summary: deref(f.Summary), Location: deref(f.Location),
		Start: whenOf(f.Start), End: whenOf(f.End), AllDay: f.AllDay, RRule: deref(f.RRule), Body: f.Body,
		Overrides: notes.Overrides, Alarms: notes.Alarms, Updated: s.a.ts(o.Updated.Time)}
	if f.Parent != nil && *f.Parent != "" {
		e.Task = s.a.tasksByUID(ctx)[*f.Parent]
	}
	e.HTML, _ = s.a.renderBody(f.Body)
	return e, nil
}

// EventInput is the event form. ID "" creates an event.
type EventInput struct {
	ID       string `json:"id"`
	Calendar string `json:"calendar"` // "" = keep, or the default calendar
	Summary  string `json:"summary"`
	Location string `json:"location"`
	Start    When   `json:"start"`
	End      When   `json:"end"`
	AllDay   bool   `json:"all_day"`
	RRule    string `json:"rrule"`
	Body     string `json:"body"`
	// Task makes the event a time block of this task (its ID): RELATED-TO
	// names the task's UID (decision 0103). "" keeps what the event has.
	Task string `json:"task,omitempty"`
}

// SaveEvent creates or changes an event; only changed properties are
// written. Times without a zone get the local zone.
func (s *CalendarService) SaveEvent(in EventInput) (*Event, error) {
	ctx := context.Background()
	zone := s.a.c.Dav.ZoneName()
	var task string
	if in.Task != "" {
		to, _, err := s.a.getDav(ctx, davdoc.Task, in.Task)
		if err != nil {
			return nil, err
		}
		task = to.UID
	}
	o, err := s.a.saveDav(ctx, davdoc.Event, in.ID, in.Calendar, func(f *davdoc.Fields) error {
		start, end := in.Start, in.End
		if in.AllDay {
			start.Time, end.Time = "", ""
		}
		var err error
		if f.Start, err = davWhen("start", start, zone); err != nil {
			return err
		}
		if f.End, err = davWhen("end", end, zone); err != nil {
			return err
		}
		f.Summary, f.Location, f.RRule, f.AllDay, f.Body = strPtr(in.Summary), strPtr(in.Location), strPtr(in.RRule), in.AllDay, in.Body
		if task != "" {
			f.Parent = &task
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetEvent(o.ID)
}

// Move moves events (whole series) to another calendar that takes events,
// all or none, and says how many moved (decision 0079).
func (s *CalendarService) Move(ids []string, calendar string) (int, error) {
	return s.a.moveDav(davdoc.Event, ids, calendar)
}

// DeleteEvent deletes an event with all its occurrences.
func (s *CalendarService) DeleteEvent(id string) error { return s.a.deleteDav(davdoc.Event, id) }

// EditEvent opens an event in the app's editor (every field, as Life Markdown).
func (s *CalendarService) EditEvent(id string) (*editflow.Draft, error) {
	return s.a.editDav(davdoc.Event, id)
}

// TaskService serves tasks.
type TaskService struct{ a *App }

// Task is a row of a task list.
type Task struct {
	ID        string `json:"id"`
	List      string `json:"list"`
	Summary   string `json:"summary"`
	Status    string `json:"status"` // NEEDS-ACTION, IN-PROCESS, COMPLETED, CANCELLED
	Done      bool   `json:"done"`
	Priority  int    `json:"priority"` // 1 (highest) … 9; 0 = none
	Due       When   `json:"due"`
	Overdue   bool   `json:"overdue"`
	Completed string `json:"completed,omitempty"`
	// Tags are the task's CATEGORIES; Notes says it has a description.
	Tags  []string `json:"tags"`
	Notes bool     `json:"notes"`
	// Subtasks counts the task's subtasks, done and in all, in a top-level
	// list (decision 0100); nil without any or in other lists.
	Subtasks *Progress `json:"subtasks,omitempty"`
}

// Progress is how many of a task's subtasks are done.
type Progress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// TaskFilter selects tasks.
type TaskFilter struct {
	Show     string   `json:"show"` // open (default), today, overdue, all
	Lists    []string `json:"lists"`
	Category string   `json:"category"`
	// TopLevel leaves out subtasks whose parent is among the lists' tasks,
	// and counts them on the parent instead (the board, decision 0100).
	TopLevel bool `json:"top_level,omitempty"`
}

// Lists lists calendars that take tasks.
func (s *TaskService) Lists() ([]Collection, error) {
	return s.a.collectionsFor(collections.Task)
}

// List lists tasks by deadline, then priority, then summary. Without
// lists it lists every task list's tasks but the shopping lists' (decision
// 0066): Today's tasks and the phone's list are not for groceries.
func (s *TaskService) List(f TaskFilter) ([]Task, error) {
	ctx := context.Background()
	lists := f.Lists
	if len(lists) == 0 {
		var err error
		if lists, err = s.notShopping(ctx); err != nil {
			return nil, err
		}
		if lists != nil && len(lists) == 0 {
			return []Task{}, nil // every task list is a shopping list
		}
	}
	show := f.Show
	if f.TopLevel {
		show = "all" // subtasks are counted done or not
	}
	ts, err := s.a.c.Dav.Tasks(ctx, dav.TaskFilter{Show: show, Lists: lists, Category: f.Category})
	if err != nil {
		return nil, err
	}
	now := s.a.opts.Now()
	today := s.a.today()
	var subs map[string]*Progress
	if f.TopLevel {
		subs = subtaskCounts(ts)
	}
	out := []Task{}
	for _, t := range ts {
		if f.TopLevel {
			if _, child := subs[t.Parent]; child && t.Parent != "" && t.Parent != t.UID || !s.a.c.Dav.Shown(t, f.Show) {
				continue
			}
		}
		row := s.task(t, now, today)
		row.Subtasks = subs[t.UID]
		out = append(out, row)
	}
	return out, nil
}

// subtaskCounts counts the subtasks of each task among ts, by the parent's
// UID: only parents that are among ts are keys.
func subtaskCounts(ts []dav.Task) map[string]*Progress {
	out := map[string]*Progress{}
	for _, t := range ts {
		out[t.UID] = nil
	}
	for _, t := range ts {
		if t.Parent == "" || t.Parent == t.UID {
			continue
		}
		p, ok := out[t.Parent]
		if !ok {
			continue // its parent is not listed: shown on its own
		}
		if p == nil {
			p = &Progress{}
			out[t.Parent] = p
		}
		p.Total++
		if t.Done() {
			p.Done++
		}
	}
	return out
}

func (s *TaskService) task(t dav.Task, now, today time.Time) Task {
	out := Task{ID: t.ID, List: t.List, Summary: t.Summary, Status: t.Status, Done: t.Done(), Tags: nonNil(t.Categories), Notes: t.Notes}
	if t.Priority != nil {
		out.Priority = *t.Priority
	}
	if t.Completed != nil {
		out.Completed = s.a.ts(*t.Completed)
	}
	if t.Due != nil {
		d := t.Due.In(s.a.loc())
		out.Due = When{Date: d.Format("2006-01-02")}
		if !t.DueDate {
			out.Due.Time = d.Format("15:04")
		}
		out.Overdue = !out.Done && ((t.DueDate && t.Due.Before(today)) || (!t.DueDate && t.Due.Before(now)))
	}
	return out
}

// TaskDetail is a task for the task form.
type TaskDetail struct {
	Task
	Start    When     `json:"start"`
	Percent  int      `json:"percent"`
	Body     string   `json:"body"`
	HTML     string   `json:"html"`
	Repeats  bool     `json:"repeats"` // completing it completes the whole series (decision 0026)
	RRule    string   `json:"rrule"`   // the rule it repeats by, as written; "" for none
	Category []string `json:"categories"`
	// Subtasks are the tasks whose parent it is, in any list, in the list
	// order; Parent the task it is a subtask of (decision 0100).
	Subtasks []Task `json:"subtasks"`
	Parent   *Task  `json:"parent,omitempty"`
	Created  string `json:"created"`
	Updated  string `json:"updated"`
}

// Get returns a task.
func (s *TaskService) Get(id string) (*TaskDetail, error) {
	ctx := context.Background()
	o, f, err := s.a.getDav(ctx, davdoc.Task, id)
	if err != nil {
		return nil, err
	}
	ts, err := s.a.c.Dav.Tasks(ctx, dav.TaskFilter{Show: "all"})
	if err != nil {
		return nil, err
	}
	d := &TaskDetail{Start: whenOf(f.Start), Body: f.Body, Repeats: o.HasRRule, Category: nonNil(f.Categories),
		Subtasks: []Task{}, Created: s.a.ts(o.Created.Time), Updated: s.a.ts(o.Updated.Time)}
	if f.RRule != nil {
		d.RRule = *f.RRule
	}
	if f.Percent != nil {
		d.Percent = *f.Percent
	}
	now, today := s.a.opts.Now(), s.a.today()
	for _, t := range ts {
		switch {
		case t.ID == id:
			d.Task = s.task(t, now, today)
		case t.Parent != "" && t.Parent == o.UID:
			d.Subtasks = append(d.Subtasks, s.task(t, now, today))
		case f.Parent != nil && t.UID == *f.Parent:
			p := s.task(t, now, today)
			d.Parent = &p
		}
	}
	if n := len(d.Subtasks); n > 0 {
		d.Task.Subtasks = &Progress{Total: n}
		for _, x := range d.Subtasks {
			if x.Done {
				d.Task.Subtasks.Done++
			}
		}
	}
	// The due time as written, with its zone.
	d.Due = whenOf(f.Due)
	d.HTML, _ = s.a.renderBody(f.Body)
	return d, nil
}

// TaskInput is the task form. ID "" creates a task.
type TaskInput struct {
	ID       string `json:"id"`
	List     string `json:"list"` // "" = keep, or the default task list
	Summary  string `json:"summary"`
	Due      When   `json:"due"`
	Priority int    `json:"priority"`
	Body     string `json:"body"`
	// Tags replace the task's CATEGORIES; nil keeps them.
	Tags []string `json:"tags,omitempty"`
	// Parent makes a new task a subtask of this task (its ID), in its list
	// unless List says otherwise (decision 0100). Ignored on a change.
	Parent string `json:"parent,omitempty"`
}

// Save creates or changes a task.
func (s *TaskService) Save(in TaskInput) (*TaskDetail, error) {
	ctx := context.Background()
	var parent string
	if in.ID == "" && in.Parent != "" {
		po, _, err := s.a.getDav(ctx, davdoc.Task, in.Parent)
		if err != nil {
			return nil, err
		}
		parent = po.UID
		if in.List == "" {
			in.List = s.a.slugOf(ctx, po)
		}
	}
	o, err := s.a.saveDav(ctx, davdoc.Task, in.ID, in.List, func(f *davdoc.Fields) error {
		var err error
		if f.Due, err = davWhen("due", in.Due, s.a.c.Dav.ZoneName()); err != nil {
			return err
		}
		f.Summary, f.Body = strPtr(in.Summary), in.Body
		if in.Tags != nil {
			f.Categories = cleanTags(in.Tags)
		}
		if parent != "" {
			f.Parent = &parent
		}
		f.Priority = nil
		if in.Priority > 0 {
			p := in.Priority
			f.Priority = &p
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Get(o.ID)
}

// Reschedule moves tasks' due dates to the day date (YYYY-MM-DD), all or
// none: a due time stays, a task without a due date gets the date, a start
// after the new due moves to it (davdoc.Reschedule; decision 0106). It
// returns how many tasks changed. A due time already past is dropped: a
// task moved to today is then due today, not late.
func (s *TaskService) Reschedule(ids []string, date string) (int, error) {
	ctx := context.Background()
	d, err := s.a.parseDay(date)
	if err != nil {
		return 0, err
	}
	chs := make([]dav.Change, 0, len(ids))
	for _, id := range ids {
		o, f, err := s.a.getDav(ctx, davdoc.Task, id)
		if err != nil {
			return 0, err
		}
		nf := davdoc.Reschedule(f, d.Year(), int(d.Month()), d.Day(), s.a.opts.Now().In(s.a.loc()))
		if err := davdoc.Validate(davdoc.Task, nf); err != nil {
			return 0, err
		}
		chs = append(chs, dav.Change{Obj: o, Old: f, New: nf})
	}
	n, err := s.a.c.Dav.UpdateMany(ctx, chs)
	if n > 0 {
		s.a.changed()
	}
	return n, err
}

// Complete marks a task completed. It reports whether the task repeats: a
// repeating task is completed as a whole (decision 0026).
func (s *TaskService) Complete(id string) (bool, error) {
	ctx := context.Background()
	o, _, err := s.a.getDav(ctx, davdoc.Task, id)
	if err != nil {
		return false, err
	}
	rec, err := s.a.c.Dav.Done(ctx, o)
	if err == nil {
		s.a.changed()
	}
	return rec, err
}

// Reopen marks a completed or cancelled task as needing action again.
func (s *TaskService) Reopen(id string) error {
	_, err := s.a.saveDav(context.Background(), davdoc.Task, id, "", func(f *davdoc.Fields) error {
		st := "NEEDS-ACTION"
		f.Status = &st
		return nil
	})
	return err
}

// Move moves tasks to the task list slug, as they are: the board's drag
// and drop (decision 0043) and its selection (decision 0079); all or none.
// It says how many moved: a task already in the list is left as it is.
func (s *TaskService) Move(ids []string, slug string) (int, error) {
	if slug == "" {
		return 0, &model.ValidationError{Field: "list", Msg: "no list to move the tasks to"}
	}
	return s.a.moveDav(davdoc.Task, ids, slug)
}

// notShopping lists the slugs of the task lists that are not shopping
// lists; nil when there are no shopping lists (every list, as before).
func (s *TaskService) notShopping(ctx context.Context) ([]string, error) {
	shop, err := s.a.c.Collections.ShoppingLists(ctx)
	if err != nil || len(shop) == 0 {
		return nil, err
	}
	all, err := s.a.c.DB.Collections(ctx, model.KindCalendar)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, c := range all {
		if collections.Takes(c, collections.Task) && !slices.ContainsFunc(shop, func(x *model.Collection) bool { return x.ID == c.ID }) {
			out = append(out, c.Slug)
		}
	}
	return out, nil
}

// ShoppingLists are the task lists this device shows on Today as shopping
// lists, in order (decision 0066); none when it has chosen none.
func (s *TaskService) ShoppingLists() ([]Collection, error) {
	cs, err := s.a.c.Collections.ShoppingLists(context.Background())
	if err != nil {
		return nil, err
	}
	out := []Collection{}
	for _, c := range cs {
		out = append(out, collectionOf(c))
	}
	return out, nil
}

// SetShoppingLists chooses this device's shopping lists, in order, by
// collection ID; none clears them.
func (s *TaskService) SetShoppingLists(ids []string) ([]Collection, error) {
	if err := s.a.c.Collections.SetShoppingLists(context.Background(), ids); err != nil {
		return nil, err
	}
	s.a.changed()
	return s.ShoppingLists()
}

// NewShoppingList creates a task list called name and adds it to this
// device's shopping lists, last. It syncs like any calendar, so another
// device may show it as a shopping list too, or as a list of tasks.
func (s *TaskService) NewShoppingList(name string) ([]Collection, error) {
	ctx := context.Background()
	if strings.TrimSpace(name) == "" {
		return nil, &model.ValidationError{Field: "name", Msg: "a shopping list needs a name"}
	}
	c, err := s.a.c.Collections.Create(ctx, collections.New{Kind: model.KindCalendar, Name: strings.TrimSpace(name),
		Components: []model.Component{collections.Task.Component()}})
	if err != nil {
		return nil, err
	}
	cur, err := s.a.c.Collections.ShoppingLists(ctx)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, x := range cur {
		ids = append(ids, x.ID)
	}
	return s.SetShoppingLists(append(ids, c.ID))
}

// TaskColumns are the task board's columns (decision 0043).
type TaskColumns struct {
	Columns []Collection `json:"columns"`
	// Chosen: this device chose them; else they are every task list, by name.
	Chosen bool `json:"chosen"`
}

// Columns returns the task board's columns.
func (s *TaskService) Columns() (*TaskColumns, error) {
	cs, chosen, err := s.a.c.Collections.TaskColumns(context.Background())
	if err != nil {
		return nil, err
	}
	out := &TaskColumns{Columns: []Collection{}, Chosen: chosen}
	for _, c := range cs {
		out.Columns = append(out.Columns, collectionOf(c))
	}
	return out, nil
}

// SetColumns chooses the task board's columns on this device, in order, by
// collection ID; none goes back to every task list.
func (s *TaskService) SetColumns(ids []string) (*TaskColumns, error) {
	if err := s.a.c.Collections.SetTaskColumns(context.Background(), ids); err != nil {
		return nil, err
	}
	s.a.changed()
	return s.Columns()
}

// Delete deletes a task.
func (s *TaskService) Delete(id string) error { return s.a.deleteDav(davdoc.Task, id) }

// Edit opens a task in the app's editor.
func (s *TaskService) Edit(id string) (*editflow.Draft, error) { return s.a.editDav(davdoc.Task, id) }

// JournalService serves journal entries (VJOURNAL, D9).
type JournalService struct{ a *App }

// Journal is a journal entry.
type Journal struct {
	ID      string `json:"id"`
	Journal string `json:"journal"` // its calendar
	Date    string `json:"date"`    // YYYY-MM-DD
	Summary string `json:"summary"`
	// Mood is one of rough, meh, okay, good, great, or "" (X-LIFE-MOOD);
	// Tags are its CATEGORIES (decision 0101).
	Mood    string   `json:"mood"`
	Tags    []string `json:"tags"`
	Words   int      `json:"words"`
	Body    string   `json:"body"` // Markdown
	HTML    string   `json:"html"`
	Updated string   `json:"updated"`
}

// JournalSummary is a row of the journal list or calendar strip.
type JournalSummary struct {
	ID      string   `json:"id"`
	Date    string   `json:"date"`
	Summary string   `json:"summary"`
	Excerpt string   `json:"excerpt"`
	Mood    string   `json:"mood,omitempty"`
	Tags    []string `json:"tags"`
	Words   int      `json:"words"`
}

func (s *JournalService) journal(ctx context.Context, o *model.DavObject) (*Journal, error) {
	f, err := dav.Parse(o.Raw)
	if err != nil {
		return nil, err
	}
	j := &Journal{ID: o.ID, Journal: s.a.slugOf(ctx, o), Date: whenOf(f.Date).Date, Summary: deref(f.Summary),
		Mood: deref(f.Mood), Tags: nonNil(f.Categories), Words: words(f.Body), Body: f.Body, Updated: s.a.ts(o.Updated.Time)}
	j.HTML, _ = s.a.renderBody(f.Body)
	return j, nil
}

// ForDate returns the entry of a day (YYYY-MM-DD), or nil when there is none.
func (s *JournalService) ForDate(date string) (*Journal, error) {
	ctx := context.Background()
	d, err := s.a.parseDay(date)
	if err != nil {
		return nil, err
	}
	o, err := s.a.c.Dav.JournalOn(ctx, d)
	if errors.Is(err, dav.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.journal(ctx, o)
}

// Get returns an entry.
func (s *JournalService) Get(id string) (*Journal, error) {
	ctx := context.Background()
	o, _, err := s.a.getDav(ctx, davdoc.Journal, id)
	if err != nil {
		return nil, err
	}
	return s.journal(ctx, o)
}

// List lists entries dated from the day from up to, not including, the
// day to (YYYY-MM-DD; "" = no bound), newest first.
func (s *JournalService) List(from, to string) ([]JournalSummary, error) {
	return s.find(func(sum JournalSummary, _ string) bool {
		return (from == "" || sum.Date >= from) && (to == "" || sum.Date < to)
	})
}

// find lists the entries keep keeps, newest first; keep gets each one's
// row and body.
func (s *JournalService) find(keep func(JournalSummary, string) bool) ([]JournalSummary, error) {
	objs, err := s.a.c.Dav.Journals(context.Background(), 0)
	if err != nil {
		return nil, err
	}
	out := []JournalSummary{}
	for _, o := range objs {
		f, err := dav.Parse(o.Raw)
		if err != nil {
			continue
		}
		sum := JournalSummary{ID: o.ID, Date: whenOf(f.Date).Date, Summary: deref(f.Summary),
			Excerpt: excerpt(&model.Item{Body: f.Body, Title: "-"}), Mood: deref(f.Mood), Tags: nonNil(f.Categories), Words: words(f.Body)}
		if keep(sum, f.Body) {
			out = append(out, sum)
		}
	}
	return out, nil
}

// JournalInput is the journal form. ID "" creates an entry.
type JournalInput struct {
	ID      string `json:"id"`
	Journal string `json:"journal"` // "" = keep, or the default journal
	Date    string `json:"date"`
	Summary string `json:"summary"`
	Body    string `json:"body"`
	// Mood and Tags change the entry's mood ("" removes it) and tags when
	// given; nil keeps them (decision 0101).
	Mood *string   `json:"mood,omitempty"`
	Tags *[]string `json:"tags,omitempty"`
}

// Save creates or changes an entry.
func (s *JournalService) Save(in JournalInput) (*Journal, error) {
	ctx := context.Background()
	o, err := s.a.saveDav(ctx, davdoc.Journal, in.ID, in.Journal, func(f *davdoc.Fields) error {
		var err error
		if f.Date, err = davWhen("date", When{Date: in.Date}, ""); err != nil {
			return err
		}
		f.Summary, f.Body = strPtr(in.Summary), in.Body
		if in.Mood != nil {
			f.Mood = strPtr(strings.ToLower(strings.TrimSpace(*in.Mood)))
		}
		if in.Tags != nil {
			f.Categories = cleanTags(*in.Tags)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.journal(ctx, o)
}

// Delete deletes an entry.
func (s *JournalService) Delete(id string) error { return s.a.deleteDav(davdoc.Journal, id) }

// Edit opens an entry in the app's editor.
func (s *JournalService) Edit(id string) (*editflow.Draft, error) {
	return s.a.editDav(davdoc.Journal, id)
}

// New opens a new entry for a day in the app's editor, in the calendar
// journal ("" = the default; a *ChooseCollectionError when several fit).
func (s *JournalService) New(date, journal string) (*editflow.Draft, error) {
	w, err := davWhen("date", When{Date: date}, "")
	if err != nil {
		return nil, err
	}
	d, err := s.a.c.Flow.BeginNewDav(context.Background(), davdoc.Journal, journal, davdoc.Fields{Date: w})
	if err != nil {
		return nil, chooseErr(err)
	}
	return &d, nil
}

// ContactService serves contacts (vCard).
type ContactService struct{ a *App }

// ContactSummary is a row of the contact list.
type ContactSummary struct {
	ID    string `json:"id"`
	Book  string `json:"book"`
	Name  string `json:"name"`
	Org   string `json:"org,omitempty"`
	Email string `json:"email,omitempty"` // the first one
	Phone string `json:"phone,omitempty"`
}

// Contact is a contact for the detail view and form.
type Contact struct {
	ID        string           `json:"id"`
	Book      string           `json:"book"`
	Name      string           `json:"name"`
	Given     string           `json:"given"`
	Family    string           `json:"family"`
	Org       string           `json:"org"`
	Title     string           `json:"title"`
	Emails    []string         `json:"emails"`
	Phones    []string         `json:"phones"`
	Addresses []davdoc.Address `json:"addresses"`
	Birthday  When             `json:"birthday"` // Date "--MM-DD" when the year is unknown
	Note      string           `json:"note"`
	NoteHTML  string           `json:"note_html"`
	Updated   string           `json:"updated"`
}

// Books lists the address books.
func (s *ContactService) Books() ([]Collection, error) {
	return s.a.collectionsFor(collections.Contact)
}

// List lists every contact by name.
func (s *ContactService) List() ([]ContactSummary, error) { return s.Search("") }

// Search lists contacts whose name, e-mail or phone contains query.
func (s *ContactService) Search(query string) ([]ContactSummary, error) {
	ctx := context.Background()
	objs, err := s.a.c.Dav.FindContacts(ctx, strings.TrimSpace(query))
	if err != nil {
		return nil, err
	}
	books := map[string]string{}
	out := []ContactSummary{}
	for _, o := range objs {
		if _, ok := books[o.CollectionID]; !ok {
			books[o.CollectionID] = s.a.slugOf(ctx, o)
		}
		c := ContactSummary{ID: o.ID, Book: books[o.CollectionID], Name: summaryOf(o)}
		if len(o.Emails) > 0 {
			c.Email = o.Emails[0]
		}
		if len(o.Phones) > 0 {
			c.Phone = o.Phones[0]
		}
		if f, err := dav.Parse(o.Raw); err == nil {
			c.Org = deref(f.Org)
		}
		out = append(out, c)
	}
	return out, nil
}

// Get returns a contact.
func (s *ContactService) Get(id string) (*Contact, error) {
	ctx := context.Background()
	o, f, err := s.a.getDav(ctx, davdoc.Contact, id)
	if err != nil {
		return nil, err
	}
	c := &Contact{ID: o.ID, Book: s.a.slugOf(ctx, o), Name: deref(f.Summary), Given: deref(f.Given),
		Family: deref(f.Family), Org: deref(f.Org), Title: deref(f.Title), Emails: nonNil(f.Emails),
		Phones: nonNil(f.Phones), Addresses: f.Addresses, Note: f.Body, Updated: s.a.ts(o.Updated.Time)}
	if c.Addresses == nil {
		c.Addresses = []davdoc.Address{}
	}
	if f.Birthday != nil {
		c.Birthday = When{Date: f.Birthday.String()}
	}
	c.NoteHTML, _ = s.a.renderBody(f.Body)
	return c, nil
}

// ContactInput is the contact form. ID "" creates a contact.
type ContactInput struct {
	ID        string           `json:"id"`
	Book      string           `json:"book"` // "" = keep, or the default address book
	Name      string           `json:"name"`
	Given     string           `json:"given"`
	Family    string           `json:"family"`
	Org       string           `json:"org"`
	Title     string           `json:"title"`
	Emails    []string         `json:"emails"`
	Phones    []string         `json:"phones"`
	Addresses []davdoc.Address `json:"addresses"`
	Birthday  string           `json:"birthday"` // YYYY-MM-DD or --MM-DD; "" = none
	Note      string           `json:"note"`
}

// Save creates or changes a contact.
func (s *ContactService) Save(in ContactInput) (*Contact, error) {
	ctx := context.Background()
	o, err := s.a.saveDav(ctx, davdoc.Contact, in.ID, in.Book, func(f *davdoc.Fields) error {
		f.Summary, f.Given, f.Family = strPtr(in.Name), strPtr(in.Given), strPtr(in.Family)
		f.Org, f.Title, f.Body = strPtr(in.Org), strPtr(in.Title), in.Note
		f.Emails, f.Phones, f.Addresses = clean(in.Emails), clean(in.Phones), in.Addresses
		f.Birthday = nil
		if b := strings.TrimSpace(in.Birthday); b != "" {
			w, err := davdoc.ParseWhen(b)
			if err != nil {
				return &model.ValidationError{Field: "birthday", Msg: err.Error()}
			}
			f.Birthday = &w
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Get(o.ID)
}

func clean(vs []string) []string {
	var out []string
	for _, v := range vs {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// Move moves contacts to another address book, all or none, and says how
// many moved (decision 0079).
func (s *ContactService) Move(ids []string, book string) (int, error) {
	return s.a.moveDav(davdoc.Contact, ids, book)
}

// Delete deletes a contact.
func (s *ContactService) Delete(id string) error { return s.a.deleteDav(davdoc.Contact, id) }

// Edit opens a contact in the app's editor.
func (s *ContactService) Edit(id string) (*editflow.Draft, error) {
	return s.a.editDav(davdoc.Contact, id)
}
