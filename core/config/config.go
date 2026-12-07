package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"runtime"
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
}

// App holds settings of the desktop app only.
type App struct {
	// Editor is the external editor of "Edit in $EDITOR". A terminal editor
	// needs a terminal around it ("foot -e nvim"); "" = the editor setting.
	Editor string `toml:"editor"`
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
