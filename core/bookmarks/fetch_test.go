package bookmarks

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

// A 1×1 PNG.
var pngIcon = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82")

func TestParsePage(t *testing.T) {
	base, _ := url.Parse("https://example.org/blog/post")
	cases := []struct {
		name, html, title string
		icons             []string
	}{
		{"title and icons", `<html><head><title>  Go
			blog </title>
			<link rel="apple-touch-icon" href="/apple.png" sizes="180x180">
			<link rel="icon" type="image/svg+xml" href="/icon.svg">
			<link rel="icon" href="icon-16.png" sizes="16x16">
			<link rel="shortcut icon" href="https://cdn.example.org/fav.ico">
			<link rel="icon" href="/icon-32.png" sizes="32x32">
			<link rel="mask-icon" href="/mask.png">
			<link rel="stylesheet" href="/s.css">
			</head><body><title>not this</title><link rel=icon href=/late.png></body></html>`,
			"Go blog", []string{"https://example.org/icon-32.png", "https://cdn.example.org/fav.ico",
				"https://example.org/blog/icon-16.png", "https://example.org/apple.png"}},
		{"og title", `<head><meta property="og:title" content="Open Graph"><title> </title></head>`, "Open Graph", nil},
		{"no head", `<title>Bare</title><p>text`, "Bare", nil},
		{"data icon", `<head><title>x</title><link rel=icon href="data:image/png;base64,AAAA"></head>`, "x", nil},
	}
	for _, c := range cases {
		p := parsePage(strings.NewReader(c.html), base)
		if p.Title != c.title || !reflect.DeepEqual(p.Icons, c.icons) {
			t.Errorf("%s: %q %q, want %q %q", c.name, p.Title, p.Icons, c.title, c.icons)
		}
	}
}

func TestPageInfoAndFavicon(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != UserAgent {
			t.Errorf("user agent %q", r.Header.Get("User-Agent"))
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(`<head><title>Home</title><link rel=icon href=/missing.png><link rel=icon href=/big.png sizes=64x64></head>`))
	})
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/", http.StatusMovedPermanently) })
	mux.HandleFunc("/file.pdf", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		w.Write([]byte("%PDF-1.4"))
	})
	mux.HandleFunc("/missing.png", http.NotFound)
	mux.HandleFunc("/big.png", func(w http.ResponseWriter, r *http.Request) { w.Write(pngIcon) })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p, err := PageInfo(ctx, srv.Client(), srv.URL+"/old")
	if err != nil || p.Title != "Home" || len(p.Icons) != 2 {
		t.Fatalf("PageInfo %+v, %v", p, err)
	}
	if _, err := PageInfo(ctx, srv.Client(), srv.URL+"/file.pdf"); err != ErrNotHTML {
		t.Errorf("pdf: %v", err)
	}
	if _, err := PageInfo(ctx, srv.Client(), "javascript:alert(1)"); err == nil {
		t.Error("javascript: fetched")
	}
	u, _ := url.Parse(srv.URL)
	b, typ, err := Favicon(ctx, srv.Client(), "http", u.Host)
	if err != nil || typ != "image/png" || len(b) != len(pngIcon) {
		t.Fatalf("Favicon: %s %d, %v", typ, len(b), err)
	}

	// No icon link, and /favicon.ico is HTML: no icon.
	bare := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<html><head><title>x</title></head></html>"))
	}))
	defer bare.Close()
	u, _ = url.Parse(bare.URL)
	if _, _, err := Favicon(ctx, bare.Client(), "http", u.Host); err == nil {
		t.Error("an HTML page taken as an icon")
	}
}
