package mcp

import (
	"runtime"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"life/core/client"
	"life/core/config"
	"life/core/davdoc"
)

// openDavClient opens a client whose zone is Europe/Brussels and whose clock
// starts on Tuesday 2026-12-01 09:00 UTC (10:00 in Brussels).
func openDavClient(t *testing.T) *client.Client {
	t.Helper()
	cfg, err := config.Load(config.Options{Getenv: func(string) string { return "" }, GOOS: runtime.GOOS, Root: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	c, err := client.Open(ctx, cfg, client.Options{Program: "test", Zone: "Europe/Brussels",
		Now: (&clock{t: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}).now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func summaries(ts []taskEntry) string {
	var out []string
	for _, t := range ts {
		out = append(out, t.Summary)
	}
	return strings.Join(out, ", ")
}

func newTask(t *testing.T, cs *sdk.ClientSession, fields map[string]any) davSummary {
	t.Helper()
	var s davSummary
	decode(t, cs, "task_create", map[string]any{"fields": fields}, &s)
	return s
}

func TestTasksCreateAndList(t *testing.T) {
	c := openDavClient(t)
	cs := connect(t, c, Options{Toolsets: []string{"tasks", "projects"}})
	var kitchen itemSummary
	decode(t, cs, "project_create", map[string]any{"title": "Kitchen"}, &kitchen)

	bank := newTask(t, cs, map[string]any{"summary": "Call bank", "due": "2026-12-03", "priority": 1})
	newTask(t, cs, map[string]any{"summary": "Pay rent", "due": "2026-11-30"})
	tiles := newTask(t, cs, map[string]any{"summary": "Order tiles", "due": "today 17:00", "project": "Kitchen", "categories": []string{"home"}})
	newTask(t, cs, map[string]any{"summary": "Someday"})
	if tiles.Fields["project"] != kitchen.ID || tiles.Fields["due"] != "2026-12-01 17:00 Europe/Brussels" {
		t.Errorf("tiles fields %v", tiles.Fields)
	}
	if bank.Collection != "personal" || bank.Fields["status"] != nil && bank.Fields["status"] != "needs-action" {
		t.Errorf("bank %+v", bank)
	}

	tests := []struct {
		name string
		args map[string]any
		want string
		err  string
	}{
		{"open by deadline", map[string]any{}, "Pay rent, Order tiles, Call bank, Someday", ""},
		{"today", map[string]any{"show": "today"}, "Pay rent, Order tiles", ""},
		{"overdue", map[string]any{"show": "overdue"}, "Pay rent", ""},
		{"project by title", map[string]any{"project": "kitchen"}, "Order tiles", ""},
		{"category", map[string]any{"category": "home"}, "Order tiles", ""},
		{"list", map[string]any{"lists": []string{"other"}}, "", ""},
		{"limit", map[string]any{"limit": 1}, "Pay rent", ""},
		{"bad show", map[string]any{"show": "soon"}, "", "want open, today, overdue or all"},
		{"unknown project", map[string]any{"project": "Garden"}, "", "project:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err != "" {
				if got := fails(t, cs, "tasks_list", tt.args); !strings.Contains(got, tt.err) {
					t.Errorf("error %q, want %q", got, tt.err)
				}
				return
			}
			var out tasksOutput
			decode(t, cs, "tasks_list", tt.args, &out)
			if got := summaries(out.Tasks); got != tt.want {
				t.Errorf("tasks %q, want %q", got, tt.want)
			}
		})
	}

	var out tasksOutput
	decode(t, cs, "tasks_list", map[string]any{}, &out)
	if out.Now != "2026-12-01 10:00 Tuesday" {
		t.Errorf("now %q", out.Now)
	}
	if rent := out.Tasks[0]; !rent.Overdue || rent.Due != "2026-11-30" {
		t.Errorf("rent %+v", rent)
	}
	if tl := out.Tasks[1]; tl.Due != "2026-12-01 17:00" || tl.Overdue || tl.Project != kitchen.ID {
		t.Errorf("tiles %+v", tl)
	}
	if out.Tasks[2].Priority != 1 {
		t.Errorf("bank %+v", out.Tasks[2])
	}
}

func TestTaskCreateErrors(t *testing.T) {
	cs := connect(t, openDavClient(t), Options{Toolsets: []string{"tasks"}})
	newTask(t, cs, map[string]any{"summary": "Water plants"})
	newTask(t, cs, map[string]any{"summary": "Water lawn"})
	tests := []struct {
		name   string
		fields map[string]any
		want   string
	}{
		{"unknown field", map[string]any{"summary": "x", "location": "home"}, `"location": a task has the fields summary, due`},
		{"bad priority", map[string]any{"summary": "x", "priority": 12}, "want 1 (highest) to 9 (lowest)"},
		{"bad status", map[string]any{"summary": "x", "status": "waiting"}, "want one of needs-action"},
		{"bad date", map[string]any{"summary": "x", "due": "someday"}, `"someday"`},
		{"due before start", map[string]any{"summary": "x", "start": "2026-12-05", "due": "2026-12-04"}, "before the start"},
		{"unknown parent", map[string]any{"summary": "x", "parent": "Nothing"}, `no task matches "Nothing"`},
		{"ambiguous parent", map[string]any{"summary": "x", "parent": "Water"}, "matches 2 entries; use the full ID"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fails(t, cs, "task_create", map[string]any{"fields": tt.fields}); !strings.Contains(got, tt.want) {
				t.Errorf("error %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTaskUpdate(t *testing.T) {
	c := openDavClient(t)
	cs := connect(t, c, Options{Toolsets: []string{"tasks"}})
	parent := newTask(t, cs, map[string]any{"summary": "Move house"})
	made := newTask(t, cs, map[string]any{"summary": "Book van", "due": "2026-12-10", "priority": 3})

	// A property the tools do not know keeps its bytes.
	o, err := c.Dav.Resolve(ctx, davdoc.Task, made.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.Replace(o.Raw, "END:VTODO", "X-OTHER-APP;X-P=1:kept as is\r\nEND:VTODO", 1)
	if err := c.Dav.SaveRaw(ctx, o, raw, ""); err != nil {
		t.Fatal(err)
	}

	var got davFull
	decode(t, cs, "task_get", map[string]any{"ref": made.ID}, &got)
	if got.Fields["summary"] != "Book van" || got.Fields["due"] != "2026-12-10" || got.Fields["priority"] != float64(3) {
		t.Fatalf("get %+v", got.Fields)
	}

	// The same values change nothing, not even updated.
	var same davSummary
	decode(t, cs, "task_update", map[string]any{"ref": made.ID, "updated": got.Updated, "fields": got.Fields}, &same)
	if same.Updated != got.Updated {
		t.Errorf("an update with the fields read changed the task: %s → %s", got.Updated, same.Updated)
	}

	var changed davSummary
	decode(t, cs, "task_update", map[string]any{"ref": made.ID, "updated": got.Updated,
		"fields": map[string]any{"priority": nil, "status": "in-process", "parent": "Move house"},
		"append": "Ask for the big one."}, &changed)
	if changed.Fields["priority"] != nil || changed.Fields["status"] != "in-process" || changed.Fields["parent"] == nil {
		t.Errorf("changed %+v", changed.Fields)
	}
	o, _ = c.Dav.Resolve(ctx, davdoc.Task, made.ID)
	if !strings.Contains(o.Raw, "X-OTHER-APP;X-P=1:kept as is\r\n") || strings.Contains(o.Raw, "PRIORITY") ||
		!strings.Contains(o.Raw, "RELATED-TO:") || !strings.Contains(o.Raw, "DESCRIPTION:Ask for the big one.\r\n") {
		t.Errorf("raw:\n%s", o.Raw)
	}
	var pg davFull
	decode(t, cs, "task_get", map[string]any{"ref": parent.ID}, &pg)
	if changed.Fields["parent"] != pg.UID {
		t.Errorf("parent %v, want UID %s", changed.Fields["parent"], pg.UID)
	}

	tests := []struct {
		name string
		args map[string]any
		want string
	}{
		{"stale", map[string]any{"ref": made.ID, "updated": got.Updated, "fields": map[string]any{"summary": "x"}}, "changed since you read it"},
		{"nothing", map[string]any{"ref": made.ID, "updated": changed.Updated}, "nothing to change"},
		{"body and edits", map[string]any{"ref": made.ID, "updated": changed.Updated, "body": "a", "append": "b"}, "not both"},
		{"edit not found", map[string]any{"ref": made.ID, "updated": changed.Updated, "edits": []map[string]string{{"old": "small", "new": "x"}}}, "occurs 0 times"},
		{"unknown calendar", map[string]any{"ref": made.ID, "updated": changed.Updated, "collection": "work"}, `no calendar "work"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fails(t, cs, "task_update", tt.args); !strings.Contains(got, tt.want) {
				t.Errorf("error %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTaskDone(t *testing.T) {
	c := openDavClient(t)
	cs := connect(t, c, Options{Toolsets: []string{"tasks"}})
	seq, _ := c.OutboxSeq(ctx)
	made := newTask(t, cs, map[string]any{"summary": "Renew passport"})
	if now, _ := c.OutboxSeq(ctx); now <= seq { // the task, and the calendar "personal" made for it
		t.Errorf("task_create left no outbox row: seq %d → %d", seq, now)
	}
	var out taskDoneOutput
	decode(t, cs, "task_done", map[string]any{"ref": "Renew passport"}, &out)
	if !out.Changed || out.Fields["status"] != "completed" || out.Recurring {
		t.Errorf("done %+v", out)
	}
	seq, _ = c.OutboxSeq(ctx)
	decode(t, cs, "task_done", map[string]any{"ref": made.ID}, &out)
	if out.Changed {
		t.Error("second done changed the task")
	}
	if now, _ := c.OutboxSeq(ctx); now != seq {
		t.Errorf("a second task_done wrote to the outbox: %d → %d", seq, now)
	}
	var list tasksOutput
	decode(t, cs, "tasks_list", map[string]any{}, &list)
	if len(list.Tasks) != 0 {
		t.Errorf("open tasks %q", summaries(list.Tasks))
	}
	decode(t, cs, "tasks_list", map[string]any{"show": "all"}, &list)
	if len(list.Tasks) != 1 || list.Tasks[0].Completed == "" {
		t.Errorf("all %+v", list.Tasks)
	}

	weekly := newTask(t, cs, map[string]any{"summary": "Water plants"})
	o, _ := c.Dav.Resolve(ctx, davdoc.Task, weekly.ID)
	c.Dav.SaveRaw(ctx, o, strings.Replace(o.Raw, "END:VTODO", "DTSTART;VALUE=DATE:20261201\r\nRRULE:FREQ=WEEKLY\r\nEND:VTODO", 1), "")
	decode(t, cs, "task_done", map[string]any{"ref": weekly.ID}, &out)
	if !out.Recurring {
		t.Error("a weekly task is not reported as recurring")
	}
}

func TestCalendarsList(t *testing.T) {
	c := openDavClient(t)
	cs := connect(t, c, Options{Toolsets: []string{"tasks"}})
	newTask(t, cs, map[string]any{"summary": "x"}) // creates "personal"
	var out calendarsOutput
	decode(t, cs, "calendars_list", map[string]any{}, &out)
	if len(out.Calendars) != 1 || out.Calendars[0].Slug != "personal" || strings.Join(out.Calendars[0].Takes, ",") != "event,task,journal" {
		t.Errorf("calendars %+v", out.Calendars)
	}
}

// An assistant calls tools in parallel: the first writes of a fresh
// database must not race to create the default calendar.
func TestParallelFirstWrites(t *testing.T) {
	cs := connect(t, openDavClient(t), Options{Toolsets: []string{"tasks", "journal", "calendar"}})
	calls := []sdk.CallToolParams{
		{Name: "task_create", Arguments: map[string]any{"fields": map[string]any{"summary": "a"}}},
		{Name: "journal_write", Arguments: map[string]any{"text": "b"}},
		{Name: "event_create", Arguments: map[string]any{"fields": map[string]any{"summary": "c", "start": "2026-12-02"}}},
		{Name: "task_create", Arguments: map[string]any{"fields": map[string]any{"summary": "d"}}},
	}
	errs := make(chan string, len(calls))
	for _, p := range calls {
		go func() {
			res, err := cs.CallTool(ctx, &p)
			switch {
			case err != nil:
				errs <- p.Name + ": " + err.Error()
			case res.IsError:
				errs <- p.Name + ": " + text(res)
			default:
				errs <- ""
			}
		}()
	}
	for range calls {
		if e := <-errs; e != "" {
			t.Error(e)
		}
	}
}
