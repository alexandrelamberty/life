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

// ThemeRequirement reads the theme's stated needs: min_version or
// [module.hugoVersion] in theme.toml, or [module.hugoVersion] in its
// hugo.toml / config.toml / config/_default/module.toml; the highest
// minimum wins. Unreadable files state nothing.
func ThemeRequirement(dir, theme string) Requirement {
	root := filepath.Join(dir, "themes", theme)
	var r Requirement
	type hv struct {
		Min      string `toml:"min"`
		Extended bool   `toml:"extended"`
	}
	// theme.toml: min_version, and themes.gohugo.io's [module.hugoVersion].
	var tt struct {
		MinVersion string `toml:"min_version"`
		Module     struct {
			HugoVersion hv `toml:"hugoVersion"`
		} `toml:"module"`
	}
	if b, err := os.ReadFile(filepath.Join(root, "theme.toml")); err == nil && toml.Unmarshal(b, &tt) == nil {
		r.MinVersion = tt.MinVersion
		if v := tt.Module.HugoVersion; v.Min != "" && newer(v.Min, r.MinVersion) {
			r.MinVersion = v.Min
		}
		r.Extended = tt.Module.HugoVersion.Extended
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

// HugoVersion runs hugo version: "0.131.0", and extended when the output
// says "+extended". Older Hugo printed the edition; recent builds
// print the same line for every edition, so false means "not said", not
// "standard".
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
	if r.MinVersion == "" {
		return ""
	}
	v, _, err := HugoVersion(ctx, c)
	if err != nil {
		return ""
	}
	switch {
	case r.MinVersion != "" && newer(r.MinVersion, v):
		return fmt.Sprintf("theme %q needs Hugo %s or newer; this hugo is %s: install a newer Hugo (https://gohugo.io/installation/) or an older release of the theme", theme, r.MinVersion, v)
	}
	// The extended edition cannot be checked: recent hugo does not say
	// which edition it is. A missing feature shows in hugo's own error.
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

var (
	themeLineValue     = regexp.MustCompile(`(?m)^theme\s*=\s*["']([^"']+)["']`)
	themeLineValueYAML = regexp.MustCompile(`(?m)^theme\s*:\s*["']?([^"'\s#]+)`)
)

// CurrentTheme is the theme the site's Hugo config names (hugo.toml, or
// config.yaml with layout domains), "" if none.
func CurrentTheme(dir string) string {
	p := siteHugoConfig(dir)
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	re := themeLineValue
	if filepath.Ext(p) == ".yaml" {
		re = themeLineValueYAML
	}
	if m := re.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}

// ExplainFailure adds the theme check to an error of hugo, which buries the
// likely cause (a theme for a newer Hugo) under template errors.
func ExplainFailure(ctx context.Context, c *Config, dir string, err error) error {
	if err == nil {
		return nil
	}
	if w := CheckTheme(ctx, c, dir, CurrentTheme(dir)); w != "" {
		return fmt.Errorf("%w\nlikely cause: %s", err, w)
	}
	return err
}
