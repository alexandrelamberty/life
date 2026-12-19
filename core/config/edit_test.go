package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestEditKeys(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		changes []Change
		want    string
		err     string // substring; "hand" = ErrHandEdit
	}{
		{
			name:    "replace a root key, keeping spacing and comment",
			in:      "# mine\nweek_start  = \"monday\"   # first day\n\n[sync]\nauto = true\n",
			changes: []Change{{"week_start", "sunday"}},
			want:    "# mine\nweek_start  = \"sunday\"   # first day\n\n[sync]\nauto = true\n",
		},
		{
			name:    "replace in a table",
			in:      "[sync]\nauto = true # yes\nattachments = 'lazy'\n",
			changes: []Change{{"sync.attachments", "all"}, {"sync.auto", false}},
			want:    "[sync]\nauto = false # yes\nattachments = \"all\"\n",
		},
		{
			name:    "a missing key takes the place of its commented example",
			in:      "[app]\n# editor = \"foot -e nvim\"   # for Edit in $EDITOR\n",
			changes: []Change{{"app.editor", "kitty nvim"}},
			want:    "[app]\neditor = \"kitty nvim\"     # for Edit in $EDITOR\n",
		},
		{
			name:    "a missing key goes after the table's last key",
			in:      "[sync]\nauto = true\n\n# about defaults\n[defaults]\nnotebook = \"inbox\"\n",
			changes: []Change{{"sync.attachments", "all"}},
			want:    "[sync]\nauto = true\nattachments = \"all\"\n\n# about defaults\n[defaults]\nnotebook = \"inbox\"\n",
		},
		{
			name:    "a missing table is added at the end",
			in:      "week_start = \"monday\"\n",
			changes: []Change{{"app.run.enabled", true}},
			want:    "week_start = \"monday\"\n\n[app.run]\nenabled = true\n",
		},
		{
			name:    "a root key goes before the first table",
			in:      "# header\n\n[sync]\nauto = true\n",
			changes: []Change{{"timezone", "Europe/Brussels"}},
			want:    "# header\ntimezone = \"Europe/Brussels\"\n\n[sync]\nauto = true\n",
		},
		{
			name:    "remove a key",
			in:      "editor = \"nvim\"\nweek_start = \"sunday\" # x\n",
			changes: []Change{{"week_start", nil}},
			want:    "editor = \"nvim\"\n",
		},
		{
			name:    "remove a missing key changes nothing",
			in:      "editor = \"nvim\"\n",
			changes: []Change{{"timezone", nil}},
			want:    "editor = \"nvim\"\n",
		},
		{
			name:    "a language with a quoted key",
			in:      "[app.run.languages]\nnode = [\"node\", \"-e\"]\n",
			changes: []Change{{`app.run.languages."c++"`, []string{"sh", "-c"}}, {"app.run.languages.node", []string{}}},
			want:    "[app.run.languages]\nnode = []\n\"c++\" = [\"sh\", \"-c\"]\n",
		},
		{
			name:    "a multi-line array is replaced whole",
			in:      "[app.run.languages]\nnode = [\n  \"node\", # the program\n  \"-e\",\n]\nruby = [\"ruby\", \"-e\"]\n",
			changes: []Change{{"app.run.languages.node", []string{"deno", "eval"}}},
			want:    "[app.run.languages]\nnode = [\"deno\", \"eval\"]\nruby = [\"ruby\", \"-e\"]\n",
		},
		{
			name:    "a dotted key at the root",
			in:      "app.run.enabled = false\n",
			changes: []Change{{"app.run.enabled", true}},
			want:    "app.run.enabled = true\n",
		},
		{
			name:    "a string with quotes and backslashes",
			in:      "",
			changes: []Change{{"editor", `my "ed" C:\x`}},
			want:    "editor = \"my \\\"ed\\\" C:\\\\x\"\n",
		},
		{
			name:    "CRLF stays",
			in:      "editor = \"a\"\r\n[sync]\r\nauto = true\r\n",
			changes: []Change{{"sync.auto", false}},
			want:    "editor = \"a\"\r\n[sync]\r\nauto = false\r\n",
		},
		{
			name:    "a key inside an inline table",
			in:      "app = { editor = \"nvim\" }\n",
			changes: []Change{{"app.editor", "vim"}},
			err:     "hand",
		},
		{
			name:    "a table a dotted key already defines",
			in:      "[app]\nrun.timeout = \"5s\"\n",
			changes: []Change{{"app.run.languages.node", []string{"node", "-e"}}},
			want:    "[app]\nrun.timeout = \"5s\"\n\n[app.run.languages]\nnode = [\"node\", \"-e\"]\n",
		},
		{
			name:    "a value the rules refuse",
			in:      "week_start = \"monday\"\n",
			changes: []Change{{"week_start", "funday"}},
			err:     "week_start",
		},
		{
			name:    "an unknown key",
			in:      "",
			changes: []Change{{"colour", "red"}},
			err:     `unknown key "colour"`,
		},
		{
			name:    "a file that does not load",
			in:      "week_start = \n",
			changes: []Change{{"editor", "vim"}},
			err:     "fix it first",
		},
		{
			name:    "a bad key",
			in:      "",
			changes: []Change{{"a..b", "x"}},
			err:     "bad key",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := EditKeys([]byte(tt.in), tt.changes)
			switch {
			case tt.err == "hand":
				if !errors.Is(err, ErrHandEdit) {
					t.Fatalf("err = %v, want ErrHandEdit", err)
				}
				return
			case tt.err != "":
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("err = %v, want %q", err, tt.err)
				}
				return
			case err != nil:
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// Every key the app sets fits in the template, next to its example.
func TestEditTemplate(t *testing.T) {
	changes := []Change{
		{"server_url", "https://life.example.org"}, {"editor", "nvim"}, {"date_format", "02.01.2006"},
		{"week_start", "sunday"}, {"timezone", "Europe/Brussels"}, {"sync.auto", false},
		{"sync.attachments", "all"}, {"defaults.calendar", "work"}, {"app.editor", "foot -e nvim"},
		{"app.run.enabled", true}, {"app.run.timeout", "5m"}, {"app.run.languages.node", []string{"node", "-e"}},
		{"app.run.languages.sh", []string{}},
	}
	out, err := EditKeys([]byte(Template), changes)
	if err != nil {
		t.Fatal(err)
	}
	// Every key replaces its example but sh, which has none.
	if n := strings.Count(string(out), "\n"); n != strings.Count(Template, "\n")+1 {
		t.Errorf("%d lines, the template has %d: keys should replace their examples\n%s", n, strings.Count(Template, "\n"), out)
	}
	c := Default()
	if _, err := decode(out, &c); err != nil {
		t.Fatal(err)
	}
	want := Config{ServerURL: "https://life.example.org", Editor: "nvim", DateFormat: "02.01.2006", WeekStart: "sunday",
		Timezone: "Europe/Brussels", Sync: Sync{Auto: false, Attachments: "all"},
		Defaults: Defaults{Notebook: "inbox", Calendar: "work"},
		App: App{Editor: "foot -e nvim", Favicons: true, LinkChecks: true, Run: Run{Enabled: true, Timeout: "5m",
			Languages: map[string][]string{"node": {"node", "-e"}, "sh": {}}}, Spell: Default().App.Spell},
		Notify: Default().Notify, Player: Default().Player}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("got %+v\nwant %+v", c, want)
	}
	if !strings.Contains(string(out), "\nweek_start  = \"sunday\"\n") ||
		!strings.Contains(string(out), "timezone    = \"Europe/Brussels\"                # default: the system's zone") ||
		!strings.Contains(string(out), "server_url  = \"https://life.example.org\"       # https only") {
		t.Errorf("examples' spacing and comments not kept:\n%s", out)
	}
}

func TestSetKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "life", "config.toml")
	if err := SetKeys(path, []Change{{"week_start", "sunday"}}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "# Life Suite client configuration") || !strings.Contains(string(b), `week_start  = "sunday"`) {
		t.Errorf("new file:\n%s", b)
	}
	if st, _ := os.Stat(path); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 { // Windows has no Unix modes
		t.Errorf("mode %v", st.Mode().Perm())
	}

	// A refused change leaves the file alone.
	if err := SetKeys(path, []Change{{"date_format", "15:04"}}); err == nil {
		t.Fatal("bad date format accepted")
	}
	if b2, _ := os.ReadFile(path); string(b2) != string(b) {
		t.Error("file changed by a refused change")
	}
	if l, err := Load(Options{ConfigFile: path, Root: dir}); err != nil || l.Config.WeekStart != "sunday" {
		t.Fatalf("load: %v %+v", err, l)
	}
	if ents, _ := os.ReadDir(filepath.Dir(path)); len(ents) != 1 {
		t.Errorf("left files behind: %v", ents)
	}
}

func TestFileKeys(t *testing.T) {
	got := FileKeys([]byte("editor = \"x\"\n[sync]\nauto = false\n[app.run.languages]\nnode = []\n\"c++\" = [\"a\"]\n"))
	want := map[string]bool{"editor": true, "sync.auto": true, "app.run.languages.node": true, "app.run.languages.c++": true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}
