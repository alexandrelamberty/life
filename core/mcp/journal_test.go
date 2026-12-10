package mcp

import (
	"strings"
	"testing"
)

func TestJournal(t *testing.T) {
	c := openDavClient(t) // Tuesday 2026-12-01 in Brussels
	cs := connect(t, c, Options{Toolsets: []string{"journal"}})

	var w journalWriteOutput
	decode(t, cs, "journal_write", map[string]any{"text": "Cold morning.", "summary": "Tuesday"}, &w)
	if !w.Created || w.Fields["date"] != "2026-12-01" || w.Fields["summary"] != "Tuesday" {
		t.Errorf("first write %+v", w)
	}
	decode(t, cs, "journal_write", map[string]any{"text": "Snow in the evening.\n", "summary": "Other title"}, &w)
	if w.Created || w.Fields["summary"] != "Tuesday" {
		t.Errorf("second write %+v", w)
	}
	decode(t, cs, "journal_write", map[string]any{"date": "yesterday", "text": "Packed."}, &w)
	decode(t, cs, "journal_write", map[string]any{"date": "2026-11-20", "text": "Long ago."}, &w)

	var got davFull
	decode(t, cs, "journal_get", map[string]any{"date": "today"}, &got)
	if got.Body != "Cold morning.\n\nSnow in the evening." {
		t.Errorf("body %q", got.Body)
	}
	o, _ := c.Dav.Resolve(ctx, journalKind.Kind, got.ID)
	if !strings.Contains(o.Raw, "DESCRIPTION:Cold morning.\\n\\nSnow in the evening.\r\n") {
		t.Errorf("raw:\n%s", o.Raw)
	}

	tests := []struct {
		name string
		args map[string]any
		want string
		more bool
	}{
		{"all, newest first", map[string]any{}, "2026-12-01, 2026-11-30, 2026-11-20", false},
		{"from", map[string]any{"from": "-3d"}, "2026-12-01, 2026-11-30", false},
		{"to", map[string]any{"to": "2026-11-30"}, "2026-11-30, 2026-11-20", false},
		{"limit", map[string]any{"limit": 1}, "2026-12-01", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out journalListOutput
			decode(t, cs, "journal_list", tt.args, &out)
			var dates []string
			for _, e := range out.Entries {
				dates = append(dates, e.Date)
			}
			if got := strings.Join(dates, ", "); got != tt.want || out.More != tt.more {
				t.Errorf("dates %q more %v, want %q more %v", got, out.More, tt.want, tt.more)
			}
		})
	}

	var up davSummary
	decode(t, cs, "journal_update", map[string]any{"ref": got.ID, "updated": got.Updated,
		"edits": []map[string]string{{"old": "Snow", "new": "Rain"}}}, &up)
	decode(t, cs, "journal_get", map[string]any{"ref": got.ID}, &got)
	if got.Body != "Cold morning.\n\nRain in the evening." {
		t.Errorf("edited body %q", got.Body)
	}

	for _, tt := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"journal_get", map[string]any{"date": "2026-10-01"}, "no journal entry on 2026-10-01"},
		{"journal_get", map[string]any{}, "give ref or date"},
		{"journal_get", map[string]any{"ref": got.ID, "date": "today"}, "give ref or date"},
		{"journal_write", map[string]any{"text": "  "}, "text: empty"},
		{"journal_update", map[string]any{"ref": got.ID, "updated": got.Updated, "fields": map[string]any{"date": nil}}, "a journal entry needs a date"},
	} {
		if err := fails(t, cs, tt.tool, tt.args); !strings.Contains(err, tt.want) {
			t.Errorf("%s %v: %q, want %q", tt.tool, tt.args, err, tt.want)
		}
	}
}
