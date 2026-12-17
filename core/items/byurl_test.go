package items

import "testing"

func TestSameURL(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"https://go.dev/doc", "https://go.dev/doc", true},
		{"https://go.dev/doc/", "https://go.dev/doc", true},
		{" https://go.dev/doc ", "https://go.dev/doc", true},
		{"https://go.dev/doc", "http://go.dev/doc", false},
		{"https://go.dev/doc", "https://go.dev/Doc", false},
		{"", "", false},
		{"", "https://go.dev", false},
	}
	for _, c := range cases {
		if got := SameURL(c.a, c.b); got != c.want {
			t.Errorf("SameURL(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
