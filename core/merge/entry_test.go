package merge

import (
	"testing"

	"life/core/model"
)

func TestEntryState(t *testing.T) {
	st := func(read, starred bool) model.EntryState {
		return model.EntryState{ID: "e", Read: read, Starred: starred}
	}
	p := func(s model.EntryState) *model.EntryState { return &s }
	cases := []struct {
		name                string
		base                *model.EntryState
		local, remote, want model.EntryState
	}{
		{"nothing changed", p(st(false, false)), st(false, false), st(false, false), st(false, false)},
		{"read here", p(st(false, false)), st(true, false), st(false, false), st(true, false)},
		{"read there", p(st(false, false)), st(false, false), st(true, false), st(true, false)},
		{"read on both", p(st(false, false)), st(true, false), st(true, false), st(true, false)},
		{"unread here", p(st(true, false)), st(false, false), st(true, false), st(false, false)},
		{"unread there", p(st(true, false)), st(true, false), st(false, false), st(false, false)},
		{"starred here, read there", p(st(false, false)), st(false, true), st(true, false), st(true, true)},
		{"unstarred here, starred elsewhere before: base says remote changed nothing", p(st(true, true)), st(true, false), st(true, true), st(true, false)},
		{"starred there, unread here", p(st(true, false)), st(false, false), st(true, true), st(false, true)},
		{"no base: read is sticky", nil, st(true, false), st(false, true), st(true, true)},
		{"no base: unread on both", nil, st(false, true), st(false, false), st(false, false)},
	}
	for _, c := range cases {
		if got := EntryState(c.base, c.local, c.remote); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
		// Deterministic: the same inputs give the same answer.
		if got := EntryState(c.base, c.local, c.remote); got != c.want {
			t.Errorf("%s: not deterministic", c.name)
		}
	}
}
