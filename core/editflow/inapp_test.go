package editflow

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"life/core/davdoc"
	"life/core/model"
)

func TestSubmit(t *testing.T) {
	cases := []struct {
		name     string
		edit     func(content string) string
		meantime func(t *testing.T, e *env, it *model.Item) // another change while the draft is open
		outcome  Outcome
		invalid  bool
		check    func(t *testing.T, e *env, it *model.Item, res Result)
	}{
		{name: "unchanged", edit: func(c string) string { return c }, outcome: NoChanges},
		{name: "emptied", edit: func(string) string { return "\n" }, outcome: Aborted},
		{
			name: "title changed", outcome: Saved,
			edit: func(c string) string { return strings.Replace(c, "title: T", "title: New", 1) },
			check: func(t *testing.T, e *env, it *model.Item, res Result) {
				if got, _ := e.s.Get(ctx, it.ID); got.Title != "New" {
					t.Errorf("title %q", got.Title)
				}
			},
		},
		{
			name: "invalid", invalid: true,
			edit: func(c string) string { return strings.Replace(c, "pinned: false", "pinned: maybe", 1) },
		},
		{
			name: "merged with a change made meanwhile", outcome: Saved,
			edit: func(c string) string { return strings.Replace(c, "title: T", "title: Mine", 1) },
			meantime: func(t *testing.T, e *env, it *model.Item) {
				cur, _ := e.s.Get(ctx, it.ID)
				cur.Pinned = true
				if err := e.s.Save(ctx, cur, ""); err != nil {
					t.Fatal(err)
				}
			},
			check: func(t *testing.T, e *env, it *model.Item, res Result) {
				got, _ := e.s.Get(ctx, it.ID)
				if !res.Merged || got.Title != "Mine" || !got.Pinned {
					t.Errorf("merged %v, got %+v", res.Merged, got)
				}
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			it := e.note(t, "T")
			d, err := e.f.Begin(ctx, it)
			if err != nil {
				t.Fatal(err)
			}
			if d.ID != it.ID || d.Changed || !strings.Contains(d.Content, "title: T") {
				t.Fatalf("draft %+v", d)
			}
			if c.meantime != nil {
				c.meantime(t, e, it)
			}
			text := c.edit(d.Content)
			res, err := e.f.Submit(ctx, d.ID, []byte(text))
			if c.invalid {
				var ve *model.ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("err = %v, want a validation error", err)
				}
				// The buffer keeps the submitted text, without an error block.
				again, err := e.f.Draft(d.ID)
				if err != nil || again.Content != text || !again.Changed {
					t.Fatalf("draft after error: %+v %v", again, err)
				}
				return
			}
			if err != nil || res.Outcome != c.outcome {
				t.Fatalf("res %+v err %v", res, err)
			}
			if e.f.HasBuffer(d.ID) {
				t.Error("buffer left behind")
			}
			if c.check != nil {
				c.check(t, e, it, res)
			}
		})
	}
}

func TestSubmitAfterFix(t *testing.T) {
	e := newEnv(t)
	it := e.note(t, "T")
	d, _ := e.f.Begin(ctx, it)
	bad := strings.Replace(d.Content, "pinned: false", "pinned: maybe", 1)
	if _, err := e.f.Submit(ctx, d.ID, []byte(bad)); err == nil {
		t.Fatal("no error")
	}
	res, err := e.f.Submit(ctx, d.ID, []byte(strings.Replace(bad, "pinned: maybe", "pinned: true", 1)))
	if err != nil || res.Outcome != Saved {
		t.Fatalf("res %+v err %v", res, err)
	}
	if got, _ := e.s.Get(ctx, it.ID); !got.Pinned {
		t.Error("not saved")
	}
}

func TestBeginNewAndInProgress(t *testing.T) {
	e := newEnv(t)
	it, _ := e.s.NewItem(model.TypeMemo)
	it.Title = "Draft memo"
	d, err := e.f.BeginNew(it, "")
	if err != nil || !d.New {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err := e.s.Get(ctx, it.ID); err == nil {
		t.Fatal("created before submit")
	}
	if _, err := e.f.BeginNew(it, ""); !errors.Is(err, ErrInProgress) {
		t.Fatalf("second begin: %v", err)
	}
	res, err := e.f.Submit(ctx, d.ID, []byte(strings.Replace(d.Content, "Draft memo", "Final memo", 1)))
	if err != nil || res.Outcome != Saved {
		t.Fatalf("res %+v err %v", res, err)
	}
	if got, err := e.s.Get(ctx, it.ID); err != nil || got.Title != "Final memo" {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestKeep(t *testing.T) {
	e := newEnv(t)
	it := e.note(t, "T")
	d, _ := e.f.Begin(ctx, it)
	text := strings.Replace(d.Content, "body", "half-written", 1)
	if err := e.f.Keep(d.ID, []byte(text)); err != nil {
		t.Fatal(err)
	}
	p := e.pending(t)
	if len(p) != 1 || !p[0].Changed || p[0].InUse != nil {
		t.Fatalf("pending %+v", p)
	}
	again, err := e.f.Draft(d.ID)
	if err != nil || again.Content != text {
		t.Fatalf("%+v %v", again, err)
	}
	if got, _ := e.s.Get(ctx, it.ID); got.Body != "body" {
		t.Error("Keep saved the item")
	}
}

func TestSubmitDav(t *testing.T) {
	e, ds := newDavEnv(t)
	o := talk(t, ds)
	d, err := e.f.BeginDav(ctx, o)
	if err != nil || d.Kind != davdoc.Event {
		t.Fatalf("%+v %v", d, err)
	}
	res, err := e.f.Submit(ctx, d.ID, []byte(strings.Replace(d.Content, "summary: Talk", "summary: Keynote", 1)))
	if err != nil || res.Outcome != Saved {
		t.Fatalf("res %+v err %v", res, err)
	}
	got := davGet(t, ds, o.ID)
	if changed := strings.Join(linesNotIn(got.Raw, o.Raw), "\n"); !strings.Contains(changed, "SUMMARY:Keynote") ||
		strings.Contains(changed, "LOCATION") {
		t.Errorf("changed lines:\n%s", changed)
	}

	nd, err := e.f.BeginNewDav(ctx, davdoc.Task, "", davdoc.Fields{Summary: str("Buy milk")})
	if err != nil || !nd.New {
		t.Fatalf("%+v %v", nd, err)
	}
	if res, err := e.f.Submit(ctx, nd.ID, []byte(strings.Replace(nd.Content, "Buy milk", "Buy oat milk", 1))); err != nil ||
		res.Object == nil || res.Object.Summary == nil || *res.Object.Summary != "Buy oat milk" {
		t.Fatalf("res %+v err %v", res, err)
	}
}

// setOwner rewrites a buffer's owner, as another process would have.
func setOwner(t *testing.T, e *env, id string, o *Owner) {
	t.Helper()
	sc, _, err := e.f.Buffers.read(id)
	if err != nil {
		t.Fatal(err)
	}
	sc.Owner = o
	if err := e.f.Buffers.writeSidecar(sc); err != nil {
		t.Fatal(err)
	}
}

// deadPID returns the ID of a process that has exited.
func deadPID(t *testing.T) int {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

func TestOwner(t *testing.T) {
	cases := []struct {
		name  string
		owner func(t *testing.T) *Owner
		inUse bool
	}{
		{name: "another running process", inUse: true,
			owner: func(*testing.T) *Owner { return &Owner{PID: os.Getppid(), Program: "life-desktop"} }},
		{name: "a process that is gone",
			owner: func(t *testing.T) *Owner { return &Owner{PID: deadPID(t), Program: "life-desktop"} }},
		{name: "no owner (buffer from before M5)", owner: func(*testing.T) *Owner { return nil }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			it := e.note(t, "T")
			d, _ := e.f.Begin(ctx, it)
			setOwner(t, e, d.ID, c.owner(t))
			p := e.pending(t)
			if len(p) != 1 || (p[0].InUse != nil) != c.inUse {
				t.Fatalf("pending %+v", p)
			}
			ops := []struct {
				name string
				op   func() error
			}{
				{"Draft", func() error { _, err := e.f.Draft(d.ID); return err }},
				{"Keep", func() error { return e.f.Keep(d.ID, []byte(d.Content)) }},
				{"Discard", func() error { return e.f.Discard(d.ID) }}, // last: it removes the buffer
			}
			for _, o := range ops {
				name, op := o.name, o.op
				err := op()
				var iu *ErrInUse
				if errors.As(err, &iu) != c.inUse {
					t.Errorf("%s: err = %v", name, err)
				}
				if c.inUse {
					continue
				}
				if err != nil {
					t.Errorf("%s: %v", name, err)
				}
				if name == "Discard" {
					break
				}
				// Claimed: this process owns it now.
				sc, _, _ := e.f.Buffers.read(d.ID)
				if sc == nil || sc.Owner == nil || sc.Owner.PID != os.Getpid() {
					t.Errorf("%s: owner %+v", name, sc)
				}
			}
		})
	}
}
