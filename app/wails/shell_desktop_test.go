//go:build !android

package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestScreenAt(t *testing.T) {
	left := &application.Screen{ID: "left", PhysicalBounds: application.Rect{X: 0, Y: 0, Width: 1920, Height: 1080}}
	right := &application.Screen{ID: "right", PhysicalBounds: application.Rect{X: 1920, Y: 0, Width: 2560, Height: 1440}}
	screens := []*application.Screen{left, right}
	for _, c := range []struct {
		x, y int
		want string
	}{
		{0, 0, "left"},
		{1919, 1079, "left"},
		{1920, 0, "right"},
		{3000, 1400, "right"},
		{1000, 1200, ""}, // below the left screen
		{-1, 10, ""},
	} {
		got := ""
		if sc := screenAt(screens, c.x, c.y); sc != nil {
			got = sc.ID
		}
		if got != c.want {
			t.Errorf("screenAt(%d, %d) = %q, want %q", c.x, c.y, got, c.want)
		}
	}
}

func TestFilesDropped(t *testing.T) {
	for _, c := range []struct {
		name  string
		paths []string
		d     *application.DropTargetDetails
		want  fileDrop
	}{
		{"no target", nil, nil, fileDrop{Paths: []string{}}},
		{"on the editor", []string{"/a.png", "/b.pdf"},
			&application.DropTargetDetails{X: 10, Y: 20, Attributes: map[string]string{"data-file-drop-target": "editor"}},
			fileDrop{Paths: []string{"/a.png", "/b.pdf"}, X: 10, Y: 20, Target: "editor"}},
		{"no attributes", []string{"/a"}, &application.DropTargetDetails{X: 1, Y: 2},
			fileDrop{Paths: []string{"/a"}, X: 1, Y: 2}},
	} {
		got := filesDropped(c.paths, c.d)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestFileWindowTitle(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plan.pdf", "plan.pdf — Life"},
		{strings.Repeat("é", 70) + ".pdf", strings.Repeat("é", 59) + "… — Life"},
	}
	for _, c := range cases {
		if got := fileWindowTitle(c.in); got != c.want {
			t.Errorf("%q: %q, want %q", c.in, got, c.want)
		}
	}
}

func TestChooseViewer(t *testing.T) {
	cases := []struct {
		name              string
		keep, mainVisible bool
		mainItem, id      string
		ownOpen           bool
		want              viewerPlace
	}{
		{"not kept: the reusable viewer", false, true, "A", "B", false, inMainViewer},
		{"not kept, hidden", false, false, "A", "B", false, inMainViewer},
		{"its own viewer is open: to the front", false, true, "A", "B", true, inOwnViewer},
		{"kept, the reusable one hidden: it shows it", true, false, "A", "B", false, inMainViewer},
		{"kept, the reusable one on this item", true, true, "B", "B", false, inMainViewer},
		{"kept, the reusable one shows another: a new viewer", true, true, "A", "B", false, inNewViewer},
		{"kept, its own already open", true, true, "A", "B", true, inOwnViewer},
	}
	for _, c := range cases {
		if got := chooseViewer(c.keep, c.mainVisible, c.mainItem, c.id, c.ownOpen); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
