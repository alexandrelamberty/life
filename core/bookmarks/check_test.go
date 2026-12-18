package bookmarks

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name  string
		raw   string
		code  int
		hops  []Hop
		want  LinkStatus
		final string
	}{
		{"ok", "https://a.org/", 200, nil, LinkOK, ""},
		{"404", "https://a.org/x", 404, nil, LinkGone, ""},
		{"410", "https://a.org/x", 410, nil, LinkGone, ""},
		{"403 is there", "https://a.org/x", 403, nil, LinkRestricted, ""},
		{"429 is there", "https://a.org/x", 429, nil, LinkRestricted, ""},
		{"linkedin 999", "https://linkedin.com/in/x", 999, nil, LinkRestricted, ""},
		{"500", "https://a.org/x", 500, nil, LinkError, ""},
		{"400", "https://a.org/x", 400, nil, LinkError, ""},
		{"301 elsewhere", "https://a.org/old", 200, []Hop{{301, "https://a.org/new"}}, LinkMoved, "https://a.org/new"},
		{"308 elsewhere", "https://a.org/old", 200, []Hop{{308, "https://b.org/"}}, LinkMoved, "https://b.org/"},
		{"301 to https is no move", "http://a.org/x", 200, []Hop{{301, "https://www.a.org/x/"}}, LinkOK, ""},
		{"302 is no move", "https://a.org/old", 200, []Hop{{302, "https://a.org/login"}}, LinkOK, ""},
		{"301 then 302: the last address", "https://a.org/old", 200, []Hop{{301, "https://a.org/mid"}, {302, "https://a.org/end"}}, LinkMoved, "https://a.org/end"},
		{"302 then 301 is no move", "https://a.org/old", 200, []Hop{{302, "https://a.org/mid"}, {301, "https://a.org/end"}}, LinkOK, ""},
		{"moved to a dead page is gone", "https://a.org/old", 404, []Hop{{301, "https://a.org/new"}}, LinkGone, ""},
	}
	for _, c := range cases {
		got := Classify(c.raw, c.code, c.hops)
		if got.Status != c.want || got.FinalURL != c.final || got.Code != c.code {
			t.Errorf("%s: %+v, want %s %q", c.name, got, c.want, c.final)
		}
	}
}

func TestCheck(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != UserAgent {
			t.Errorf("user agent %q", r.Header.Get("User-Agent"))
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<head><title>Home</title><meta name="description" content="  A   home page.  ">
			<meta property="og:image" content="/pic.png"></head>`))
	})
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/new", http.StatusMovedPermanently) })
	mux.HandleFunc("/new", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<head><meta property="og:description" content="New place"></head>`))
	})
	mux.HandleFunc("/gone", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusGone) })
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) })
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	})
	mux.HandleFunc("/pdf", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		w.Write([]byte(`<head><meta name="description" content="not read"></head>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	client := srv.Client()
	// The caller's redirect policy is not used: a check follows redirects itself.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	r := Check(context.Background(), client, srv.URL+"/")
	if r.Status != LinkOK || r.Code != 200 || r.Description != "A home page." || r.Image != srv.URL+"/pic.png" {
		t.Errorf("home: %+v", r)
	}
	r = Check(context.Background(), client, srv.URL+"/old")
	if r.Status != LinkMoved || r.FinalURL != srv.URL+"/new" || r.Description != "New place" {
		t.Errorf("old: %+v", r)
	}
	if r = Check(context.Background(), client, srv.URL+"/gone"); r.Status != LinkGone || r.Code != 410 {
		t.Errorf("gone: %+v", r)
	}
	if r = Check(context.Background(), client, srv.URL+"/loop"); r.Status != LinkError || !strings.Contains(r.Err, "redirects") {
		t.Errorf("loop: %+v", r)
	}
	if strings.Contains(r.Err, srv.URL) {
		t.Errorf("error repeats the URL: %q", r.Err)
	}
	if r = Check(context.Background(), client, srv.URL+"/pdf"); r.Status != LinkOK || r.Description != "" {
		t.Errorf("pdf: %+v", r)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if r = Check(ctx, client, srv.URL+"/slow"); r.Status != LinkError {
		t.Errorf("slow: %+v", r)
	}
	for _, raw := range []string{"javascript:alert(1)", "file:///x", "place:folder=1", "not a url", ""} {
		if r := Check(context.Background(), client, raw); r.Status != LinkSkipped {
			t.Errorf("%q: %+v", raw, r)
		}
	}
	// A server that is not there.
	u, _ := url.Parse(srv.URL)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	if r := Check(context.Background(), client, closed.URL+"/"); r.Status != LinkError || r.Err == "" {
		t.Errorf("closed (%s): %+v", u.Host, r)
	}
}

func TestBroken(t *testing.T) {
	cases := []struct {
		s     LinkStatus
		fails int
		want  bool
	}{
		{LinkGone, 1, true}, {LinkError, 1, false}, {LinkError, 2, true}, {LinkOK, 5, false},
		{LinkMoved, 0, false}, {LinkRestricted, 3, false}, {LinkSkipped, 0, false},
	}
	for _, c := range cases {
		if got := Broken(c.s, c.fails); got != c.want {
			t.Errorf("Broken(%s, %d) = %v", c.s, c.fails, got)
		}
	}
}

func TestPageDescriptionAndImage(t *testing.T) {
	base, _ := url.Parse("https://example.org/a/b")
	cases := []struct {
		name, html, desc, img string
	}{
		{"og wins", `<head><meta name=description content="plain"><meta property="og:description" content="og">
			<meta property="og:image" content="https://cdn.example.org/i.jpg"></head>`, "og", "https://cdn.example.org/i.jpg"},
		{"plain description, relative image", `<head><meta name="Description" content="plain">
			<meta name="twitter:image" content="pic.png"></head>`, "plain", "https://example.org/a/pic.png"},
		{"data image dropped", `<head><meta property="og:image" content="data:image/png;base64,AA"></head>`, "", ""},
		{"long description cut", `<head><meta name=description content="` + strings.Repeat("é", 400) + `"></head>`,
			strings.Repeat("é", (maxDescription-len("…"))/2) + "…", ""},
		{"after head not read", `<head></head><meta name=description content="late">`, "", ""},
	}
	for _, c := range cases {
		p := parsePage(strings.NewReader(c.html), base)
		if p.Description != c.desc || p.Image != c.img {
			t.Errorf("%s: %q %q, want %q %q", c.name, p.Description, p.Image, c.desc, c.img)
		}
	}
}
