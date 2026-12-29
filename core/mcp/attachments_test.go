package mcp

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"life/core/client"
	"life/core/items"
	"life/core/model"
)

// The values are made up.
const vaultJSON = `{
  "username": "life",
  "password": "hunter2",
  "connection_url": "postgresql://life:hunter2@db:5432/life"
}
`

type attachFixture struct {
	c      *client.Client
	cs     *sdk.ClientSession
	note   *model.Item
	vault  *model.Attachment // linked
	loose  *model.Attachment // not linked
	png    *model.Attachment
	writes int
}

func newAttachFixture(t *testing.T) *attachFixture {
	t.Helper()
	f := &attachFixture{c: openClient(t)}
	it, slug, err := f.c.NewItem(model.TypeNote)
	if err != nil {
		t.Fatal(err)
	}
	it.Title, it.Body = "OpenBao", "Before.\n"
	if err := f.c.Items.Save(ctx, it, slug); err != nil {
		t.Fatal(err)
	}
	add := func(name, data string, link bool) *model.Attachment {
		a, err := f.c.Items.Attach(ctx, it.ID, name, strings.NewReader(data), link)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	f.vault = add("postgres.json", vaultJSON, true)
	f.loose = add("policy.hcl", "path \"kv/*\" {}\n", false)
	f.png = add("map.png", "\x89PNG\r\n\x1a\n\x00\x01", true)
	if f.note, err = f.c.DB.Item(ctx, it.ID); err != nil {
		t.Fatal(err)
	}
	f.cs = connect(t, f.c, Options{Toolsets: []string{"attachments", "notes"}, Wrote: func() { f.writes++ }})
	return f
}

func (f *attachFixture) body(t *testing.T) string {
	t.Helper()
	it, err := f.c.DB.Item(ctx, f.note.ID)
	if err != nil {
		t.Fatal(err)
	}
	return it.Body
}

func (f *attachFixture) content(t *testing.T, id string) string {
	t.Helper()
	a, err := f.c.DB.Attachment(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(f.c.Blobs.Path(a.SHA256))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNoteGetListsAttachments(t *testing.T) {
	f := newAttachFixture(t)
	var out itemFull
	decode(t, f.cs, "note_get", map[string]any{"ref": f.note.ID}, &out)
	if len(out.Attachments) != 3 {
		t.Fatalf("attachments %+v", out.Attachments)
	}
	a := out.Attachments[0]
	if a.ID != f.vault.ID || a.Name != "postgres.json" || a.MIME != "application/json" || a.Size != int64(len(vaultJSON)) || a.Created == "" || !a.Referenced {
		t.Errorf("first %+v", a)
	}
	if out.Attachments[1].Referenced || !out.Attachments[2].Referenced {
		t.Errorf("referenced: %+v", out.Attachments)
	}
}

func TestAttachmentsList(t *testing.T) {
	f := newAttachFixture(t)
	names := func(o attachmentsListOutput) string {
		var s []string
		for _, a := range o.Attachments {
			s = append(s, a.Name)
		}
		return strings.Join(s, " ")
	}
	for _, tt := range []struct {
		name string
		args map[string]any
		want string
		more bool
	}{
		{"all, newest first", map[string]any{}, "map.png policy.hcl postgres.json", false},
		{"one item", map[string]any{"ref": f.note.ID}, "postgres.json policy.hcl map.png", false},
		{"by title", map[string]any{"ref": "openbao", "limit": 1}, "postgres.json", true},
		{"leftovers", map[string]any{"unreferenced": true}, "policy.hcl", false},
		{"leftovers, limit", map[string]any{"unreferenced": true, "limit": 1}, "policy.hcl", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out attachmentsListOutput
			decode(t, f.cs, "attachments_list", tt.args, &out)
			if names(out) != tt.want || out.More != tt.more {
				t.Errorf("got %q more %v, want %q more %v", names(out), out.More, tt.want, tt.more)
			}
		})
	}
	// The files of a deleted item are leftovers too.
	if err := f.c.Items.Delete(ctx, f.note.ID); err != nil {
		t.Fatal(err)
	}
	var out attachmentsListOutput
	decode(t, f.cs, "attachments_list", map[string]any{"unreferenced": true}, &out)
	if len(out.Attachments) != 3 || !out.Attachments[0].Item.Deleted {
		t.Errorf("after deleting the item: %+v", out)
	}
}

func TestAttachmentGet(t *testing.T) {
	f := newAttachFixture(t)
	var out attachmentGetOutput
	decode(t, f.cs, "attachment_get", map[string]any{"id": f.vault.ID}, &out)
	if strings.Contains(out.Text, "hunter2") || out.Hidden != 2 || !strings.Contains(out.Text, `"password": "⟦secret 1⟧"`) || !strings.Contains(out.Text, "life:⟦secret 2⟧@db") {
		t.Errorf("hidden %d: %s", out.Hidden, out.Text)
	}
	if out.Name != "postgres.json" || out.Item.ID != f.note.ID || out.Item.Title != "OpenBao" || !out.Referenced {
		t.Errorf("details %+v", out.ownedAttachment)
	}
	out = attachmentGetOutput{}
	decode(t, f.cs, "attachment_get", map[string]any{"id": f.vault.ID, "reveal": true}, &out)
	if out.Text != vaultJSON || out.Hidden != 0 {
		t.Errorf("revealed %d: %s", out.Hidden, out.Text)
	}

	// In parts.
	var got strings.Builder
	for off := 0; ; {
		var p attachmentGetOutput
		decode(t, f.cs, "attachment_get", map[string]any{"id": f.vault.ID, "reveal": true, "offset": off, "max_chars": 40}, &p)
		got.WriteString(p.Text)
		if !p.Truncated {
			break
		}
		off = p.NextOffset
	}
	if got.String() != vaultJSON {
		t.Errorf("parts %q", got.String())
	}

	out = attachmentGetOutput{}
	decode(t, f.cs, "attachment_get", map[string]any{"id": f.png.ID}, &out)
	if out.Text != "" || !strings.Contains(out.Note, "not a text file") || out.MIME != "image/png" {
		t.Errorf("binary: %+v", out)
	}
	if err := f.c.Blobs.Remove(f.vault.SHA256); err != nil {
		t.Fatal(err)
	}
	out = attachmentGetOutput{}
	decode(t, f.cs, "attachment_get", map[string]any{"id": f.vault.ID}, &out)
	if !strings.Contains(out.Note, "life attachment get "+f.vault.ID) {
		t.Errorf("not here: %+v", out)
	}
	for _, tt := range []struct{ id, want string }{{f.vault.ID[:8], "full ID"}, {model.NewID(), "deleted, or replaced"}} {
		if got := fails(t, f.cs, "attachment_get", map[string]any{"id": tt.id}); !strings.Contains(got, tt.want) {
			t.Errorf("%s: %q", tt.id, got)
		}
	}
}

func TestAttachmentsSearch(t *testing.T) {
	f := newAttachFixture(t)
	for _, tt := range []struct{ query, name, snippet string }{
		{"POSTGRES.json", "postgres.json", ""},
		{"username", "postgres.json", `"username": "life",`},
		{"kv/*", "policy.hcl", `path "kv/*" {}`},
		{"hunter2", "", ""}, // a hidden value is not found
		{"db:5432", "postgres.json", `"connection_url": "postgresql://life:⟦secret 2⟧@db:5432/life"`},
		{"nothing", "", ""},
	} {
		t.Run(tt.query, func(t *testing.T) {
			var out attachmentsSearchOutput
			decode(t, f.cs, "attachments_search", map[string]any{"query": tt.query}, &out)
			if tt.name == "" {
				if len(out.Results) != 0 {
					t.Fatalf("results %+v", out.Results)
				}
				return
			}
			if len(out.Results) != 1 || out.Results[0].Name != tt.name || out.Results[0].Snippet != tt.snippet {
				t.Fatalf("results %+v", out.Results)
			}
		})
	}
	f.c.Blobs.Remove(f.loose.SHA256)
	f.c.Blobs.Remove(f.png.SHA256)
	var out attachmentsSearchOutput
	decode(t, f.cs, "attachments_search", map[string]any{"query": "policy"}, &out)
	if len(out.Results) != 1 || !out.Results[0].InName || out.NotHere != 1 {
		t.Errorf("without the files: %+v", out)
	}
}

// The case the toolset was made for: a password replaced without entering
// the conversation, the links kept, the old content gone.
func TestAttachmentUpdateReplacesAHiddenPassword(t *testing.T) {
	f := newAttachFixture(t)
	res := call(t, f.cs, "attachment_update", map[string]any{"id": f.vault.ID, "edits": []map[string]any{
		{"old": "⟦secret 1⟧", "new": "changeme"},
		{"old": "life:⟦secret 2⟧@", "new": "life:changeme@"},
	}})
	raw, _ := json.Marshal(res)
	if res.IsError || strings.Contains(string(raw), "hunter2") {
		t.Fatalf("result %s", raw)
	}
	var out attachmentUpdateOutput
	b, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if got := f.content(t, out.ID); got != strings.ReplaceAll(vaultJSON, "hunter2", "changeme") {
		t.Errorf("content %s", got)
	}
	if out.ID == f.vault.ID || out.Replaced != f.vault.ID || !out.Referenced || out.Name != "postgres.json" {
		t.Errorf("output %+v", out)
	}
	if body := f.body(t); strings.Contains(body, f.vault.ID) || !strings.Contains(body, out.Reference) {
		t.Errorf("body %q", body)
	}
	if ok, _ := f.c.Blobs.Has(f.vault.SHA256); ok || !out.FileRemoved {
		t.Error("the old content is still on this device")
	}
	if len(out.MayRemainIn) != 1 || !strings.Contains(out.MayRemainIn[0], "backups") { // never synced
		t.Errorf("may remain in %q", out.MayRemainIn)
	}
	it, _ := f.c.DB.Item(ctx, f.note.ID)
	if out.Item.Updated != it.Updated.String() {
		t.Error("want the item's new updated value")
	}
	if f.writes != 1 {
		t.Errorf("%d writes", f.writes)
	}
	ob, _ := f.c.DB.Outbox(ctx)
	last := map[string]model.Op{}
	for _, o := range ob {
		last[o.EntityID] = o.Op
	}
	if last[f.vault.ID] != model.OpDelete || last[out.ID] != model.OpPut || last[f.note.ID] != model.OpPut {
		t.Errorf("outbox %v", last)
	}
	// The old ID is stale now.
	if got := fails(t, f.cs, "attachment_update", map[string]any{"id": f.vault.ID, "content": "x"}); !strings.Contains(got, "replaced by a new one") {
		t.Errorf("stale: %q", got)
	}
}

func TestAttachmentUpdate(t *testing.T) {
	f := newAttachFixture(t)
	id := f.vault.ID
	update := func(args map[string]any) attachmentUpdateOutput {
		t.Helper()
		var out attachmentUpdateOutput
		args["id"] = id
		decode(t, f.cs, "attachment_update", args, &out)
		id = out.ID
		return out
	}
	// The whole content; a placeholder left in keeps its value.
	update(map[string]any{"content": "password: ⟦secret 1⟧\nuser: me\n"})
	if got := f.content(t, id); got != "password: hunter2\nuser: me\n" {
		t.Errorf("content %q", got)
	}
	// A plain edit, then only a name: the content is shared, then the same.
	update(map[string]any{"edits": []map[string]any{{"old": "me", "new": "you"}}})
	out := update(map[string]any{"name": "renamed.yaml"})
	if got := f.content(t, id); got != "password: hunter2\nuser: you\n" || out.Name != "renamed.yaml" {
		t.Errorf("%s: %q", out.Name, got)
	}
	if out.FileRemoved || len(out.SameContent) != 1 {
		t.Errorf("after a rename: %+v", out.removal)
	}
	// A binary file can be renamed, not changed.
	var png attachmentUpdateOutput
	decode(t, f.cs, "attachment_update", map[string]any{"id": f.png.ID, "name": "plan.png"}, &png)
	if png.Name != "plan.png" || png.MIME != "image/png" {
		t.Errorf("png %+v", png)
	}

	for _, tt := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"nothing", map[string]any{"id": id}, "nothing to change"},
		{"the same", map[string]any{"id": id, "content": "password: hunter2\nuser: you\n"}, "like this already"},
		{"both", map[string]any{"id": id, "content": "x", "edits": []map[string]any{{"old": "a", "new": "b"}}}, "not both"},
		{"not found", map[string]any{"id": id, "edits": []map[string]any{{"old": "zzz", "new": "b"}}}, "old occurs 0 times"},
		{"no such secret", map[string]any{"id": id, "content": "⟦secret 7⟧"}, "stands for no hidden value"},
		{"binary", map[string]any{"id": png.ID, "content": "x"}, "not a text file"},
		{"bad name", map[string]any{"id": id, "name": "../x"}, "filename"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := fails(t, f.cs, "attachment_update", tt.args); !strings.Contains(got, tt.want) {
				t.Errorf("error %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAttachmentCreateAndDelete(t *testing.T) {
	f := newAttachFixture(t)
	var made attachmentWriteOutput
	decode(t, f.cs, "attachment_create", map[string]any{"ref": f.note.ID, "name": "a.txt", "content": "hello"}, &made)
	if made.Referenced || made.Reference != "{{< attachment "+made.ID+" >}}" || f.content(t, made.ID) != "hello" {
		t.Errorf("created %+v", made)
	}
	var linked attachmentWriteOutput
	decode(t, f.cs, "attachment_create", map[string]any{"ref": f.note.ID, "name": "b.txt", "content": "hello", "link": true}, &linked)
	if !linked.Referenced || !strings.Contains(f.body(t), linked.ID) {
		t.Errorf("linked %+v", linked)
	}
	for name, args := range map[string]map[string]any{
		"filename":     {"ref": f.note.ID, "name": "a/b.txt", "content": "x"},
		"hidden value": {"ref": f.note.ID, "name": "b.txt", "content": "⟦secret 1⟧"},
	} {
		if got := fails(t, f.cs, "attachment_create", args); !strings.Contains(got, name) {
			t.Errorf("error %q, want %q", got, name)
		}
	}

	var del attachmentDeleteOutput
	decode(t, f.cs, "attachment_delete", map[string]any{"id": linked.ID}, &del)
	if !del.Deleted || del.FileRemoved || len(del.SameContent) != 1 || del.SameContent[0] != made.ID {
		t.Errorf("same content: %+v", del)
	}
	if strings.Contains(f.body(t), linked.ID) {
		t.Error("the link stayed")
	}

	// Synced before, and linked from another item.
	other, slug, _ := f.c.NewItem(model.TypeNote)
	other.Title, other.Body = "Other", "See [it](attachment:"+f.vault.ID+").\n"
	if err := f.c.Items.Save(ctx, other, slug); err != nil {
		t.Fatal(err)
	}
	ob, _ := f.c.DB.Outbox(ctx)
	for _, o := range ob {
		if o.EntityID == f.vault.ID {
			f.c.DB.MarkAttempt(ctx, []string{o.OpID})
		}
	}
	del = attachmentDeleteOutput{}
	decode(t, f.cs, "attachment_delete", map[string]any{"id": f.vault.ID}, &del)
	if len(del.LinksIn) != 1 || del.LinksIn[0] != other.ID {
		t.Errorf("links in %v", del.LinksIn)
	}
	if del.FileRemoved || len(del.MayRemainIn) != 4 { // its put is not settled: the file goes with the next sync
		t.Errorf("after a sync: %+v", del.removal)
	}
	if got := fails(t, f.cs, "attachment_delete", map[string]any{"id": f.vault.ID}); !strings.Contains(got, "no attachment") {
		t.Errorf("twice: %q", got)
	}
}

func TestAttachmentUpdateLeavesBoardsAlone(t *testing.T) {
	f := newAttachFixture(t)
	it, slug, _ := f.c.NewItem(model.TypeNote)
	it.Title = "Board"
	it.Extra = map[string]any{"board": true}
	if err := f.c.Items.Save(ctx, it, slug); err != nil {
		t.Fatal(err)
	}
	if !items.IsBoard(it) {
		t.Fatal("not a board")
	}
	a, err := f.c.Items.SaveBoard(ctx, it.ID, []byte("<svg/>"), "")
	if err != nil {
		t.Fatal(err)
	}
	if got := fails(t, f.cs, "attachment_update", map[string]any{"id": a.ID, "content": "x"}); !strings.Contains(got, "whiteboard") {
		t.Errorf("error %q", got)
	}
}

func TestAttachmentToolsAccess(t *testing.T) {
	es, err := Tools(Options{Toolsets: []string{"attachments"}})
	if err != nil {
		t.Fatal(err)
	}
	want := "attachments/attachments_list:read attachments/attachments_search:read attachments/attachment_get:read " +
		"attachments/attachment_create:write attachments/attachment_update:destructive attachments/attachment_delete:destructive"
	if names(es) != want {
		t.Errorf("tools %q", names(es))
	}
	f := newAttachFixture(t)
	ro := connect(t, f.c, Options{Toolsets: []string{"attachments"}, ReadOnly: true})
	l, err := ro.ListTools(ctx, nil)
	if err != nil || len(l.Tools) != 3 {
		t.Fatalf("read only: %d tools, %v", len(l.Tools), err)
	}
	all, _ := f.cs.ListTools(ctx, nil)
	for _, tool := range all.Tools {
		want := tool.Name == "attachment_update" || tool.Name == "attachment_delete"
		if got := tool.Annotations.DestructiveHint != nil && *tool.Annotations.DestructiveHint; got != want {
			t.Errorf("%s destructive %v", tool.Name, got)
		}
	}
}
