package editflow

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"life/core/dav"
	"life/core/davdoc"
	"life/core/model"
	"life/core/store"
)

func newDavEnv(t *testing.T) (*env, *dav.Service) {
	t.Helper()
	e := newEnv(t)
	clock := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	ds := &dav.Service{DB: e.s.DB, Zone: "Europe/Brussels", Now: func() time.Time {
		clock = clock.Add(time.Second)
		return clock
	}}
	e.f.Dav = ds
	return e, ds
}

func str(s string) *string { return &s }

func talk(t *testing.T, ds *dav.Service) *model.DavObject {
	t.Helper()
	o, err := ds.Create(ctx, davdoc.Event, "", davdoc.Fields{Summary: str("Talk"), Location: str("Room 1"),
		Start: &davdoc.When{Year: 2026, Month: 12, Day: 8, Hour: 10, HasTime: true, Zone: "Europe/Brussels"},
		End:   &davdoc.When{Year: 2026, Month: 12, Day: 8, Hour: 11, HasTime: true, Zone: "Europe/Brussels"}})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func davGet(t *testing.T, ds *dav.Service, id string) *model.DavObject {
	t.Helper()
	o, err := ds.DB.DavAny(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// lines returns the content lines of raw that are not in other.
func linesNotIn(raw, other string) []string {
	var out []string
	for _, l := range strings.Split(raw, "\r\n") {
		if !strings.Contains(other, l) {
			out = append(out, l)
		}
	}
	return out
}

func TestDavEditSavesOnlyChangedProperties(t *testing.T) {
	e, ds := newDavEnv(t)
	o := talk(t, ds)
	e.edits = []func(string) error{replace("summary: Talk", "summary: Keynote")}
	res, err := e.f.EditDav(ctx, o)
	if err != nil || res.Outcome != Saved || res.Object == nil {
		t.Fatalf("%+v %v", res, err)
	}
	got := davGet(t, ds, o.ID)
	changed := strings.Join(linesNotIn(got.Raw, o.Raw), "\n")
	for _, want := range []string{"SUMMARY:Keynote", "DTSTAMP:", "LAST-MODIFIED:"} {
		if !strings.Contains(changed, want) {
			t.Errorf("%s not written; changed lines:\n%s", want, changed)
		}
	}
	if strings.Contains(changed, "DTSTART") || strings.Contains(changed, "LOCATION") || strings.Contains(changed, "SEQUENCE") {
		t.Errorf("untouched lines rewritten:\n%s", changed)
	}
	if len(e.pending(t)) != 0 {
		t.Error("buffer left behind")
	}
}

func TestDavEditNoChanges(t *testing.T) {
	e, ds := newDavEnv(t)
	o := talk(t, ds)
	// Saved untouched, then with only a YAML comment added.
	e.edits = []func(string) error{noop}
	if res, err := e.f.EditDav(ctx, o); err != nil || res.Outcome != NoChanges {
		t.Fatalf("%+v %v", res, err)
	}
	e.edits, e.runs = []func(string) error{replace("summary: Talk", "summary: Talk # same")}, 0
	if res, err := e.f.EditDav(ctx, o); err != nil || res.Outcome != NoChanges {
		t.Fatalf("comment: %+v %v", res, err)
	}
	if got := davGet(t, ds, o.ID); got.Raw != o.Raw {
		t.Errorf("raw changed:\n%s", got.Raw)
	}
}

func TestDavEditInvalidThenFixed(t *testing.T) {
	e, ds := newDavEnv(t)
	o := talk(t, ds)
	// A bad time, then a kind change: each is refused and the buffer
	// reopened with the error on top, until it is fixed.
	e.edits = []func(string) error{
		replace("start: 2026-12-08 10:00", "start: banana"),
		func(p string) error {
			if err := replace("# life: ", "# life: ")(p); err != nil {
				return err
			}
			if err := replace("start: banana", "start: 2026-12-08 10:30")(p); err != nil {
				return err
			}
			return replace("kind: event", "kind: task")(p)
		},
		replace("kind: task", "kind: event"),
	}
	res, err := e.f.EditDav(ctx, o)
	if err != nil || res.Outcome != Saved || e.runs != 3 {
		t.Fatalf("%+v %v runs=%d", res, err, e.runs)
	}
	if got := davGet(t, ds, o.ID); !strings.Contains(got.Raw, "DTSTART;TZID=Europe/Brussels:20261208T103000") ||
		!strings.Contains(got.Raw, "DTEND;TZID=Europe/Brussels:20261208T113000") {
		t.Errorf("start not moved with its end:\n%s", got.Raw)
	}
}

func TestDavEditReadOnlyKeys(t *testing.T) {
	e, ds := newDavEnv(t)
	o := talk(t, ds)
	e.edits = []func(string) error{func(p string) error {
		if err := replace("uid: "+o.UID, "uid: mine")(p); err != nil {
			return err
		}
		return replace("summary: Talk", "summary: Keynote")(p)
	}}
	if _, err := e.f.EditDav(ctx, o); err != nil {
		t.Fatal(err)
	}
	if got := davGet(t, ds, o.ID); got.UID != o.UID || !strings.Contains(got.Raw, "SUMMARY:Keynote") {
		t.Errorf("uid %q", got.UID)
	}
	if !strings.Contains(strings.Join(e.warnings, "\n"), "uid is read-only") {
		t.Errorf("warnings %v", e.warnings)
	}
}

// An edit that leaves updated alone warns about nothing; one that changes or
// removes it is told the change was undone.
func TestDavEditUpdatedKey(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(o *model.DavObject) func(string) error
		warn string
	}{
		{"untouched", func(*model.DavObject) func(string) error { return replace("summary: Talk", "summary: Keynote") }, ""},
		{"changed", func(*model.DavObject) func(string) error {
			return func(p string) error {
				if err := replace("summary: Talk", "summary: Keynote")(p); err != nil {
					return err
				}
				return replaceLine(p, "updated: ", "updated: 2001-01-01T00:00:00.000Z")
			}
		}, "updated is read-only"},
		{"removed", func(*model.DavObject) func(string) error {
			return func(p string) error {
				if err := replace("summary: Talk", "summary: Keynote")(p); err != nil {
					return err
				}
				return replaceLine(p, "updated: ", "")
			}
		}, "updated is read-only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, ds := newDavEnv(t)
			o := talk(t, ds)
			e.edits = []func(string) error{tc.edit(o)}
			if _, err := e.f.EditDav(ctx, o); err != nil {
				t.Fatal(err)
			}
			if got := davGet(t, ds, o.ID); !strings.Contains(got.Raw, "SUMMARY:Keynote") {
				t.Errorf("not saved:\n%s", got.Raw)
			}
			w := strings.Join(e.warnings, "\n")
			if tc.warn == "" && w != "" {
				t.Errorf("warnings %v", e.warnings)
			}
			if tc.warn != "" && !strings.Contains(w, tc.warn) {
				t.Errorf("want %q in %v", tc.warn, e.warnings)
			}
		})
	}
}

// replaceLine replaces the whole line of p that starts with prefix.
func replaceLine(p, prefix, line string) error {
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, prefix) {
			lines[i] = line
			return os.WriteFile(p, []byte(strings.Join(lines, "\n")), 0o600)
		}
	}
	return fmt.Errorf("no line starting with %q", prefix)
}

func TestDavEditMove(t *testing.T) {
	e, ds := newDavEnv(t)
	o := talk(t, ds)
	now := model.Now()
	work := &model.Collection{ID: model.NewID(), Kind: model.KindCalendar, Slug: "work", DisplayName: "Work", Components: []model.Component{model.CompEvent},
		Created: now, Updated: now}
	if err := ds.DB.Update(ctx, func(tx *store.Tx) error { return tx.PutCollection(work) }); err != nil {
		t.Fatal(err)
	}
	e.edits = []func(string) error{replace("calendar: personal", "calendar: work")}
	if _, err := e.f.EditDav(ctx, o); err != nil {
		t.Fatal(err)
	}
	if got := davGet(t, ds, o.ID); got.CollectionID != work.ID || got.Raw != o.Raw {
		t.Errorf("moved to %s, raw changed: %v", got.CollectionID, got.Raw != o.Raw)
	}
}

// A sync changed the event while it was open: both edits are kept.
func TestDavEditMergesConcurrentChange(t *testing.T) {
	e, ds := newDavEnv(t)
	o := talk(t, ds)
	e.edits = []func(string) error{func(p string) error {
		other := davGet(t, ds, o.ID)
		if err := ds.SaveRaw(ctx, other, strings.Replace(other.Raw, "LOCATION:Room 1", "LOCATION:Room 9", 1), ""); err != nil {
			return err
		}
		return replace("summary: Talk", "summary: Keynote")(p)
	}}
	res, err := e.f.EditDav(ctx, o)
	if err != nil || !res.Merged || len(res.Properties) != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	got := davGet(t, ds, o.ID)
	if !strings.Contains(got.Raw, "SUMMARY:Keynote") || !strings.Contains(got.Raw, "LOCATION:Room 9") {
		t.Errorf("merged:\n%s", got.Raw)
	}
}

func TestDavEditMergeConflict(t *testing.T) {
	e, ds := newDavEnv(t)
	o := talk(t, ds)
	e.edits = []func(string) error{func(p string) error {
		other := davGet(t, ds, o.ID)
		if err := ds.SaveRaw(ctx, other, strings.Replace(other.Raw, "SUMMARY:Talk", "SUMMARY:Theirs", 1), ""); err != nil {
			return err
		}
		return replace("summary: Talk", "summary: Mine")(p)
	}}
	res, err := e.f.EditDav(ctx, o)
	if err != nil || len(res.Properties) != 1 || res.Properties[0] != "VEVENT SUMMARY" {
		t.Fatalf("%+v %v", res, err)
	}
	if got := davGet(t, ds, o.ID); !strings.Contains(got.Raw, "SUMMARY:Theirs") {
		t.Errorf("the other change must win:\n%s", got.Raw)
	}
	cs, _ := ds.DB.Conflicts(ctx, false)
	if len(cs) != 1 || cs[0].Entity != model.EntityDav || !strings.Contains(string(cs[0].LosingVersion), "SUMMARY:Mine") {
		t.Errorf("conflicts %+v", cs)
	}
}

func TestDavEditRestoresDeleted(t *testing.T) {
	e, ds := newDavEnv(t)
	o := talk(t, ds)
	e.edits = []func(string) error{func(p string) error {
		if err := ds.Delete(ctx, o.ID); err != nil {
			return err
		}
		return replace("summary: Talk", "summary: Keynote")(p)
	}}
	if _, err := e.f.EditDav(ctx, o); err != nil {
		t.Fatal(err)
	}
	if got := davGet(t, ds, o.ID); got.Deleted || !strings.Contains(got.Raw, "SUMMARY:Keynote") {
		t.Errorf("deleted=%v\n%s", got.Deleted, got.Raw)
	}
	if !strings.Contains(strings.Join(e.warnings, "\n"), "restored") {
		t.Errorf("warnings %v", e.warnings)
	}
}

func TestNewDav(t *testing.T) {
	e, ds := newDavEnv(t)
	// Saved unchanged: nothing is created. Emptied: aborted.
	e.edits = []func(string) error{noop}
	if res, err := e.f.NewDav(ctx, davdoc.Task, "", davdoc.Fields{Summary: str("Draft")}); err != nil || res.Outcome != NoChanges {
		t.Fatalf("%+v %v", res, err)
	}
	e.edits, e.runs = []func(string) error{func(p string) error { return os.WriteFile(p, nil, 0o600) }}, 0
	if res, err := e.f.NewDav(ctx, davdoc.Task, "", davdoc.Fields{Summary: str("Draft")}); err != nil || res.Outcome != Aborted {
		t.Fatalf("%+v %v", res, err)
	}
	if ts, _ := ds.Tasks(ctx, dav.TaskFilter{Show: "all"}); len(ts) != 0 {
		t.Fatalf("created %+v", ts)
	}
	e.edits, e.runs = []func(string) error{replace("summary: Draft", "summary: Buy milk")}, 0
	res, err := e.f.NewDav(ctx, davdoc.Task, "", davdoc.Fields{Summary: str("Draft")})
	if err != nil || res.Outcome != Saved {
		t.Fatalf("%+v %v", res, err)
	}
	if got := davGet(t, ds, res.Object.ID); !strings.Contains(got.Raw, "SUMMARY:Buy milk") || got.Component != model.CompTodo {
		t.Errorf("%s", got.Raw)
	}
}

func TestDavRecover(t *testing.T) {
	e, ds := newDavEnv(t)
	o := talk(t, ds)
	e.edits = []func(string) error{func(p string) error {
		replace("summary: Talk", "summary: Saved before the crash")(p)
		return errors.New("signal: killed")
	}}
	var ee *ErrEditor
	if _, err := e.f.EditDav(ctx, o); !errors.As(err, &ee) {
		t.Fatalf("err = %v", err)
	}
	ps := e.pending(t)
	if len(ps) != 1 || ps[0].Kind != davdoc.Event || ps[0].Title != "Saved before the crash" || !ps[0].Changed {
		t.Fatalf("pending %+v", ps)
	}
	if _, err := e.f.EditDav(ctx, o); !errors.Is(err, ErrInProgress) {
		t.Errorf("second edit: %v", err)
	}
	if res, err := e.f.Apply(ctx, o.ID); err != nil || res.Outcome != Saved {
		t.Fatalf("apply %+v %v", res, err)
	}
	if got := davGet(t, ds, o.ID); !strings.Contains(got.Raw, "SUMMARY:Saved before the crash") {
		t.Errorf("%s", got.Raw)
	}
}
