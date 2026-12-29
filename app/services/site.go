package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	gosync "sync"
	"time"

	"life/core/exportfmt"
	"life/core/model"
	"life/core/site"
)

// The Website page in Settings (decision 0042): one Hugo site per device,
// its folder kept in desktop.json. Everything goes through core/site, as
// `life site` does; building needs the hugo program, so the page exists on
// the desktop only.

// SiteService manages the site of this device.
type SiteService struct {
	a *App

	mu       gosync.Mutex
	busy     bool               // a create, theme install or build runs
	stop     context.CancelFunc // the running hugo servers; nil = none
	previews []SitePreview      // their URLs
	done     chan struct{}      // closed when every server has exited
}

// SitePreview is a running preview server: the whole site, or one section
// of a domains site.
type SitePreview struct {
	Section string `json:"section"` // "" = the whole site
	URL     string `json:"url"`
}

// SiteSection is a section of site.toml.
type SiteSection struct {
	Name            string   `json:"name"`
	Title           string   `json:"title"`
	Kind            string   `json:"kind"`      // "items" or "page" (no items: you write its content)
	Port            int      `json:"port"`      // preview port with layout domains; 0 = 1313 + its place
	Types           []string `json:"types"`     // empty = every type
	Notebooks       []string `json:"notebooks"` // empty = every notebook
	IncludeArchived bool     `json:"include_archived"`
	// NoMenu leaves the section out of the site's menu; it is still built
	// (site.toml menu = false, decision 0133).
	NoMenu bool `json:"no_menu"`
}

// SitePage is an item on the site, or marked published but left out.
type SitePage struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Title   string `json:"title"`
	Section string `json:"section,omitempty"`
	URL     string `json:"url,omitempty"`
	// Published is a scheduled item's day.
	Published string `json:"published,omitempty"`
}

// SiteImage is a Docker image GitHub builds of the site (decision 0143).
type SiteImage struct {
	Section string `json:"section"` // "" = the whole site
	Name    string `json:"name"`
	Address string `json:"address"` // the site's baseURL
	Local   bool   `json:"local"`   // Address is still a preview one: Push refuses it
	Port    int    `json:"port"`    // on the server
}

// SiteState is what the Website page shows.
type SiteState struct {
	Dir         string        `json:"dir"`    // "" = no site chosen yet
	Exists      bool          `json:"exists"` // the folder has a site.toml
	Layout      string        `json:"layout"` // "single" or "domains"
	Theme       string        `json:"theme"`
	ThemeSource string        `json:"theme_source"`
	Hugo        string        `json:"hugo"` // the hugo found, with its version; "" = none
	Warnings    []string      `json:"warnings"`
	Error       string        `json:"error"` // site.toml or the preview failed
	Sections    []SiteSection `json:"sections"`
	Pages       []SitePage    `json:"pages"`     // what a build publishes
	Elsewhere   []SitePage    `json:"elsewhere"` // marked, but no section takes them
	Scheduled   []SitePage    `json:"scheduled"` // website items published on a later day, soonest first (decision 0127)
	Serving     string        `json:"serving"`   // the first preview server's URL, "" = stopped
	Previews    []SitePreview `json:"previews"`  // every preview server
	GitHub      string        `json:"github"`    // owner/name it is pushed to (life site github), "" = not set up
	Images      []SiteImage   `json:"images"`    // what GitHub builds of the last build's sites
}

// SiteBuild is the result of a build.
type SiteBuild struct {
	Pages   int    `json:"pages"`
	Written int    `json:"written"`
	Removed int    `json:"removed"`
	Missing int    `json:"missing"` // attachment files not available
	Public  string `json:"public"`  // the built site
	Output  string `json:"output"`  // hugo's messages
	// Notes are changes the build made to your files, such as the title
	// moved from site.toml into the Hugo config.
	Notes []string `json:"notes"`
	// Commit and Actions are Push's: the commit pushed ("" = nothing
	// changed), its version and the page where GitHub builds the images.
	Commit  string `json:"commit"`
	Version string `json:"version"` // the images' tag
	Actions string `json:"actions"`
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
		return nil, s.a.fail(ErrSiteBusy, "site.err.busy")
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
	st := &SiteState{Dir: dir, Layout: site.LayoutSingle, Sections: []SiteSection{}, Pages: []SitePage{}, Elsewhere: []SitePage{}, Scheduled: []SitePage{},
		Warnings: []string{}, Previews: []SitePreview{}, Images: []SiteImage{}}
	s.mu.Lock()
	st.Previews = append(st.Previews, s.previews...)
	s.mu.Unlock()
	if len(st.Previews) > 0 {
		st.Serving = st.Previews[0].URL
	}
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
	c.Today = s.a.day()
	if err != nil {
		st.Error = err.Error()
	}
	st.GitHub = site.GitHubRepo(dir)
	for _, i := range site.Images(dir, c) {
		st.Images = append(st.Images, SiteImage{Section: i.Section, Name: i.Name, Address: i.Address, Local: i.Local, Port: i.Port})
	}
	st.ThemeSource = c.ThemeSource
	st.Theme = site.CurrentTheme(dir)
	if c.Domains() {
		st.Layout = site.LayoutDomains
	}
	for _, sec := range c.Sections {
		kind := site.KindItems
		if sec.IsPage() {
			kind = site.KindPage
		}
		st.Sections = append(st.Sections, SiteSection{Name: sec.Name, Title: sec.Title, Kind: kind, Port: sec.Port,
			Types: nonNil(sec.Types), Notebooks: nonNil(sec.Notebooks), IncludeArchived: sec.IncludeArchived, NoMenu: !sec.InMenu()})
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
	for _, it := range res.Scheduled {
		st.Scheduled = append(st.Scheduled, SitePage{ID: it.ID, Type: string(it.Type), Title: it.DisplayTitle(),
			Published: string(it.Meta.(model.WebMeta).Web().Published)})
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
// item type, or with notebooks given, a section per notebook. Layout
// "domains" makes every section a Hugo site of its own and adds a page
// section "home" first.
func (s *SiteService) Create(title, baseURL string, notebooks []string, layout string) (*SiteState, error) {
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
		return nil, s.a.fail(ErrNoSite, "site.err.no_site")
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
	if layout == site.LayoutDomains {
		secs = append([]site.Section{{Name: "home", Title: "Home", Kind: site.KindPage}}, secs...)
		baseURL = "" // each section's config.yaml has its own
	}
	if err := site.Init(dir, site.InitOptions{Title: strings.TrimSpace(title), BaseURL: strings.TrimSpace(baseURL), Sections: secs, Layout: layout}); err != nil {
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
		ns := site.Section{Name: strings.TrimSpace(sec.Name), Title: strings.TrimSpace(sec.Title), Port: sec.Port,
			Types: sec.Types, Notebooks: sec.Notebooks, IncludeArchived: sec.IncludeArchived}
		if sec.Kind == site.KindPage {
			ns.Kind, ns.Types, ns.Notebooks, ns.IncludeArchived = site.KindPage, nil, nil, false
		}
		ns.SetInMenu(!sec.NoMenu)
		c.Sections = append(c.Sections, ns)
	}
	err = site.SaveConfig(dir, c)
	if err == nil {
		err = site.EnsureSectionSites(dir, c) // a new section's config.yaml, to edit at once
	}
	end()
	if err != nil {
		return nil, err
	}
	return s.State()
}

// ImportPages moves the pages you wrote in the site folder into Life as
// page items (life site import-pages, decision 0129); dry lists them only.
// The items go to the default notebook.
func (s *SiteService) ImportPages(dry bool) (*site.PageImport, error) {
	end, err := s.begin()
	if err != nil {
		return nil, err
	}
	defer end()
	dir, c, err := s.config()
	if err != nil {
		return nil, err
	}
	res, err := site.ImportPages(context.Background(), s.a.c.Items, dir, c, "", dry)
	if err != nil {
		return nil, err
	}
	if !dry && len(res.Pages) > 0 {
		s.a.changed()
	}
	if res.Pages == nil {
		res.Pages = []site.ImportedPage{}
	}
	return res, nil
}

// SiteLayoutPlan is what changing the site's layout moves (site.PlanLayout).
type SiteLayoutPlan struct {
	To        string      `json:"to"` // "single" or "domains"
	Moves     []site.Move `json:"moves"`
	Conflicts []string    `json:"conflicts"` // files in the way: the change is refused
	Notes     []string    `json:"notes"`
}

// PlanLayout lists what changing the site to layout to ("single" or
// "domains") would move, changing nothing.
func (s *SiteService) PlanLayout(to string) (*SiteLayoutPlan, error) {
	dir, c, err := s.config()
	if err != nil {
		return nil, err
	}
	p, err := site.PlanLayout(dir, c, to)
	if err != nil {
		return nil, err
	}
	return layoutPlan(p), nil
}

// SwitchLayout changes the site to layout to (life site layout): it stops
// the preview, moves the files and saves site.toml. With files in the way
// it changes nothing and returns the error.
func (s *SiteService) SwitchLayout(to string) (*SiteState, error) {
	s.StopServe() // its folders are about to move
	end, err := s.begin()
	if err != nil {
		return nil, err
	}
	dir, c, err := s.config()
	if err == nil {
		_, err = site.SwitchLayout(dir, c, to)
	}
	end()
	if err != nil {
		return nil, err
	}
	return s.State()
}

func layoutPlan(p *site.LayoutPlan) *SiteLayoutPlan {
	return &SiteLayoutPlan{To: p.To, Moves: p.Moves, Conflicts: p.Conflicts, Notes: p.Notes}
}

// config loads site.toml of the chosen folder, which must be a site. A
// site.toml that does not validate is still returned, so it can be fixed.
func (s *SiteService) config() (string, *site.Config, error) {
	dir, err := s.dir()
	if err != nil {
		return "", nil, err
	}
	if dir == "" {
		return "", nil, s.a.fail(ErrNoSite, "site.err.no_site")
	}
	c, err := site.LoadConfig(dir)
	if errors.Is(err, site.ErrNoConfig) {
		return "", nil, s.a.fail(ErrNoSite, "site.err.no_site")
	}
	if c == nil {
		return "", nil, err
	}
	c.Today = s.a.day() // scheduled items wait for their day (decision 0127)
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
		return nil, s.a.fail(nil, "site.err.theme_source")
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

// SetupGitHub makes the site folder a Git repository pushed to the GitHub
// repository repo (owner/name or URL) and writes the workflow and the
// server's files into it (life site github). "" = its remote origin's.
func (s *SiteService) SetupGitHub(repo string) (*SiteState, error) {
	end, err := s.begin()
	if err != nil {
		return nil, err
	}
	dir, c, err := s.config()
	if err == nil {
		_, _, err = site.SetupGitHub(context.Background(), dir, c, strings.TrimSpace(repo), "")
	}
	end()
	if err != nil {
		return nil, err
	}
	return s.State()
}

// OpenServerFiles shows the folder with the files for the server.
func (s *SiteService) OpenServerFiles() error {
	dir, _, err := s.config()
	if err != nil {
		return err
	}
	return s.a.openFile(filepath.Join(dir, "deploy"))
}

// Build writes the content and runs hugo into public/ (life site build).
func (s *SiteService) Build() (*SiteBuild, error) { return s.build(false) }

// Push builds, then commits the site folder and pushes it to GitHub, which
// builds the site's images (life site push).
func (s *SiteService) Push() (*SiteBuild, error) { return s.build(true) }

func (s *SiteService) build(push bool) (*SiteBuild, error) {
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
		return nil, s.a.fail(nil, "site.err.no_section")
	}
	ctx := context.Background()
	res, err := site.Generate(ctx, s.a.c.DB, dir, c, s.files(), false)
	if err != nil {
		return nil, err
	}
	out := &SiteBuild{Pages: len(res.Pages), Written: res.Written, Removed: res.Removed, Missing: len(res.MissingFiles),
		Public: filepath.Join(dir, "public")}
	ts, err := site.Targets(dir, c, res, out.Public, false)
	if err != nil {
		return nil, err
	}
	if len(ts) == 0 {
		return nil, s.a.fail(nil, "site.err.nothing_build")
	}
	if push {
		if err := site.CheckPush(dir, c, ts); err != nil {
			return nil, err
		}
	}
	var log bytes.Buffer
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	out.Notes = append([]string{}, res.Notes...)
	err = site.BuildTargets(ctx, c, ts, &log)
	out.Output = tail(log.String(), 8000)
	if err != nil {
		return nil, fmt.Errorf("%w\n%s", site.ExplainFailure(ctx, c, dir, err), out.Output)
	}
	if push {
		r, err := site.Push(ctx, dir, c, ts, "")
		if err != nil {
			return nil, err
		}
		out.Commit, out.Version, out.Actions = r.Commit, r.Version, r.ActionsURL()
		for _, p := range r.Kept {
			out.Notes = append(out.Notes, p+" is yours (changed since Life wrote it): left as it is")
		}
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
// serve): one for the site, or one per section of a domains site, each on
// its own port. It returns the first URL once every server listens. Hugo
// rebuilds when files change: Build or Refresh updates the content while
// they run. port is the single site's (default 1313).
func (s *SiteService) Serve(port int) (string, error) {
	end, err := s.begin()
	if err != nil {
		return "", err
	}
	defer end()
	s.mu.Lock()
	running := len(s.previews) > 0
	var url string
	if running {
		url = s.previews[0].URL
	}
	s.mu.Unlock()
	if running {
		return url, nil
	}
	dir, c, err := s.config()
	if err != nil {
		return "", err
	}
	if err := c.Validate(); err != nil {
		return "", err
	}
	res, err := site.Generate(context.Background(), s.a.c.DB, dir, c, s.files(), false)
	if err != nil {
		return "", err
	}
	ts, err := site.Targets(dir, c, res, "", true)
	if err != nil {
		return "", err
	}
	if len(ts) == 0 {
		return "", s.a.fail(nil, "site.err.nothing_preview")
	}
	if port <= 0 {
		port = 1313
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var wg gosync.WaitGroup
	type started struct {
		i   int
		url string
		err error
		out *readyWriter
	}
	startc := make(chan started, len(ts))
	for i, t := range ts {
		w := &readyWriter{ready: make(chan string, 1)}
		exited := make(chan error, 1)
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := site.ServeTarget(ctx, c, t, "127.0.0.1", port, w)
			cancel() // one server stopped: stop them all
			exited <- err
		}()
		go func() {
			select {
			case u := <-w.ready:
				startc <- started{i: i, url: u, out: w}
			case err := <-exited:
				if err == nil {
					err = errors.New("hugo server stopped")
				}
				if t.Section != "" {
					err = fmt.Errorf("section %q: %w", t.Section, err)
				}
				startc <- started{i: i, err: err, out: w}
			case <-time.After(2 * time.Minute):
				startc <- started{i: i, err: errors.New("hugo server did not start"), out: w}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(done)
		s.mu.Lock()
		if s.done == done {
			s.stop, s.previews, s.done = nil, nil, nil
		}
		s.mu.Unlock()
		s.a.emit.Emit(EventSiteServer, "")
	}()
	previews := make([]SitePreview, len(ts))
	for range ts {
		st := <-startc
		if st.err != nil {
			cancel()
			<-done
			return "", fmt.Errorf("%w\n%s", site.ExplainFailure(context.Background(), c, dir, st.err), tail(st.out.String(), 4000))
		}
		previews[st.i] = SitePreview{Section: ts[st.i].Section, URL: st.url}
	}
	s.mu.Lock()
	s.stop, s.previews, s.done = cancel, previews, done
	s.mu.Unlock()
	s.a.emit.Emit(EventSiteServer, previews[0].URL)
	return previews[0].URL, nil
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

// SiteConfigFile is a Hugo config file of the site, to edit as text.
type SiteConfigFile struct {
	Section string `json:"section"` // "" = the site's own (shared) config
	Path    string `json:"path"`
	Text    string `json:"text"`
}

// SitePageFile is a file of a page section (site.ListPageFiles): its page,
// pages under it, their files, and data files.
type SitePageFile struct {
	Path string `json:"path"` // content/_index.md, content/cv/index.md, content/cv/photo.jpg, data/movies.json
	Size int64  `json:"size"`
	Text bool   `json:"text"` // editable as text
	Kind string `json:"kind"` // the shortcode that shows it (image, pdf, sheet, …); "" for pages and data
}

// SitePageText is a page section's text file, to edit.
type SitePageText struct {
	Section string `json:"section"`
	Path    string `json:"path"` // as in SitePageFile
	File    string `json:"file"` // where it is on disk
	Text    string `json:"text"`
}

// PageFiles lists a page section's files.
func (s *SiteService) PageFiles(section string) ([]SitePageFile, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	dir, c, err := s.config()
	if err != nil {
		return nil, err
	}
	fs, err := site.ListPageFiles(dir, c, section)
	if err != nil {
		return nil, err
	}
	out := []SitePageFile{}
	for _, f := range fs {
		out = append(out, SitePageFile{Path: f.Path, Size: f.Size, Text: f.Text, Kind: f.Kind})
	}
	return out, nil
}

// ReadPageFile reads a page section's text file; content/_index.md before
// you write it is the starter a build would write.
func (s *SiteService) ReadPageFile(section, path string) (*SitePageText, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	dir, c, err := s.config()
	if err != nil {
		return nil, err
	}
	text, err := site.ReadPageFile(dir, c, section, path)
	if err != nil {
		return nil, err
	}
	return &SitePageText{Section: section, Path: path, File: s.pageDiskPath(dir, c, section, path), Text: text}, nil
}

// SavePageFile writes a page section's text file (a page, or a data file,
// which must parse). From then on it is yours: builds never change it, and
// a running preview shows it at once.
func (s *SiteService) SavePageFile(section, path, text string) (*SitePageText, error) {
	end, err := s.begin()
	if err != nil {
		return nil, err
	}
	defer end()
	dir, c, err := s.config()
	if err != nil {
		return nil, err
	}
	if err := site.WritePageFile(dir, c, section, path, text); err != nil {
		return nil, err
	}
	return &SitePageText{Section: section, Path: path, File: s.pageDiskPath(dir, c, section, path), Text: text}, nil
}

// NewSubpage makes a page under a page section, content/<name>/index.md
// (at /<name>/), with its title; it returns the page's path.
func (s *SiteService) NewSubpage(section, name, title string) (string, error) {
	end, err := s.begin()
	if err != nil {
		return "", err
	}
	defer end()
	dir, c, err := s.config()
	if err != nil {
		return "", err
	}
	return site.NewSubpage(dir, c, section, strings.TrimSpace(name), strings.TrimSpace(title))
}

// AddPageFiles copies files of this computer into a folder of a page
// section ("content", "content/cv" or "data"); it returns their paths.
func (s *SiteService) AddPageFiles(section, folder string, files []string) ([]string, error) {
	end, err := s.begin()
	if err != nil {
		return nil, err
	}
	defer end()
	dir, c, err := s.config()
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, f := range files {
		rel, err := site.AddPageFile(dir, c, section, folder, f)
		if err != nil {
			return out, err
		}
		out = append(out, rel)
	}
	return out, nil
}

// RemovePageFile deletes a page section's file.
func (s *SiteService) RemovePageFile(section, path string) error {
	end, err := s.begin()
	if err != nil {
		return err
	}
	defer end()
	dir, c, err := s.config()
	if err != nil {
		return err
	}
	return site.RemovePageFile(dir, c, section, path)
}

// SectionIntro reads an items section's introduction (its _index.md), the
// Markdown shown before its list of items; before it exists, the starter a
// build writes. Path is "introduction".
func (s *SiteService) SectionIntro(section string) (*SitePageText, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	dir, c, err := s.config()
	if err != nil {
		return nil, err
	}
	p, err := site.IntroFilePath(dir, c, section)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		for _, sec := range c.Sections {
			if sec.Name == section {
				b, err = []byte(site.PageStarter(sec)), nil
			}
		}
	}
	if err != nil {
		return nil, err
	}
	return &SitePageText{Section: section, Path: "introduction", File: p, Text: string(b)}, nil
}

// SaveSectionIntro writes an items section's introduction. From then on it
// is yours: builds never change it.
func (s *SiteService) SaveSectionIntro(section, text string) (*SitePageText, error) {
	end, err := s.begin()
	if err != nil {
		return nil, err
	}
	defer end()
	dir, c, err := s.config()
	if err != nil {
		return nil, err
	}
	p, err := site.IntroFilePath(dir, c, section)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		return nil, err
	}
	return &SitePageText{Section: section, Path: "introduction", File: p, Text: text}, nil
}

// pageDiskPath is where a page file is, for the editor's caption; "" when
// the path is refused (the call that follows says why).
func (s *SiteService) pageDiskPath(dir string, c *site.Config, section, path string) string {
	p, _ := site.PageFileDiskPath(dir, c, section, path)
	return p
}

// ConfigFile reads a Hugo config: the site's (section "") or, with layout
// domains, a section's own config.yaml (created when missing).
func (s *SiteService) ConfigFile(section string) (*SiteConfigFile, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	dir, c, err := s.config()
	if err != nil {
		return nil, err
	}
	if section != "" {
		if err := site.EnsureSectionSites(dir, c); err != nil {
			return nil, err
		}
	}
	p, err := site.ConfigFilePath(dir, c, section)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return &SiteConfigFile{Section: section, Path: p, Text: string(b)}, nil
}

// SaveConfigFile writes a Hugo config read with ConfigFile, after checking
// that it parses; hugo reads it at the next build (a running preview
// restarts its site by itself).
func (s *SiteService) SaveConfigFile(section, text string) (*SiteConfigFile, error) {
	end, err := s.begin()
	if err != nil {
		return nil, err
	}
	defer end()
	dir, c, err := s.config()
	if err != nil {
		return nil, err
	}
	p, err := site.ConfigFilePath(dir, c, section)
	if err != nil {
		return nil, err
	}
	if err := site.CheckConfigText(p, text); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		return nil, err
	}
	return &SiteConfigFile{Section: section, Path: p, Text: text}, nil
}

// OpenFolder shows the site folder (or its public/ when built) in the file
// manager.
func (s *SiteService) OpenFolder() error {
	dir, err := s.dir()
	if err != nil {
		return err
	}
	if dir == "" {
		return s.a.fail(ErrNoSite, "site.err.no_site")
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
