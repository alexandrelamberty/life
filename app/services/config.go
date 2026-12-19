package services

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"life/core/config"
	"life/core/dav"
)

// Changing config.toml from the app (decision 0040). The form sends one
// key at a time; config.SetKeys changes only that key's lines, checks the
// result and writes it; the configuration is then read again and applied
// to the running client. A file changed by hand or by the CLI is read again
// the next time the settings are shown.

// ConfigView is config.toml as the settings form edits it: each key's
// value (its default when the file does not set it) and which keys the
// file sets.
type ConfigView struct {
	ServerURL       string `json:"server_url"`
	Editor          string `json:"editor"`
	DateFormat      string `json:"date_format"`
	WeekStart       string `json:"week_start"`
	Timezone        string `json:"timezone"`    // "" = automatic
	SystemZone      string `json:"system_zone"` // the zone "automatic" gives now
	SyncAuto        bool   `json:"sync_auto"`
	SyncAttachments string `json:"sync_attachments"`
	// Defaults are the [defaults] keys the file sets (notebook, calendar,
	// task_list, journal, addressbook); they win over the Collections page.
	Defaults  map[string]string `json:"defaults"`
	AppEditor string            `json:"app_editor"`
	Vim       bool              `json:"vim"` // app.vim: Vim keys in the editor (decision 0095)
	// PaletteApps: app.palette_apps, applications in the palette (decision 0096).
	PaletteApps bool `json:"palette_apps"`
	// Favicons: app.favicons, site icons on bookmarks (decision 0114).
	Favicons bool `json:"favicons"`
	// LinkChecks: app.link_checks, bookmark link checks (decision 0119).
	LinkChecks bool   `json:"link_checks"`
	RunEnabled bool   `json:"run_enabled"`
	RunTimeout string `json:"run_timeout"` // "" = the default
	// CalendarHours is app.calendar.hours as written ("" = the whole day).
	CalendarHours string `json:"calendar_hours"`
	// Languages are the [app.run.languages] the file sets; an empty list
	// turns a language off. DefaultLanguages run without a setting.
	Languages        map[string][]string `json:"languages"`
	DefaultLanguages map[string][]string `json:"default_languages"`
	DefaultTimeout   string              `json:"default_timeout"`
	EnvEditor        string              `json:"env_editor"` // the editor when editor is empty
	// Notify is [notify]: the reminders of this device (decision 0091).
	Notify NotifyConfig `json:"notify"`
	// Player is [player]: the local video player (decision 0120).
	Player PlayerConfig `json:"player"`
	// Set lists the dotted keys the file sets.
	Set []string `json:"set"`
	// Error: the file has an error since it was last read; the values are
	// those of before. Saving from the form is refused until it is fixed.
	Error string `json:"error,omitempty"`
}

// NotifyConfig is config.toml's [notify] for the form.
type NotifyConfig struct {
	Events      bool   `json:"events"`
	Tasks       bool   `json:"tasks"`
	Memos       bool   `json:"memos"`
	Overdue     bool   `json:"overdue"`
	Sync        bool   `json:"sync"`
	EventBefore string `json:"event_before"` // "" = none
	DayTime     string `json:"day_time"`     // "" = 09:00
}

// PlayerConfig is config.toml's [player] for the form. Command is empty
// when the file sets none: DefaultCommand plays.
type PlayerConfig struct {
	Enabled        bool     `json:"enabled"`
	Command        []string `json:"command"`
	Quality        string   `json:"quality"` // "" = best
	YtdlFormat     string   `json:"ytdl_format"`
	YtdlPath       string   `json:"ytdl_path"`
	ConfigDir      string   `json:"config_dir"`
	DefaultCommand []string `json:"default_command"`
	Qualities      []string `json:"qualities"`
}

// ConfigChange sets Key to Value: a string, a boolean, a list of strings
// (a language's command), or null to remove the key so its default applies.
type ConfigChange struct {
	Key   string `json:"key"`
	Value any    `json:"value"`
}

// configKeys are the keys the form may set, with the kind of their value.
var configKeys = map[string]string{
	"server_url": "string", "editor": "string", "date_format": "string", "week_start": "string",
	"timezone": "string", "sync.auto": "bool", "sync.attachments": "string",
	"defaults.notebook": "string", "defaults.calendar": "string", "defaults.task_list": "string",
	"defaults.journal": "string", "defaults.addressbook": "string",
	"app.editor": "string", "app.run.enabled": "bool", "app.run.timeout": "string",
	"app.calendar.hours": "string", "app.spell.enabled": "bool", "app.vim": "bool", "app.palette_apps": "bool", "app.favicons": "bool", "app.link_checks": "bool", "app.spell.language": "string",
	"notify.events": "bool", "notify.tasks": "bool", "notify.memos": "bool", "notify.overdue": "bool",
	"notify.sync": "bool", "notify.event_before": "string", "notify.day_time": "string",
	"player.enabled": "bool", "player.command": "list", "player.quality": "string", "player.ytdl_format": "string",
	"player.ytdl_path": "string", "player.config_dir": "string",
}

const languagePrefix = "app.run.languages."

// SetConfig changes keys of config.toml, applies them and returns the
// settings as they are now. A value the rules refuse changes nothing; the
// error names the key.
func (s *SettingsService) SetConfig(changes []ConfigChange) (*Settings, error) {
	if err := s.a.reloadConfig(false); err != nil {
		return nil, s.a.fail(err, "config.err.broken", "error", err)
	}
	cs := make([]config.Change, 0, len(changes))
	for _, ch := range changes {
		c, err := configChange(ch)
		if err != nil {
			return nil, err
		}
		cs = append(cs, c)
	}
	s.a.cfgMu.Lock()
	err := config.SetKeys(s.a.c.Config().File, cs)
	s.a.cfgMu.Unlock()
	if err != nil {
		return nil, err
	}
	if err := s.a.reloadConfig(true); err != nil {
		return nil, err
	}
	return s.Get()
}

// configChange checks a change from the form and makes it a config.Change.
func configChange(ch ConfigChange) (config.Change, error) {
	kind, ok := configKeys[ch.Key]
	key := ch.Key
	if lang, isLang := strings.CutPrefix(ch.Key, languagePrefix); isLang {
		if !config.ValidRunLanguage(lang) {
			return config.Change{}, fmt.Errorf("%q: a language is a-z, 0-9, _, + or -, at most 32 characters", lang)
		}
		kind, ok = "list", true
		if strings.ContainsAny(lang, "+") {
			key = languagePrefix + `"` + lang + `"`
		}
	}
	if !ok {
		return config.Change{}, fmt.Errorf("%q cannot be set here", ch.Key)
	}
	if ch.Value == nil {
		return config.Change{Key: key}, nil
	}
	switch kind {
	case "string":
		if v, ok := ch.Value.(string); ok {
			return config.Change{Key: key, Value: v}, nil
		}
	case "bool":
		if v, ok := ch.Value.(bool); ok {
			return config.Change{Key: key, Value: v}, nil
		}
	case "list":
		var list []string
		switch v := ch.Value.(type) {
		case []string:
			list = v
		case []any:
			for _, x := range v {
				s, ok := x.(string)
				if !ok {
					return config.Change{}, fmt.Errorf("%s: want a list of words", ch.Key)
				}
				list = append(list, s)
			}
		default:
			return config.Change{}, fmt.Errorf("%s: want a list of words", ch.Key)
		}
		return config.Change{Key: key, Value: append([]string{}, list...)}, nil
	}
	return config.Change{}, fmt.Errorf("%s: want a %s", ch.Key, kind)
}

// configState remembers the config file as last read, to notice changes
// made outside the app.
type configState struct {
	mod  time.Time
	size int64
	err  string // the error of a file that did not load
}

// reloadConfig reads config.toml again when it changed since it was last
// read (always when force), and applies it. A file that does not load
// keeps the configuration in use and returns its error.
func (a *App) reloadConfig(force bool) error {
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	file := a.c.Config().File
	st, err := os.Stat(file)
	var mod time.Time
	var size int64 = -1
	if err == nil {
		mod, size = st.ModTime(), st.Size()
	}
	if !force && mod.Equal(a.cfgState.mod) && size == a.cfgState.size {
		if a.cfgState.err != "" {
			return errors.New(a.cfgState.err)
		}
		return nil
	}
	a.cfgState = configState{mod: mod, size: size}
	cfg, err := config.Load(a.opts.Config)
	if err != nil {
		a.cfgState.err = err.Error()
		return err
	}
	zone := a.c.Reconfigure(cfg)
	a.c.Flow.SetEditor(cfg.AppEditor)
	if zone {
		a.emit.Emit(EventDataChanged, nil)
	}
	return nil
}

// noteConfig records the config file as read at start.
func (a *App) noteConfig() {
	if st, err := os.Stat(a.c.Config().File); err == nil {
		a.cfgState = configState{mod: st.ModTime(), size: st.Size()}
	} else {
		a.cfgState = configState{size: -1}
	}
}

// configView builds the form's view of cfg.
func configView(cfg *config.Loaded, getenv func(string) string) ConfigView {
	c := cfg.Config
	v := ConfigView{ServerURL: c.ServerURL, Editor: c.Editor, DateFormat: c.DateFormat, WeekStart: c.WeekStart,
		Timezone: c.Timezone, SystemZone: dav.LocalZone(""), SyncAuto: c.Sync.Auto, SyncAttachments: c.Sync.Attachments,
		Defaults: map[string]string{}, AppEditor: c.App.Editor, Vim: c.App.Vim, PaletteApps: c.App.PaletteApps, Favicons: c.App.Favicons, LinkChecks: c.App.LinkChecks, RunEnabled: c.App.Run.Enabled, RunTimeout: c.App.Run.Timeout, CalendarHours: c.App.Calendar.Hours,
		Languages: map[string][]string{}, DefaultLanguages: maps.Clone(config.DefaultRunLanguages),
		DefaultTimeout: fmt.Sprintf("%gs", config.DefaultRunTimeout.Seconds()), EnvEditor: firstSet(getenv("VISUAL"), getenv("EDITOR")),
		Notify: NotifyConfig{Events: c.Notify.Events, Tasks: c.Notify.Tasks, Memos: c.Notify.Memos, Overdue: c.Notify.Overdue,
			Sync: c.Notify.Sync, EventBefore: c.Notify.EventBefore, DayTime: c.Notify.DayTime},
		Player: PlayerConfig{Enabled: c.Player.Enabled, Command: append([]string{}, c.Player.Command...), Quality: c.Player.Quality,
			YtdlFormat: c.Player.YtdlFormat, YtdlPath: c.Player.YtdlPath, ConfigDir: c.Player.ConfigDir,
			DefaultCommand: slices.Clone(config.DefaultPlayer), Qualities: slices.Clone(config.PlayerQualities)}}
	for k, x := range map[string]string{"notebook": cfg.FileDefaults.Notebook, "calendar": cfg.FileDefaults.Calendar,
		"task_list": cfg.FileDefaults.TaskList, "journal": cfg.FileDefaults.Journal, "addressbook": cfg.FileDefaults.Addressbook} {
		if x != "" {
			v.Defaults[k] = x
		}
	}
	for k, cmd := range c.App.Run.Languages {
		v.Languages[k] = append([]string{}, cmd...)
	}
	if b, err := os.ReadFile(cfg.File); err == nil {
		v.Set = slices.Sorted(maps.Keys(config.FileKeys(b)))
	}
	if v.Set == nil {
		v.Set = []string{}
	}
	return v
}

func firstSet(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}
