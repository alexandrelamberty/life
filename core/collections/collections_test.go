package collections

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"life/core/model"
	"life/core/store"
)

var ctx = context.Background()

var (
	events = []model.Component{model.CompEvent}
	all    = []model.Component{model.CompEvent, model.CompTodo, model.CompJournal}
)

func newService(t *testing.T) *Service {
	t.Helper()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &Service{DB: db}
}

func create(t *testing.T, s *Service, kind model.CollectionKind, slug string, comps ...model.Component) *model.Collection {
	t.Helper()
	c, err := s.Create(ctx, New{Kind: kind, Slug: slug, Name: strings.ToUpper(slug), Components: comps})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func addTask(t *testing.T, s *Service, c *model.Collection, uid string) *model.DavObject {
	t.Helper()
	o := &model.DavObject{ID: model.NewID(), CollectionID: c.ID, Href: uid + ".ics",
		Raw: "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VTODO\r\nUID:" + uid + "\r\nSUMMARY:x\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"}
	if err := s.DB.Update(ctx, func(tx *store.Tx) error { return tx.PutDavObject(o) }); err != nil {
		t.Fatal(err)
	}
	return o
}

func TestParsePurpose(t *testing.T) {
	for in, want := range map[string]Purpose{"task": Task, "Tasks": Task, "events": Event, "journal": Journal,
		"journals": Journal, "contacts": Contact, "notebook": Notebook} {
		if got, err := ParsePurpose(in); err != nil || got != want {
			t.Errorf("ParsePurpose(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "calendar", "x"} {
		if _, err := ParsePurpose(in); err == nil {
			t.Errorf("ParsePurpose(%q) accepted", in)
		}
	}
}

// The default's sources, in order: config.toml, the device's setting, the
// only one that fits.
func TestDefaultPrecedence(t *testing.T) {
	cases := []struct {
		name       string
		config     string // config.toml task_list
		stored     string // slug set on the device
		calendars  []string
		want       string // slug, "" = none
		wantSource Source
	}{
		{"none", "", "", nil, "", ""},
		{"only one", "", "", []string{"home"}, "home", FromOnly},
		{"several", "", "", []string{"home", "work"}, "", ""},
		{"stored", "", "work", []string{"home", "work"}, "work", FromStored},
		{"config wins", "home", "work", []string{"home", "work"}, "home", FromConfig},
		{"config names a missing one", "gone", "work", []string{"home", "work"}, "", FromConfig},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newService(t)
			bySlug := map[string]*model.Collection{}
			for _, slug := range c.calendars {
				bySlug[slug] = create(t, s, model.KindCalendar, slug, all...)
			}
			if c.stored != "" {
				if err := s.SetDefault(ctx, Task, bySlug[c.stored].ID); err != nil {
					t.Fatal(err)
				}
			}
			if c.config != "" {
				s.Config = map[Purpose]string{Task: c.config}
			}
			d, err := s.Default(ctx, Task)
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if d.Collection != nil {
				got = d.Collection.Slug
			}
			if got != c.want || d.Source != c.wantSource {
				t.Errorf("default %q from %q, want %q from %q", got, d.Source, c.want, c.wantSource)
			}
		})
	}
}

func TestFor(t *testing.T) {
	s := newService(t)
	// None: "personal" is created and serves every calendar kind.
	c, err := s.For(ctx, Task, "")
	if err != nil || c.Slug != "personal" {
		t.Fatalf("first: %v %v", c, err)
	}
	if c, err := s.For(ctx, Contact, ""); err != nil || c.Slug != "contacts" {
		t.Fatalf("contacts: %v %v", c, err)
	}
	work := create(t, s, model.KindCalendar, "work", all...)
	_, err = s.For(ctx, Task, "")
	var choose *ChooseError
	if !errors.As(err, &choose) || len(choose.Candidates) != 2 || choose.Purpose != Task {
		t.Fatalf("two: %v", err)
	}
	if !strings.Contains(err.Error(), "2 calendars take tasks (Personal [personal], WORK [work])") {
		t.Errorf("message %q", err)
	}
	if err := s.SetDefault(ctx, Task, work.ID); err != nil {
		t.Fatal(err)
	}
	if c, err := s.For(ctx, Task, ""); err != nil || c.ID != work.ID {
		t.Fatalf("default: %v %v", c, err)
	}
	if c, err := s.For(ctx, Task, "personal"); err != nil || c.Slug != "personal" {
		t.Fatalf("slug wins: %v %v", c, err)
	}
	if _, err := s.For(ctx, Task, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	create(t, s, model.KindCalendar, "meetings", events...)
	var ve *model.ValidationError
	if _, err := s.For(ctx, Task, "meetings"); !errors.As(err, &ve) || !strings.Contains(ve.Msg, "takes events") {
		t.Fatalf("not taking: %v", err)
	}
	// Events have two calendars and no default; journal entries too.
	if _, err := s.For(ctx, Event, ""); !errors.As(err, &choose) || len(choose.Candidates) != 3 {
		t.Fatalf("events: %v", err)
	}
}

func TestSetDefaultRefuses(t *testing.T) {
	s := newService(t)
	meetings := create(t, s, model.KindCalendar, "meetings", events...)
	nb := create(t, s, model.KindNotebook, "work")
	var ve *model.ValidationError
	for name, err := range map[string]error{
		"calendar without tasks": s.SetDefault(ctx, Task, meetings.ID),
		"notebook for events":    s.SetDefault(ctx, Event, nb.ID),
		"unknown purpose":        s.SetDefault(ctx, "calendar", meetings.ID),
	} {
		if !errors.As(err, &ve) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := s.SetDefault(ctx, Task, model.NewID()); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown collection: %v", err)
	}
	if err := s.SetDefault(ctx, Notebook, nb.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDefault(ctx, Notebook, ""); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.Default(ctx, Notebook); d.Collection != nil {
		t.Errorf("cleared default: %+v", d)
	}
}

func TestNotebookSlug(t *testing.T) {
	s := newService(t)
	if slug, _ := s.NotebookSlug(ctx); slug != FallbackNotebook {
		t.Errorf("fallback %q", slug)
	}
	// A single notebook is not a default: items still go to inbox.
	work := create(t, s, model.KindNotebook, "work")
	if slug, _ := s.NotebookSlug(ctx); slug != FallbackNotebook {
		t.Errorf("one notebook %q", slug)
	}
	s.SetDefault(ctx, Notebook, work.ID)
	if slug, _ := s.NotebookSlug(ctx); slug != "work" {
		t.Errorf("stored %q", slug)
	}
	s.Config = map[Purpose]string{Notebook: "later"} // created on first use
	if slug, _ := s.NotebookSlug(ctx); slug != "later" {
		t.Errorf("config %q", slug)
	}
}

func TestCreate(t *testing.T) {
	s := newService(t)
	a, err := s.Create(ctx, New{Kind: model.KindCalendar, Name: "Été à Paris"})
	if err != nil || a.Slug != "ete-a-paris" || a.DisplayName != "Été à Paris" || len(a.Components) != 3 {
		t.Fatalf("first %+v %v", a, err)
	}
	b, err := s.Create(ctx, New{Kind: model.KindCalendar, Name: "Ete a Paris", Components: events})
	if err != nil || b.Slug != "ete-a-paris-2" {
		t.Fatalf("second %+v %v", b, err)
	}
	// The same name in another kind keeps the plain slug.
	if c, err := s.Create(ctx, New{Kind: model.KindNotebook, Name: "Ete a Paris"}); err != nil || c.Slug != "ete-a-paris" {
		t.Fatalf("notebook %+v %v", c, err)
	}
	var ve *model.ValidationError
	for name, n := range map[string]New{
		"no name":                {Kind: model.KindNotebook},
		"bad kind":               {Kind: "folder", Name: "x"},
		"components on notebook": {Kind: model.KindNotebook, Name: "x", Components: events},
		"taken slug":             {Kind: model.KindCalendar, Slug: "ete-a-paris"},
		"bad colour":             {Kind: model.KindNotebook, Name: "y", Color: "red"},
	} {
		if _, err := s.Create(ctx, n); !errors.As(err, &ve) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestUpdateComponents(t *testing.T) {
	s := newService(t)
	work := create(t, s, model.KindCalendar, "work", all...)
	addTask(t, s, work, "t1")
	name, color := "Work stuff", "#336699"
	c, err := s.Update(ctx, work.ID, Changes{Name: &name, Color: &color})
	if err != nil || c.DisplayName != name || c.Color != color || c.Slug != "work" {
		t.Fatalf("update %+v %v", c, err)
	}
	cases := []struct {
		name  string
		comps []model.Component
		ok    bool
	}{
		{"keep tasks, drop journal", []model.Component{model.CompEvent, model.CompTodo}, true},
		{"drop tasks while it holds one", events, false},
		{"none", []model.Component{}, false},
		{"not a calendar component", []model.Component{model.CompCard}, false},
	}
	for _, tc := range cases {
		_, err := s.Update(ctx, work.ID, Changes{Components: tc.comps})
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	_, err = s.Update(ctx, work.ID, Changes{Components: events})
	if err == nil || !strings.Contains(err.Error(), "holds 1 tasks") {
		t.Errorf("message: %v", err)
	}
	nb := create(t, s, model.KindNotebook, "notes")
	if _, err := s.Update(ctx, nb.ID, Changes{Components: events}); err == nil {
		t.Error("components on a notebook")
	}
	// An empty name falls back to the slug.
	empty := " "
	if c, _ := s.Update(ctx, nb.ID, Changes{Name: &empty}); c.DisplayName != "notes" {
		t.Errorf("empty name: %q", c.DisplayName)
	}
}

// Defaults kept on the device follow a rename (they name the ID) and are
// dropped when their collection is deleted or stops taking their purpose.
func TestDefaultsFollowChanges(t *testing.T) {
	s := newService(t)
	work := create(t, s, model.KindCalendar, "work", all...)
	home := create(t, s, model.KindCalendar, "home", all...)
	s.SetDefault(ctx, Task, work.ID)
	s.SetDefault(ctx, Event, home.ID)
	s.SetDefault(ctx, Journal, home.ID)
	if _, err := s.Rename(ctx, work.ID, "job", ""); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.Default(ctx, Task); d.Collection == nil || d.Collection.Slug != "job" || d.Collection.DisplayName != "WORK" {
		t.Fatalf("after rename: %+v", d.Collection)
	}
	if _, err := s.Update(ctx, home.ID, Changes{Components: events}); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.DB.Setting(ctx, "default.journal"); v != "" {
		t.Errorf("journal default kept: %q", v)
	}
	if v, _ := s.DB.Setting(ctx, "default.event"); v != home.ID {
		t.Errorf("event default lost: %q", v)
	}
	if err := s.Delete(ctx, home.ID); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.DB.Setting(ctx, "default.event"); v != "" {
		t.Errorf("event default kept after delete: %q", v)
	}
	addTask(t, s, work, "t1")
	if err := s.Delete(ctx, work.ID); !errors.Is(err, store.ErrNotEmpty) {
		t.Errorf("delete non-empty: %v", err)
	}
}

func TestList(t *testing.T) {
	s := newService(t)
	work := create(t, s, model.KindCalendar, "work", model.CompEvent, model.CompTodo)
	create(t, s, model.KindNotebook, "notes")
	addTask(t, s, work, "t1")
	addTask(t, s, work, "t2")
	// A task kept after the calendar stopped taking tasks is still listed.
	if _, err := s.Update(ctx, work.ID, Changes{Components: events}); err == nil {
		t.Fatal("dropped tasks while holding two")
	}
	s.SetDefault(ctx, Event, work.ID)
	list, err := s.List(ctx, "")
	if err != nil || len(list) != 2 {
		t.Fatalf("list %v %v", list, err)
	}
	cal := list[0]
	if cal.Slug != "work" || cal.Count != 2 || len(cal.Holding) != 2 {
		t.Fatalf("calendar %+v", cal)
	}
	if h := cal.Holding[1]; h.Purpose != Task || !h.Takes || h.Count != 2 {
		t.Errorf("tasks %+v", h)
	}
	// Set for events; for tasks it is the only calendar that takes them.
	if got := cal.DefaultFor; len(got) != 2 || got[0] != Event || got[1] != Task {
		t.Errorf("default for %v", got)
	}
	if list[1].Kind != model.KindNotebook || list[1].Count != 0 || list[1].Holding != nil {
		t.Errorf("notebook %+v", list[1])
	}
}
