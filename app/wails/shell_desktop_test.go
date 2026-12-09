//go:build !android

package main

import (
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
