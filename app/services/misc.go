package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"life/app/locales"
	"life/core/client"
	"life/core/config"
	"life/core/model"
	"life/core/pairing"
	"life/core/search"
	"life/core/store"
)

// SearchService runs the local full-text search (section 13).
type SearchService struct{ a *App }

// SearchResult is one hit.
type SearchResult struct {
	Ref     string   `json:"ref"`
	Kind    string   `json:"kind"` // item type, or event, task, journal, contact
	Title   string   `json:"title"`
	Snippet string   `json:"snippet,omitempty"`
	Tags    []string `json:"tags"`
	Updated string   `json:"updated"`
}

// Query searches with the query syntax of section 13: free text plus
// type: tag: status: is:archived is:pinned before: after: in:.
func (s *SearchService) Query(text string, limit int) ([]SearchResult, error) {
	q, err := search.Parse(text)
	if err != nil {
		return nil, err
	}
	if limit > 0 {
		q.Limit = limit
	}
	rs, err := search.Run(context.Background(), s.a.c.DB, q)
	if err != nil {
		return nil, err
	}
	out := []SearchResult{}
	for _, r := range rs {
		out = append(out, SearchResult{Ref: r.Ref, Kind: r.Kind, Title: r.Title, Snippet: r.Snippet,
			Tags: nonNil(r.Tags), Updated: s.a.ts(r.Updated.Time)})
	}
	return out, nil
}

// ConflictService lists and resolves conflicts from merging (section 9).
type ConflictService struct{ a *App }

// List returns open field conflicts (all: resolved ones too), then
// conflict copies.
func (s *ConflictService) List(all bool) ([]client.Conflict, error) {
	return s.a.c.Conflicts(context.Background(), all)
}

// Resolve marks a field conflict resolved. Conflict copies are items: keep
// the text you want and delete the other.
func (s *ConflictService) Resolve(id string) error {
	ctx := context.Background()
	c, err := s.a.c.FindConflict(ctx, id)
	if err != nil {
		return err
	}
	if err := s.a.c.DB.ResolveConflict(ctx, c.ID); err != nil {
		return err
	}
	s.a.emit.Emit(EventDataChanged, nil)
	return nil
}

// SettingsService shows and changes settings, and pairs the device.
type SettingsService struct{ a *App }

// Settings are what the settings screen shows. SetConfig changes keys of
// config.toml (decision 0040).
type Settings struct {
	Server     string `json:"server"` // the paired server; "" = not paired
	ServerURL  string `json:"server_url"`
	DeviceName string `json:"device_name"`
	DeviceID   string `json:"device_id"`
	Editor     string `json:"editor"` // for "Edit in $EDITOR" (app.editor, else editor)
	Timezone   string `json:"timezone"`
	WeekStart  string `json:"week_start"`
	DateFormat string `json:"date_format"`
	ConfigFile string `json:"config_file"`
	Database   string `json:"database"`
	Prefs      Prefs  `json:"prefs"`
	// RunEnabled: [app.run] enabled in config.toml (decision 0039).
	RunEnabled bool `json:"run_enabled"`
	// DayFrom and DayTo are the part of the day the calendar's day and week
	// views show, in minutes from midnight (app.calendar.hours, decision
	// 0064); 0 and 1440 when the whole day.
	DayFrom int `json:"day_from"`
	DayTo   int `json:"day_to"`
	// Platform: what works on this device (decision 0034).
	Platform Platform `json:"platform"`
	// LocalOnly: used without a server on purpose, "This device only"
	// (decision 0074).
	LocalOnly bool `json:"local_only"`
	// Config: config.toml's keys, for the form that changes them (decision 0040).
	Config ConfigView `json:"config"`
	// Language is the language the apps speak now: Prefs.Language, else
	// the system's (decision 0097). SystemLanguage is the system's alone.
	Language       string             `json:"language"`
	SystemLanguage string             `json:"system_language"`
	Languages      []locales.Language `json:"languages"`
}

// Prefs are the app's own preferences, kept in desktop.json in the state
// directory: how this app looks, not settings the CLI shares.
type Prefs struct {
	Theme string `json:"theme"` // system (default), light, dark
	// SiteDir is the folder of this device's website (decision 0042).
	SiteDir string `json:"site_dir,omitempty"`
	// KeepQuickList keeps the desktop's quick list open when it opens an
	// item in the quick viewer; by default it closes (decision 0047).
	KeepQuickList bool `json:"keep_quick_list,omitempty"`
	// KeepViewers keeps quick viewers open: each item opens in a viewer of
	// its own instead of replacing the one shown (the viewer's pin,
	// decision 0068).
	KeepViewers bool `json:"keep_viewers,omitempty"`
	// PaletteOpen is where Ctrl+K in the main window opens an item: "here"
	// (the default, also written "") or "viewer", the quick viewer; Shift
	// opens it the other way (decision 0062).
	PaletteOpen string `json:"palette_open,omitempty"`
	// Language is the apps' language on this device: a code of
	// locales.Languages, or "" for the system's (decision 0097).
	Language string `json:"language,omitempty"`
	// SystemLanguages are the languages the web view reports
	// (navigator.languages), kept for what Go writes while no page runs:
	// notifications on Android. Only SetSystemLanguages changes them.
	SystemLanguages []string `json:"system_languages,omitempty"`
	// SavedFilters are the menu's saved filters (decision 0099), on this
	// device. Only SetSavedFilters changes them.
	SavedFilters []SavedFilter `json:"saved_filters,omitempty"`
}

// SavedFilter is a filter of the item lists kept under a name in the menu
// (decision 0099): the list it opens, by its address.
type SavedFilter struct {
	ID   string `json:"id"`   // a ULID; SetSavedFilters gives one to a new filter
	Name string `json:"name"` // what the menu shows
	// Type is the list: "" for every item, an item type, or board.
	Type string `json:"type"`
	// Query is the list's query string, as in its address: tag=linux&period=month.
	Query string `json:"query"`
}

// maxSavedFilters is how many saved filters a device keeps.
const maxSavedFilters = 100

// Get returns the settings.
func (s *SettingsService) Get() (*Settings, error) {
	ctx := context.Background()
	cfgErr := s.a.reloadConfig(false)
	cfg := s.a.c.Config()
	out := &Settings{ServerURL: cfg.Config.ServerURL, Editor: cfg.AppEditor, Timezone: s.a.c.Dav.ZoneName(),
		WeekStart: cfg.Config.WeekStart, DateFormat: cfg.Config.DateFormat, ConfigFile: cfg.File, Database: cfg.DBPath,
		Platform: s.a.opts.Platform, RunEnabled: cfg.Config.App.Run.Enabled}
	out.DayFrom, out.DayTo, _ = config.ParseHours(cfg.Config.App.Calendar.Hours) // checked when loaded
	if out.DayTo == 0 {
		out.DayFrom, out.DayTo = 0, 24*60
	}
	getenv := s.a.opts.Config.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	out.Config = configView(cfg, getenv)
	if cfgErr != nil {
		out.Config.Error = cfgErr.Error()
	}
	db := s.a.c.DB
	for k, p := range map[string]*string{store.StateServerURL: &out.Server, store.StateDeviceID: &out.DeviceID,
		store.StateDeviceName: &out.DeviceName} {
		v, err := db.SyncState(ctx, k)
		if err != nil {
			return nil, err
		}
		*p = v
	}
	localOnly, err := s.a.c.LocalOnly(ctx)
	if err != nil {
		return nil, err
	}
	out.LocalOnly = localOnly
	prefs, err := s.prefs()
	if err != nil {
		return nil, err
	}
	out.Prefs = prefs
	out.Language, out.SystemLanguage, out.Languages = s.a.langOf(prefs), s.a.systemLang(prefs), locales.Languages()
	return out, nil
}

// Prefs returns the app's preferences alone, without the rest of Get.
func (s *SettingsService) Prefs() (Prefs, error) { return s.prefs() }

func (s *SettingsService) prefsPath() string {
	return filepath.Join(s.a.c.Cfg.Paths.StateDir, "desktop.json")
}

func (s *SettingsService) prefs() (Prefs, error) {
	p := Prefs{Theme: "system"}
	b, err := os.ReadFile(s.prefsPath())
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	json.Unmarshal(b, &p) // a damaged file falls back to the defaults
	if p.Theme == "" {
		p.Theme = "system"
	}
	p.PaletteOpen = paletteOpen(p.PaletteOpen)
	return p, nil
}

// SetPrefs saves the app's preferences.
// The site folder is kept as stored: only SiteService.SetDir changes it, so
// a page holding older settings cannot clear it.
func (s *SettingsService) SetPrefs(p Prefs) error {
	cur, err := s.prefs()
	if err != nil {
		return err
	}
	p.SiteDir = cur.SiteDir
	p.SystemLanguages = cur.SystemLanguages
	p.SavedFilters = cur.SavedFilters
	return s.savePrefs(p)
}

// SetSavedFilters replaces the saved filters, in the menu's order
// (decision 0099), and returns them as kept: names trimmed, an ID given to
// each new one. A filter without a name, of an unknown list or with a query
// that does not parse is refused, and nothing changes.
func (s *SettingsService) SetSavedFilters(list []SavedFilter) ([]SavedFilter, error) {
	if len(list) > maxSavedFilters {
		return nil, &model.ValidationError{Field: "saved_filters", Msg: fmt.Sprintf("at most %d", maxSavedFilters)}
	}
	out := []SavedFilter{}
	seen := map[string]bool{}
	for _, f := range list {
		f.Name = strings.TrimSpace(f.Name)
		if f.Name == "" {
			return nil, &model.ValidationError{Field: "name", Msg: "a saved filter needs a name"}
		}
		if len([]rune(f.Name)) > 80 {
			return nil, &model.ValidationError{Field: "name", Msg: "at most 80 characters"}
		}
		if f.Type != "" && f.Type != "board" && !model.ItemType(f.Type).Valid() {
			return nil, &model.ValidationError{Field: "type", Msg: fmt.Sprintf("unknown list %q", f.Type)}
		}
		f.Query = strings.TrimPrefix(strings.TrimSpace(f.Query), "?")
		if _, err := url.ParseQuery(f.Query); err != nil {
			return nil, &model.ValidationError{Field: "query", Msg: err.Error()}
		}
		if f.ID == "" || seen[f.ID] {
			f.ID = model.NewID()
		}
		seen[f.ID] = true
		out = append(out, f)
	}
	cur, err := s.prefs()
	if err != nil {
		return nil, err
	}
	cur.SavedFilters = out
	if err := s.savePrefs(cur); err != nil {
		return nil, err
	}
	return out, nil
}

// SetSystemLanguages keeps the languages the web view reports
// (navigator.languages, best first), so Go speaks the system's language
// too where the environment does not say it (Android).
func (s *SettingsService) SetSystemLanguages(tags []string) error {
	cur, err := s.prefs()
	if err != nil {
		return err
	}
	if len(tags) > 8 {
		tags = tags[:8]
	}
	if slices.Equal(cur.SystemLanguages, tags) {
		return nil
	}
	cur.SystemLanguages = tags
	return s.savePrefs(cur)
}

// paletteOpen keeps a known palette_open value; anything else is the default.
func paletteOpen(v string) string {
	if v == "viewer" {
		return v
	}
	return "here"
}

func (s *SettingsService) savePrefs(p Prefs) error {
	switch p.Theme {
	case "system", "light", "dark":
	default:
		p.Theme = "system"
	}
	if p.PaletteOpen = paletteOpen(p.PaletteOpen); p.PaletteOpen == "here" {
		p.PaletteOpen = "" // the default is not written
	}
	if p.Language != "" && locales.Match(p.Language) != p.Language {
		p.Language = "" // not a language of the apps: the system's
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.prefsPath()), 0o700); err != nil {
		return err
	}
	tmp := s.prefsPath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.prefsPath())
}

// Pair pairs this device with a server (life login) using a code from
// lifed pair, then syncs. serverURL may be a pairing link (the QR code's
// text, decision 0071), which carries the code too.
func (s *SettingsService) Pair(serverURL, code, name string) (*SyncResult, error) {
	ctx := context.Background()
	if pairing.IsLink(serverURL) {
		l, err := pairing.Parse(serverURL)
		if err != nil {
			return nil, err
		}
		serverURL, code = l.Server, l.Code
	}
	u, err := client.ServerURL(serverURL)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(name) == "" {
		name = s.a.opts.DeviceName
	}
	if _, err := s.a.c.Login(ctx, client.Login{ServerURL: u, Code: code, Name: name, KeepToken: true}, s.a.auth); err != nil {
		return nil, err
	}
	return s.a.Sync.SyncNow(false)
}

// SetLocalOnly says this device is used without a server ("This device
// only", decision 0074), or not: the app then shows no "Not paired"
// warnings. A paired device refuses; pairing clears it.
func (s *SettingsService) SetLocalOnly(on bool) error {
	if err := s.a.c.SetLocalOnly(context.Background(), on); err != nil {
		return err
	}
	return nil
}

// Unpair forgets the server and the token (life logout). Local data and
// waiting changes stay. It returns the number of changes still waiting.
func (s *SettingsService) Unpair() (int, error) {
	_, pending, err := s.a.c.Logout(context.Background(), s.a.auth)
	return pending, err
}
