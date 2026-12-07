//go:build !android

package main

import "testing"

func TestParseLaunch(t *testing.T) {
	cases := []struct {
		args    []string
		capture bool
		route   string
		bad     bool
	}{
		{args: nil},
		{args: []string{"--capture"}, capture: true},
		{args: []string{"-capture"}, capture: true},
		{args: []string{"--open", "calendar/week/2026-12-07"}, route: "#/calendar/week/2026-12-07"},
		{args: []string{"--open=#/tasks"}, route: "#/tasks"},
		{args: []string{"--open", "/item/01ARZ3NDEKTSV4RRFFQ69G5FAV"}, route: "#/item/01ARZ3NDEKTSV4RRFFQ69G5FAV"},
		{args: []string{"--nonsense"}, bad: true},
	}
	for _, c := range cases {
		l, err := parseLaunch(c.args)
		if (err != nil) != c.bad {
			t.Errorf("%v: err %v", c.args, err)
			continue
		}
		if !c.bad && (l.capture != c.capture || l.route() != c.route) {
			t.Errorf("%v: got %+v route %q", c.args, l, l.route())
		}
	}
}
