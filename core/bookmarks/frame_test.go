package bookmarks

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFramable(t *testing.T) {
	for _, tc := range []struct {
		name string
		h    map[string][]string
		want bool
	}{
		{"no headers", nil, true},
		{"deny", map[string][]string{"X-Frame-Options": {"DENY"}}, false},
		{"sameorigin", map[string][]string{"X-Frame-Options": {"sameorigin"}}, false},
		{"allow-from", map[string][]string{"X-Frame-Options": {"ALLOW-FROM https://a.example"}}, false},
		{"csp without frame-ancestors", map[string][]string{"Content-Security-Policy": {"default-src 'self'; img-src *"}}, true},
		{"frame-ancestors none", map[string][]string{"Content-Security-Policy": {"frame-ancestors 'none'"}}, false},
		{"frame-ancestors self", map[string][]string{"Content-Security-Policy": {"default-src *; Frame-Ancestors 'self' https://x.example"}}, false},
		{"frame-ancestors star", map[string][]string{"Content-Security-Policy": {"frame-ancestors *"}}, true},
		{"second policy refuses", map[string][]string{"Content-Security-Policy": {"script-src 'self', frame-ancestors 'self'"}}, false},
		{"two headers", map[string][]string{"Content-Security-Policy": {"img-src *", "frame-ancestors 'none'"}}, false},
		{"report only", map[string][]string{"Content-Security-Policy-Report-Only": {"frame-ancestors 'none'"}}, true},
	} {
		h := http.Header{}
		for k, vs := range tc.h {
			for _, v := range vs {
				h.Add(k, v)
			}
		}
		if got := Framable(h); got != tc.want {
			t.Errorf("%s: Framable = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestFrameCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open":
			w.Header().Set("Content-Type", "text/html")
		case "/deny":
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("X-Frame-Options", "DENY")
		case "/moved":
			http.Redirect(w, r, "/deny", http.StatusMovedPermanently)
			return
		case "/pdf":
			w.Header().Set("Content-Type", "application/pdf")
		default:
			http.NotFound(w, r)
			return
		}
		w.Write([]byte("<html></html>"))
	}))
	defer srv.Close()
	for path, want := range map[string]bool{"/open": true, "/deny": false, "/moved": false, "/pdf": false, "/gone": false} {
		if got := FrameCheck(context.Background(), srv.Client(), srv.URL+path); got != want {
			t.Errorf("%s: FrameCheck = %v, want %v", path, got, want)
		}
	}
	if FrameCheck(context.Background(), srv.Client(), "javascript:alert(1)") {
		t.Error("javascript: URL framable")
	}
}
