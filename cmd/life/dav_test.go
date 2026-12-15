package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// davCLI is a CLI home with a fixed time zone, so times do not depend on
// the machine.
func davCLI(t *testing.T) *cli {
	t.Helper()
	c := newCLI(t)
	dir := filepath.Join(c.vars["XDG_CONFIG_HOME"], "life")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("timezone = \"Europe/Brussels\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCalCommands(t *testing.T) {
	c := davCLI(t)
	dentist := id(c.ok("cal", "add", "Dentist", "--start", "2026-12-08 14:00", "--location", "Rue Haute 1"))
	c.ok("cal", "add", "Standup", "--start", "2026-12-01 9:30", "--duration", "15m", "--rrule", "FREQ=DAILY;BYDAY=MO,TU,WE,TH,FR")
	c.ok("cal", "add", "Holiday", "--start", "2026-12-10", "--end", "2026-12-11")
	c.ok("cal", "add", "Flight", "--start", "2026-12-09 08:00 UTC", "--duration", "2h")

	got := c.ok("cal", "agenda", "--from", "2026-12-07", "--days", "4", "--format", "plain")
	want := []string{
		"Mon 2026-12-07\t09:30–09:45\tStandup",
		"Tue 2026-12-08\t09:30–09:45\tStandup",
		"Tue 2026-12-08\t14:00–15:00\tDentist @ Rue Haute 1",
		"Wed 2026-12-09\t09:00–11:00\tFlight", // 08:00 UTC shown in Brussels
		"Wed 2026-12-09\t09:30–09:45\tStandup",
		"Thu 2026-12-10\tall day (2 days)\tHoliday",
		"Thu 2026-12-10\t09:30–09:45\tStandup",
	}
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) != len(want) {
		t.Fatalf("agenda:\n%s", got)
	}
	for i, w := range want {
		if !strings.HasPrefix(lines[i], w+"\t") {
			t.Errorf("line %d: %q, want prefix %q", i, lines[i], w)
		}
	}
	var occ []agendaJSON
	json.Unmarshal([]byte(c.ok("cal", "agenda", "--from", "2026-12-10", "--to", "2026-12-10", "--json")), &occ)
	if len(occ) != 2 || occ[0].Summary != "Holiday" || occ[0].Start != "2026-12-10" || occ[0].End != "2026-12-11" ||
		!occ[1].Recurring || occ[1].Start != "2026-12-10T09:30:00+01:00" {
		t.Errorf("json: %+v", occ)
	}

	show := c.ok("cal", "show", "dentist")
	for _, w := range []string{"id: " + dentist, "start: 2026-12-08 14:00 Europe/Brussels", "location: Rue Haute 1"} {
		if !strings.Contains(show, w) {
			t.Errorf("show lacks %q:\n%s", w, show)
		}
	}
	raw := c.ok("cal", "show", strings.ToLower(dentist[:16]), "--raw")
	if !strings.HasPrefix(raw, "BEGIN:VCALENDAR\r\n") || !strings.Contains(raw, "BEGIN:VTIMEZONE") {
		t.Errorf("raw:\n%s", raw)
	}
	var j davJSON
	json.Unmarshal([]byte(c.ok("cal", "show", dentist, "--json")), &j)
	if j.Kind != "event" || j.Collection != "personal" || j.Fields["end"] != "2026-12-08 15:00 Europe/Brussels" || j.Fields["rrule"] != nil {
		t.Errorf("json: %+v", j)
	}

	// Edit: only the summary line changes; the rest keeps its bytes.
	editor(t, "summary: Dentist", "summary: Dentist (Dr. Peeters)")
	c.ok("cal", "edit", dentist)
	after := c.ok("cal", "show", dentist, "--raw")
	if !strings.Contains(after, "SUMMARY:Dentist (Dr. Peeters)") || !strings.Contains(after, "LOCATION:Rue Haute 1") {
		t.Errorf("after edit:\n%s", after)
	}

	c.fails(exitUsage, "cal", "add", "No start")
	c.fails(exitUsage, "cal", "add", "Both", "--start", "2026-12-08", "--end", "2026-12-09", "--duration", "1h")
	c.fails(exitInvalid, "cal", "add", "Bad", "--start", "someday")
	c.fails(exitInvalid, "cal", "add", "Bad rule", "--start", "2026-12-08", "--rrule", "FREQ=SOMETIMES")
	c.fails(exitNotFound, "cal", "add", "X", "--start", "2026-12-08", "--calendar", "nope")
	c.fails(exitNotFound, "cal", "show", "nothing like it")
	c.fails(exitNotFound, "cal", "agenda", "--calendar", "nope")
	c.fails(exitNotFound, "task", "list", "--list", "nope")
	c.fails(exitUsage, "cal", "rm", dentist) // needs --yes without a terminal
	c.ok("cal", "rm", dentist, "--yes")
	c.fails(exitNotFound, "cal", "show", dentist)
}

func TestCalAmbiguous(t *testing.T) {
	c := davCLI(t)
	c.ok("cal", "add", "Talk A", "--start", "2026-12-08 10:00")
	c.ok("cal", "add", "Talk B", "--start", "2026-12-08 11:00")
	errOut := c.fails(exitAmbiguous, "cal", "show", "talk")
	if !strings.Contains(errOut, "Talk A") || !strings.Contains(errOut, "Talk B") {
		t.Errorf("stderr: %s", errOut)
	}
	// Two calendars and no default: the command asks for one.
	c.ok("collections", "new", "work", "--kind", "calendar", "--components", "event")
	errOut = c.fails(exitInvalid, "cal", "add", "Review", "--start", "2026-12-09 10:00")
	if !strings.Contains(errOut, "--calendar") {
		t.Errorf("stderr: %s", errOut)
	}
	c.ok("cal", "add", "Review", "--start", "2026-12-09 10:00", "--calendar", "work")
	// Tasks still go to the only calendar that takes them.
	c.ok("task", "add", "Prepare")
}

func TestTaskCommands(t *testing.T) {
	c := davCLI(t)
	project := id(c.ok("project", "new", "Kitchen", "--no-edit"))
	pcat := "project:" + project // a category of tasks made before decision 0077
	old := id(c.ok("task", "add", "Old thing", "--due", "2020-01-01"))
	bank := id(c.ok("task", "add", "Call bank", "--due", "2099-12-24 17:00", "--priority", "1"))
	tiles := id(c.ok("task", "add", "Buy tiles", "--category", "errands", "--category", pcat))

	got := c.ok("task", "list", "--format", "plain")
	if lines := strings.Split(strings.TrimSpace(got), "\n"); len(lines) != 3 || !strings.HasPrefix(lines[0], old) ||
		!strings.HasPrefix(lines[1], bank+"\t2099-12-24 17:00\t1\t") || !strings.HasPrefix(lines[2], tiles) {
		t.Errorf("list:\n%s", got)
	}
	if got := c.ok("task", "list", "--overdue", "--format", "plain"); strings.Count(got, "\n") != 1 || !strings.HasPrefix(got, old) {
		t.Errorf("overdue:\n%s", got)
	}
	var ts []taskJSON
	json.Unmarshal([]byte(c.ok("task", "list", "--category", pcat, "--json")), &ts)
	if len(ts) != 1 || ts[0].ID != tiles || ts[0].Due != nil {
		t.Errorf("json: %+v", ts)
	}
	// project:<id> is an ordinary category: no project field, no link.
	if show := c.ok("task", "show", tiles); strings.Contains(show, "\nproject:") || !strings.Contains(show, "categories: [errands, '"+pcat+"']") {
		t.Errorf("show:\n%s", show)
	}
	if links := c.ok("links", project, "--format", "plain"); strings.Contains(links, tiles) {
		t.Errorf("links:\n%s", links)
	}

	c.ok("task", "done", "bank")
	if got := c.ok("task", "list", "--format", "plain"); strings.Contains(got, bank) {
		t.Errorf("done task still listed:\n%s", got)
	}
	if got := c.ok("task", "list", "--all", "--format", "plain"); !strings.Contains(got, bank) || !strings.Contains(got, "completed") {
		t.Errorf("--all:\n%s", got)
	}
	c.fails(exitInvalid, "task", "add", "X", "--priority", "12")
	c.fails(exitUsage, "task", "list", "--today", "--all")
	c.fails(exitUsage, "task", "add", "X", "--project", "kitchen")
	c.fails(exitUsage, "project", "tasks", project)
}

func TestJournalAndContactCommands(t *testing.T) {
	c := davCLI(t)
	_, errOut, code := c.runIn("Felt good.\nLong day.\n", "journal", "new", "First day", "--date", "2026-12-01")
	if code != exitOK {
		t.Fatalf("journal new: %d %s", code, errOut)
	}
	// today: there is no entry yet, so a new one opens in the editor.
	editor(t, "summary: null", "summary: Today")
	if _, errOut := c.ok("journal", "today"), ""; errOut != "" {
		t.Error(errOut)
	}
	got := c.ok("journal", "list", "--format", "plain")
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "\tToday\t") || !strings.Contains(lines[1], "\tTue 2026-12-01\tFirst day\t4") {
		t.Errorf("journal list:\n%s", got)
	}
	// today again: the same entry is edited, not a new one.
	editor(t, "summary: Today", "summary: Today, edited")
	c.ok("journal", "today")
	if got := c.ok("journal", "list", "--format", "plain"); strings.Count(got, "\n") != 2 || !strings.Contains(got, "Today, edited") {
		t.Errorf("after today:\n%s", got)
	}

	ann := id(c.ok("contact", "new", "Ann Lee", "--email", "ann@example.org", "--phone", "+32 470 12 34 56", "--no-edit"))
	c.ok("contact", "new", "Bob", "--no-edit")
	for _, q := range []string{"ann", "EXAMPLE.ORG", "0470 12 34 56"} {
		if got := c.ok("contact", "find", q, "--format", "plain"); !strings.HasPrefix(got, ann+"\tAnn Lee\t") || strings.Count(got, "\n") != 1 {
			t.Errorf("find %q:\n%s", q, got)
		}
	}
	var cs []contactJSON
	json.Unmarshal([]byte(c.ok("contact", "list", "--json")), &cs)
	if len(cs) != 2 || cs[0].Name != "Ann Lee" || cs[0].Addressbook != "contacts" || len(cs[1].Emails) != 0 {
		t.Errorf("json: %+v", cs)
	}
	editor(t, "org: null", "org: Example Corp")
	c.ok("contact", "edit", ann)
	if raw := c.ok("contact", "show", ann, "--raw"); !strings.Contains(raw, "ORG:Example Corp") || !strings.Contains(raw, "EMAIL:ann@example.org") {
		t.Errorf("raw:\n%s", raw)
	}
	c.fails(exitUsage, "contact", "new", "--no-edit")

	// Search finds both kinds, and items.
	c.ok("note", "new", "Ann's birthday ideas", "--no-edit")
	var res []map[string]any
	json.Unmarshal([]byte(c.ok("search", "ann", "--json")), &res)
	kinds := map[string]bool{}
	for _, r := range res {
		kinds[r["kind"].(string)] = true
	}
	if !kinds["contact"] || !kinds["note"] {
		t.Errorf("search: %v", res)
	}
	if got := c.ok("search", "long", "day", "--type", "journal", "--format", "plain"); !strings.Contains(got, "\tjournal\tFirst day\t") {
		t.Errorf("search journal:\n%s", got)
	}
}

func TestCollectionsKinds(t *testing.T) {
	c := davCLI(t)
	c.ok("collections", "new", "work", "--kind", "calendar", "--components", "event,task")
	c.ok("collections", "new", "work", "--name", "Work notes") // a notebook can share the slug
	c.ok("collections", "new", "friends", "--kind", "addressbook")
	c.fails(exitUsage, "collections", "new", "x", "--components", "event")
	c.fails(exitUsage, "collections", "new", "x", "--kind", "calendar", "--components", "meeting")
	c.fails(exitUsage, "collections", "rename", "work", "job") // two collections are called work
	c.ok("collections", "rename", "work", "job", "--kind", "calendar")
	ev := id(c.ok("cal", "add", "Review", "--start", "2026-12-09 10:00", "--calendar", "job"))
	got := c.ok("collections", "list", "--format", "plain")
	for _, w := range []string{"addressbook\tfriends\tfriends\t0\t", "calendar\tjob\tjob\t1\tevent, task", "notebook\twork\tWork notes\t0\t"} {
		if !strings.Contains(got, w) {
			t.Errorf("list lacks %q:\n%s", w, got)
		}
	}
	errOut := c.fails(exitError, "collections", "rm", "job")
	if !strings.Contains(errOut, "calendar:") {
		t.Errorf("rm: %s", errOut)
	}
	c.ok("cal", "rm", ev, "--yes")
	c.ok("collections", "rm", "job")
	c.ok("collections", "rm", "friends")
	c.fails(exitNotFound, "collections", "rm", "friends")
}

func TestDavRecover(t *testing.T) {
	c := davCLI(t)
	ev := id(c.ok("cal", "add", "Talk", "--start", "2026-12-08 10:00"))
	t.Setenv("LIFE_FAKE_EDITOR", "1")
	t.Setenv("LIFE_FAKE_FROM", "summary: Talk")
	t.Setenv("LIFE_FAKE_TO", "summary: Keynote")
	// A failing editor leaves the buffer behind (see TestRecoverKilledEdit
	// for a real crash); here the editor exits non-zero after writing.
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell function as the editor")
	}
	c.vars["EDITOR"] = "e() { " + c.vars["EDITOR"] + ` "$1"; false; }; e`
	c.fails(exitError, "cal", "edit", ev)
	got := c.ok("recover", "list", "--format", "plain")
	if !strings.HasPrefix(got, ev+"\tevent\tKeynote\tchanged") {
		t.Fatalf("recover list:\n%s", got)
	}
	if out := c.ok("recover", "apply", ev); id(out) != ev {
		t.Errorf("apply: %q", out)
	}
	if raw := c.ok("cal", "show", ev, "--raw"); !strings.Contains(raw, "SUMMARY:Keynote") {
		t.Errorf("raw:\n%s", raw)
	}
}

// Defaults kept in the database (decision 0033): life collections default.
func TestCollectionsDefault(t *testing.T) {
	c := davCLI(t)
	c.ok("collections", "new", "work", "--kind", "calendar", "--name", "Work")
	c.ok("collections", "new", "home", "--kind", "calendar", "--name", "Home")
	errOut := c.fails(exitInvalid, "task", "add", "Call bank")
	for _, w := range []string{"2 calendars take tasks and none is the default; choose one with --list:", "home ", "Home",
		"life collections default <slug> --for task"} {
		if !strings.Contains(errOut, w) {
			t.Errorf("stderr lacks %q:\n%s", w, errOut)
		}
	}
	c.fails(exitUsage, "collections", "default", "work") // a calendar needs --for
	c.ok("collections", "default", "work", "--for", "task,journal")
	task := id(c.ok("task", "add", "Call bank"))
	if !strings.Contains(c.ok("task", "show", task), "calendar: work") {
		t.Error("task not in the default list")
	}
	got := c.ok("collections", "default", "--format", "plain")
	for _, w := range []string{"tasks\twork\tWork\tthis device", "journal entries\twork\tWork\tthis device",
		"items\tinbox\t\tbuilt in", "events\t\t\tnone: asks when there are several"} {
		if !strings.Contains(got, w) {
			t.Errorf("defaults lack %q:\n%s", w, got)
		}
	}
	if got := c.ok("collections", "list", "--format", "plain"); !strings.Contains(got, "calendar\twork\tWork\t1\tevent, task, journal entry\ttask, journal entry") {
		t.Errorf("list:\n%s", got)
	}
	// A rename keeps it (it names the ID).
	c.ok("collections", "rename", "work", "job", "--kind", "calendar")
	if !strings.Contains(c.ok("collections", "default", "--format", "plain"), "tasks\tjob\t") {
		t.Error("default lost on rename")
	}
	// A notebook and an address book need no --for.
	c.ok("collections", "new", "notes")
	c.ok("collections", "default", "notes")
	note := id(c.ok("note", "new", "Plan", "--no-edit"))
	if !strings.Contains(c.ok("note", "show", note), "collection: notes") {
		t.Error("note not in the default notebook")
	}
	c.ok("collections", "default", "--clear", "--for", "task")
	c.fails(exitInvalid, "task", "add", "Again")
	c.fails(exitUsage, "collections", "default", "--clear")
	c.fails(exitUsage, "collections", "default", "--for", "task")
	c.fails(exitUsage, "collections", "default", "job", "--for", "calendar")
	c.fails(exitNotFound, "collections", "default", "nope", "--for", "task")
}

// config.toml's [defaults] wins over the database.
func TestCollectionsDefaultConfigWins(t *testing.T) {
	c := davCLI(t)
	cfg := filepath.Join(c.vars["XDG_CONFIG_HOME"], "life", "config.toml")
	os.WriteFile(cfg, []byte("timezone = \"Europe/Brussels\"\n[defaults]\ntask_list = \"home\"\n"), 0o600)
	c.ok("collections", "new", "work", "--kind", "calendar")
	c.ok("collections", "new", "home", "--kind", "calendar")
	_, errOut, code := c.runIn("", "collections", "default", "work", "--for", "task")
	if !strings.Contains(errOut, `defaults.task_list = "home"`) || code != exitOK {
		t.Errorf("note: %d %s", code, errOut)
	}
	task := id(c.ok("task", "add", "Call bank"))
	if !strings.Contains(c.ok("task", "show", task), "calendar: home") {
		t.Error("config.toml's default did not win")
	}
	if !strings.Contains(c.ok("collections", "default", "--format", "plain"), "tasks\thome\thome\tconfig.toml") {
		t.Error("source not shown")
	}
}

// TestMvCommands: life cal|task|journal|contact mv (decision 0078).
func TestMvCommands(t *testing.T) {
	c := davCLI(t)
	dentist := id(c.ok("cal", "add", "Dentist", "--start", "2026-12-08 14:00"))
	standup := id(c.ok("cal", "add", "Standup", "--start", "2026-12-09 09:30"))
	bank := id(c.ok("task", "add", "Call bank"))
	ann := id(c.ok("contact", "new", "Ann Lee", "--no-edit"))
	c.ok("collections", "new", "work", "--kind", "calendar", "--components", "event,task")
	c.ok("collections", "new", "shop", "--kind", "calendar", "--components", "task")
	c.ok("collections", "new", "friends", "--kind", "addressbook")
	raw := c.ok("cal", "show", dentist, "--raw")

	// Two events at once; the IDs on stdout, a line each on stderr.
	out, errOut, code := c.runIn("", "cal", "mv", "dentist", standup, "--to", "work")
	if code != exitOK || out != dentist+"\n"+standup+"\n" || strings.Count(errOut, "moved event") != 2 {
		t.Fatalf("cal mv: %d %q %q", code, out, errOut)
	}
	if got := c.ok("cal", "show", dentist, "--raw"); got != raw {
		t.Errorf("raw changed:\n%s", got)
	}
	if got := c.ok("cal", "show", dentist); !strings.Contains(got, "calendar: work") {
		t.Errorf("show:\n%s", got)
	}
	// Already there: said, and still exit 0.
	if _, errOut, code := c.runIn("", "cal", "mv", dentist, "--to", "work"); code != exitOK || !strings.Contains(errOut, "already in work") {
		t.Errorf("again: %d %q", code, errOut)
	}
	var js []davJSON
	json.Unmarshal([]byte(c.ok("task", "mv", bank, "--to", "shop", "--json")), &js)
	if len(js) != 1 || js[0].Collection != "shop" {
		t.Errorf("task mv --json: %+v", js)
	}
	c.ok("contact", "mv", ann, "--to", "friends")
	if got := c.ok("contact", "show", ann); !strings.Contains(got, "addressbook: friends") {
		t.Errorf("contact show:\n%s", got)
	}

	c.fails(exitUsage, "cal", "mv", dentist)                          // no --to
	c.fails(exitUsage, "cal", "mv", "--to", "work")                   // no ref
	c.fails(exitNotFound, "cal", "mv", dentist, "--to", "nope")       // no such calendar
	c.fails(exitNotFound, "cal", "mv", "nothing", "--to", "personal") // no such event
	c.fails(exitInvalid, "cal", "mv", dentist, "--to", "shop")        // a task list only
	c.fails(exitNotFound, "contact", "mv", ann, "--to", "work")       // a calendar
	// One bad ref: nothing moves.
	c.fails(exitNotFound, "cal", "mv", dentist, "nothing", "--to", "personal")
	if got := c.ok("cal", "show", dentist); !strings.Contains(got, "calendar: work") {
		t.Errorf("moved despite a bad ref:\n%s", got)
	}
}
