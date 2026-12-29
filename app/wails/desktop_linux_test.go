//go:build linux && !android

package main

import "testing"

func TestCheckGTK(t *testing.T) {
	for _, c := range []struct {
		major, minor int
		ok           bool
	}{{4, 8, false}, {4, 13, false}, {4, 14, true}, {4, 18, true}, {5, 0, true}, {3, 24, false}} {
		if err := checkGTK(c.major, c.minor); (err == nil) != c.ok {
			t.Errorf("GTK %d.%d: %v", c.major, c.minor, err)
		}
	}
}
