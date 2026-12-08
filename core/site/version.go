package site

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Requirement is what a theme asks of Hugo.
type Requirement struct {
	MinVersion string // "0.146.0"; "" = none stated
	Extended   bool
}

// ThemeRequirement reads the theme's stated needs: min_version in
// theme.toml, or [module.hugoVersion] in its hugo.toml / config.toml /
// config/_default/module.toml. Unreadable files state nothing.
func ThemeRequirement(dir, theme string) Requirement {
	root := filepath.Join(dir, "themes", theme)
	var r Requirement
	var tt struct {
		MinVersion string `toml:"min_version"`
	}
	if b, err := os.ReadFile(filepath.Join(root, "theme.toml")); err == nil && toml.Unmarshal(b, &tt) == nil {
		r.MinVersion = tt.MinVersion
	}
	type hv struct {
		Min      string `toml:"min"`
		Extended bool   `toml:"extended"`
	}
	read := func(p string, inModule bool) {
		b, err := os.ReadFile(p)
		if err != nil {
			return
		}
		var v hv
		if inModule {
			var m struct {
				HugoVersion hv `toml:"hugoVersion"`
			}
			if toml.Unmarshal(b, &m) != nil {
				return
			}
			v = m.HugoVersion
		} else {
			var m struct {
				Module struct {
					HugoVersion hv `toml:"hugoVersion"`
				} `toml:"module"`
			}
			if toml.Unmarshal(b, &m) != nil {
				return
			}
			v = m.Module.HugoVersion
		}
		if v.Min != "" && newer(v.Min, r.MinVersion) {
			r.MinVersion = v.Min
		}
		r.Extended = r.Extended || v.Extended
	}
	read(filepath.Join(root, "config", "_default", "module.toml"), true)
	read(filepath.Join(root, "hugo.toml"), false)
	read(filepath.Join(root, "config.toml"), false)
	return r
}

var hugoVersionRE = regexp.MustCompile(`v(\d+\.\d+(?:\.\d+)?)(\S*)`)

// HugoVersion runs hugo version: "0.131.0" and whether it is the extended
// edition.
func HugoVersion(ctx context.Context, c *Config) (version string, extended bool, err error) {
	bin, err := HugoBinary(c)
	if err != nil {
		return "", false, err
	}
	out, err := exec.CommandContext(ctx, bin, "version").Output()
	if err != nil {
		return "", false, fmt.Errorf("%s version: %w", bin, err)
	}
	m := hugoVersionRE.FindSubmatch(out)
	if m == nil {
		return "", false, fmt.Errorf("%s version: unexpected output %q", bin, bytes.TrimSpace(out))
	}
	return string(m[1]), strings.Contains(string(m[2]), "extended"), nil
}

// CheckTheme compares the theme's requirement with the hugo found; "" when
// it fits or nothing can be told, else a sentence to show.
func CheckTheme(ctx context.Context, c *Config, dir, theme string) string {
	r := ThemeRequirement(dir, theme)
	if r.MinVersion == "" && !r.Extended {
		return ""
	}
	v, ext, err := HugoVersion(ctx, c)
	if err != nil {
		return ""
	}
	switch {
	case r.MinVersion != "" && newer(r.MinVersion, v):
		return fmt.Sprintf("theme %q needs Hugo %s or newer; this hugo is %s: install a newer Hugo or an older release of the theme", theme, r.MinVersion, v)
	case r.Extended && !ext:
		return fmt.Sprintf("theme %q needs the extended edition of Hugo; this hugo %s is not extended", theme, v)
	}
	return ""
}

// newer reports whether version a is greater than b ("" is lowest).
func newer(a, b string) bool {
	pa, pb := parts(a), parts(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func parts(v string) [3]int {
	var out [3]int
	for i, p := range strings.SplitN(strings.TrimPrefix(v, "v"), ".", 3) {
		n, _ := strconv.Atoi(strings.TrimFunc(p, func(r rune) bool { return r < '0' || r > '9' }))
		out[i] = n
	}
	return out
}

var themeLineValue = regexp.MustCompile(`(?m)^theme\s*=\s*["']([^"']+)["']`)

// CurrentTheme is the theme hugo.toml names, "" if none.
func CurrentTheme(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, HugoConfigName))
	if err != nil {
		return ""
	}
	if m := themeLineValue.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}
