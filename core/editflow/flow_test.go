package editflow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"life/core/items"
	"life/core/model"
	"life/core/store"
)

// When LIFE_FAKE_EDITOR is set, the test binary acts as an editor: it
// replaces the text in LIFE_FAKE_FROM with LIFE_FAKE_TO in the file named by
// its last argument.
func TestMain(m *testing.M) {
	if os.Getenv("LIFE_FAKE_EDITOR") == "1" {
		path := os.Args[len(os.Args)-1]
		b, err := os.ReadFile(path)
		if err == nil {
			b = []byte(strings.Replace(string(b), os.Getenv("LIFE_FAKE_FROM"), os.Getenv("LIFE_FAKE_TO"), 1))
			err = os.WriteFile(path, b, 0o600)
		}
		if err != nil {
			os.Stderr.WriteString(err.Error())
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

var ctx = context.Background()

type env struct {
	s        *items.Service
	f        *Flow
	warnings []string
	edits    []func(path string) error // one per editor run
	runs     int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	e := &env{s: items.New(db, "inbox")}
	e.f = &Flow{Items: e.s, Buffers: Buffers{Dir: filepath.Join(t.TempDir(), "edits")}, Location: time.UTC,
		Warn: func(w string) { e.warnings = append(e.warnings, w) }}
	e.f.RunEditor = func(_ context.Context, path string) error {
		if e.runs >= len(e.edits) {
			t.Fatalf("editor opened %d times, script has %d steps", e.runs+1, len(e.edits))
		}
		e.runs++
		return e.edits[e.runs-1](path)
	}
	return e
}

func replace(from, to string) func(string) error {
	return func(path string) error {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !strings.Contains(string(b), from) {
			return errors.New("fake editor: " + from + " not in buffer:\n" + string(b))
		}
		return os.WriteFile(path, []byte(strings.Replace(string(b), from, to, 1)), 0o600)
	}
}

func noop(string) error { return nil }

func (e *env) note(t *testing.T, title string) *model.Item {
	t.Helper()
	it, _ := e.s.NewItem(model.TypeNote)
	it.Title, it.Body = title, "body"
	if err := e.s.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	return it
}

func (e *env) pending(t *testing.T) []Pending {
	t.Helper()
	p, err := e.f.Buffers.List()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestEditSaves(t *testing.T) {
	e := newEnv(t)
	it := e.note(t, "Old title")
	e.edits = []func(string) error{func(p string) error {
		if err := replace("title: Old title", "title: New title")(p); err != nil {
			return err
		}
		return replace("body", "new body [["+it.ID+"]]")(p)
	}}
	res, err := e.f.Edit(ctx, it)
	if err != nil || res.Outcome != Saved {
		t.Fatalf("res %v err %v", res, err)
	}
	got, _ := e.s.Get(ctx, it.ID)
	if got.Title != "New title" || !strings.HasPrefix(got.Body, "new body") || !got.Updated.After(it.Updated.Time) {
		t.Errorf("got %+v", got)
	}
	if len(e.pending(t)) != 0 {
		t.Error("buffer left behind")
	}
}

func TestEditNoChanges(t *testing.T) {
	e := newEnv(t)
	it := e.note(t, "T")
	ob, _ := e.s.DB.Outbox(ctx)
	e.edits = []func(string) error{noop}
	res, err := e.f.Edit(ctx, it)
	if err != nil || res.Outcome != NoChanges {
		t.Fatalf("res %v err %v", res, err)
	}
	ob2, _ := e.s.DB.Outbox(ctx)
	if len(ob2) != len(ob) || ob2[len(ob2)-1].OpID != ob[len(ob)-1].OpID {
		t.Error("unchanged edit wrote to the outbox")
	}
	if len(e.pending(t)) != 0 {
		t.Error("buffer left behind")
	}
}

func TestEditEmptyAborts(t *testing.T) {
	e := newEnv(t)
	it := e.note(t, "T")
	e.edits = []func(string) error{func(p string) error { return os.WriteFile(p, []byte("\n"), 0o600) }}
	res, err := e.f.Edit(ctx, it)
	if err != nil || res.Outcome != Aborted {
		t.Fatalf("res %v err %v", res, err)
	}
	if got, _ := e.s.Get(ctx, it.ID); got.Title != "T" {
		t.Error("item changed")
	}
}

func TestEditInvalidThenFixed(t *testing.T) {
	e := newEnv(t)
	it := e.note(t, "T")
	var second string
	e.edits = []func(string) error{
		replace("pinned: false", "pinned: maybe"),
		func(p string) error {
			b, _ := os.ReadFile(p)
			second = string(b)
			return replace("pinned: maybe", "pinned: true")(p)
		},
	}
	res, err := e.f.Edit(ctx, it)
	if err != nil || res.Outcome != Saved {
		t.Fatalf("res %v err %v", res, err)
	}
	if !strings.HasPrefix(second, "# life: pinned: line ") || !strings.Contains(second, "\n\n---\n") {
		t.Errorf("second open:\n%s", second)
	}
	if got, _ := e.s.Get(ctx, it.ID); !got.Pinned {
		t.Error("not saved")
	}
}

func TestEditValidationErrors(t *testing.T) {
	cases := map[string]func(string) error{
		"title removed":    replace("title: T", "title: \"\""),
		"unknown notebook": replace("collection: inbox", "collection: nowhere"),
		"bad status value": replace("source: null", "source: not a url"),
	}
	for name, bad := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			it := e.note(t, "T")
			// Second run: the user leaves the buffer as shown; the flow stops.
			e.edits = []func(string) error{bad, noop}
			_, err := e.f.Edit(ctx, it)
			var ve *model.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("err = %v, want validation error", err)
			}
			if p := e.pending(t); len(p) != 1 || !p[0].Changed {
				t.Errorf("pending = %+v, want the buffer kept", p)
			}
		})
	}
}

func TestEditRestoresReadOnly(t *testing.T) {
	e := newEnv(t)
	it := e.note(t, "T")
	it2, _ := e.s.Get(ctx, it.ID)
	e.edits = []func(string) error{func(p string) error {
		b, _ := os.ReadFile(p)
		s := string(b)
		s = strings.Replace(s, "id: "+it.ID, "id: "+model.NewID(), 1)
		s = strings.Replace(s, "type: note", "type: idea", 1)
		s = strings.Replace(s, "source: null", "source: https://example.com", 1)
		s = strings.Replace(s, "rev: 0", "rev: 7", 1)
		s = strings.Replace(s, "created: 2", "created: 1", 1)
		s = strings.Replace(s, "title: T", "title: T2", 1)
		return os.WriteFile(p, []byte(s), 0o600)
	}}
	res, err := e.f.Edit(ctx, it2)
	if err != nil || res.Outcome != Saved {
		t.Fatalf("res %v err %v", res, err)
	}
	got, _ := e.s.Get(ctx, it.ID)
	if got.Type != model.TypeNote || got.Rev != 0 || !got.Created.Equal(it.Created.Time) || got.Title != "T2" {
		t.Errorf("got %+v", got)
	}
	if src := got.Meta.(*model.NoteMeta).Source; src != "https://example.com" {
		t.Errorf("source = %q (lost through the type restore)", src)
	}
	joined := strings.Join(e.warnings, "\n")
	for _, k := range []string{"id is read-only", "type is read-only", "convert", "rev is read-only", "created is read-only"} {
		if !strings.Contains(joined, k) {
			t.Errorf("warnings %q lack %q", joined, k)
		}
	}
}

// Step 7: the item changes while the editor is open (another command or a
// sync). The edit is merged with the rendered version as base.
func TestEditMergesConcurrentChange(t *testing.T) {
	e := newEnv(t)
	it := e.note(t, "T")
	it.Body = "one\ntwo\nthree"
	if err := e.s.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	e.edits = []func(string) error{func(p string) error {
		other, _ := e.s.Get(ctx, it.ID)
		other.Body = "one\ntwo\nTHREE"
		other.Tags = []string{"elsewhere"}
		if err := e.s.Save(ctx, other, ""); err != nil {
			return err
		}
		if err := replace("title: T", "title: Mine")(p); err != nil {
			return err
		}
		return replace("one\n", "ONE\n")(p)
	}}
	res, err := e.f.Edit(ctx, it)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Merged || len(res.Conflicts) != 0 || res.ConflictCopy != nil {
		t.Errorf("result %+v", res)
	}
	got, _ := e.s.Get(ctx, it.ID)
	if got.Title != "Mine" || got.Body != "ONE\ntwo\nTHREE" || len(got.Tags) != 1 || got.Tags[0] != "elsewhere" {
		t.Errorf("merged %q %q %v", got.Title, got.Body, got.Tags)
	}
	if len(e.pending(t)) != 0 {
		t.Error("buffer kept after a merge")
	}
}

func TestEditMergeConflicts(t *testing.T) {
	e := newEnv(t)
	e.f.Device = "laptop"
	it := e.note(t, "T")
	it.Body = "line"
	e.s.Save(ctx, it, "")
	e.edits = []func(string) error{func(p string) error {
		other, _ := e.s.Get(ctx, it.ID)
		other.Title, other.Body = "Theirs", "their line"
		if err := e.s.Save(ctx, other, ""); err != nil {
			return err
		}
		if err := replace("title: T", "title: Mine")(p); err != nil {
			return err
		}
		return replace("\nline", "\nmy line")(p)
	}}
	res, err := e.f.Edit(ctx, it)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Conflicts) != 1 || res.Conflicts[0].Field != "title" || res.ConflictCopy == nil {
		t.Fatalf("result %+v", res)
	}
	got, _ := e.s.Get(ctx, it.ID)
	if got.Title != "Theirs" || got.Body != "their line" {
		t.Errorf("original %q %q: the other change wins", got.Title, got.Body)
	}
	cp, _ := e.s.Get(ctx, res.ConflictCopy.ID)
	if cp == nil || cp.Body != "my line" || !strings.Contains(cp.Title, "(conflict laptop ") {
		t.Errorf("copy %+v", cp)
	}
	cs, _ := e.s.DB.Conflicts(ctx, false)
	if len(cs) != 1 || !strings.Contains(string(cs[0].LosingVersion), "Mine") {
		t.Errorf("conflicts %+v", cs)
	}
}

// Deleted while being edited: the edit wins and the item comes back.
func TestEditRestoresDeletedItem(t *testing.T) {
	e := newEnv(t)
	it := e.note(t, "T")
	e.edits = []func(string) error{func(p string) error {
		if err := e.s.Delete(ctx, it.ID); err != nil {
			return err
		}
		return replace("title: T", "title: Mine")(p)
	}}
	if _, err := e.f.Edit(ctx, it); err != nil {
		t.Fatal(err)
	}
	if got, err := e.s.Get(ctx, it.ID); err != nil || got.Title != "Mine" {
		t.Errorf("item %+v %v", got, err)
	}
	if !strings.Contains(strings.Join(e.warnings, "\n"), "restored") {
		t.Errorf("warnings %v", e.warnings)
	}
}

func TestEditorFailureThenRecover(t *testing.T) {
	e := newEnv(t)
	it := e.note(t, "T")
	e.edits = []func(string) error{func(p string) error {
		replace("title: T", "title: Saved before the crash")(p)
		return errors.New("signal: killed")
	}}
	_, err := e.f.Edit(ctx, it)
	var ee *ErrEditor
	if !errors.As(err, &ee) {
		t.Fatalf("err = %v, want ErrEditor", err)
	}
	if _, err := e.f.Edit(ctx, it); !errors.Is(err, ErrInProgress) {
		t.Errorf("second edit: %v, want ErrInProgress", err)
	}
	res, err := e.f.Apply(ctx, it.ID)
	if err != nil || res.Outcome != Saved {
		t.Fatalf("apply: %v %v", res, err)
	}
	if got, _ := e.s.Get(ctx, it.ID); got.Title != "Saved before the crash" {
		t.Errorf("title %q", got.Title)
	}
}

func TestResume(t *testing.T) {
	e := newEnv(t)
	it := e.note(t, "T")
	e.edits = []func(string) error{
		func(string) error { return errors.New("crash") },
		replace("title: T", "title: Resumed"),
	}
	e.f.Edit(ctx, it)
	res, err := e.f.Resume(ctx, it.ID)
	if err != nil || res.Outcome != Saved || res.Item.Title != "Resumed" {
		t.Fatalf("resume: %+v %v", res, err)
	}
}

func TestNew(t *testing.T) {
	e := newEnv(t)
	it, _ := e.s.NewItem(model.TypeIdea)
	e.edits = []func(string) error{replace(`title: ""`, "title: Fresh idea")}
	res, err := e.f.New(ctx, it, "")
	if err != nil || res.Outcome != Saved {
		t.Fatalf("res %v err %v", res, err)
	}
	got, err := e.s.Get(ctx, it.ID)
	if err != nil || got.Title != "Fresh idea" || got.Meta.(*model.IdeaMeta).Status != model.IdeaSeed {
		t.Errorf("got %+v %v", got, err)
	}

	unchanged, _ := e.s.NewItem(model.TypeNote)
	e.edits, e.runs = []func(string) error{noop}, 0
	res, err = e.f.New(ctx, unchanged, "")
	if err != nil || res.Outcome != NoChanges {
		t.Fatalf("unchanged new: %v %v", res, err)
	}
	if _, err := e.s.Get(ctx, unchanged.ID); !errors.Is(err, items.ErrNotFound) {
		t.Error("unchanged new item was created")
	}
}

func TestRealEditorCommand(t *testing.T) {
	e := newEnv(t)
	e.f.RunEditor = nil
	it := e.note(t, "Before")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	e.f.Editor = "'" + exe + "'"
	if runtime.GOOS == "windows" {
		e.f.Editor = exe
	}
	t.Setenv("LIFE_FAKE_EDITOR", "1")
	t.Setenv("LIFE_FAKE_FROM", "title: Before")
	t.Setenv("LIFE_FAKE_TO", "title: After")
	res, err := e.f.Edit(ctx, it)
	if err != nil || res.Outcome != Saved || res.Item.Title != "After" {
		t.Fatalf("res %+v err %v", res, err)
	}

	e.f.Editor = "false"
	if runtime.GOOS == "windows" {
		t.Skip("no 'false' command on Windows")
	}
	got, _ := e.s.Get(ctx, it.ID)
	if _, err := e.f.Edit(ctx, got); !errors.As(err, new(*ErrEditor)) {
		t.Errorf("failing editor: %v", err)
	}
}

// A change saved during the edit that leaves rev and updated as they were
// (same millisecond, or a clock that went back) is still merged, not
// overwritten.
func TestEditMergesChangeWithSameUpdated(t *testing.T) {
	e := newEnv(t)
	it := e.note(t, "T")
	frozen := it.Updated
	e.s.Now = func() model.Timestamp { return frozen }
	e.edits = []func(string) error{func(p string) error {
		other, _ := e.s.Get(ctx, it.ID)
		other.Pinned = true
		if err := e.s.Save(ctx, other, ""); err != nil {
			return err
		}
		if again, _ := e.s.Get(ctx, it.ID); !again.Updated.Equal(frozen.Time) || again.Rev != it.Rev {
			return errors.New("test setup: updated or rev moved")
		}
		return replace("title: T", "title: Mine")(p)
	}}
	res, err := e.f.Edit(ctx, it)
	if err != nil || !res.Merged {
		t.Fatalf("res %+v err %v", res, err)
	}
	got, _ := e.s.Get(ctx, it.ID)
	if got.Title != "Mine" || !got.Pinned {
		t.Errorf("got title %q pinned %v: the other change was lost", got.Title, got.Pinned)
	}
}
