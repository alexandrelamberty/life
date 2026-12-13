package services

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func configFile(e *env) string { return filepath.Join(e.dir, "config", "life", "config.toml") }

func TestSetConfig(t *testing.T) {
	e := newEnv(t)
	e.writeConfig(t, "# my settings\ntimezone = \"Europe/Brussels\"  # home\n\n[sync]\nauto = true\n")
	a, rec := newApp(t, e, nil)

	s, err := a.Settings.SetConfig([]ConfigChange{
		{Key: "week_start", Value: "sunday"},
		{Key: "date_format", Value: "02.01.2006"},
		{Key: "app.editor", Value: "foot -e kak"},
		{Key: "timezone", Value: "Asia/Tokyo"},
		{Key: "app.run.enabled", Value: true},
		{Key: "app.run.languages.node", Value: []any{"node", "-e"}},
		{Key: "app.run.languages.c++", Value: []any{"sh", "-c"}},
		{Key: "app.run.languages.sh", Value: []any{}},
		{Key: "app.calendar.hours", Value: "6-22"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.DayFrom != 360 || s.DayTo != 1320 || s.Config.CalendarHours != "6-22" {
		t.Fatalf("calendar hours: %d-%d, %q", s.DayFrom, s.DayTo, s.Config.CalendarHours)
	}
	if s.WeekStart != "sunday" || s.DateFormat != "02.01.2006" || s.Editor != "foot -e kak" || !s.RunEnabled ||
		s.Timezone != "Asia/Tokyo" || s.Config.Timezone != "Asia/Tokyo" {
		t.Fatalf("settings %+v", s)
	}
	if got := s.Config.Languages; len(got["node"]) != 2 || len(got["c++"]) != 2 || got["sh"] == nil || len(got["sh"]) != 0 {
		t.Fatalf("languages %v", got)
	}
	for _, k := range []string{"week_start", "app.run.languages.c++", "sync.auto", "timezone"} {
		if !slices.Contains(s.Config.Set, k) {
			t.Errorf("%s not in Set %v", k, s.Config.Set)
		}
	}
	if a.c.Flow.Editor != "foot -e kak" || a.c.Dav.ZoneName() != "Asia/Tokyo" {
		t.Errorf("not applied: editor %q, zone %s", a.c.Flow.Editor, a.c.Dav.ZoneName())
	}
	if rec.count(EventDataChanged) == 0 {
		t.Error("no data:changed after the zone changed")
	}
	b, _ := os.ReadFile(configFile(e))
	if !strings.HasPrefix(string(b), "# my settings\ntimezone = \"Asia/Tokyo\"       # home\n") {
		t.Errorf("comments not kept:\n%s", b)
	}

	// Removing a key brings its default back.
	s, err = a.Settings.SetConfig([]ConfigChange{{Key: "week_start", Value: nil}, {Key: "app.run.languages.sh", Value: nil}})
	if err != nil {
		t.Fatal(err)
	}
	if s.WeekStart != "monday" || slices.Contains(s.Config.Set, "week_start") || s.Config.Languages["sh"] != nil {
		t.Errorf("after reset: %s, %v", s.WeekStart, s.Config.Set)
	}
}

func TestSetConfigRefuses(t *testing.T) {
	e := newEnv(t)
	a, _ := newApp(t, e, nil)
	before, _ := os.ReadFile(configFile(e))
	for _, tc := range []struct {
		change ConfigChange
		err    string
	}{
		{ConfigChange{Key: "week_start", Value: "funday"}, "week_start"},
		{ConfigChange{Key: "date_format", Value: "15:04"}, "date_format"},
		{ConfigChange{Key: "app.run.timeout", Value: "48h"}, "app.run.timeout"},
		{ConfigChange{Key: "app.calendar.hours", Value: "night"}, "app.calendar.hours"},
		{ConfigChange{Key: "server_url", Value: "http://x"}, "https"},
		{ConfigChange{Key: "colour", Value: "red"}, "cannot be set"},
		{ConfigChange{Key: "app.run.languages.C#", Value: []any{"x"}}, "a language is"},
		{ConfigChange{Key: "app.run.languages.node", Value: []any{"", "-e"}}, "program is empty"},
		{ConfigChange{Key: "sync.auto", Value: "yes"}, "want a bool"},
		{ConfigChange{Key: "app.run.languages.node", Value: "node -e"}, "list of words"},
	} {
		if _, err := a.Settings.SetConfig([]ConfigChange{tc.change}); err == nil || !strings.Contains(err.Error(), tc.err) {
			t.Errorf("%s = %v: err %v, want %q", tc.change.Key, tc.change.Value, err, tc.err)
		}
	}
	if after, _ := os.ReadFile(configFile(e)); string(after) != string(before) {
		t.Errorf("a refused change wrote the file:\n%s", after)
	}
}

// A change made outside the app shows the next time the settings are read;
// a file with an error keeps the settings in use and blocks the form.
func TestConfigChangedOutside(t *testing.T) {
	e := newEnv(t)
	a, _ := newApp(t, e, nil)
	later := time.Now().Add(2 * time.Second)

	e.writeConfig(t, "timezone = \"Europe/Brussels\"\nweek_start = \"tuesday\"\n[app]\neditor = \"gvim -f\"\n")
	os.Chtimes(configFile(e), later, later)
	s, err := a.Settings.Get()
	if err != nil {
		t.Fatal(err)
	}
	if s.WeekStart != "tuesday" || a.c.Flow.Editor != "gvim -f" || s.Config.Error != "" {
		t.Fatalf("outside change not read: %+v", s)
	}

	e.writeConfig(t, "week_start = \"someday\"\n")
	later = later.Add(2 * time.Second)
	os.Chtimes(configFile(e), later, later)
	s, err = a.Settings.Get()
	if err != nil {
		t.Fatal(err)
	}
	if s.WeekStart != "tuesday" || !strings.Contains(s.Config.Error, "week_start") {
		t.Fatalf("broken file: week %s, error %q", s.WeekStart, s.Config.Error)
	}
	if _, err := a.Settings.SetConfig([]ConfigChange{{Key: "editor", Value: "vim"}}); err == nil || !strings.Contains(err.Error(), "fix it first") {
		t.Fatalf("saving over a broken file: %v", err)
	}
}

func TestAbout(t *testing.T) {
	e := newEnv(t)
	a, _ := newApp(t, e, nil)
	must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "One"}))
	must[*Item](t)(a.Items.Create(NewItem{Type: "memo", Title: "Two"}))
	ab, err := a.Settings.About()
	if err != nil {
		t.Fatal(err)
	}
	if ab.Items != 2 || ab.Pending == 0 || ab.Schema < 5 || ab.DBBytes == 0 || ab.Platform != "desktop" ||
		ab.Go == "" || ab.Version == "" || ab.Database == "" || ab.Collections == 0 {
		t.Errorf("%+v", ab)
	}
}
