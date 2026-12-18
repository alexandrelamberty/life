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
		{"https://go.dev/doc", "http://go.dev/doc", true},
		{"https://www.Go.dev:443/doc", "https://go.dev/doc", true},
		{"https://go.dev:8080/doc", "https://go.dev/doc", false},
		{"https://go.dev/doc", "https://go.dev/Doc", false},
		{"https://go.dev/doc?utm_source=x&b=2&a=1&fbclid=y", "https://go.dev/doc?a=1&b=2", true},
		{"https://go.dev/doc?", "https://go.dev/doc", true},
		{"https://go.dev/doc#install", "https://go.dev/doc", false},
		{"https://go.dev/doc#", "https://go.dev/doc", true},
		{"https://go.dev/", "https://go.dev", true},
		{"https://go.dev/a%2Fb", "https://go.dev/a/b", false},
		{"javascript:alert(1)", "javascript:alert(1)", true},
		{"file:///tmp/a.html", "file:///tmp/a.html/", false},
		{"", "", false},
		{"", "https://go.dev", false},
	}
	for _, c := range cases {
		if got := SameURL(c.a, c.b); got != c.want {
			t.Errorf("SameURL(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
