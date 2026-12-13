package mcp

import (
	"strings"
	"testing"
)

// The memos, ideas and projects toolsets are built on the generic item
// tools tested with notes; these tests cover what each adds.

func TestMemos(t *testing.T) {
	c := openClient(t)
	cs := connect(t, c, Options{Toolsets: []string{"memos"}})

	var made itemSummary
	decode(t, cs, "memo_create", map[string]any{"body": "Call the plumber\n\nabout the leak", "fields": map[string]string{"due": "2026-12-12"}}, &made)
	if made.Title != "Call the plumber" || made.Fields["due"] != "2026-12-12" {
		t.Fatalf("created %+v", made)
	}
	var out listOutput
	decode(t, cs, "memos_list", map[string]any{"title": "plumber"}, &out)
	if ids(out.Items) != "Call the plumber" {
		t.Errorf("list %q", ids(out.Items))
	}
	var got itemFull
	decode(t, cs, "memo_get", map[string]any{"ref": made.ID}, &got)
	decode(t, cs, "memo_update", map[string]any{"ref": made.ID, "updated": got.Updated, "append": "Done by Friday."}, &made)
	decode(t, cs, "memo_get", map[string]any{"ref": made.ID}, &got)
	if !strings.HasSuffix(got.Body, "about the leak\n\nDone by Friday.\n") {
		t.Errorf("body %q", got.Body)
	}
	if err := fails(t, cs, "memo_create", map[string]any{"fields": map[string]string{"source": "x"}}); !strings.Contains(err, `"source": a memo has the fields due`) {
		t.Errorf("error %q", err)
	}
}

func TestNoteNeedsATitle(t *testing.T) {
	cs := connect(t, openClient(t), Options{Toolsets: []string{"notes"}})
	if err := fails(t, cs, "note_create", map[string]any{"body": "no title"}); !strings.Contains(err, "title") {
		t.Errorf("error %q", err)
	}
}

func TestIdeas(t *testing.T) {
	c := openClient(t)
	cs := connect(t, c, Options{Toolsets: []string{"ideas", "projects"}})
	var seed, ready itemSummary
	decode(t, cs, "idea_create", map[string]any{"title": "Garden sensor", "tags": []string{"garden"}}, &seed)
	decode(t, cs, "idea_create", map[string]any{"title": "Home wiki", "fields": map[string]string{"status": "ready"}}, &ready)
	if seed.Fields["status"] != "seed" {
		t.Errorf("new idea status %v", seed.Fields["status"])
	}

	tests := []struct {
		name, status, want, err string
	}{
		{"all", "", "Home wiki, Garden sensor", ""},
		{"seeds", "seed", "Garden sensor", ""},
		{"ready", "ready", "Home wiki", ""},
		{"bad status", "ripe", "", "want seed, growing, ready, done or dropped"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := map[string]any{"status": tt.status}
			if tt.err != "" {
				if got := fails(t, cs, "ideas_list", args); !strings.Contains(got, tt.err) {
					t.Errorf("error %q, want %q", got, tt.err)
				}
				return
			}
			var out listOutput
			decode(t, cs, "ideas_list", args, &out)
			if got := ids(out.Items); got != tt.want {
				t.Errorf("items %q, want %q", got, tt.want)
			}
		})
	}

	var p promoteOutput
	decode(t, cs, "idea_promote", map[string]any{"ref": ready.ID}, &p)
	if p.Project.Title != "Home wiki" || p.Idea.Fields["promoted_to"] != p.Project.ID || p.Project.Fields["status"] != "planned" {
		t.Errorf("promoted %+v", p)
	}
	var proj itemFull
	decode(t, cs, "project_get", map[string]any{"ref": p.Project.ID}, &proj)
	if len(proj.Links) != 1 || proj.Links[0] != ready.ID {
		t.Errorf("project links %v", proj.Links)
	}
	if err := fails(t, cs, "idea_promote", map[string]any{"ref": ready.ID}); !strings.Contains(err, "already promoted to "+p.Project.ID) {
		t.Errorf("second promote: %q", err)
	}
	if err := fails(t, cs, "idea_promote", map[string]any{"ref": p.Project.ID}); !strings.Contains(err, "not a idea") {
		t.Errorf("promote a project: %q", err)
	}
}

func TestProjects(t *testing.T) {
	c := openClient(t)
	cs := connect(t, c, Options{Toolsets: []string{"projects"}})
	var p itemSummary
	decode(t, cs, "project_create", map[string]any{"title": "Kitchen", "fields": map[string]string{"status": "active", "due": "2027-03-01", "area": "home"}}, &p)
	decode(t, cs, "project_create", map[string]any{"title": "Thesis"}, &itemSummary{})

	var out listOutput
	decode(t, cs, "projects_list", map[string]any{"status": "active"}, &out)
	if ids(out.Items) != "Kitchen" || out.Items[0].Fields["area"] != "home" {
		t.Errorf("active %+v", out.Items)
	}
	if err := fails(t, cs, "projects_list", map[string]any{"status": "open"}); !strings.Contains(err, "want planned, active, paused, done or cancelled") {
		t.Errorf("error %q", err)
	}
	if err := fails(t, cs, "project_create", map[string]any{"title": "X", "fields": map[string]string{"status": "open"}}); err == "" {
		t.Error("bad status accepted")
	}
	var got itemFull
	decode(t, cs, "project_get", map[string]any{"ref": p.ID}, &got)
	decode(t, cs, "project_update", map[string]any{"ref": p.ID, "updated": got.Updated, "fields": map[string]string{"status": "done"}}, &p)
	if p.Fields["status"] != "done" {
		t.Errorf("status %v", p.Fields["status"])
	}
	// Source code URLs and websites (decision 0065): lists, separated by spaces.
	decode(t, cs, "project_get", map[string]any{"ref": p.ID}, &got)
	decode(t, cs, "project_update", map[string]any{"ref": p.ID, "updated": got.Updated,
		"fields": map[string]string{"sources": "https://git.example.org/k https://github.com/x/k", "websites": "https://k.example.org"}}, &p)
	if s, ok := p.Fields["sources"].([]any); !ok || len(s) != 2 || s[1] != "https://github.com/x/k" {
		t.Errorf("sources %v", p.Fields["sources"])
	}
	decode(t, cs, "project_get", map[string]any{"ref": p.ID}, &got)
	if err := fails(t, cs, "project_update", map[string]any{"ref": p.ID, "updated": got.Updated,
		"fields": map[string]string{"websites": "k.example.org"}}); !strings.Contains(err, "want an http:// or https:// URL") {
		t.Errorf("bad website: %q", err)
	}
}
