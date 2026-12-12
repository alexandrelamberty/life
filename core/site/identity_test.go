package site

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAddIdentity(t *testing.T) {
	ann := Identity{Title: "Ann Lee", Description: `Builder, "reader" & <dreamer>.`, License: "MIT"}
	for _, c := range []struct {
		name, file, in string
		id             Identity
		want           string
		written, kept  []string
	}{
		{"toml, no params", "hugo.toml", "# mine\nbaseURL = \"x\"\n\n[taxonomies]\ntag = \"tags\"\n", ann,
			"# mine\nbaseURL = \"x\"\ntitle = \"Ann Lee\"\n\n[taxonomies]\ntag = \"tags\"\n\n[params]\ndescription = \"Builder, \\\"reader\\\" & <dreamer>.\"\nlicense = \"MIT\"\n",
			[]string{"title", "params.description", "params.license"}, nil},
		{"toml, params with a key, table after", "hugo.toml", "[params]\n  socials = []\n\n[menu]\n", Identity{License: "MIT"},
			"[params]\n  socials = []\nlicense = \"MIT\"\n\n[menu]\n", []string{"params.license"}, nil},
		{"toml, keys set already", "hugo.toml", "Title = 'kept'\n[Params]\nlicense = 'GPL'\n", ann,
			"Title = 'kept'\n[Params]\nlicense = 'GPL'\ndescription = \"Builder, \\\"reader\\\" & <dreamer>.\"\n",
			[]string{"params.description"}, []string{"title", "params.license"}},
		{"toml, no newline at the end", "hugo.toml", "[params]\nx = 1", Identity{License: "MIT"},
			"[params]\nx = 1\nlicense = \"MIT\"\n", []string{"params.license"}, nil},
		{"yaml, header comment, params block", "config.yaml",
			"# shared\nlanguageCode: en\nparams:\n    socials: []\n    mainURL: x\ntaxonomies:\n  tag: tags\n", ann,
			"# shared\ntitle: \"Ann Lee\"\nlanguageCode: en\nparams:\n    socials: []\n    mainURL: x\n    description: \"Builder, \\\"reader\\\" & <dreamer>.\"\n    license: \"MIT\"\ntaxonomies:\n  tag: tags\n",
			[]string{"title", "params.description", "params.license"}, nil},
		{"yaml, no params", "config.yaml", "---\nlanguageCode: en\n", Identity{Title: "T", License: "MIT"},
			"---\ntitle: \"T\"\nlanguageCode: en\nparams:\n  license: \"MIT\"\n", []string{"title", "params.license"}, nil},
		{"yaml, empty file", "config.yaml", "", Identity{Title: "T"}, "title: \"T\"\n", []string{"title"}, nil},
		{"nothing to add", "config.yaml", "title: x\n", Identity{Title: "T"}, "title: x\n", nil, []string{"title"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), c.file)
			os.WriteFile(p, []byte(c.in), 0o644)
			w, k, err := AddIdentity(p, c.id)
			if err != nil {
				t.Fatal(err)
			}
			b, _ := os.ReadFile(p)
			if string(b) != c.want {
				t.Errorf("file\n got %q\nwant %q", b, c.want)
			}
			if !slices.Equal(w, c.written) || !slices.Equal(k, c.kept) {
				t.Errorf("written %v kept %v, want %v %v", w, k, c.written, c.kept)
			}
			// Twice: nothing more is added.
			if w, _, err := AddIdentity(p, c.id); err != nil || len(w) != 0 {
				t.Errorf("second run wrote %v: %v", w, err)
			}
		})
	}
}

func TestAddIdentityRefuses(t *testing.T) {
	for _, c := range []struct{ file, in string }{
		{"config.yaml", "params: {socials: []}\n"},
		{"hugo.toml", "params.socials = []\n"},
		{"hugo.toml", "params = { socials = [] }\n"},
		{"config.yaml", "params: [1]\n"},
		{"config.yaml", "title: [\n"},
	} {
		p := filepath.Join(t.TempDir(), c.file)
		os.WriteFile(p, []byte(c.in), 0o644)
		if _, _, err := AddIdentity(p, Identity{Title: "T", License: "MIT"}); err == nil {
			t.Errorf("%s %q: no error", c.file, c.in)
		}
		if b, _ := os.ReadFile(p); string(b) != c.in {
			t.Errorf("%s changed: %q", c.file, b)
		}
	}
}

func TestMoveIdentity(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ConfigName), []byte("title = 'Ann'\ndescription = 'Slogan'\nlicense = 'MIT'\n\n[[section]]\nname = 'notes'\ntypes = ['note']\n"), 0o644)
	os.WriteFile(filepath.Join(dir, HugoConfigName), []byte("baseURL = 'x'\n[params]\nlicense = 'GPL'\n"), 0o644)
	c, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	notes, err := MoveIdentity(dir, c)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"moved title, params.description from site.toml into hugo.toml, where you edit them now",
		"removed params.license from site.toml: hugo.toml sets them already"}
	if !slices.Equal(notes, want) {
		t.Errorf("notes\n got %q\nwant %q", notes, want)
	}
	b, _ := os.ReadFile(filepath.Join(dir, HugoConfigName))
	if string(b) != "baseURL = 'x'\ntitle = \"Ann\"\n[params]\nlicense = 'GPL'\ndescription = \"Slogan\"\n" {
		t.Errorf("hugo.toml:\n%s", b)
	}
	c, _ = LoadConfig(dir)
	if c.Title != "" || c.Description != "" || c.License != "" || len(c.Sections) != 1 {
		t.Errorf("site.toml after: %+v", c)
	}
	if notes, err := MoveIdentity(dir, c); notes != nil || err != nil {
		t.Errorf("second move: %v %v", notes, err)
	}

	// A domains site: the old head comment of config.yaml is updated.
	dom := t.TempDir()
	os.WriteFile(filepath.Join(dom, ConfigName), []byte("title = 'Ann'\nlayout = 'domains'\n"), 0o644)
	os.WriteFile(filepath.Join(dom, SharedConfigName), []byte(oldSharedHead+"languageCode: en\n"), 0o644)
	c, _ = LoadConfig(dom)
	if _, err := MoveIdentity(dom, c); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dom, SharedConfigName)); string(b) != sharedHead+"title: \"Ann\"\nlanguageCode: en\n" {
		t.Errorf("config.yaml:\n%s", b)
	}

	// A Hugo config it cannot add to: site.toml keeps them, the build stops.
	bad := t.TempDir()
	os.WriteFile(filepath.Join(bad, ConfigName), []byte("title = 'Ann'\n"), 0o644)
	os.WriteFile(filepath.Join(bad, HugoConfigName), []byte("title = [\n"), 0o644)
	c, _ = LoadConfig(bad)
	if _, err := MoveIdentity(bad, c); err == nil || !strings.Contains(err.Error(), "add them there yourself") {
		t.Errorf("unparsable hugo.toml: %v", err)
	}
	if c, _ := LoadConfig(bad); c.Title != "Ann" {
		t.Errorf("site.toml lost its title: %+v", c)
	}
}
