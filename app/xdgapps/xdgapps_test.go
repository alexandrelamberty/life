package xdgapps

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseEntryAndLocale(t *testing.T) {
	e, err := ParseEntry(`# comment
[Desktop Action new]
Name=Not this one
[Desktop Entry]
Type=Application
Name=Files
Name[fr]=Fichiers
Name[fr_BE]=Fichiers belges
Name[de@euro]=Dateien
Comment=Browse\sfiles\\here
Keywords=folder;manager;a\;b;
Exec=nautilus --new-window %U
Name=Second Name ignored
`)
	if err != nil {
		t.Fatal(err)
	}
	for locale, want := range map[string]string{
		"": "Files", "C": "Files", "en_US.UTF-8": "Files", "fr_FR.UTF-8": "Fichiers", "fr_BE.UTF-8": "Fichiers belges",
		"de_DE.UTF-8@euro": "Dateien", "de_DE": "Files",
	} {
		if got := e.Localized("Name", locale); got != want {
			t.Errorf("Name in %q = %q, want %q", locale, got, want)
		}
	}
	if got := e.Localized("Comment", ""); got != `Browse files\here` {
		t.Errorf("Comment %q", got)
	}
	if got := list(e["Keywords"]); !reflect.DeepEqual(got, []string{"folder", "manager", "a;b"}) {
		t.Errorf("Keywords %q", got)
	}
	if _, err := ParseEntry("[Other]\nName=x\n"); err == nil {
		t.Error("no [Desktop Entry]: no error")
	}
}

func TestFromEntry(t *testing.T) {
	base := "[Desktop Entry]\nType=Application\nName=App\nExec=app\n"
	env := Env{Desktops: []string{"GNOME"}, LookPath: func(p string) (string, error) {
		if p == "present" {
			return "/usr/bin/present", nil
		}
		return "", errors.New("not found")
	}}
	for name, c := range map[string]struct {
		extra string
		ok    bool
	}{
		"plain":         {"", true},
		"hidden":        {"Hidden=true\n", false},
		"no display":    {"NoDisplay=true\n", false},
		"only KDE":      {"OnlyShowIn=KDE;\n", false},
		"only GNOME":    {"OnlyShowIn=KDE;GNOME;\n", true},
		"not GNOME":     {"NotShowIn=GNOME;\n", false},
		"try missing":   {"TryExec=missing\n", false},
		"try present":   {"TryExec=present\n", true},
		"terminal":      {"Terminal=true\n", true},
		"a link":        {"Type=Link\n", true}, // the first Type wins
		"in a terminal": {"Terminal=true\n", true},
	} {
		e, _ := ParseEntry(base + c.extra)
		if _, ok := FromEntry("app.desktop", e, env); ok != c.ok {
			t.Errorf("%s: shown %v", name, ok)
		}
	}
	e, _ := ParseEntry("[Desktop Entry]\nType=Link\nName=L\nURL=https://x\n")
	if _, ok := FromEntry("l.desktop", e, env); ok {
		t.Error("a Link is not an application")
	}
	e, _ = ParseEntry("[Desktop Entry]\nType=Application\nName=NoExec\n")
	if _, ok := FromEntry("n.desktop", e, env); ok {
		t.Error("no Exec")
	}
}

func TestCommand(t *testing.T) {
	for exec, want := range map[string][]string{
		`firefox %u`:                          {"firefox"},
		`nautilus --new-window %U`:            {"nautilus", "--new-window"},
		`"/opt/My App/bin/app" --flag %F`:     {"/opt/My App/bin/app", "--flag"},
		`sh -c "echo \\"hi\\" \\$HOME; true"`: {"sh", "-c", `echo "hi" $HOME; true`}, // as the spec escapes it
		`app --name=%c --icon-arg %i %k 50%%`: {"app", "--name=My App", "--icon-arg", "--icon", "my-icon", "/apps/my.desktop", "50%"},
		`app --file=%f`:                       {"app", "--file="},
		`env A=1  app  ""`:                    {"env", "A=1", "app", ""},
	} {
		got, err := Command(App{ID: "my.desktop", Name: "My App", Icon: "my-icon", File: "/apps/my.desktop", Exec: exec})
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q %v, want %q", exec, got, err, want)
		}
	}
	for _, bad := range []string{`"unclosed`, `%U`, ``} {
		if got, err := Command(App{ID: "x", Exec: bad}); err == nil {
			t.Errorf("%q: %q, want an error", bad, got)
		}
	}
}

func TestScan(t *testing.T) {
	d := t.TempDir()
	user := filepath.Join(d, "home", "applications")
	sys := filepath.Join(d, "usr", "applications")
	write(t, filepath.Join(sys, "firefox.desktop"), "[Desktop Entry]\nType=Application\nName=Firefox\nExec=firefox %u\nIcon=firefox\n")
	write(t, filepath.Join(sys, "hidden-by-user.desktop"), "[Desktop Entry]\nType=Application\nName=Hidden\nExec=h\n")
	write(t, filepath.Join(user, "hidden-by-user.desktop"), "[Desktop Entry]\nHidden=true\n")
	write(t, filepath.Join(sys, "kde", "dolphin.desktop"), "[Desktop Entry]\nType=Application\nName=Dolphin\nExec=dolphin\n")
	write(t, filepath.Join(user, "firefox.desktop"), "[Desktop Entry]\nType=Application\nName=Firefox (mine)\nExec=firefox -P me\n")
	write(t, filepath.Join(sys, "broken.desktop"), "not an entry")
	write(t, filepath.Join(sys, "readme.txt"), "x")

	apps := Scan([]string{user, filepath.Join(d, "missing"), sys}, Env{})
	var got []string
	for _, a := range apps {
		got = append(got, a.ID+"="+a.Name)
	}
	if strings.Join(got, ",") != "kde-dolphin.desktop=Dolphin,firefox.desktop=Firefox (mine)" {
		t.Fatalf("scan: %v", got)
	}
	if apps[1].File != filepath.Join(user, "firefox.desktop") {
		t.Errorf("file %s", apps[1].File)
	}
}

func TestDataDirs(t *testing.T) {
	env := map[string]string{"HOME": "/home/u", "XDG_DATA_DIRS": "/usr/share:relative::/usr/share:/var/lib/flatpak/exports/share"}
	got := DataDirs(func(k string) string { return env[k] })
	want := []string{filepath.Join("/home/u", ".local", "share"), "/usr/share", "/var/lib/flatpak/exports/share"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v", got)
	}
	env = map[string]string{"XDG_DATA_HOME": "/data"}
	if got := ApplicationDirs(func(k string) string { return env[k] }); !reflect.DeepEqual(got,
		[]string{filepath.Join("/data", "applications"), filepath.Join("/usr/local/share", "applications"), filepath.Join("/usr/share", "applications")}) {
		t.Errorf("defaults %v", got)
	}
}

func TestIcons(t *testing.T) {
	d := t.TempDir()
	share := filepath.Join(d, "share", "icons")
	home := filepath.Join(d, "home", ".icons")
	write(t, filepath.Join(share, "hicolor", "index.theme"), `[Icon Theme]
Name=Hicolor
Directories=16x16/apps,48x48/apps,scalable/apps

[16x16/apps]
Size=16
[48x48/apps]
Size=48
[scalable/apps]
Size=128
MinSize=8
MaxSize=512
Type=Scalable
`)
	write(t, filepath.Join(share, "Papirus", "index.theme"), `[Icon Theme]
Name=Papirus
Inherits=breeze,hicolor
Directories=64x64/apps,32x32/apps

[64x64/apps]
Size=64
[32x32/apps]
Size=32
`)
	write(t, filepath.Join(share, "hicolor", "16x16", "apps", "small.png"), "png")
	write(t, filepath.Join(share, "hicolor", "48x48", "apps", "small.png"), "png")
	write(t, filepath.Join(share, "hicolor", "scalable", "apps", "vector.svg"), "<svg/>")
	write(t, filepath.Join(share, "Papirus", "64x64", "apps", "themed.svg"), "<svg/>")
	write(t, filepath.Join(share, "Papirus", "32x32", "apps", "themed.svg"), "<svg/>")
	write(t, filepath.Join(share, "hicolor", "48x48", "apps", "themed.png"), "png")
	write(t, filepath.Join(home, "hicolor", "48x48", "apps", "mine.png"), "png")
	pix := filepath.Join(d, "share", "pixmaps")
	write(t, filepath.Join(pix, "old.png"), "png")
	abs := filepath.Join(d, "opt", "app.png")
	write(t, abs, "png")
	notImage := filepath.Join(d, "opt", "secret.txt")
	write(t, notImage, "text")

	ic := &Icons{Bases: []string{home, share}, Theme: "Papirus", Pixmaps: []string{pix}}
	for name, want := range map[string]string{
		"small":   filepath.Join(share, "hicolor", "48x48", "apps", "small.png"),
		"vector":  filepath.Join(share, "hicolor", "scalable", "apps", "vector.svg"),
		"themed":  filepath.Join(share, "Papirus", "32x32", "apps", "themed.svg"), // the theme before hicolor
		"mine":    filepath.Join(home, "hicolor", "48x48", "apps", "mine.png"),
		"old":     filepath.Join(pix, "old.png"),
		abs:       abs,
		notImage:  "",
		"missing": "",
		"../etc":  "",
	} {
		got := ic.Find(name)
		if name == "themed" && (got == filepath.Join(share, "Papirus", "64x64", "apps", "themed.svg")) {
			continue // 64 is as far from 48 as 32: either is right
		}
		if got != want {
			t.Errorf("Find(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestThemeName(t *testing.T) {
	d := t.TempDir()
	env := map[string]string{"HOME": d}
	get := func(k string) string { return env[k] }
	if got := themeName(get); got != "" {
		t.Errorf("none: %q", got)
	}
	write(t, filepath.Join(d, ".config", "kdeglobals"), "[General]\nTheme=x\n[Icons]\nTheme=breeze-dark\n")
	if got := themeName(get); got != "breeze-dark" {
		t.Errorf("kde: %q", got)
	}
	write(t, filepath.Join(d, ".config", "gtk-3.0", "settings.ini"), "[Settings]\ngtk-icon-theme-name = \"Papirus-Dark\"\n")
	if got := themeName(get); got != "Papirus-Dark" {
		t.Errorf("gtk: %q", got)
	}
}
