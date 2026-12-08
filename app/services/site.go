package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	gosync "sync"
	"time"

	"life/core/exportfmt"
	"life/core/site"
)

// The Website page in Settings (decision 0042): one Hugo site per device,
// its folder kept in desktop.json. Everything goes through core/site, as
// `life site` does; building needs the hugo program, so the page exists on
// the desktop only.

// SiteService manages the site of this device.
type SiteService struct {
	a *App

	mu      gosync.Mutex
	busy    bool               // a create, theme install or build runs
	stop    context.CancelFunc // the running hugo server; nil = none
	serving string             // its URL
	done    chan struct{}      // closed when the server has exited
}

// SiteSection is a section of site.toml.
type SiteSection struct {
	Name            string   `json:"name"`
	Title           string   `json:"title"`
	Types           []string `json:"types"`     // empty = every type
	Notebooks       []string `json:"notebooks"` // empty = every notebook
	IncludeArchived bool     `json:"include_archived"`
}

// SitePage is an item on the site, or marked published but left out.
type SitePage struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Title   string `json:"title"`
	Section string `json:"section,omitempty"`
	URL     string `json:"url,omitempty"`
}

// SiteState is what the Website page shows.
type SiteState struct {
	Dir         string        `json:"dir"`    // "" = no site chosen yet
	Exists      bool          `json:"exists"` // the folder has a site.toml
	Theme       string        `json:"theme"`
	ThemeSource string        `json:"theme_source"`
	Hugo        string        `json:"hugo"` // the hugo found, with its version; "" = none
	Warnings    []string      `json:"warnings"`
	Error       string        `json:"error"` // site.toml or the preview failed
	Sections    []SiteSection `json:"sections"`
	Pages       []SitePage    `json:"pages"`     // what a build publishes
	Elsewhere   []SitePage    `json:"elsewhere"` // marked, but no section takes them
	Serving     string        `json:"serving"`   // the preview server's URL, "" = stopped
}

// SiteBuild is the result of a build.
type SiteBuild struct {
	Pages   int    `json:"pages"`
	Written int    `json:"written"`
	Removed int    `json:"removed"`
	Missing int    `json:"missing"` // attachment files not available
	Public  string `json:"public"`  // the built site
	Output  string `json:"output"`  // hugo's messages
}

// ErrSiteBusy: another site action runs.
var ErrSiteBusy = errors.New("the website is busy with another action")

// ErrNoSite: no site folder chosen, or it has no site.toml.
var ErrNoSite = errors.New("choose or create a site folder first")

func (s *SiteService) check() error {
	if !s.a.opts.Platform.Website {
		return ErrNotOnPlatform
	}
	return nil
}

// begin marks a long action as running; the returned func ends it.
func (s *SiteService) begin() (func(), error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy {
		return nil, ErrSiteBusy
	}
	s.busy = true
	return func() { s.mu.Lock(); s.busy = false; s.mu.Unlock() }, nil
}

func (s *SiteService) dir() (string, error) {
	p, err := s.a.Settings.prefs()
	return p.SiteDir, err
}

// State reads the site: settings, theme, hugo, and the pages a build would
// write (a dry run). A broken site.toml is reported in Error, not failed.
func (s *SiteService) State() (*SiteState, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	dir, err := s.dir()
	if err != nil {
		return nil, err
	}
	st := &SiteState{Dir: dir, Sections: []SiteSection{}, Pages: []SitePage{}, Elsewhere: []SitePage{}, Warnings: []string{}}
	s.mu.Lock()
	st.Serving = s.serving
	s.mu.Unlock()
	if dir == "" {
		return st, nil
	}
	c, err := site.LoadConfig(dir)
	if errors.Is(err, site.ErrNoConfig) {
		return st, nil
	}
	st.Exists = true
	if c == nil {
		st.Error = err.Error()
		return st, nil
	}
	if err != nil {
		st.Error = err.Error()
	}
	st.ThemeSource = c.ThemeSource
	st.Theme = site.CurrentTheme(dir)
	for _, sec := range c.Sections {
		st.Sections = append(st.Sections, SiteSection{Name: sec.Name, Title: sec.Title, Types: nonNil(sec.Types), Notebooks: nonNil(sec.Notebooks), IncludeArchived: sec.IncludeArchived})
	}
	ctx := context.Background()
	if v, ext, herr := site.HugoVersion(ctx, c); herr != nil {
		st.Warnings = append(st.Warnings, herr.Error())
	} else {
		bin, _ := site.HugoBinary(c)
		st.Hugo = bin + " " + v
		if ext {
			st.Hugo += " (extended)"
		}
		if w := site.CheckTheme(ctx, c, dir, st.Theme); w != "" {
			st.Warnings = append(st.Warnings, w)
		}
	}
	if st.Theme == "" {
		st.Warnings = append(st.Warnings, "no theme installed: Hugo builds pages without one, but they have no layout")
	}
	if err != nil || len(c.Sections) == 0 {
		return st, nil
	}
	res, err := site.Generate(ctx, s.a.c.DB, dir, c, exportfmt.Files{}, true)
	if err != nil {
		st.Error = err.Error()
		return st, nil
	}
	for _, p := range res.Pages {
		st.Pages = append(st.Pages, SitePage{ID: p.Item.ID, Type: string(p.Item.Type), Title: p.Item.DisplayTitle(), Section: p.Section, URL: p.URL()})
	}
	for _, it := range res.Elsewhere {
		st.Elsewhere = append(st.Elsewhere, SitePage{ID: it.ID, Type: string(it.Type), Title: it.DisplayTitle()})
	}
	return st, nil
}

// SetDir chooses the site folder ("~" allowed); it need not be a site yet.
// "" forgets it. Choosing another folder stops the preview server.
func (s *SiteService) SetDir(dir string) (*SiteState, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	dir = strings.TrimSpace(dir)
	if dir != "" {
		abs, err := filepath.Abs(expandHome(dir))
		if err != nil {
			return nil, err
		}
		dir = abs
	}
	p, err := s.a.Settings.prefs()
	if err != nil {
		return nil, err
	}
	if p.SiteDir != dir {
		s.StopServe()
	}
	p.SiteDir = dir
	if err := s.a.Settings.savePrefs(p); err != nil {
		return nil, err
	}
	return s.State()
}

// Create makes the chosen folder a site (life site init): a section per
// item type, or with notebooks given, a section per notebook.
func (s *SiteService) Create(title, baseURL string, notebooks []string) (*SiteState, error) {
	end, err := s.begin()
	if err != nil {
		return nil, err
	}
	defer end()
	dir, err := s.dir()
	if err != nil {
		return nil, err
	}
	if dir == "" {
		return nil, ErrNoSite
	}
	var secs []site.Section
	for _, nb := range notebooks {
		col, err := s.a.c.DB.CollectionBySlug(context.Background(), "notebook", nb)
		if err != nil {
			return nil, fmt.Errorf("notebook %q: %w", nb, err)
		}
		name := sectionName(nb)
		secs = append(secs, site.Section{Name: name, Title: col.DisplayName, Notebooks: []string{nb}})
	}
	if len(secs) == 0 {
		secs = site.TypeSections()
	}
	if err := site.Init(dir, site.InitOptions{Title: strings.TrimSpace(title), BaseURL: strings.TrimSpace(baseURL), Sections: secs}); err != nil {
		return nil, err
	}
	return s.State()
}

var nonSection = regexp.MustCompile(`[^a-z0-9_-]+`)

// sectionName makes a notebook slug a section name.
func sectionName(slug string) string {
	n := strings.Trim(nonSection.ReplaceAllString(strings.ToLower(slug), "-"), "-_")
	if n == "" {
		return "section"
	}
	return n
}

// SaveSections replaces the sections of site.toml; its other keys stay.
func (s *SiteService) SaveSections(secs []SiteSection) (*SiteState, error) {
	end, err := s.begin()
	if err != nil {
		return nil, err
	}
	dir, c, err := s.config()
	if err != nil {
		end()
		return nil, err
	}
	c.Sections = nil
	for _, sec := range secs {
		c.Sections = append(c.Sections, site.Section{Name: strings.TrimSpace(sec.Name), Title: strings.TrimSpace(sec.Title),
			Types: sec.Types, Notebooks: sec.Notebooks, IncludeArchived: sec.IncludeArchived})
	}
	err = site.SaveConfig(dir, c)
	end()
	if err != nil {
		return nil, err
	}
	return s.State()
}

// config loads site.toml of the chosen folder, which must be a site. A
// site.toml that does not validate is still returned, so it can be fixed.
func (s *SiteService) config() (string, *site.Config, error) {
	dir, err := s.dir()
	if err != nil {
		return "", nil, err
	}
	if dir == "" {
		return "", nil, ErrNoSite
	}
	c, err := site.LoadConfig(dir)
	if errors.Is(err, site.ErrNoConfig) {
		return "", nil, ErrNoSite
	}
	if c == nil {
		return "", nil, err
	}
	return dir, c, nil
}

// InstallTheme installs or replaces the theme (life site theme): a git URL,
// a .zip/.tar.gz path or URL, or a folder. "" installs the last source again.
func (s *SiteService) InstallTheme(src string) (*SiteState, error) {
	end, err := s.begin()
	if err != nil {
		return nil, err
	}
	dir, c, err := s.config()
	if err != nil {
		end()
		return nil, err
	}
	src = strings.TrimSpace(src)
	if src == "" {
		src = c.ThemeSource
	}
	if src == "" {
		end()
		return nil, errors.New("give a git URL, an archive or a folder")
	}
	if local := expandHome(src); local != src || filepath.IsAbs(local) {
		src = local
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	name, err := site.InstallTheme(ctx, dir, src)
	if err == nil {
		err = site.SetTheme(dir, name)
	}
	if err == nil {
		c.ThemeSource = src
		err = site.SaveConfig(dir, c)
	}
	end()
	if err != nil {
		return nil, err
	}
	return s.State()
}

// Build writes the content and runs hugo into public/ (life site build).
func (s *SiteService) Build() (*SiteBuild, error) {
	end, err := s.begin()
	if err != nil {
		return nil, err
	}
	defer end()
	dir, c, err := s.config()
	if err != nil {
		return nil, err
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if len(c.Sections) == 0 {
		return nil, errors.New("add a section first: it says which types or notebooks go on the site")
	}
	ctx := context.Background()
	res, err := site.Generate(ctx, s.a.c.DB, dir, c, s.files(), false)
	if err != nil {
		return nil, err
	}
	out := &SiteBuild{Pages: len(res.Pages), Written: res.Written, Removed: res.Removed, Missing: len(res.MissingFiles),
		Public: filepath.Join(dir, "public")}
	var log bytes.Buffer
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	err = site.Hugo(ctx, c, dir, &log, "--destination", out.Public, "--cleanDestinationDir", "--logLevel", "warn")
	out.Output = tail(log.String(), 8000)
	if err != nil {
		return nil, fmt.Errorf("%w\n%s", site.ExplainFailure(ctx, c, dir, err), out.Output)
	}
	return out, nil
}

// files gives the build the attachment files, downloading missing ones
// when this device is paired.
func (s *SiteService) files() exportfmt.Files {
	return exportfmt.Files{Blobs: s.a.c.Blobs, Fetch: func(ctx context.Context, sum string) error {
		sess, err := s.a.c.Session(ctx, s.a.auth)
		if err != nil {
			return err
		}
		return s.a.c.Fetch(ctx, sess, sum)
	}}
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n:]
}

var serverReady = regexp.MustCompile(`available at (https?://\S+)`)

// Serve writes the content and starts hugo server on 127.0.0.1 (life site
// serve); it returns the URL once the server listens. Hugo rebuilds when
// files change: Build or Refresh updates the content while it runs.
func (s *SiteService) Serve(port int) (string, error) {
	end, err := s.begin()
	if err != nil {
		return "", err
	}
	defer end()
	s.mu.Lock()
	url := s.serving
	s.mu.Unlock()
	if url != "" {
		return url, nil
	}
	dir, c, err := s.config()
	if err != nil {
		return "", err
	}
	if err := c.Validate(); err != nil {
		return "", err
	}
	if _, err := site.Generate(context.Background(), s.a.c.DB, dir, c, s.files(), false); err != nil {
		return "", err
	}
	if port <= 0 {
		port = 1313
	}
	ctx, cancel := context.WithCancel(context.Background())
	w := &readyWriter{ready: make(chan string, 1)}
	done := make(chan struct{})
	errc := make(chan error, 1)
	go func() {
		defer close(done)
		errc <- site.Hugo(ctx, c, dir, w, "server", "--bind", "127.0.0.1", "--port", strconv.Itoa(port))
		s.mu.Lock()
		if s.done == done {
			s.stop, s.serving, s.done = nil, "", nil
		}
		s.mu.Unlock()
		s.a.emit.Emit(EventSiteServer, "")
	}()
	select {
	case url = <-w.ready:
	case err := <-errc:
		cancel()
		if err == nil {
			err = errors.New("hugo server stopped")
		}
		return "", fmt.Errorf("%w\n%s", site.ExplainFailure(context.Background(), c, dir, err), tail(w.String(), 4000))
	case <-time.After(2 * time.Minute):
		cancel()
		<-done
		return "", fmt.Errorf("hugo server did not start\n%s", tail(w.String(), 4000))
	}
	s.mu.Lock()
	s.stop, s.serving, s.done = cancel, url, done
	s.mu.Unlock()
	s.a.emit.Emit(EventSiteServer, url)
	return url, nil
}

// EventSiteServer carries the preview server's URL when it starts, "" when
// it stops.
const EventSiteServer = "site:server"

// Refresh writes the content again while the server runs, so it shows
// changed items; without a server it is a build without hugo.
func (s *SiteService) Refresh() (*SiteBuild, error) {
	end, err := s.begin()
	if err != nil {
		return nil, err
	}
	defer end()
	dir, c, err := s.config()
	if err != nil {
		return nil, err
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	res, err := site.Generate(context.Background(), s.a.c.DB, dir, c, s.files(), false)
	if err != nil {
		return nil, err
	}
	return &SiteBuild{Pages: len(res.Pages), Written: res.Written, Removed: res.Removed, Missing: len(res.MissingFiles)}, nil
}

// StopServe stops the preview server, if one runs, and waits for it.
func (s *SiteService) StopServe() {
	s.mu.Lock()
	stop, done := s.stop, s.done
	s.mu.Unlock()
	if stop == nil {
		return
	}
	stop()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
	}
}

// OpenFolder shows the site folder (or its public/ when built) in the file
// manager.
func (s *SiteService) OpenFolder() error {
	dir, err := s.dir()
	if err != nil {
		return err
	}
	if dir == "" {
		return ErrNoSite
	}
	if st, err := os.Stat(filepath.Join(dir, "public")); err == nil && st.IsDir() {
		dir = filepath.Join(dir, "public")
	}
	return s.a.openFile(dir)
}

// readyWriter collects hugo's output and sends the server URL once.
type readyWriter struct {
	mu    gosync.Mutex
	buf   bytes.Buffer
	ready chan string
	sent  bool
}

func (w *readyWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.buf.Len() < 1<<20 {
		w.buf.Write(p)
	}
	if !w.sent {
		if m := serverReady.FindStringSubmatch(w.buf.String()); m != nil {
			w.sent = true
			w.ready <- m[1]
		}
	}
	return len(p), nil
}

func (w *readyWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}
