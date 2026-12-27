package services

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"life/core/editflow"
	"life/core/model"
	"life/core/render"
)

func TestItemCreateListGet(t *testing.T) {
	e := newEnv(t)
	tmpl := filepath.Join(e.dir, "config", "life", "templates", "note.md")
	os.MkdirAll(filepath.Dir(tmpl), 0o700)
	os.WriteFile(tmpl, []byte("---\ntags: [from-template]\n---\n\nTemplate body\n"), 0o600)
	a, rec := newApp(t, e, nil)
	s := a.Items

	before := outboxSeq(t, a)
	memo := must[*Item](t)(s.Create(NewItem{Type: "memo", Title: "Call the plumber"}))
	if memo.Type != "memo" || memo.Body != "Call the plumber" || memo.Title != "Call the plumber" || memo.Notebook != "inbox" {
		t.Errorf("memo %+v", memo)
	}
	note := must[*Item](t)(s.Create(NewItem{Type: "note", Title: "Go tips", Tags: []string{"Go"}}))
	if strings.TrimSpace(note.Body) != "Template body" || strings.Join(note.Tags, ",") != "from-template,go" {
		t.Errorf("template not applied: %+v", note)
	}
	if outboxSeq(t, a) <= before || rec.count(EventDataChanged) != 2 {
		t.Errorf("writes not recorded: outbox %d, events %v", outboxSeq(t, a), rec.names())
	}

	all := must[[]ItemSummary](t)(s.List(ItemFilter{}))
	if len(all) != 2 {
		t.Fatalf("list %+v", all)
	}
	notes := must[[]ItemSummary](t)(s.List(ItemFilter{Type: "note"}))
	if len(notes) != 1 || notes[0].ID != note.ID || notes[0].Excerpt != "Template body" {
		t.Errorf("notes %+v", notes)
	}
	if got := must[[]ItemSummary](t)(s.List(ItemFilter{Tags: []string{"go"}})); len(got) != 1 {
		t.Errorf("by tag %+v", got)
	}
	if _, err := s.List(ItemFilter{Type: "nonsense"}); err == nil {
		t.Error("bad type accepted")
	}
	got := must[*Item](t)(s.Get(note.ID))
	if got.Title != "Go tips" || got.Fields == nil || got.Editing {
		t.Errorf("get %+v", got)
	}
	nbs := must[[]Collection](t)(s.Notebooks())
	if len(nbs) != 1 || nbs[0].Slug != "inbox" {
		t.Errorf("notebooks %+v", nbs)
	}
	if tags := must[[]Tag](t)(s.Tags()); len(tags) != 2 {
		t.Errorf("tags %+v", tags)
	}
}

func TestItemSet(t *testing.T) {
	cases := []struct {
		name  string
		exprs []string
		check func(t *testing.T, it *Item)
		bad   bool
	}{
		{name: "status", exprs: []string{"status=active"}, check: func(t *testing.T, it *Item) {
			if it.Fields[0].Name != "status" || it.Fields[0].Value != "active" {
				t.Errorf("fields %+v", it.Fields)
			}
		}},
		{name: "tags add and remove", exprs: []string{"tags+=a,b", "tags-=a"}, check: func(t *testing.T, it *Item) {
			if strings.Join(it.Tags, ",") != "b" {
				t.Errorf("tags %v", it.Tags)
			}
		}},
		{name: "pinned", exprs: []string{"pinned=true"}, check: func(t *testing.T, it *Item) {
			if !it.Pinned {
				t.Error("not pinned")
			}
		}},
		{name: "date field", exprs: []string{"due=2027-03-31"}, check: func(t *testing.T, it *Item) {
			for _, f := range it.Fields {
				if f.Name == "due" && (f.Value != "2027-03-31" || f.Kind != "date") {
					t.Errorf("due %+v", f)
				}
			}
		}},
		{name: "read-only", exprs: []string{"id=x"}, bad: true},
		{name: "bad value", exprs: []string{"status=sleeping"}, bad: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, _ := newApp(t, newEnv(t), nil)
			p := must[*Item](t)(a.Items.Create(NewItem{Type: "project", Title: "Read-later app"}))
			it, err := a.Items.Set(p.ID, c.exprs)
			if c.bad {
				if err == nil {
					t.Fatal("accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			c.check(t, it)
		})
	}
}

func TestItemRenderBacklinksComplete(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	s := a.Items
	target := must[*Item](t)(s.Create(NewItem{Type: "note", Title: "Target <note>"}))
	src := must[*Item](t)(s.Create(NewItem{Type: "note", Title: "Source",
		Body: "See [[" + target.ID + "]] and [[01ARZ3NDEKTSV4RRFFQ69G5FAV]].\n\n<script>x()</script>"}))

	r := must[*Rendered](t)(s.Render(src.ID))
	if !strings.Contains(r.HTML, ">Target &lt;note&gt;</a>") || !strings.Contains(r.HTML, "wikilink broken") ||
		strings.Contains(r.HTML, "<script") {
		t.Errorf("render:\n%s", r.HTML)
	}
	bl := must[[]LinkedObject](t)(s.Backlinks(target.ID))
	if len(bl) != 1 || bl[0].Ref != src.ID || bl[0].Title != "Source" || bl[0].Kind != "note" || bl[0].Via != "wikilink" {
		t.Errorf("backlinks %+v", bl)
	}
	out := must[[]LinkedObject](t)(s.Outgoing(src.ID))
	if len(out) != 2 {
		t.Fatalf("outgoing %+v", out)
	}
	for _, l := range out {
		if (l.Ref == target.ID) != (l.Kind == "note") {
			t.Errorf("outgoing %+v", l)
		}
	}
	if lo := must[*LinkedObject](t)(s.Locate(target.ID)); lo.ID != target.ID || lo.Kind != "note" {
		t.Errorf("locate %+v", lo)
	}
	ada := must[*Contact](t)(a.Contacts.Save(ContactInput{Name: "Ada"}))
	o, _ := a.c.DB.DavByID(ctx, ada.ID)
	if lo := must[*LinkedObject](t)(s.Locate("dav:addressbooks/contacts/" + o.UID)); lo.ID != ada.ID || lo.Kind != "contact" || lo.Title != "Ada" {
		t.Errorf("locate contact %+v", lo)
	}
	if lo := must[*LinkedObject](t)(s.Locate(ada.ID)); lo.ID != ada.ID || lo.Kind != "contact" {
		t.Errorf("locate contact by ID %+v", lo)
	}
	// A contact's backlinks, asked by its ID: links name it by dav: ref.
	about := must[*Item](t)(s.Create(NewItem{Type: "note", Title: "About Ada", Body: "Met [[dav:addressbooks/contacts/" + o.UID + "]]."}))
	if bl := must[[]LinkedObject](t)(s.Backlinks(ada.ID)); len(bl) != 1 || bl[0].ID != about.ID {
		t.Errorf("contact backlinks %+v", bl)
	}
	if lo := must[*LinkedObject](t)(s.Locate("01ARZ3NDEKTSV4RRFFQ69G5FAW")); lo.Kind != "" || lo.ID != "" {
		t.Errorf("locate missing %+v", lo)
	}
	if c := must[[]ItemSummary](t)(s.Complete("targ", 5)); len(c) != 1 || c[0].ID != target.ID {
		t.Errorf("complete %+v", c)
	}
	p := must[*Rendered](t)(s.Preview("---\ntitle: x\n---\n\n**bold**"))
	if !strings.Contains(p.HTML, "<strong>bold</strong>") || strings.Contains(p.HTML, "title:") {
		t.Errorf("preview %s", p.HTML)
	}
	// Text that does not parse yet still previews its body.
	p = must[*Rendered](t)(s.Preview("---\npinned: maybe\n---\n\n*half*"))
	if !strings.Contains(p.HTML, "<em>half</em>") {
		t.Errorf("preview of invalid text %s", p.HTML)
	}
}

func TestItemEditSubmit(t *testing.T) {
	e := newEnv(t)
	a, rec := newApp(t, e, nil)
	s := a.Items
	n := must[*Item](t)(s.Create(NewItem{Type: "note", Title: "Old"}))

	d, err := s.Edit(n.ID)
	if err != nil || !strings.Contains(d.Content, "title: Old") {
		t.Fatalf("%+v %v", d, err)
	}
	if got := must[*Item](t)(s.Get(n.ID)); !got.Editing {
		t.Error("Editing not set while a buffer is open")
	}
	// Editing again returns the same buffer (e.g. after reopening the view).
	if again, err := s.Edit(n.ID); err != nil || again.ID != d.ID {
		t.Fatalf("second edit %+v %v", again, err)
	}
	if ps := must[[]editflow.Pending](t)(s.Drafts()); len(ps) != 1 {
		t.Errorf("drafts %+v", ps)
	}
	bad := strings.Replace(d.Content, "pinned: false", "pinned: maybe", 1)
	res := must[*SubmitResult](t)(s.Submit(d.ID, bad))
	if res.Outcome != "invalid" || res.Field != "pinned" || res.Error == "" {
		t.Errorf("invalid submit %+v", res)
	}
	rec.reset()
	res = must[*SubmitResult](t)(s.Submit(d.ID, strings.Replace(d.Content, "title: Old", "title: New", 1)))
	if res.Outcome != "saved" || res.Merged {
		t.Errorf("submit %+v", res)
	}
	if got := must[*Item](t)(s.Get(n.ID)); got.Title != "New" || got.Editing {
		t.Errorf("after submit %+v", got)
	}
	if rec.count(EventDataChanged) != 1 {
		t.Errorf("events %v", rec.names())
	}

	// A change by the CLI while the app's editor is open is merged.
	d = must[*editflow.Draft](t)(s.Edit(n.ID))
	cli := e.cli(t)
	it, _ := cli.Items.Get(ctx, n.ID)
	it.Pinned = true
	if err := cli.Items.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	res = must[*SubmitResult](t)(s.Submit(d.ID, strings.Replace(d.Content, "title: New", "title: Newer", 1)))
	if res.Outcome != "saved" || !res.Merged {
		t.Errorf("merge %+v", res)
	}
	if got := must[*Item](t)(s.Get(n.ID)); got.Title != "Newer" || !got.Pinned {
		t.Errorf("merged %+v", got)
	}

	// New: created only on submit.
	nd := must[*editflow.Draft](t)(s.New("idea", ""))
	if !nd.New {
		t.Fatalf("new %+v", nd)
	}
	if _, err := s.Get(nd.ID); err == nil {
		t.Fatal("created before submit")
	}
	res = must[*SubmitResult](t)(s.Submit(nd.ID, strings.Replace(nd.Content, "title: \"\"", "title: Flying cars", 1)))
	if res.Outcome != "saved" {
		t.Fatalf("new submit %+v\n%s", res, nd.Content)
	}
	if got := must[*Item](t)(s.Get(nd.ID)); got.Type != "idea" || got.Title != "Flying cars" {
		t.Errorf("new item %+v", got)
	}
	// Discard.
	d = must[*editflow.Draft](t)(s.Edit(n.ID))
	if err := s.Discard(d.ID); err != nil {
		t.Fatal(err)
	}
	if got := must[*Item](t)(s.Get(n.ID)); got.Editing {
		t.Error("buffer kept after discard")
	}
}

func TestItemConvertDelete(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	s := a.Items
	m := must[*Item](t)(s.Create(NewItem{Type: "memo", Title: "Build a sauna"}))
	idea := must[*Item](t)(s.Convert(m.ID, "idea"))
	if idea.Type != "idea" {
		t.Errorf("convert %+v", idea)
	}
	p := must[*Item](t)(s.Promote(idea.ID))
	if p.Type != "project" || p.Title != "Build a sauna" {
		t.Errorf("promote %+v", p)
	}
	idea = must[*Item](t)(s.Get(idea.ID))
	if got := fieldValue(idea, "promoted_to"); got != p.ID {
		t.Errorf("promoted_to %q, want %q", got, p.ID)
	}
	if _, err := s.Promote(idea.ID); err == nil {
		t.Error("promoted twice")
	}
	if _, err := s.Promote(p.ID); err == nil {
		t.Error("promoted a project")
	}
	w := must[*Item](t)(s.MakeWork(p.ID))
	if w.Type != "work" || fieldValue(w, "project") != p.ID {
		t.Errorf("make work %+v", w)
	}
	if _, err := s.MakeWork(idea.ID); err == nil {
		t.Error("made work from an idea")
	}
	if err := s.Delete(m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(m.ID); err == nil {
		t.Error("deleted item still there")
	}
}

func fieldValue(it *Item, name string) string {
	for _, f := range it.Fields {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

func TestItemLinkUnlink(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	s := a.Items
	n := must[*Item](t)(s.Create(NewItem{Type: "note", Title: "Garden"}))
	m := must[*Item](t)(s.Create(NewItem{Type: "memo", Title: "Seeds"}))
	task := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{Summary: "Dig"}))

	must[*Item](t)(s.Link(n.ID, m.ID))
	n = must[*Item](t)(s.Link(n.ID, task.ID))
	if len(n.Links) != 2 || n.Links[0] != m.ID || !strings.HasPrefix(n.Links[1], "dav:calendars/") {
		t.Fatalf("links %v", n.Links)
	}
	out := must[[]LinkedObject](t)(s.Outgoing(n.ID))
	kinds := map[string]string{}
	for _, l := range out {
		kinds[l.Kind] = l.Title
	}
	if kinds["memo"] != "Seeds" || kinds["task"] != "Dig" {
		t.Errorf("outgoing %+v", out)
	}
	back := must[[]LinkedObject](t)(s.Backlinks(task.ID))
	if len(back) != 1 || back[0].ID != n.ID {
		t.Errorf("task backlinks %+v", back)
	}
	if _, err := s.Link(n.ID, n.ID); err == nil {
		t.Error("linked to itself")
	}
	n = must[*Item](t)(s.Unlink(n.ID, n.Links[1]))
	if len(n.Links) != 1 || n.Links[0] != m.ID {
		t.Errorf("after unlink %v", n.Links)
	}
}

func TestJournalOutgoing(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	n := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Garden"}))
	j := must[*Journal](t)(a.Journal.Save(JournalInput{Date: "2026-12-07", Summary: "Day", Body: "Worked on [[" + n.ID + "]]."}))
	out := must[[]LinkedObject](t)(a.Items.Outgoing(j.ID))
	if len(out) != 1 || out[0].ID != n.ID || out[0].Via != "wikilink" {
		t.Errorf("journal outgoing %+v", out)
	}
}

func TestItemPublish(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	n := must[*Item](t)(a.Items.Create(NewItem{Type: "note", Title: "Bonsai"}))
	if n.Published {
		t.Fatal("new item published")
	}
	steps := []struct {
		on   bool
		want bool
	}{{true, true}, {true, true}, {false, false}, {false, false}}
	for i, st := range steps {
		it, err := a.Items.Publish(n.ID, st.on)
		if err != nil {
			t.Fatal(err)
		}
		if it.Published != st.want {
			t.Errorf("step %d: published = %v, want %v", i, it.Published, st.want)
		}
		list := must[[]ItemSummary](t)(a.Items.List(ItemFilter{Type: "note"}))
		if len(list) != 1 || list[0].Published != st.want {
			t.Errorf("step %d: list %+v", i, list)
		}
	}
	// Unpublishing removes the key: the document shows no publish line.
	d := must[*editflow.Draft](t)(a.Items.Edit(n.ID))
	if strings.Contains(d.Content, "publish:") {
		t.Errorf("document:\n%s", d.Content)
	}
	a.Items.Discard(d.ID)
	if _, err := a.Items.Publish("01JD8K2Q7XG4M9T3V5W8Y0ZB1A", true); err == nil {
		t.Error("unknown item published")
	}
	// Bookmarks and feeds stay off the website (decision 0112).
	b := must[*Item](t)(a.Items.Create(NewItem{Type: "bookmark", Title: "Go docs"}))
	if _, err := a.Items.Publish(b.ID, true); err == nil {
		t.Error("bookmark published")
	}
	if _, err := a.Items.Publish(b.ID, false); err != nil {
		t.Errorf("unpublishing a bookmark: %v", err)
	}
}

// A website item is published by its status (decision 0127): Publish sets
// it, today (the app's clock: 2026-12-07) when it has no date; a later day
// schedules it; the Website overview counts and lists them.
func TestItemPublishWeb(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	art := must[*Item](t)(a.Items.Create(NewItem{Type: "article", Title: "Runners"}))
	if art.Published || !art.Web || art.Scheduled {
		t.Fatalf("new article %+v", art)
	}
	field := func(it *Item, name string) string {
		for _, f := range it.Fields {
			if f.Name == name {
				return f.Value
			}
		}
		return ""
	}
	it := must[*Item](t)(a.Items.Publish(art.ID, true))
	if !it.Published || field(it, "status") != "published" || field(it, "published") != "2026-12-07" {
		t.Errorf("published %+v", it)
	}
	if strings.Contains(must[*editflow.Draft](t)(a.Items.Edit(art.ID)).Content, "publish: true") {
		t.Error("an article has no globe")
	}
	soon := must[*Item](t)(a.Items.Create(NewItem{Type: "article", Title: "Soon"}))
	it = must[*Item](t)(a.Items.SetWebStatus(soon.ID, "published", "2026-12-20"))
	if it.Published || !it.Scheduled {
		t.Errorf("scheduled %+v", it)
	}
	must[*Item](t)(a.Items.Create(NewItem{Type: "article", Title: "Draft"}))
	for st, want := range map[string]string{"draft": "Draft", "scheduled": "Soon", "published": "Runners"} {
		list := must[[]ItemSummary](t)(a.Items.List(ItemFilter{Type: "article", Status: st}))
		if len(list) != 1 || list[0].Title != want || list[0].Status != st {
			t.Errorf("%s: %+v", st, list)
		}
	}
	ov := must[*WebOverview](t)(a.Items.WebOverview())
	if ov.Today != "2026-12-07" || len(ov.Types) == 0 || ov.Types[0] != (WebTypeCount{Type: "article", Draft: 1, Scheduled: 1, Published: 1}) {
		t.Errorf("overview %+v", ov)
	}
	if len(ov.Scheduled) != 1 || ov.Scheduled[0].Date != "2026-12-20" || len(ov.Drafts) != 1 {
		t.Errorf("overview lists %+v", ov)
	}
	// Articles are left out of All items, like bookmarks (decision 0128).
	for _, s := range must[[]ItemSummary](t)(a.Items.List(ItemFilter{})) {
		if s.Type == "article" {
			t.Errorf("article in All items: %+v", s)
		}
	}
	it = must[*Item](t)(a.Items.Publish(art.ID, false))
	if it.Published || field(it, "status") != "draft" || field(it, "published") != "2026-12-07" {
		t.Errorf("unpublished %+v", it)
	}
	if _, err := a.Items.SetWebStatus(art.ID, "unread", ""); err == nil {
		t.Error("a reading state accepted")
	}
}

// An edit buffer of a deleted item or task does not stay under "Edits in
// progress": deleting in the app drops it, and Drafts drops an unchanged one
// whose object was deleted elsewhere. One with changes stays, so typed text
// is not lost.
func TestDraftsOfDeleted(t *testing.T) {
	e := newEnv(t)
	a, _ := newApp(t, e, nil)
	s := a.Items
	cli := e.cli(t)
	list := must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Work", Holds: []string{"task"}}))
	ids := func() []string {
		out := []string{}
		for _, p := range must[[]editflow.Pending](t)(s.Drafts()) {
			out = append(out, p.ID)
		}
		return out
	}

	inApp := must[*Item](t)(s.Create(NewItem{Type: "note", Title: "Deleted in the app"}))
	byCLI := must[*Item](t)(s.Create(NewItem{Type: "note", Title: "Deleted by the CLI"}))
	changed := must[*Item](t)(s.Create(NewItem{Type: "note", Title: "Changed, then deleted"}))
	kept := must[*Item](t)(s.Create(NewItem{Type: "note", Title: "Still here"}))
	task := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{List: list.Slug, Summary: "Deleted task"}))
	for _, id := range []string{inApp.ID, byCLI.ID, changed.ID, kept.ID} {
		must[*editflow.Draft](t)(s.Edit(id))
	}
	must[*editflow.Draft](t)(a.Tasks.Edit(task.ID))
	if err := s.Keep(changed.ID, "---\ntitle: Changed\n---\n\ntyped text\n"); err != nil {
		t.Fatal(err)
	}
	if got := ids(); len(got) != 5 {
		t.Fatalf("drafts before %v", got)
	}

	if err := s.Delete(inApp.ID); err != nil {
		t.Fatal(err)
	}
	if err := a.Tasks.Delete(task.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{byCLI.ID, changed.ID} {
		if err := cli.Items.Delete(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	got := ids()
	if want := []string{changed.ID, kept.ID}; !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))) {
		t.Errorf("drafts after %v, want %v", got, want)
	}
	for _, id := range []string{inApp.ID, byCLI.ID, task.ID} {
		if a.c.Flow.HasBuffer(id) {
			t.Errorf("buffer of %s still there", id)
		}
	}
}

func TestItemSetTask(t *testing.T) {
	a, rec := newApp(t, newEnv(t), nil)
	s := a.Items
	it := must[*Item](t)(s.Create(NewItem{Type: "note", Title: "List", Body: "Été\r\n\r\n- [ ] a\r\n- [X] b\r\n"}))
	before := outboxSeq(t, a)

	got := must[*Item](t)(s.SetTask(it.ID, it.Updated, 0, true))
	if got.Body != "Été\r\n\r\n- [x] a\r\n- [X] b\r\n" {
		t.Errorf("tick: %q", got.Body)
	}
	if outboxSeq(t, a) <= before || rec.count(EventDataChanged) != 2 {
		t.Errorf("tick not recorded: outbox %d, events %v", outboxSeq(t, a), rec.names())
	}
	// A box already as asked saves nothing.
	seq := outboxSeq(t, a)
	same := must[*Item](t)(s.SetTask(it.ID, got.Updated, 1, true))
	if same.Body != got.Body || outboxSeq(t, a) != seq {
		t.Errorf("no-op saved: %q, outbox %d → %d", same.Body, seq, outboxSeq(t, a))
	}
	// The page's copy is stale: refused, nothing saved.
	if _, err := s.SetTask(it.ID, "2000-01-01T00:00:00Z", 1, false); !errors.Is(err, ErrItemChanged) {
		t.Errorf("stale: err %v", err)
	}
	if _, err := s.SetTask(it.ID, got.Updated, 5, true); err != render.ErrNoTask {
		t.Errorf("missing box: err %v", err)
	}
	if b := must[*Item](t)(s.Get(it.ID)).Body; b != got.Body {
		t.Errorf("changed after refusals: %q", b)
	}
}

func TestHeadingOffsets(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	got := a.Items.HeadingOffsets("# é😀\n\n## Set up\n")
	if got["h-set-up"] != 7 || len(got) != 2 { // # space é 😀(2) and two line ends
		t.Fatalf("%v", got)
	}
}

func TestItemPreviewTask(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	s := a.Items
	text := "---\ntitle: 🌞 Sun\n---\n\n- [x] a\n- [ ] b\n"
	e := must[*TaskEdit](t)(s.PreviewTask(text, 1, true))
	// The offset is in UTF-16 units: the emoji is 4 bytes but 2 units.
	want := strings.Index(text, "[ ]") + 1 - 2 // 4 bytes, 2 units
	if e == nil || e.From != want || e.Insert != "x" {
		t.Errorf("edit %+v, want from %d", e, want)
	}
	if e := must[*TaskEdit](t)(s.PreviewTask(text, 0, true)); e != nil {
		t.Errorf("already ticked: %+v", e)
	}
	if e := must[*TaskEdit](t)(s.PreviewTask(text, 0, false)); e == nil || e.Insert != " " {
		t.Errorf("untick: %+v", e)
	}
	if _, err := s.PreviewTask(text, 2, true); err != render.ErrNoTask {
		t.Errorf("missing box: err %v", err)
	}
}

func TestItemListSortPinned(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	s := a.Items
	b := must[*Item](t)(s.Create(NewItem{Type: "note", Title: "Banana"}))
	must[*Item](t)(s.Create(NewItem{Type: "note", Title: "apple"}))
	must[*Item](t)(s.Create(NewItem{Type: "note", Title: "Cherry"}))
	must[*Item](t)(s.Set(b.ID, []string{"pinned=true"}))
	titles := func(f ItemFilter) string {
		var out []string
		for _, it := range must[[]ItemSummary](t)(s.List(f)) {
			out = append(out, it.Title)
		}
		return strings.Join(out, ",")
	}
	cases := []struct {
		name string
		f    ItemFilter
		want string
	}{
		{"A to Z, case ignored", ItemFilter{Type: "note", Sort: "title"}, "apple,Banana,Cherry"},
		{"Z to A", ItemFilter{Type: "note", Sort: "title-desc"}, "Cherry,Banana,apple"},
		{"pinned on top", ItemFilter{Type: "note", Sort: "title-desc", PinnedFirst: true}, "Banana,Cherry,apple"},
		// The limit counts pinned items only, so an older pinned item is not cut off.
		{"pinned only, limit", ItemFilter{Type: "note", Pinned: true, Sort: "title-desc", Limit: 1}, "Banana"},
	}
	for _, c := range cases {
		if got := titles(c.f); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if _, err := s.List(ItemFilter{Sort: "size"}); err == nil {
		t.Error("bad sort accepted")
	}
}

func TestItemListField(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	p := must[*Item](t)(a.Items.Create(NewItem{Type: "project", Title: "Life"}))
	p = must[*Item](t)(a.Items.Set(p.ID, []string{"sources=https://a.org https://b.org"}))
	for _, f := range p.Fields {
		if f.Name == "sources" {
			if f.Kind != "list" || f.Value != "https://a.org https://b.org" || len(f.Values) != 2 || f.Values[1] != "https://b.org" {
				t.Errorf("sources field %+v", f)
			}
			return
		}
	}
	t.Error("no sources field")
}

func TestPlainLinks(t *testing.T) {
	titles := map[string]string{"01ABCDEFGHJKMNPQRSTVWXYZ012": "Sync design"}
	title := func(ref string) string { return titles[ref] }
	for _, tc := range []struct{ in, want string }{
		{"no links", "no links"},
		{"see [[01ABCDEFGHJKMNPQRSTVWXYZ012]] first", "see Sync design first"},
		{"see [[01ABCDEFGHJKMNPQRSTVWXYZ012|the design]]", "see the design"},
		{"gone [[01ZZZZZZZZZZZZZZZZZZZZZZZZ]]", "gone 01ZZZZZZZZZZZZZZZZZZZZZZZZ"},
		{"[[ 01ABCDEFGHJKMNPQRSTVWXYZ012 |]] and [[a|b]]", "Sync design and b"},
		{"not a link [x] [[", "not a link [x] [["},
	} {
		if got := plainLinks(tc.in, title); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.in, got, tc.want)
		}
	}
	if got := plainLinks("[[x]]", nil); got != "x" {
		t.Errorf("nil title: %q", got)
	}
}

// A list row shows a wikilink as the title of the item it links to.
func TestListExcerptLinks(t *testing.T) {
	e := newEnv(t)
	a, _ := newApp(t, e, nil)
	s := a.Items
	target := must[*Item](t)(s.Create(NewItem{Type: "memo", Title: "Sync design"}))
	must[*Item](t)(s.Create(NewItem{Type: "idea", Title: "Plan", Body: "Read [[" + target.ID + "]] and [[" + target.ID + "|the memo]]."}))
	got := must[[]ItemSummary](t)(s.List(ItemFilter{Type: "idea"}))
	if len(got) != 1 || got[0].Excerpt != "Read Sync design and the memo." {
		t.Errorf("excerpt %+v", got)
	}
}

// A gallery's row shows its text and captions, not its photo lines (decision 0132).
func TestGalleryExcerpt(t *testing.T) {
	it := &model.Item{Type: model.TypeGallery, Title: "Summer",
		Body: "By the lake.\n\n![](attachment:01JD8K2Q7XG4M9T3V5W8Y0ZB1A)\n![At dusk](attachment:01JD8K2Q7XG4M9T3V5W8Y0ZB1B)"}
	if got := excerpt(it, nil); got != "By the lake. At dusk" {
		t.Errorf("excerpt %q", got)
	}
}
