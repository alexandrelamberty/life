package mcp

import (
	"fmt"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"life/core/client"
	"life/core/collections"
	"life/core/model"
)

// notesFixture is a client with a few items and the notes toolset served.
type notesFixture struct {
	c      *client.Client
	cs     *sdk.ClientSession
	writes int
	go1    *model.Item // note "Go tips", work, tags dev/go, category Software / Go
	bonsai *model.Item // note "Bonsai watering", inbox, tag garden, archived
	memo   *model.Item // a memo that mentions Go: never in notes results
}

func newNotesFixture(t *testing.T) *notesFixture {
	t.Helper()
	f := &notesFixture{c: openClient(t)}
	if _, err := f.c.Collections.Create(ctx, collections.New{Kind: model.KindNotebook, Slug: "work", Name: "Work"}); err != nil {
		t.Fatal(err)
	}
	add := func(typ model.ItemType, slug, title, body string, tags []string, set func(*model.Item)) *model.Item {
		t.Helper()
		it, def, err := f.c.NewItem(typ)
		if err != nil {
			t.Fatal(err)
		}
		it.Title, it.Body, it.Tags = title, body, tags
		if set != nil {
			set(it)
		}
		if slug == "" {
			slug = def
		}
		if err := f.c.Items.Save(ctx, it, slug); err != nil {
			t.Fatal(err)
		}
		return it
	}
	f.go1 = add(model.TypeNote, "work", "Go tips", "Use gofmt.\n\nTable tests.\n", []string{"dev/go"}, func(it *model.Item) {
		it.Meta.(*model.NoteMeta).Category = "Software / Go"
	})
	f.bonsai = add(model.TypeNote, "", "Bonsai watering", "Water when dry.\n", []string{"garden"}, func(it *model.Item) {
		it.Archived = true
	})
	f.memo = add(model.TypeMemo, "", "", "gofmt everything", nil, nil)
	f.cs = connect(t, f.c, Options{Toolsets: []string{"notes"}, Wrote: func() { f.writes++ }})
	return f
}

func (f *notesFixture) outbox(t *testing.T) int64 {
	t.Helper()
	n, err := f.c.OutboxSeq(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func ids(items []itemSummary) string {
	var out []string
	for _, it := range items {
		out = append(out, it.Title)
	}
	return strings.Join(out, ", ")
}

func TestNotesList(t *testing.T) {
	f := newNotesFixture(t)
	f.c.NewItem(model.TypeNote)
	tests := []struct {
		name string
		args map[string]any
		want string
		more bool
		err  string
	}{
		{"default hides archived", map[string]any{}, "Go tips", false, ""},
		{"archived only", map[string]any{"archived": "only"}, "Bonsai watering", false, ""},
		{"include, by title", map[string]any{"archived": "include", "sort": "title"}, "Bonsai watering, Go tips", false, ""},
		{"limit", map[string]any{"archived": "include", "sort": "title", "limit": 1}, "Bonsai watering", true, ""},
		{"title Z to A", map[string]any{"archived": "include", "sort": "title-desc"}, "Go tips, Bonsai watering", false, ""},
		{"tag matches its children", map[string]any{"tags": []string{"dev"}}, "Go tips", false, ""},
		{"category matches lower levels", map[string]any{"category": "software"}, "Go tips", false, ""},
		{"other category", map[string]any{"category": "Garden"}, "", false, ""},
		{"notebook", map[string]any{"notebook": "work"}, "Go tips", false, ""},
		{"title part", map[string]any{"title": "TIPS"}, "Go tips", false, ""},
		{"unknown notebook", map[string]any{"notebook": "nope"}, "", false, `no notebook "nope"; notebooks_list`},
		{"bad archived", map[string]any{"archived": "yes"}, "", false, "want exclude, only or include"},
		{"bad sort", map[string]any{"sort": "size"}, "", false, "want updated, updated-asc, created"},
		{"limit too big", map[string]any{"limit": 500}, "", false, "want 1 to 200"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err != "" {
				if got := fails(t, f.cs, "notes_list", tt.args); !strings.Contains(got, tt.err) {
					t.Errorf("error %q, want %q", got, tt.err)
				}
				return
			}
			var out listOutput
			decode(t, f.cs, "notes_list", tt.args, &out)
			if got := ids(out.Items); got != tt.want || out.More != tt.more {
				t.Errorf("items %q more %v, want %q more %v", got, out.More, tt.want, tt.more)
			}
		})
	}

	var out listOutput
	decode(t, f.cs, "notes_list", map[string]any{}, &out)
	got := out.Items[0]
	if got.ID != f.go1.ID || got.Notebook != "work" || got.Fields["category"] != "Software / Go" ||
		got.Excerpt != "Use gofmt. Table tests." || got.Updated != f.go1.Updated.String() {
		t.Errorf("summary %+v", got)
	}
}

func TestNotesSearch(t *testing.T) {
	f := newNotesFixture(t)
	tests := []struct {
		name, query, want string
	}{
		{"word in the body, notes only", "gofmt", "Go tips"},
		{"archived left out", "water", ""},
		{"archived asked for", "water is:archived", "Bonsai watering"},
		{"tag filter", "tag:garden is:archived", "Bonsai watering"},
		{"a type filter cannot widen it", "gofmt type:memo", "Go tips"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out searchOutput
			decode(t, f.cs, "notes_search", map[string]any{"query": tt.query}, &out)
			var titles []string
			for _, r := range out.Results {
				titles = append(titles, r.Title)
			}
			if got := strings.Join(titles, ", "); got != tt.want {
				t.Errorf("results %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNoteGet(t *testing.T) {
	f := newNotesFixture(t)
	for _, ref := range []string{f.go1.ID, strings.ToLower(f.go1.ID[:12]), "go tips"} {
		var out itemFull
		decode(t, f.cs, "note_get", map[string]any{"ref": ref}, &out)
		if out.ID != f.go1.ID || out.Body != f.go1.Body || out.Type != "note" || out.Notebook != "work" ||
			strings.Join(out.Tags, ",") != "dev/go" || out.Created == "" {
			t.Errorf("%s: %+v", ref, out)
		}
	}
	tests := []struct{ name, ref, err string }{
		{"no match", "nothing like it", `no note matches "nothing like it"`},
		{"a memo is not a note", f.memo.ID, "is a memo, not a note"},
		{"empty", " ", "empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fails(t, f.cs, "note_get", map[string]any{"ref": tt.ref}); !strings.Contains(got, tt.err) {
				t.Errorf("error %q, want %q", got, tt.err)
			}
		})
	}
}

func TestNoteCreate(t *testing.T) {
	f := newNotesFixture(t)
	before := f.outbox(t)
	var out itemSummary
	decode(t, f.cs, "note_create", map[string]any{"title": " Porto trip ", "body": "Book the train.", "notebook": "work",
		"tags": []string{"Travel"}, "fields": map[string]string{"category": "Travel / Portugal", "source": "https://example.org/porto"}}, &out)
	it, err := f.c.Items.Get(ctx, out.ID)
	if err != nil {
		t.Fatal(err)
	}
	m := it.Meta.(*model.NoteMeta)
	if it.Title != "Porto trip" || it.Body != "Book the train." || strings.Join(it.Tags, ",") != "travel" ||
		m.Category != "Travel / Portugal" || m.Source != "https://example.org/porto" || out.Notebook != "work" {
		t.Errorf("created %+v %+v", it, m)
	}
	if f.outbox(t) <= before || f.writes != 1 {
		t.Errorf("outbox %d (was %d), writes %d", f.outbox(t), before, f.writes)
	}

	decode(t, f.cs, "note_create", map[string]any{"title": "Inbox note"}, &out)
	if out.Notebook != "inbox" {
		t.Errorf("default notebook %q", out.Notebook)
	}

	tests := []struct {
		name string
		args map[string]any
		err  string
	}{
		{"unknown field", map[string]any{"title": "x", "fields": map[string]string{"rating": "3"}}, `"rating": a note has the fields source, category`},
		{"unknown notebook", map[string]any{"title": "x", "notebook": "nope"}, `no notebook "nope"`},
		{"title missing", map[string]any{"body": "x"}, "title"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := f.outbox(t)
			if got := fails(t, f.cs, "note_create", tt.args); !strings.Contains(got, tt.err) {
				t.Errorf("error %q, want %q", got, tt.err)
			}
			if f.outbox(t) != n {
				t.Error("a failed create wrote to the outbox")
			}
		})
	}
}

func TestNoteUpdate(t *testing.T) {
	tests := []struct {
		name  string
		args  map[string]any // ref and updated are added
		check func(t *testing.T, it *model.Item)
		err   string
	}{
		{"title, tags, pinned, fields", map[string]any{"title": "Go notes", "add_tags": []string{"Lang", "dev/go"},
			"remove_tags": []string{"DEV/GO"}, "pinned": true, "fields": map[string]string{"category": "", "source": "https://go.dev"}},
			func(t *testing.T, it *model.Item) {
				m := it.Meta.(*model.NoteMeta)
				if it.Title != "Go notes" || strings.Join(it.Tags, ",") != "lang" || !it.Pinned || m.Category != "" || m.Source != "https://go.dev" {
					t.Errorf("%+v %+v", it, m)
				}
			}, ""},
		{"whole body", map[string]any{"body": "New."}, func(t *testing.T, it *model.Item) {
			if it.Body != "New." {
				t.Errorf("body %q", it.Body)
			}
		}, ""},
		{"edits then append", map[string]any{"edits": []map[string]string{{"old": "gofmt", "new": "gofmt -s"}, {"old": "Table tests.\n", "new": ""}},
			"append": "- vet too\n\n"}, func(t *testing.T, it *model.Item) {
			if it.Body != "Use gofmt -s.\n\n- vet too\n" {
				t.Errorf("body %q", it.Body)
			}
		}, ""},
		{"move", map[string]any{"notebook": "inbox"}, func(*testing.T, *model.Item) {}, ""}, // notebook checked below
		{"edit not found", map[string]any{"edits": []map[string]string{{"old": "Rust", "new": "x"}}}, nil, "edit 1: old occurs 0 times"},
		{"edit twice", map[string]any{"edits": []map[string]string{{"old": "t", "new": "x"}}}, nil, "occurs 3 times"},
		{"empty old", map[string]any{"edits": []map[string]string{{"old": "", "new": "x"}}}, nil, "old is empty"},
		{"body and append", map[string]any{"body": "x", "append": "y"}, nil, "not both"},
		{"nothing", map[string]any{}, nil, "nothing to change"},
		{"unknown field", map[string]any{"fields": map[string]string{"url": "x"}}, nil, `"url": a note has the fields`},
		{"unknown notebook", map[string]any{"notebook": "nope"}, nil, `no notebook "nope"`},
		{"bad rating field", map[string]any{"fields": map[string]string{"rating": "9"}}, nil, `"rating": a note has the fields`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newNotesFixture(t)
			args := map[string]any{"ref": f.go1.ID, "updated": f.go1.Updated.String()}
			for k, v := range tt.args {
				args[k] = v
			}
			before := f.outbox(t)
			if tt.err != "" {
				if got := fails(t, f.cs, "note_update", args); !strings.Contains(got, tt.err) {
					t.Errorf("error %q, want %q", got, tt.err)
				}
				if f.outbox(t) != before || f.writes != 0 {
					t.Error("a failed update wrote")
				}
				return
			}
			var out itemSummary
			decode(t, f.cs, "note_update", args, &out)
			it, err := f.c.Items.Get(ctx, f.go1.ID)
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, it)
			if want := map[bool]string{true: "inbox", false: "work"}[tt.name == "move"]; out.Notebook != want {
				t.Errorf("notebook %q, want %q", out.Notebook, want)
			}
			if out.Updated != it.Updated.String() || out.Updated == f.go1.Updated.String() {
				t.Errorf("updated %s, item %s, before %s", out.Updated, it.Updated, f.go1.Updated)
			}
			if f.outbox(t) <= before || f.writes != 1 {
				t.Errorf("outbox %d (was %d), writes %d", f.outbox(t), before, f.writes)
			}
		})
	}
}

func TestNoteUpdateRefusesStaleRead(t *testing.T) {
	f := newNotesFixture(t)
	read := f.go1.Updated.String()
	// Another program (the desktop app, a sync) changes the note.
	it, _ := f.c.Items.Get(ctx, f.go1.ID)
	it.Body = "Changed elsewhere.\n"
	if err := f.c.Items.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	got := fails(t, f.cs, "note_update", map[string]any{"ref": f.go1.ID, "updated": read, "append": "mine"})
	if !strings.Contains(got, "changed since you read it") || !strings.Contains(got, it.Updated.String()) {
		t.Errorf("error %q", got)
	}
	if now, _ := f.c.Items.Get(ctx, f.go1.ID); now.Body != "Changed elsewhere.\n" {
		t.Errorf("body %q", now.Body)
	}
	// With the new value it goes through.
	var out itemSummary
	decode(t, f.cs, "note_update", map[string]any{"ref": f.go1.ID, "updated": it.Updated.String(), "append": "mine"}, &out)
}

func TestNoteArchive(t *testing.T) {
	f := newNotesFixture(t)
	steps := []struct {
		args            map[string]any
		archived, chang bool
	}{
		{map[string]any{"ref": "go tips"}, true, true},
		{map[string]any{"ref": "go tips"}, true, false},
		{map[string]any{"ref": "go tips", "archived": false}, false, true},
	}
	for i, s := range steps {
		var out archiveOutput
		decode(t, f.cs, "note_archive", s.args, &out)
		if out.Archived != s.archived || out.Changed != s.chang || out.ID != f.go1.ID {
			t.Errorf("step %d: %+v", i, out)
		}
	}
}

func TestNotesSharedTools(t *testing.T) {
	f := newNotesFixture(t)
	var cats categoriesOutput
	decode(t, f.cs, "note_categories", map[string]any{}, &cats)
	if len(cats.Categories) != 1 || cats.Categories[0].Category != "Software / Go" || cats.Categories[0].Count != 1 {
		t.Errorf("categories %+v", cats)
	}
	var nbs notebooksOutput
	decode(t, f.cs, "notebooks_list", map[string]any{}, &nbs)
	var got []string
	for _, n := range nbs.Notebooks {
		got = append(got, n.Slug+":"+n.Name+":"+map[bool]string{true: "default", false: ""}[n.Default])
	}
	if strings.Join(got, " ") != "inbox:inbox:default work:Work:" {
		t.Errorf("notebooks %v", got)
	}
	var tags tagsOutput
	decode(t, f.cs, "tags_list", map[string]any{}, &tags)
	if len(tags.Tags) != 2 || tags.Tags[0].Tag != "dev/go" || tags.Tags[1].Tag != "garden" {
		t.Errorf("tags %+v", tags)
	}
}

func TestNotesReadOnly(t *testing.T) {
	es, err := Tools(Options{Toolsets: []string{"notes"}, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(es); got != "notes/notes_list:read notes/notes_search:read notes/note_get:read notes/note_categories:read notes/notebooks_list:read notes/tags_list:read" {
		t.Errorf("read-only tools %s", got)
	}
}

// TestNotesImportedTogether: notes imported from one git commit get IDs
// with the same time part (model.NewIDAt), so their first 10 characters are
// equal. A prefix of those matches them all; the full ID always works, and
// the error lists only the first matches.
func TestNotesImportedTogether(t *testing.T) {
	f := newNotesFixture(t)
	at := time.Date(2021, 3, 14, 10, 0, 0, 0, time.UTC)
	var full []string
	for i := range 15 {
		it, slug, err := f.c.NewItem(model.TypeNote)
		if err != nil {
			t.Fatal(err)
		}
		it.ID, it.Title = model.NewIDAt(at), fmt.Sprintf("Imported %02d", i)
		if err := f.c.Items.Save(ctx, it, slug); err != nil {
			t.Fatal(err)
		}
		full = append(full, it.ID)
	}
	prefix := full[0][:10]
	got := fails(t, f.cs, "note_get", map[string]any{"ref": prefix})
	lines := strings.Split(got, "\n")
	if !strings.Contains(lines[0], `matches 15 items; use the full ID`) || len(lines) != 12 || lines[11] != "… and 5 more" {
		t.Errorf("error:\n%s", got)
	}

	var list listOutput
	decode(t, f.cs, "notes_list", map[string]any{"title": "Imported", "limit": 200}, &list)
	if len(list.Items) != 15 {
		t.Fatalf("%d notes", len(list.Items))
	}
	for _, s := range list.Items {
		var out itemFull
		decode(t, f.cs, "note_get", map[string]any{"ref": s.ID}, &out)
		if len(s.ID) != 26 || out.ID != s.ID || !strings.HasPrefix(s.ID, prefix) {
			t.Errorf("listed %s, got %s", s.ID, out.ID)
		}
	}
}

// TestNoteGetLongBody reads a 30,000-character note in parts, by offset
// and by section.
func TestNoteGetLongBody(t *testing.T) {
	f := newNotesFixture(t)
	var b strings.Builder
	b.WriteString("# OpenBao\n\nIntro.\n\n")
	for s := 1; s <= 3; s++ {
		fmt.Fprintf(&b, "## Part %d\n\n", s)
		for i := range 200 {
			fmt.Fprintf(&b, "Line %d of part %d, with é and some padding text here.\n", i, s)
		}
		b.WriteString("\n")
	}
	body := b.String()
	it, slug, _ := f.c.NewItem(model.TypeNote)
	it.Title, it.Body = "OpenBao", body
	if err := f.c.Items.Save(ctx, it, slug); err != nil {
		t.Fatal(err)
	}
	total := len([]rune(body))
	if total < 30000 {
		t.Fatalf("body has %d characters", total)
	}

	// The whole body, part by part.
	var got strings.Builder
	offset, reads := 0, 0
	for {
		var out itemFull
		decode(t, f.cs, "note_get", map[string]any{"ref": it.ID, "offset": offset}, &out)
		reads++
		if out.BodyLength != total || out.BodyOffset != offset || len([]rune(out.Body)) > defaultMaxChars ||
			out.Updated != it.Updated.String() || len(out.Outline) != 4 {
			t.Fatalf("read %d: offset %d length %d body %d outline %d", reads, out.BodyOffset, out.BodyLength, len(out.Body), len(out.Outline))
		}
		if out.Truncated && !strings.HasSuffix(out.Body, "\n") {
			t.Errorf("read %d cuts a line: %q", reads, out.Body[len(out.Body)-20:])
		}
		got.WriteString(out.Body)
		if !out.Truncated {
			break
		}
		offset = out.NextOffset
	}
	if got.String() != body || reads != 4 {
		t.Errorf("%d reads; same body: %v", reads, got.String() == body)
	}

	// One section, and reading on inside it.
	var sec itemFull
	decode(t, f.cs, "note_get", map[string]any{"ref": it.ID, "section": "part 2", "max_chars": 5000}, &sec)
	if !strings.HasPrefix(sec.Body, "## Part 2\n") || !sec.Truncated || sec.BodyOffset != sec.Outline[2].Offset {
		t.Errorf("section: offset %d truncated %v %q", sec.BodyOffset, sec.Truncated, sec.Body[:20])
	}
	var rest itemFull
	decode(t, f.cs, "note_get", map[string]any{"ref": it.ID, "section": "Part 2", "offset": sec.NextOffset, "max_chars": 50000}, &rest)
	if rest.Truncated || strings.Contains(rest.Body, "## Part 3") || sec.Body+rest.Body != string([]rune(body)[sec.Outline[2].Offset:sec.Outline[3].Offset]) {
		t.Errorf("rest of the section: truncated %v, %d characters", rest.Truncated, len([]rune(rest.Body)))
	}

	// A short note comes whole.
	var short itemFull
	decode(t, f.cs, "note_get", map[string]any{"ref": f.go1.ID}, &short)
	if short.Body != f.go1.Body || short.Truncated || short.BodyOffset != 0 || len(short.Outline) != 0 {
		t.Errorf("short note %+v", short)
	}

	for _, tt := range []struct {
		args map[string]any
		err  string
	}{
		{map[string]any{"max_chars": 60000}, "60000: want 1 to 50000"},
		{map[string]any{"offset": total + 1}, fmt.Sprintf("the body has %d characters", total)},
		{map[string]any{"section": "Part 9"}, `no section "Part 9"; the sections are "OpenBao", "Part 1"`},
	} {
		tt.args["ref"] = it.ID
		if got := fails(t, f.cs, "note_get", tt.args); !strings.Contains(got, tt.err) {
			t.Errorf("%v: %q, want %q", tt.args, got, tt.err)
		}
	}
}
