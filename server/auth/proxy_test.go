package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseTrustedProxies(t *testing.T) {
	p, err := ParseTrustedProxies([]string{"192.168.1.55", " 10.0.0.0/8 ", "::1", "", "fd00::/8"})
	if err != nil || len(p) != 4 {
		t.Fatalf("%v %v", p, err)
	}
	for _, bad := range []string{"proxy.lan", "192.168.1.300", "10.0.0.0/33", "192.168.1.55:443"} {
		if _, err := ParseTrustedProxies([]string{bad}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestClientAddr(t *testing.T) {
	p, err := ParseTrustedProxies([]string{"192.168.1.55", "10.0.0.0/8", "::1"})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		remote string
		fwd    []string
		want   string
	}{
		{"direct client", "192.168.1.247:5000", nil, "192.168.1.247"},
		{"direct client lies", "192.168.1.247:5000", []string{"1.2.3.4"}, "192.168.1.247"},
		{"proxy", "192.168.1.55:4000", []string{"192.168.1.239"}, "192.168.1.239"},
		{"proxy, no header", "192.168.1.55:4000", nil, "192.168.1.55"},
		{"proxy, client wrote a fake first entry", "192.168.1.55:4000", []string{"1.2.3.4, 192.168.1.239"}, "192.168.1.239"},
		{"two proxies", "192.168.1.55:4000", []string{"203.0.113.9, 10.1.2.3"}, "203.0.113.9"},
		{"header split over lines", "192.168.1.55:4000", []string{"203.0.113.9", "10.1.2.3"}, "203.0.113.9"},
		{"only proxies", "192.168.1.55:4000", []string{"10.1.2.3"}, "10.1.2.3"},
		{"garbage stops at the hop that wrote it", "192.168.1.55:4000", []string{"203.0.113.9, junk, 10.1.2.3"}, "10.1.2.3"},
		{"garbage from the proxy itself", "192.168.1.55:4000", []string{"unknown"}, "192.168.1.55"},
		{"entry with a port", "192.168.1.55:4000", []string{"203.0.113.9:1234"}, "203.0.113.9"},
		{"ipv6 client", "192.168.1.55:4000", []string{"2a02:a03f::1"}, "2a02:a03f::1"},
		{"bracketed ipv6", "192.168.1.55:4000", []string{"[2a02:a03f::1]:443"}, "2a02:a03f::1"},
		{"ipv6 loopback proxy", "[::1]:4000", []string{"192.168.1.239"}, "192.168.1.239"},
		{"v4-mapped proxy", "[::ffff:192.168.1.55]:4000", []string{"192.168.1.239"}, "192.168.1.239"},
		{"no port", "192.168.1.55", []string{"192.168.1.239"}, "192.168.1.239"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := p.ClientAddr(tc.remote, tc.fwd); got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestWrap(t *testing.T) {
	var seen string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = r.RemoteAddr })
	p, _ := ParseTrustedProxies([]string{"192.168.1.55"})
	serve := func(h http.Handler, remote, fwd string) string {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = remote
		if fwd != "" {
			r.Header.Set("X-Forwarded-For", fwd)
		}
		h.ServeHTTP(httptest.NewRecorder(), r)
		return seen
	}
	if got := serve(p.Wrap(h), "192.168.1.55:4000", "192.168.1.239"); got != "192.168.1.239:0" {
		t.Errorf("behind the proxy: %s", got)
	}
	if got := serve(p.Wrap(h), "192.168.1.247:5000", "1.2.3.4"); got != "192.168.1.247:5000" {
		t.Errorf("direct: %s", got)
	}
	if got := serve(TrustedProxies(nil).Wrap(h), "192.168.1.55:4000", "192.168.1.239"); got != "192.168.1.55:4000" {
		t.Errorf("no trusted proxies: %s", got)
	}
}
