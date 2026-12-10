//go:build !android

package main

import (
	"testing"

	"life/core/model"
)

func TestParseLaunch(t *testing.T) {
	cases := []struct {
		args    []string
		capture bool
		list    string
		view    string
		route   string
		bad     bool
	}{
		{args: nil},
		{args: []string{"--capture"}, capture: true},
		{args: []string{"-capture"}, capture: true},
		{args: []string{"--open", "calendar/week/2026-12-07"}, route: "#/calendar/week/2026-12-07"},
		{args: []string{"--open=#/tasks"}, route: "#/tasks"},
		{args: []string{"--open", "/item/01ARZ3NDEKTSV4RRFFQ69G5FAV"}, route: "#/item/01ARZ3NDEKTSV4RRFFQ69G5FAV"},
		{args: []string{"--list", "memo"}, list: "memo"},
		{args: []string{"--list=note"}, list: "note"},
		{args: []string{"--list", "task"}, bad: true},
		{args: []string{"--view", "01ARZ3NDEKTSV4RRFFQ69G5FAV"}, view: "01ARZ3NDEKTSV4RRFFQ69G5FAV"},
		{args: []string{"--palette"}},
		{args: []string{"--nonsense"}, bad: true},
	}
	for _, c := range cases {
		l, err := parseLaunch(c.args)
		if (err != nil) != c.bad {
			t.Errorf("%v: err %v", c.args, err)
			continue
		}
		if !c.bad && (l.capture != c.capture || l.list != c.list || l.view != c.view || l.route() != c.route) {
			t.Errorf("%v: got %+v route %q", c.args, l, l.route())
		}
	}
}

func TestLaunchQuick(t *testing.T) {
	for _, c := range []struct {
		l    launch
		want bool
	}{
		{launch{}, false},
		{launch{open: "tasks"}, false},
		{launch{capture: true}, true},
		{launch{list: "memo"}, true},
		{launch{view: "x"}, true},
		{launch{palette: true}, true},
	} {
		if got := c.l.quick(); got != c.want {
			t.Errorf("%+v.quick() = %v, want %v", c.l, got, c.want)
		}
	}
}

func TestListTitles(t *testing.T) {
	for _, typ := range model.ItemTypes {
		if listTitles[string(typ)] == "" {
			t.Errorf("no quick list title for %s", typ)
		}
	}
}
