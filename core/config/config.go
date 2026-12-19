package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"life/core/model"
)

// Config is the content of config.toml.
type Config struct {
	ServerURL  string   `toml:"server_url"`
	Editor     string   `toml:"editor"`      // overrides $VISUAL / $EDITOR
	DateFormat string   `toml:"date_format"` // Go layout, e.g. "02.01.2006"
	WeekStart  string   `toml:"week_start"`  // monday … sunday
	Timezone   string   `toml:"timezone"`    // IANA name for times typed without a zone; "" = detect
	Sync       Sync     `toml:"sync"`
	Defaults   Defaults `toml:"defaults"`
	App        App      `toml:"app"`
	Notify     Notify   `toml:"notify"`
	MCP        MCP      `toml:"mcp"`
	Player     Player   `toml:"player"`
}

// MCP is the MCP server `life mcp` (decision 0044).
type MCP struct {
	// Toolsets are the toolsets it offers, by name (notes, articles, …);
	// empty = all of them. core/mcp checks the names.
	Toolsets []string `toml:"toolsets"`
	// ReadOnly offers only the tools that change nothing.
	ReadOnly bool `toml:"read_only"`
}

// App holds settings of the desktop app only.
type App struct {
	// Editor is the external editor of "Edit in $EDITOR". A terminal editor
	// needs a terminal around it ("foot -e nvim"); "" = the editor setting.
	Editor string `toml:"editor"`
	// Vim turns on Vim keys in the desktop app's editor (decision 0095).
	Vim bool `toml:"vim"`
	// PaletteApps lists the Linux desktop's applications in the desktop
	// app's command palette (decision 0096).
	PaletteApps bool `toml:"palette_apps"`
	// Favicons shows bookmarks with their site's icon, fetched from the
	// site and kept on this device (decision 0114); default on.
	Favicons bool `toml:"favicons"`
	// LinkChecks lets the desktop app check bookmarked links in the
	// background, about once a month each (decision 0119); default on.
	LinkChecks bool     `toml:"link_checks"`
	Run        Run      `toml:"run"`
	Calendar   Calendar `toml:"calendar"`
	Spell      Spell    `toml:"spell"`
}

// Spell is the desktop app's spell checking (decision 0094). The Android
// app leaves it to the keyboard.
type Spell struct {
	Enabled bool `toml:"enabled"`
	// Language is the dictionary of items without a lang: field, such as
	// "en", "fr" or "en_GB"; "" = DefaultSpellLanguage.
	Language string `toml:"language"`
}

// DefaultSpellLanguage is Spell.Language when it is empty: the bundled
// English dictionary.
const DefaultSpellLanguage = "en"

// ValidSpellLanguage reports whether lang names a dictionary: "en", "fr",
// "en_GB", "de-CH", "sr_Latn_RS"; "" is allowed (the default).
func ValidSpellLanguage(lang string) bool {
	return lang == "" || spellLanguage.MatchString(lang)
}

var spellLanguage = regexp.MustCompile(`^[A-Za-z]{2,3}([_-][A-Za-z0-9]{2,8}){0,3}$`)

// Notify is what reminds you (decision 0091): the desktop and Android apps
// send notifications, life reminders lists them. config.toml is not synced,
// so each device decides.
type Notify struct {
	Events  bool `toml:"events"`  // an event's alarms (VALARM)
	Tasks   bool `toml:"tasks"`   // a task's alarms, else its due time
	Memos   bool `toml:"memos"`   // a memo's due date
	Overdue bool `toml:"overdue"` // each morning, the open tasks and memos past due
	Sync    bool `toml:"sync"`    // new conflicts, sync or backups failing (the apps)
	// EventBefore is a reminder before events that have no alarm of their
	// own, such as "15m" (at most 7 days); "" = none.
	EventBefore string `toml:"event_before"`
	// DayTime is when a reminder of a day without a time comes: a memo's
	// due date, a task due on a day, the morning's overdue list. "09:00".
	DayTime string `toml:"day_time"`
}

// DefaultDayTime is Notify.DayTime when it is empty.
const DefaultDayTime = "09:00"

// MaxEventBefore is the longest Notify.EventBefore.
const MaxEventBefore = 7 * 24 * time.Hour

var clockPattern = regexp.MustCompile(`^(\d{1,2}):(\d{2})$`)

// ParseClock reads a time of day, "09:00" or "9:30", as minutes from
// midnight; "" is DefaultDayTime.
func ParseClock(s string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		s = DefaultDayTime
	}
	m := clockPattern.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("%q: want a time of day such as 09:00", s)
	}
	h, _ := strconv.Atoi(m[1])
	mm, _ := strconv.Atoi(m[2])
	if h > 23 || mm > 59 {
		return 0, fmt.Errorf("%q: want a time of day such as 09:00", s)
	}
	return h*60 + mm, nil
}

// ParseBefore reads Notify.EventBefore: "" is 0 (no reminder).
func ParseBefore(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 || d > MaxEventBefore {
		return 0, fmt.Errorf("%q: want a duration such as 15m or 1h, at most 168h", s)
	}
	return d, nil
}

// Calendar is the app's calendar (decision 0064).
type Calendar struct {
	// Hours is the part of the day the day and week views show, such as
	// "06:00-22:00" (ParseHours); "" = the whole day.
	Hours string `toml:"hours"`
}

var hoursPattern = regexp.MustCompile(`^(\d{1,2})(?::(\d{2}))?\s*-\s*(\d{1,2})(?::(\d{2}))?$`)

// ParseHours reads a range of hours, "06:00-22:00" (or "6-22", "7:30-19"),
// as minutes from midnight: from is 00:00 to 23:00, to is up to 24:00, and
// the range is at least an hour. "" is the whole day (0, 1440).
func ParseHours(s string) (from, to int, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, 24 * 60, nil
	}
	m := hoursPattern.FindStringSubmatch(s)
	bad := fmt.Errorf("%q: want a range of hours such as 06:00-22:00", s)
	if m == nil {
		return 0, 0, bad
	}
	minutes := func(h, mm string) (int, bool) {
		hv, _ := strconv.Atoi(h)
		mv := 0
		if mm != "" {
			mv, _ = strconv.Atoi(mm)
		}
		return hv*60 + mv, hv <= 24 && mv < 60
	}
	from, ok1 := minutes(m[1], m[2])
	to, ok2 := minutes(m[3], m[4])
	if !ok1 || !ok2 || to > 24*60 {
		return 0, 0, bad
	}
	if to-from < 60 {
		return 0, 0, fmt.Errorf("%q: the end must come at least an hour after the start", s)
	}
	return from, to, nil
}

// Run is the running of code blocks in the desktop app (decision 0039): a
// fenced block marked "<language> run" gets a Run button. It is off until
// enabled here; config.toml is not synced, so each computer decides.
type Run struct {
	Enabled bool   `toml:"enabled"`
	Timeout string `toml:"timeout"` // a Go duration; "" = DefaultRunTimeout
	// Languages adds to or replaces DefaultRunLanguages: a language's
	// program and its arguments, the code is the last argument. An empty
	// list turns a language off.
	Languages map[string][]string `toml:"languages"`
}

// ValidRunLanguage reports whether name can be a language of a "<language>
// run" block: a-z, 0-9, _, + or -, 1 to 32 characters (render.RunBlocks
// reads the same).
func ValidRunLanguage(name string) bool { return runLanguage.MatchString(name) }

var runLanguage = regexp.MustCompile(`^[a-z0-9_+-]{1,32}$`)

// DefaultRunTimeout is how long a block may run without a timeout setting.
const DefaultRunTimeout = 60 * time.Second

// DefaultRunLanguages are the languages that run without a languages setting.
var DefaultRunLanguages = map[string][]string{
	"bash":   {"bash", "-c"},
	"sh":     {"sh", "-c"},
	"python": {"python3", "-c"},
}

// Command is the program and arguments that run lang's code (appended
// last); false when lang does not run.
func (r Run) Command(lang string) ([]string, bool) {
	cmd, ok := r.Languages[lang]
	if !ok {
		cmd, ok = DefaultRunLanguages[lang]
	}
	if !ok || len(cmd) == 0 {
		return nil, false
	}
	return append([]string(nil), cmd...), true
}

// TimeoutDuration is Timeout, or DefaultRunTimeout when unset.
func (r Run) TimeoutDuration() time.Duration {
	if d, err := time.ParseDuration(r.Timeout); err == nil && d > 0 {
		return d
	}
	return DefaultRunTimeout
}

type Sync struct {
	Auto bool `toml:"auto"` // sync in the background after every write command
	// Attachments says when attachment files are downloaded: "lazy" (when
	// opened) or "all" (after every sync). Decision 0032.
	Attachments string `toml:"attachments"`
}

// Values of sync.attachments.
const (
	AttachmentsLazy = "lazy"
	AttachmentsAll  = "all"
)

// Defaults are the collection slugs used when a command names none.
type Defaults struct {
	Notebook    string `toml:"notebook"`
	Calendar    string `toml:"calendar"`
	TaskList    string `toml:"task_list"`
	Journal     string `toml:"journal"`
	Addressbook string `toml:"addressbook"`
}

// Default returns the configuration used when config.toml is missing.
func Default() Config {
	return Config{
		DateFormat: model.DateLayout,
		WeekStart:  "monday",
		Sync:       Sync{Auto: true, Attachments: AttachmentsLazy},
		Defaults:   Defaults{Notebook: "inbox"},
		App:        App{Spell: Spell{Enabled: true}, Favicons: true, LinkChecks: true},
		Notify:     Notify{Events: true, Tasks: true, Memos: true, Overdue: true, Sync: true},
		Player:     Player{Enabled: true},
	}
}

// Options are the inputs that override or locate the configuration.
type Options struct {
	DBFlag     string              // --db
	ConfigFile string              // "" = Paths.ConfigFile()
	Getenv     func(string) string // nil = os.Getenv
	GOOS       string              // "" = runtime.GOOS
	// Root puts every file in one directory instead of the platform's
	// locations: <Root>/config, <Root>/data and <Root>/state. The Android app
	// sets it to its private storage. "" = the platform's locations.
	Root string
}

// Loaded is a resolved configuration.
type Loaded struct {
	Config Config
	Paths  Paths
	File   string // config file that was read (may not exist)
	DBPath string // --db, else $LIFE_DB, else Paths.DB()
	Editor string // config editor, else $VISUAL, else $EDITOR, else platform default
	// AppEditor is the desktop app's external editor: app.editor, else Editor.
	AppEditor string
	// FileDefaults are the [defaults] keys config.toml itself sets, without
	// the built-in notebook: they win over the defaults kept in the database
	// (decision 0033).
	FileDefaults Defaults
	Warnings     []string // unknown keys; not fatal so older builds can read newer files
}

// Load resolves paths, reads the config file if present and applies
// overrides. Precedence: flag, then environment, then file, then defaults.
func Load(opts Options) (*Loaded, error) {
	getenv, goos := opts.Getenv, opts.GOOS
	if getenv == nil {
		getenv = os.Getenv
	}
	if goos == "" {
		goos = runtime.GOOS
	}
	paths, err := resolvePaths(goos, opts.Root, getenv)
	if err != nil {
		return nil, err
	}
	l := &Loaded{Config: Default(), Paths: paths, File: opts.ConfigFile}
	if l.File == "" {
		l.File = paths.ConfigFile()
	}

	data, err := os.ReadFile(l.File)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("config: %w", err)
	default:
		if l.Warnings, err = decode(data, &l.Config); err != nil {
			return nil, fmt.Errorf("config: %s: %w", l.File, err)
		}
		var file struct {
			Defaults Defaults `toml:"defaults"`
		}
		if err := toml.Unmarshal(data, &file); err != nil {
			return nil, fmt.Errorf("config: %s: %w", l.File, err)
		}
		l.FileDefaults = file.Defaults
	}
	if err := l.Config.Validate(); err != nil {
		return nil, fmt.Errorf("config: %s: %w", l.File, err)
	}

	l.DBPath = firstNonEmpty(opts.DBFlag, getenv("LIFE_DB"), paths.DB())
	defaultEditor := "vi"
	if goos == "windows" {
		defaultEditor = "notepad"
	}
	l.Editor = firstNonEmpty(l.Config.Editor, getenv("VISUAL"), getenv("EDITOR"), defaultEditor)
	l.AppEditor = firstNonEmpty(l.Config.App.Editor, l.Editor)
	return l, nil
}

// decode reads TOML into c, returning unknown keys as warnings.
func decode(data []byte, c *Config) ([]string, error) {
	dec := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields()
	err := dec.Decode(c)
	var missing *toml.StrictMissingError
	if !errors.As(err, &missing) {
		return nil, err
	}
	// Known fields were decoded before the strict check failed; decode again
	// leniently to be sure they all are, then report the unknown keys.
	if err := toml.Unmarshal(data, c); err != nil {
		return nil, err
	}
	var warnings []string
	for _, e := range missing.Errors {
		warnings = append(warnings, fmt.Sprintf("unknown key %q ignored", strings.Join(e.Key(), ".")))
	}
	return warnings, nil
}

var weekdays = []string{"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday"}

// Validate checks every field.
func (c *Config) Validate() error {
	if c.ServerURL != "" {
		u, err := url.Parse(c.ServerURL)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return &model.ValidationError{Field: "server_url", Msg: fmt.Sprintf("%q: want an https:// URL (TLS is always on)", c.ServerURL)}
		}
	}
	if !validDateFormat(c.DateFormat) {
		return &model.ValidationError{Field: "date_format", Msg: fmt.Sprintf("%q: want a Go date layout with year, month and day, e.g. 2006-01-02", c.DateFormat)}
	}
	found := false
	for _, d := range weekdays {
		found = found || c.WeekStart == d
	}
	if !found {
		return &model.ValidationError{Field: "week_start", Msg: fmt.Sprintf("%q: want monday … sunday", c.WeekStart)}
	}
	if c.Sync.Attachments != AttachmentsLazy && c.Sync.Attachments != AttachmentsAll {
		return &model.ValidationError{Field: "sync.attachments", Msg: fmt.Sprintf("%q: want lazy or all", c.Sync.Attachments)}
	}
	if t := c.App.Run.Timeout; t != "" {
		if d, err := time.ParseDuration(t); err != nil || d <= 0 || d > 24*time.Hour {
			return &model.ValidationError{Field: "app.run.timeout", Msg: fmt.Sprintf("%q: want a duration such as 60s or 5m, at most 24h", t)}
		}
	}
	for lang, cmd := range c.App.Run.Languages {
		if !ValidRunLanguage(lang) {
			return &model.ValidationError{Field: "app.run.languages." + lang, Msg: "a language is a-z, 0-9, _, + or -, at most 32 characters"}
		}
		if len(cmd) > 0 && strings.TrimSpace(cmd[0]) == "" {
			return &model.ValidationError{Field: "app.run.languages." + lang, Msg: "the program is empty; use [] to turn the language off"}
		}
	}
	if err := c.Player.Validate(); err != nil {
		return err
	}
	if !ValidSpellLanguage(c.App.Spell.Language) {
		return &model.ValidationError{Field: "app.spell.language", Msg: fmt.Sprintf("%q is not a language: use en, fr, en_GB…", c.App.Spell.Language)}
	}
	if _, err := ParseClock(c.Notify.DayTime); err != nil {
		return &model.ValidationError{Field: "notify.day_time", Msg: err.Error()}
	}
	if _, err := ParseBefore(c.Notify.EventBefore); err != nil {
		return &model.ValidationError{Field: "notify.event_before", Msg: err.Error()}
	}
	if _, _, err := ParseHours(c.App.Calendar.Hours); err != nil {
		return &model.ValidationError{Field: "app.calendar.hours", Msg: err.Error()}
	}
	if c.Timezone != "" {
		if _, err := time.LoadLocation(c.Timezone); err != nil || c.Timezone == "Local" {
			return &model.ValidationError{Field: "timezone", Msg: fmt.Sprintf("%q: want an IANA time zone name such as Europe/Brussels, or UTC", c.Timezone)}
		}
	}
	for field, slug := range map[string]string{
		"defaults.notebook": c.Defaults.Notebook, "defaults.calendar": c.Defaults.Calendar,
		"defaults.task_list": c.Defaults.TaskList, "defaults.journal": c.Defaults.Journal,
		"defaults.addressbook": c.Defaults.Addressbook,
	} {
		if slug == "" {
			continue
		}
		if err := model.ValidateSlug(slug); err != nil {
			return &model.ValidationError{Field: field, Msg: err.Error()}
		}
	}
	if c.Defaults.Notebook == "" {
		return &model.ValidationError{Field: "defaults.notebook", Msg: "empty"}
	}
	return nil
}

// validDateFormat reports whether layout formats and parses back a date
// unambiguously (it holds a year, month and day).
func validDateFormat(layout string) bool {
	ref := time.Date(2031, 12, 29, 0, 0, 0, 0, time.UTC)
	s := ref.Format(layout)
	back, err := time.Parse(layout, s)
	return err == nil && back.Equal(ref)
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}
