package mcp

import (
	"strings"
	"testing"

	"life/core/model"
)

// The pages toolset (decision 0129): create with a place, publish, list by
// status, a bad path refused.
func TestPagesToolset(t *testing.T) {
	c := openClient(t)
	cs := connect(t, c, Options{Toolsets: []string{"pages"}})
	var made itemSummary
	decode(t, cs, "page_create", map[string]any{"title": "About", "body": "Me.",
		"fields": map[string]any{"path": "about", "menu": "true", "weight": "2"}}, &made)
	if made.Fields["path"] != "about" || made.Fields["status"] != "draft" {
		t.Fatalf("made %+v", made)
	}
	var out itemSummary
	decode(t, cs, "page_set_status", map[string]any{"ref": made.ID, "status": "published", "published": "2026-11-30"}, &out)
	it, err := c.Items.Get(ctx, made.ID)
	if err != nil {
		t.Fatal(err)
	}
	if m := it.Meta.(*model.PageMeta); m.Status != model.WebPublished || m.Published != "2026-11-30" || !m.InMenu() || m.Weight != 2 {
		t.Errorf("page %+v", m)
	}
	var list listOutput
	decode(t, cs, "pages_list", map[string]any{"status": "published"}, &list)
	if len(list.Items) != 1 || list.Items[0].ID != made.ID {
		t.Errorf("published %+v", list.Items)
	}
	decode(t, cs, "pages_list", map[string]any{"status": "draft"}, &list)
	if len(list.Items) != 0 {
		t.Errorf("drafts %+v", list.Items)
	}
	if got := fails(t, cs, "page_create", map[string]any{"title": "Bad", "fields": map[string]any{"path": "About Me"}}); !strings.Contains(got, "path") {
		t.Errorf("bad path: %q", got)
	}
}

// The news toolset (decision 0130): create with a link, schedule, filter.
func TestNewsToolset(t *testing.T) {
	c := openClient(t)
	cs := connect(t, c, Options{Toolsets: []string{"news"}})
	var made itemSummary
	decode(t, cs, "news_create", map[string]any{"title": "v1 is out", "fields": map[string]any{"url": "https://example.org/v1"}}, &made)
	decode(t, cs, "news_set_status", map[string]any{"ref": made.ID, "status": "published", "published": "2099-01-01"}, &made)
	var list listOutput
	decode(t, cs, "news_list", map[string]any{"status": "scheduled"}, &list)
	if len(list.Items) != 1 || list.Items[0].Fields["url"] != "https://example.org/v1" {
		t.Errorf("scheduled %+v", list.Items)
	}
	if got := fails(t, cs, "news_create", map[string]any{"title": "Bad", "fields": map[string]any{"url": "nope"}}); !strings.Contains(got, "url") {
		t.Errorf("bad url: %q", got)
	}
}

// The work toolset (decision 0131): from a project, linked, checked.
func TestWorkToolset(t *testing.T) {
	c := openClient(t)
	cs := connect(t, c, Options{Toolsets: []string{"work", "projects"}})
	var proj, made itemSummary
	decode(t, cs, "project_create", map[string]any{"title": "Sea", "fields": map[string]any{"category": "Software"}}, &proj)
	decode(t, cs, "work_from_project", map[string]any{"ref": proj.ID}, &made)
	if made.Fields["project"] != proj.ID || made.Fields["status"] != "draft" || made.Title != "Sea" {
		t.Errorf("made %+v", made)
	}
	var list listOutput
	decode(t, cs, "work_list", map[string]any{"category": "Software"}, &list)
	if len(list.Items) != 1 {
		t.Errorf("by category %+v", list.Items)
	}
	if got := fails(t, cs, "work_create", map[string]any{"title": "Bad", "fields": map[string]any{"project": made.ID}}); !strings.Contains(got, "project") {
		t.Errorf("a work as project: %q", got)
	}
}

// The galleries toolset (decision 0132): create, publish, list by status.
func TestGalleriesToolset(t *testing.T) {
	c := openClient(t)
	cs := connect(t, c, Options{Toolsets: []string{"galleries"}})
	var made itemSummary
	decode(t, cs, "gallery_create", map[string]any{"title": "Summer"}, &made)
	if made.Fields["status"] != "draft" {
		t.Errorf("made %+v", made)
	}
	decode(t, cs, "gallery_set_status", map[string]any{"ref": made.ID, "status": "published"}, &made)
	var list listOutput
	decode(t, cs, "galleries_list", map[string]any{"status": "published"}, &list)
	if len(list.Items) != 1 || list.Items[0].ID != made.ID {
		t.Errorf("published %+v", list.Items)
	}
}
