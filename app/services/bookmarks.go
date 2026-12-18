package services

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"life/core/bookmarks"
	"life/core/model"
	"life/core/store"
)

// BookmarkService adds bookmarks from the app, imports them from the
// browsers, exports them, and serves their sites' icons (decision 0114).
type BookmarkService struct {
	a       *App
	client  *http.Client
	icons   *faviconCache
	checks  *linkChecker  // decision 0119
	peeks   chan struct{} // checks made because a bookmark is shown (peek)
	frames  sync.Map      // URL → frameAnswer: whether the page may be shown live (Framable)
	program func() string // the life program; nil = lifeProgram (tests set it)
}

func newBookmarkService(a *App) *BookmarkService {
	return &BookmarkService{a: a, client: &http.Client{Timeout: 10 * time.Second},
		icons: &faviconCache{dir: filepath.Join(a.c.Config().Paths.StateDir, "favicons"), busy: map[string]*sync.WaitGroup{},
			slots: make(chan struct{}, 6)}, peeks: make(chan struct{}, 4)}
}

// NewBookmark is a bookmark the app adds: the URL, and optionally its
// title (the page's own when empty), category and notebook; ReadLater puts
// it on the read-later list.
type NewBookmark struct {
	URL       string `json:"url"`
	Title     string `json:"title"`
	Category  string `json:"category"`
	Notebook  string `json:"notebook"`
	ReadLater bool   `json:"read_later"`
	// Via is where it came from (decision 0119): "" is the app, share a
	// link shared from another app, feed an entry of Feeds.
	Via string `json:"via"`
}

// AddedBookmark is the bookmark added, or the one that already has the URL
// (Existing true, nothing added).
type AddedBookmark struct {
	Item     *Item `json:"item"`
	Existing bool  `json:"existing"`
}

var bareHost = regexp.MustCompile(`^[\w-]+(\.[\w-]+)+(:\d+)?(/.*)?$`)

// webAddress reads what was typed as a URL: "go.dev/doc" gets https://.
func webAddress(s string) string {
	s = strings.TrimSpace(s)
	if u, err := url.Parse(s); err == nil && u.Scheme != "" && (u.Host != "" || u.Opaque != "") {
		return s
	}
	if bareHost.MatchString(s) {
		return "https://" + s
	}
	return s
}

// Add bookmarks a URL (decision 0114). A URL a bookmark already has
// (items.URLKey) is not added twice: that bookmark is returned. Without a
// title, the page's title is read from the web (10 s at most), else the
// URL is the title.
func (s *BookmarkService) Add(in NewBookmark) (*AddedBookmark, error) {
	ctx := context.Background()
	u := webAddress(in.URL)
	if u == "" {
		return nil, &model.ValidationError{Field: "url", Msg: "required"}
	}
	if found, err := s.a.c.Items.ByURL(ctx, model.TypeBookmark, u, ""); err != nil {
		return nil, err
	} else if found != nil {
		return &AddedBookmark{Item: s.a.Items.item(ctx, found), Existing: true}, nil
	}
	it, err := s.a.c.Items.NewItem(model.TypeBookmark)
	if err != nil {
		return nil, err
	}
	m := it.Meta.(*model.BookmarkMeta)
	m.URL, m.Category = u, model.NormalizeCategory(in.Category)
	if site := siteOf(u); site != "" {
		m.Site = site
	}
	if in.ReadLater {
		m.ReadStatus = model.ReadUnread
	}
	switch in.Via {
	case model.ViaShare, model.ViaFeed:
		m.AddedVia = in.Via
	default:
		m.AddedVia = model.ViaApp
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	it.Title = strings.Join(strings.Fields(in.Title), " ")
	if it.Title == "" {
		it.Title = s.pageTitle(ctx, u)
	}
	if err := bookmarks.Save(ctx, s.a.c.Items, it, in.Notebook); err != nil {
		return nil, err
	}
	s.a.changed()
	return &AddedBookmark{Item: s.a.Items.item(ctx, it)}, nil
}

// pageTitle is the title of the page at u, or u when it has none or cannot
// be read.
func (s *BookmarkService) pageTitle(ctx context.Context, u string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if p, err := bookmarks.PageInfo(ctx, s.client, u); err == nil && p.Title != "" {
		return p.Title
	}
	return u
}

func siteOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// browserEnv is where browsers keep their profiles, from the app's own
// environment (tests give it a home of their own).
func (s *BookmarkService) browserEnv() bookmarks.Env {
	env := bookmarks.SystemEnv()
	getenv := s.a.opts.Config.Getenv
	if getenv == nil {
		return env
	}
	if h := getenv("HOME"); h != "" && env.OS != "windows" {
		env.Home = h
	}
	env.AppData, env.LocalAppData, env.ConfigHome = getenv("APPDATA"), getenv("LOCALAPPDATA"), getenv("XDG_CONFIG_HOME")
	return env
}

// BrowserProfile is a browser profile the Import page offers.
type BrowserProfile struct {
	Browser       string `json:"browser"` // firefox, chrome…
	BrowserName   string `json:"browser_name"`
	Name          string `json:"name"`
	File          string `json:"file"`
	Default       bool   `json:"default"`        // the browser's default profile
	SystemDefault bool   `json:"system_default"` // the system's default browser
	Install       string `json:"install"`
}

// Browsers lists this computer's browser profiles with bookmarks, the
// default browser's first (decision 0113). Desktop only.
func (s *BookmarkService) Browsers() ([]BrowserProfile, error) {
	if !s.a.opts.Platform.Browsers {
		return nil, ErrNotOnPlatform
	}
	env := s.browserEnv()
	def := bookmarks.DefaultBrowser(context.Background(), env)
	out := []BrowserProfile{}
	for _, p := range bookmarks.Profiles(env) {
		out = append(out, BrowserProfile{Browser: p.Browser.ID, BrowserName: p.Browser.Name, Name: p.Name, File: p.File,
			Default: p.Default, SystemDefault: p.Browser.ID == def, Install: p.Install})
	}
	for i := range out { // the default browser first, its order kept
		if out[i].SystemDefault {
			def := append([]BrowserProfile{}, out[i:]...)
			out = append(def, out[:i]...)
			break
		}
	}
	return out, nil
}

// BookmarkSource is what to import: a browser profile's file (from
// Browsers) or a file chosen by the user; the reader is picked from the
// file's first bytes.
type BookmarkSource struct {
	File     string `json:"file"`
	Notebook string `json:"notebook"` // "" = bookmarks
}

// Import imports bookmarks from a source (decision 0113): with dryRun, only
// what would happen. Desktop only.
func (s *BookmarkService) Import(src BookmarkSource, dryRun bool) (*bookmarks.Report, error) {
	if !s.a.opts.Platform.Browsers {
		return nil, ErrNotOnPlatform
	}
	ctx := context.Background()
	if strings.TrimSpace(src.File) == "" {
		return nil, &model.ValidationError{Field: "file", Msg: "required"}
	}
	bms, err := bookmarks.ReadFile(ctx, src.File)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		return nil, &model.ValidationError{Field: "file", Msg: err.Error()}
	}
	via := bookmarks.SourceVia(src.File, bookmarks.Profiles(s.browserEnv()))
	rep, err := bookmarks.Import(ctx, s.a.c.Items, bms, bookmarks.ImportOptions{Notebook: src.Notebook, DryRun: dryRun, Via: via})
	if err != nil {
		return nil, err
	}
	if rep.Entries == nil {
		rep.Entries = []bookmarks.Entry{}
	}
	if !dryRun && rep.Added > 0 {
		s.a.changed()
	}
	return rep, nil
}

// Export is the bookmarks as an HTML bookmark file (decision 0113), for the
// shell to save; archived ones only when asked.
func (s *BookmarkService) Export(archived bool) (string, error) {
	ctx := context.Background()
	f := store.ItemFilter{Type: model.TypeBookmark, Sort: "created-asc"}
	if archived {
		f.Archived = store.ArchivedInclude
	}
	its, err := s.a.c.DB.Items(ctx, f)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	if err := bookmarks.WriteHTML(&b, bookmarks.FromItems(its)); err != nil {
		return "", err
	}
	return b.String(), nil
}

// SameURL is the bookmark that already has url (items.URLKey), if any: the
// Add dialog says so before saving.
func (s *BookmarkService) SameURL(raw string) (*ItemSummary, error) {
	ctx := context.Background()
	found, err := s.a.c.Items.ByURL(ctx, model.TypeBookmark, webAddress(raw), "")
	if err != nil || found == nil {
		return nil, err
	}
	sum := s.a.Items.summary(found, s.a.Items.notebooks(ctx), nil)
	return &sum, nil
}
