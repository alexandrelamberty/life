package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRemindersCommand(t *testing.T) {
	c := davCLI(t)
	c.ok("task", "add", "Pay rent", "--due", "2026-12-16 17:00")
	c.ok("task", "add", "Old thing", "--due", "2026-12-10")
	memo := id(c.ok("memo", "Call the plumber"))
	c.ok("memo", "set", memo, "due=2026-12-16")

	got := c.ok("reminders", "--from", "2026-12-16", "--format", "plain")
	want := []string{
		"Wed 2026-12-16\t09:00\tmemo\tCall the plumber\t2026-12-16\t",
		"Wed 2026-12-16\t09:00\toverdue\t1 thing past due\t\t",
		"Wed 2026-12-16\t17:00\ttask\tPay rent\t2026-12-16 17:00\t",
	}
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) != len(want) {
		t.Fatalf("reminders:\n%s", got)
	}
	for i, w := range want {
		if !strings.HasPrefix(lines[i], w) {
			t.Errorf("line %d: %q, want prefix %q", i, lines[i], w)
		}
	}
	var rs []reminderJSON
	if err := json.Unmarshal([]byte(c.ok("reminders", "--from", "2026-12-16 12:00", "--json")), &rs); err != nil {
		t.Fatal(err)
	}
	// From noon for a day: the rent at 17:00, and the next morning three things past due.
	if len(rs) != 2 || rs[0].Kind != "task" || rs[0].At != "2026-12-16T17:00:00+01:00" || rs[0].When != "2026-12-16T17:00:00+01:00" ||
		rs[1].Kind != "overdue" || rs[1].Count != 3 || rs[1].At != "2026-12-17T09:00:00+01:00" {
		t.Errorf("json: %+v", rs)
	}
	if _, errOut, code := c.runIn("", "reminders", "--days", "0"); code == exitOK || !strings.Contains(errOut, "--days") {
		t.Errorf("--days 0: %d %s", code, errOut)
	}
}
