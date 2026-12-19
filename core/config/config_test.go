package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"life/core/model"
)

func env(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

func TestResolvePaths(t *testing.T) {
	cases := []struct {
		name string
		goos string
		env  map[string]string
		want Paths
		ok   bool
	}{
		{"linux", "linux", map[string]string{"HOME": "/home/u"},
			Paths{"/home/u/.config/life", "/home/u/.local/share/life", "/home/u/.local/state/life"}, true},
		{"linux xdg", "linux", map[string]string{"HOME": "/home/u", "XDG_CONFIG_HOME": "/c", "XDG_DATA_HOME": "/d", "XDG_STATE_HOME": "/s"},
			Paths{"/c/life", "/d/life", "/s/life"}, true},
		{"linux relative xdg ignored", "linux", map[string]string{"HOME": "/home/u", "XDG_DATA_HOME": "rel"},
			Paths{"/home/u/.config/life", "/home/u/.local/share/life", "/home/u/.local/state/life"}, true},
		{"freebsd", "freebsd", map[string]string{"HOME": "/usr/home/u"},
			Paths{"/usr/home/u/.config/life", "/usr/home/u/.local/share/life", "/usr/home/u/.local/state/life"}, true},
		{"linux no home", "linux", map[string]string{}, Paths{}, false},
		{"darwin", "darwin", map[string]string{"HOME": "/Users/u"},
			Paths{"/Users/u/Library/Application Support/life", "/Users/u/Library/Application Support/life", "/Users/u/Library/Application Support/life/state"}, true},
		{"darwin xdg", "darwin", map[string]string{"HOME": "/Users/u", "XDG_CONFIG_HOME": "/Users/u/.config"},
			Paths{"/Users/u/.config/life", "/Users/u/Library/Application Support/life", "/Users/u/Library/Application Support/life/state"}, true},
		{"windows", "windows", map[string]string{"APPDATA": `C:\Users\u\AppData\Roaming`, "LOCALAPPDATA": `C:\Users\u\AppData\Local`},
			Paths{`C:\Users\u\AppData\Roaming\life`, `C:\Users\u\AppData\Local\life`, `C:\Users\u\AppData\Local\life\state`}, true},
		{"windows xdg", "windows", map[string]string{"APPDATA": `C:\R`, "LOCALAPPDATA": `C:\L`, "XDG_CONFIG_HOME": `D:\cfg`, "XDG_DATA_HOME": "/unix"},
			Paths{`D:\cfg\life`, `C:\L\life`, `C:\L\life\state`}, true},
		{"windows no appdata", "windows", map[string]string{"LOCALAPPDATA": `C:\L`}, Paths{}, false},
	}
	rootCases := []struct {
		name, goos, root string
		env              map[string]string
		want             Paths
		ok               bool
	}{
		{"android root, no HOME", "android", "/data/user/0/org.lifesuite.android/files", map[string]string{},
			Paths{"/data/user/0/org.lifesuite.android/files/config", "/data/user/0/org.lifesuite.android/files/data", "/data/user/0/org.lifesuite.android/files/state"}, true},
		{"root wins over HOME and XDG", "linux", "/r", map[string]string{"HOME": "/home/u", "XDG_DATA_HOME": "/d"},
			Paths{"/r/config", "/r/data", "/r/state"}, true},
		{"windows root", "windows", `C:\R`, map[string]string{}, Paths{`C:\R\config`, `C:\R\data`, `C:\R\state`}, true},
		{"relative root", "android", "files", map[string]string{}, Paths{}, false},
	}
	for _, c := range rootCases {
		t.Run(c.name, func(t *testing.T) {
			got, err := resolvePaths(c.goos, c.root, env(c.env))
			if (err == nil) != c.ok {
				t.Fatalf("err = %v, want ok=%v", err, c.ok)
			}
			if got != c.want {
				t.Fatalf("got  %+v\nwant %+v", got, c.want)
			}
		})
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := resolvePaths(c.goos, "", env(c.env))
			if (err == nil) != c.ok {
				t.Fatalf("err = %v, want ok=%v", err, c.ok)
			}
			if got != c.want {
				t.Fatalf("got  %+v\nwant %+v", got, c.want)
			}
		})
	}
}

func TestPathHelpers(t *testing.T) {
	p, _ := resolvePaths("linux", "", env(map[string]string{"HOME": "/h"}))
	got := []string{p.ConfigFile(), p.Templates(), p.DB(), p.Blobs(), p.Edits()}
	want := []string{"/h/.config/life/config.toml", "/h/.config/life/templates", "/h/.local/share/life/life.db",
		"/h/.local/share/life/blobs", "/h/.local/state/life/edits"}
	for i := range got {
		if filepath.ToSlash(got[i]) != want[i] {
			t.Errorf("got %q, want %q", got[i], want[i])
		}
	}
}

// load writes body (if non-nil) to a temp config.toml and loads it.
func load(t *testing.T, body *string, opts Options, vars map[string]string) (*Loaded, error) {
	t.Helper()
	dir := t.TempDir()
	if vars == nil {
		vars = map[string]string{}
	}
	if _, ok := vars["HOME"]; !ok {
		vars["HOME"] = dir
	}
	opts.Getenv, opts.GOOS = env(vars), "linux"
	opts.ConfigFile = filepath.Join(dir, "config.toml")
	if body != nil {
		if err := os.WriteFile(opts.ConfigFile, []byte(*body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return Load(opts)
}

func ptr(s string) *string { return &s }

func TestLoadMissingFileGivesDefaults(t *testing.T) {
	l, err := load(t, nil, Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(l.Config, Default()) || len(l.Warnings) != 0 {
		t.Fatalf("config = %+v, warnings = %v", l.Config, l.Warnings)
	}
}

func TestLoadFullFile(t *testing.T) {
	body := `
server_url = "https://lifed.example.ts.net"
editor = "nvim"
date_format = "02.01.2006"
week_start = "sunday"

[sync]
auto = false
attachments = "all"

[defaults]
notebook = "notes"
calendar = "personal"
task_list = "tasks"
journal = "journal"
addressbook = "contacts"

[app]
editor = "foot -e nvim"
`
	l, err := load(t, &body, Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		ServerURL: "https://lifed.example.ts.net", Editor: "nvim", DateFormat: "02.01.2006", WeekStart: "sunday",
		Sync:     Sync{Auto: false, Attachments: AttachmentsAll},
		Defaults: Defaults{Notebook: "notes", Calendar: "personal", TaskList: "tasks", Journal: "journal", Addressbook: "contacts"},
		App:      App{Editor: "foot -e nvim", Favicons: true, LinkChecks: true, Spell: Default().App.Spell},
		Notify:   Default().Notify,
		Player:   Default().Player,
	}
	if !reflect.DeepEqual(l.Config, want) {
		t.Fatalf("got  %+v\nwant %+v", l.Config, want)
	}
	if l.Editor != "nvim" || l.AppEditor != "foot -e nvim" {
		t.Fatalf("Editor = %q, AppEditor = %q", l.Editor, l.AppEditor)
	}
	if l.FileDefaults != want.Defaults {
		t.Fatalf("FileDefaults = %+v", l.FileDefaults)
	}
}

func TestLoadPartialFileKeepsDefaults(t *testing.T) {
	l, err := load(t, ptr(`editor = "hx"`), Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !l.Config.Sync.Auto || l.Config.Sync.Attachments != AttachmentsLazy || l.Config.Defaults.Notebook != "inbox" ||
		l.Config.WeekStart != "monday" {
		t.Fatalf("defaults lost: %+v", l.Config)
	}
	// The built-in notebook is not a default the file sets (decision 0033).
	if l.FileDefaults != (Defaults{}) {
		t.Fatalf("FileDefaults = %+v", l.FileDefaults)
	}
	l, err = load(t, ptr("[defaults]\ntask_list = \"todo\""), Options{}, nil)
	if err != nil || l.FileDefaults != (Defaults{TaskList: "todo"}) {
		t.Fatalf("FileDefaults = %+v, %v", l.FileDefaults, err)
	}
}

func TestLoadUnknownKeysWarn(t *testing.T) {
	body := `
editor = "nvim"
token = "secret"
[sync]
auto = false
interval = 5
`
	l, err := load(t, &body, Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l.Config.Editor != "nvim" || l.Config.Sync.Auto {
		t.Fatalf("known keys not applied: %+v", l.Config)
	}
	got := strings.Join(l.Warnings, "|")
	if !strings.Contains(got, `"token"`) || !strings.Contains(got, `"sync.interval"`) || len(l.Warnings) != 2 {
		t.Fatalf("warnings = %v", l.Warnings)
	}
}

func TestLoadInvalid(t *testing.T) {
	cases := []struct {
		name, body, field string
	}{
		{"http url", `server_url = "http://lifed.lan"`, "server_url"},
		{"relative url", `server_url = "lifed.lan"`, "server_url"},
		{"date format without day", `date_format = "2006-01"`, "date_format"},
		{"date format garbage", `date_format = "YYYY-MM-DD"`, "date_format"},
		{"week start", `week_start = "Mon"`, "week_start"},
		{"attachments", "[sync]\nattachments = \"some\"", "sync.attachments"},
		{"time zone", `timezone = "Mars/Olympus"`, "timezone"},
		{"local zone", `timezone = "Local"`, "timezone"},
		{"empty notebook", "[defaults]\nnotebook = \"\"", "defaults.notebook"},
		{"bad slug", "[defaults]\ncalendar = \"a/b\"", "defaults.calendar"},
		{"run timeout", "[app.run]\ntimeout = \"soon\"", "app.run.timeout"},
		{"negative run timeout", "[app.run]\ntimeout = \"-5s\"", "app.run.timeout"},
		{"empty run program", "[app.run.languages]\nnode = [\"\", \"-e\"]", "app.run.languages.node"},
		{"calendar hours", "[app.calendar]\nhours = \"morning\"", "app.calendar.hours"},
		{"calendar hours backwards", "[app.calendar]\nhours = \"22:00-06:00\"", "app.calendar.hours"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := load(t, &c.body, Options{}, nil)
			var ve *model.ValidationError
			if !errors.As(err, &ve) || ve.Field != c.field {
				t.Fatalf("err = %v, want ValidationError on %s", err, c.field)
			}
		})
	}
}

func TestRunSettings(t *testing.T) {
	l, err := load(t, nil, Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := l.Config.App.Run
	if r.Enabled || r.TimeoutDuration() != DefaultRunTimeout {
		t.Fatalf("defaults: %+v, %v", r, r.TimeoutDuration())
	}
	if cmd, ok := r.Command("bash"); !ok || !reflect.DeepEqual(cmd, []string{"bash", "-c"}) {
		t.Errorf("default bash = %v, %v", cmd, ok)
	}

	body := "[app.run]\nenabled = true\ntimeout = \"5m\"\n[app.run.languages]\nnode = [\"node\", \"-e\"]\npython = [\"python3.12\", \"-c\"]\nsh = []\n"
	if l, err = load(t, &body, Options{}, nil); err != nil {
		t.Fatal(err)
	}
	r = l.Config.App.Run
	if !r.Enabled || r.TimeoutDuration() != 5*time.Minute {
		t.Fatalf("file: %+v", r)
	}
	for lang, want := range map[string][]string{
		"node":   {"node", "-e"},       // added
		"python": {"python3.12", "-c"}, // replaced
		"bash":   {"bash", "-c"},       // default kept
		"sh":     nil,                  // turned off
		"ruby":   nil,                  // never set
	} {
		got, ok := r.Command(lang)
		if ok != (want != nil) || !reflect.DeepEqual(got, want) {
			t.Errorf("Command(%q) = %v, %v; want %v", lang, got, ok, want)
		}
	}
	cmd, _ := r.Command("bash")
	cmd[0] = "changed"
	if again, _ := r.Command("bash"); again[0] != "bash" {
		t.Error("Command returns the defaults themselves, not a copy")
	}
}

func TestLoadSyntaxError(t *testing.T) {
	if _, err := load(t, ptr(`editor = `), Options{}, nil); err == nil {
		t.Fatal("want error")
	}
	if _, err := load(t, ptr(`week_start = 3`), Options{}, nil); err == nil {
		t.Fatal("type mismatch: want error")
	}
}

func TestDBPathPrecedence(t *testing.T) {
	cases := []struct {
		name, root, flag, envDB, want string
	}{
		{"default", "", "", "", "/h/.local/share/life/life.db"},
		{"env", "", "", "/env.db", "/env.db"},
		{"flag over env", "", "/flag.db", "/env.db", "/flag.db"},
		{"root", "/r", "", "", "/r/data/life.db"},
		{"env over root", "/r", "", "/env.db", "/env.db"},
		{"flag over root", "/r", "/flag.db", "", "/flag.db"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l, err := load(t, nil, Options{DBFlag: c.flag, Root: c.root}, map[string]string{"HOME": "/h", "LIFE_DB": c.envDB})
			if err != nil {
				t.Fatal(err)
			}
			if filepath.ToSlash(l.DBPath) != c.want {
				t.Fatalf("DBPath = %q, want %q", l.DBPath, c.want)
			}
		})
	}
}

func TestEditorPrecedence(t *testing.T) {
	cases := []struct {
		name, file, visual, editor, want string
	}{
		{"default", "", "", "", "vi"},
		{"editor", "", "", "nano", "nano"},
		{"visual over editor", "", "code -w", "nano", "code -w"},
		{"config over env", `editor = "hx"`, "code -w", "nano", "hx"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l, err := load(t, &c.file, Options{}, map[string]string{"VISUAL": c.visual, "EDITOR": c.editor})
			if err != nil {
				t.Fatal(err)
			}
			if l.Editor != c.want || l.AppEditor != c.want {
				t.Fatalf("Editor = %q, AppEditor = %q, want %q", l.Editor, l.AppEditor, c.want)
			}
		})
	}
	l, err := Load(Options{GOOS: "windows", Getenv: env(map[string]string{"APPDATA": `C:\R`, "LOCALAPPDATA": `C:\L`}), ConfigFile: filepath.Join(t.TempDir(), "none.toml")})
	if err != nil || l.Editor != "notepad" {
		t.Fatalf("windows editor = %v, %v", l, err)
	}
}

func TestLoadUnreadableFile(t *testing.T) {
	dir := t.TempDir() // a directory is not a readable config file
	_, err := Load(Options{GOOS: "linux", Getenv: env(map[string]string{"HOME": dir}), ConfigFile: dir})
	if err == nil {
		t.Fatal("want error")
	}
}

func TestParseHours(t *testing.T) {
	cases := []struct {
		in       string
		from, to int
		ok       bool
	}{
		{"", 0, 1440, true},
		{"06:00-22:00", 360, 1320, true},
		{"6-22", 360, 1320, true},
		{" 7:30 - 19 ", 450, 1140, true},
		{"0-24", 0, 1440, true},
		{"00:00-24:00", 0, 1440, true},
		{"08:00-09:00", 480, 540, true},
		{"08:00-08:59", 0, 0, false}, // less than an hour
		{"22:00-06:00", 0, 0, false}, // backwards
		{"06:00-24:30", 0, 0, false},
		{"25-26", 0, 0, false},
		{"06:60-22:00", 0, 0, false},
		{"6am-10pm", 0, 0, false},
		{"06:00", 0, 0, false},
	}
	for _, c := range cases {
		from, to, err := ParseHours(c.in)
		if (err == nil) != c.ok || (c.ok && (from != c.from || to != c.to)) {
			t.Errorf("%q: %d, %d, %v; want %d, %d, ok %v", c.in, from, to, err, c.from, c.to, c.ok)
		}
	}
}

func TestParseClock(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int
		ok   bool
	}{
		{"", 9 * 60, true},
		{"09:00", 9 * 60, true},
		{"7:30", 7*60 + 30, true},
		{" 23:59 ", 23*60 + 59, true},
		{"00:00", 0, true},
		{"24:00", 0, false},
		{"9", 0, false},
		{"9:5", 0, false},
		{"12:60", 0, false},
		{"noon", 0, false},
	} {
		got, err := ParseClock(c.in)
		if (err == nil) != c.ok || (c.ok && got != c.want) {
			t.Errorf("ParseClock(%q) = %d, %v; want %d, ok %v", c.in, got, err, c.want, c.ok)
		}
	}
}

func TestParseBefore(t *testing.T) {
	for _, c := range []struct {
		in   string
		want time.Duration
		ok   bool
	}{
		{"", 0, true},
		{"15m", 15 * time.Minute, true},
		{"1h30m", 90 * time.Minute, true},
		{"168h", MaxEventBefore, true},
		{"169h", 0, false},
		{"0s", 0, false},
		{"-5m", 0, false},
		{"15", 0, false},
	} {
		got, err := ParseBefore(c.in)
		if (err == nil) != c.ok || (c.ok && got != c.want) {
			t.Errorf("ParseBefore(%q) = %v, %v; want %v, ok %v", c.in, got, err, c.want, c.ok)
		}
	}
}

func TestValidateNotify(t *testing.T) {
	for field, n := range map[string]Notify{
		"notify.day_time":     {DayTime: "25:00"},
		"notify.event_before": {EventBefore: "soon"},
	} {
		c := Default()
		c.Notify = n
		var ve *model.ValidationError
		if err := c.Validate(); !errors.As(err, &ve) || ve.Field != field {
			t.Errorf("%+v: got %v, want a %s error", n, err, field)
		}
	}
}

func TestSpellLanguage(t *testing.T) {
	for lang, ok := range map[string]bool{
		"": true, "en": true, "fr": true, "en_GB": true, "de-CH": true, "sr_Latn_RS": true, "ast": true,
		"e": false, "english": false, "en_": false, "en GB": false, "../en": false, "en/x": false,
	} {
		if got := ValidSpellLanguage(lang); got != ok {
			t.Errorf("ValidSpellLanguage(%q) = %v", lang, got)
		}
		c := Default()
		c.App.Spell.Language = lang
		var ve *model.ValidationError
		if err := c.Validate(); ok != (err == nil) || (!ok && (!errors.As(err, &ve) || ve.Field != "app.spell.language")) {
			t.Errorf("Validate %q: %v", lang, err)
		}
	}
}
