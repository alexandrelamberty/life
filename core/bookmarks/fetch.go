package bookmarks

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
)

// UserAgent is what Life calls itself when it reads a page or an icon.
const UserAgent = "Mozilla/5.0 (compatible; Life Suite bookmarks)"

// Limits on what is read from the web.
const (
	maxPage = 1 << 20   // a page's start: the title and icon links are in <head>
	MaxIcon = 256 << 10 // a favicon
)

// Page is what a web page says about itself.
type Page struct {
	Title       string   // <title>, else og:title
	Icons       []string // its icon links, absolute, best first
	Description string   // og:description, else <meta name=description> (decision 0119)
	Image       string   // og:image (or twitter:image), absolute http(s): the preview (decision 0119)
}

// ErrNotHTML: the URL does not lead to an HTML page.
var ErrNotHTML = errors.New("not an HTML page")

func get(ctx context.Context, client *http.Client, u string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: %s", u, resp.Status)
	}
	return resp, nil
}

// PageInfo reads the title and icon links of a web page (decision 0114):
// only http(s), only the first MiB, after redirects.
func PageInfo(ctx context.Context, client *http.Client, raw string) (Page, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Page{}, fmt.Errorf("bookmarks: %q is not a web address", raw)
	}
	resp, err := get(ctx, client, u.String())
	if err != nil {
		return Page{}, err
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "" && !strings.Contains(ct, "html") {
		return Page{}, ErrNotHTML
	}
	return parsePage(io.LimitReader(resp.Body, maxPage), resp.Request.URL), nil
}

type iconLink struct {
	href string
	rank int
}

// parsePage reads <title>, og:title and the icon links of a page whose
// address is base. Icon links are ranked: PNG or ICO icons by size (the
// closest to 32 px first), then apple-touch-icon; SVG is left out, as the
// app shows icons with <img> under a policy that refuses SVG there.
func parsePage(r io.Reader, base *url.URL) Page {
	z := xhtml.NewTokenizer(r)
	var p Page
	inTitle := false
	var title strings.Builder
	var og, ogDesc, desc, img string
	var icons []iconLink
	finish := func() Page {
		p.Title = clean(title.String())
		if p.Title == "" {
			p.Title = clean(og)
		}
		p.Description = clean(ogDesc)
		if p.Description == "" {
			p.Description = clean(desc)
		}
		if len(p.Description) > maxDescription {
			p.Description = cut(p.Description, maxDescription)
		}
		if h, err := base.Parse(strings.TrimSpace(img)); err == nil && img != "" && (h.Scheme == "http" || h.Scheme == "https") {
			p.Image = h.String()
		}
		sortIcons(icons)
		for _, i := range icons {
			p.Icons = append(p.Icons, i.href)
		}
		return p
	}
	for {
		tt := z.Next()
		switch tt {
		case xhtml.ErrorToken:
			return finish()
		case xhtml.TextToken:
			if inTitle {
				title.Write(z.Text())
			}
		case xhtml.EndTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "title":
				inTitle = false
			case "head":
				// Icons and titles are in <head>; the rest is not read.
				return finish()
			}
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			attrs := map[string]string{}
			for hasAttr {
				var k, v []byte
				k, v, hasAttr = z.TagAttr()
				attrs[string(k)] = string(v)
			}
			switch string(name) {
			case "title":
				inTitle = title.Len() == 0
			case "meta":
				prop := strings.ToLower(attrs["property"])
				if prop == "" {
					prop = strings.ToLower(attrs["name"])
				}
				switch {
				case prop == "og:title" && og == "":
					og = attrs["content"]
				case prop == "og:description" && ogDesc == "":
					ogDesc = attrs["content"]
				case prop == "description" && desc == "":
					desc = attrs["content"]
				case (prop == "og:image" || prop == "og:image:url" || prop == "twitter:image") && img == "":
					img = attrs["content"]
				}
			case "link":
				rel := " " + strings.ToLower(attrs["rel"]) + " "
				href := strings.TrimSpace(attrs["href"])
				if href == "" || !strings.Contains(rel, "icon") {
					continue
				}
				h, err := base.Parse(href)
				if err != nil || (h.Scheme != "http" && h.Scheme != "https") {
					continue
				}
				typ := strings.ToLower(attrs["type"])
				if typ == "image/svg+xml" || strings.HasSuffix(strings.ToLower(h.Path), ".svg") || strings.Contains(rel, " mask-icon ") {
					continue
				}
				icons = append(icons, iconLink{href: h.String(), rank: iconRank(rel, attrs["sizes"])})
			}
		}
	}
}

// iconRank orders icons: lower is better. A plain icon near 32 px wins; an
// apple-touch-icon (180 px, made for home screens) comes after the others.
func iconRank(rel, sizes string) int {
	size := 0
	if f := strings.Fields(strings.ToLower(sizes)); len(f) > 0 {
		if w, _, ok := strings.Cut(f[0], "x"); ok {
			size, _ = strconv.Atoi(w)
		}
	}
	d := 16 // no size given: probably a 16 or 32 px favicon
	if size > 0 {
		d = size - 32
		if d < 0 {
			d = -d * 2 // smaller than 32 looks worse than larger
		}
	}
	if strings.Contains(rel, "apple-touch-icon") {
		d += 1000
	}
	return d
}

func sortIcons(icons []iconLink) {
	for i := 1; i < len(icons); i++ { // stable insertion sort: few links
		for j := i; j > 0 && icons[j].rank < icons[j-1].rank; j-- {
			icons[j], icons[j-1] = icons[j-1], icons[j]
		}
	}
}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

// maxDescription caps a page's description: a line or two in the list.
const maxDescription = 500

// cut shortens s to at most n bytes at a rune boundary, with an ellipsis.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n-len("…")]
	for !utf8.ValidString(s) { // a rune cut in two
		s = s[:len(s)-1]
	}
	return strings.TrimRightFunc(s, unicode.IsSpace) + "…"
}

// Favicon fetches a site's icon (decision 0114): the icons its home page
// links to, then /favicon.ico. It returns the bytes and their type; only
// PNG, ICO, GIF, JPEG and WebP of at most MaxIcon bytes are taken.
func Favicon(ctx context.Context, client *http.Client, scheme, host string) ([]byte, string, error) {
	base := &url.URL{Scheme: scheme, Host: host, Path: "/"}
	var tries []string
	if p, err := PageInfo(ctx, client, base.String()); err == nil {
		tries = append(tries, p.Icons...)
	} else if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	tries = append(tries, base.ResolveReference(&url.URL{Path: "/favicon.ico"}).String())
	var last error = errors.New("no icon")
	for _, t := range tries {
		b, typ, err := fetchIcon(ctx, client, t)
		if err == nil {
			return b, typ, nil
		}
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		last = err
	}
	return nil, "", last
}

// IconType says whether b is an image the app shows as a favicon, and its
// type.
func IconType(b []byte) (string, bool) {
	t := http.DetectContentType(b)
	switch t {
	case "image/png", "image/x-icon", "image/vnd.microsoft.icon", "image/gif", "image/jpeg", "image/webp":
		return t, true
	}
	return t, false
}

func fetchIcon(ctx context.Context, client *http.Client, u string) ([]byte, string, error) {
	resp, err := get(ctx, client, u)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, MaxIcon+1))
	if err != nil {
		return nil, "", err
	}
	if len(b) > MaxIcon {
		return nil, "", fmt.Errorf("%s: icon larger than %d bytes", u, MaxIcon)
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, "", fmt.Errorf("%s: empty icon", u)
	}
	t, ok := IconType(b)
	if !ok {
		return nil, "", fmt.Errorf("%s: %s is not an icon", u, t)
	}
	return b, t, nil
}
