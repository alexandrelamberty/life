package render

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"life/core/model"
)

var update = flag.Bool("update", false, "rewrite golden files in testdata/")

// resolve knows one item and one contact.
func resolve(r model.Ref) (string, bool) {
	switch r.String() {
	case "01ARZ3NDEKTSV4RRFFQ69G5FAV":
		return "Go tips & tricks", true
	case "dav:addressbooks/contacts/ada-uid":
		return "Ada Lovelace", true
	}
	return "", false
}

// Golden files: testdata/<name>.md renders to testdata/<name>.html. After an
// intended change, rewrite them with: go test ./core/render -update
func TestGolden(t *testing.T) {
	r := New()
	files, _ := filepath.Glob("testdata/*.md")
	if len(files) == 0 {
		t.Fatal("no golden files")
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			got, err := r.HTML(string(src), Options{Resolve: resolve})
			if err != nil {
				t.Fatal(err)
			}
			golden := strings.TrimSuffix(f, ".md") + ".html"
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func TestRender(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		opts    Options
		want    []string // substrings of the output
		notWant []string
	}{
		{
			name: "resolved wikilink shows the title, escaped",
			src:  "[[01ARZ3NDEKTSV4RRFFQ69G5FAV]]", opts: Options{Resolve: resolve},
			want:    []string{`<a class="wikilink" href="life:01ARZ3NDEKTSV4RRFFQ69G5FAV" data-ref="01ARZ3NDEKTSV4RRFFQ69G5FAV">Go tips &amp; tricks</a>`},
			notWant: []string{"broken"},
		},
		{
			name: "label wins over the title",
			src:  "[[01ARZ3NDEKTSV4RRFFQ69G5FAV|here]]", opts: Options{Resolve: resolve},
			want: []string{`>here</a>`},
		},
		{
			name: "missing target is a broken link, not an error",
			src:  "[[01ARZ3NDEKTSV4RRFFQ69G5FAW]]", opts: Options{Resolve: resolve},
			want: []string{`class="wikilink broken"`, `>01ARZ3NDEKTSV4RRFFQ69G5FAW</a>`},
		},
		{
			name: "no resolver: every link broken",
			src:  "[[01ARZ3NDEKTSV4RRFFQ69G5FAV]]",
			want: []string{`class="wikilink broken"`},
		},
		{
			name: "label with HTML is escaped",
			src:  "[[01ARZ3NDEKTSV4RRFFQ69G5FAV|<img src=x onerror=alert(1)>]]", opts: Options{Resolve: resolve},
			want:    []string{">&lt;img src=x onerror=alert(1)&gt;</a>"},
			notWant: []string{"<img"},
		},
		{
			name:    "wikilink in code stays text",
			src:     "`[[01ARZ3NDEKTSV4RRFFQ69G5FAV]]`",
			opts:    Options{Resolve: resolve},
			want:    []string{"<code>[[01ARZ3NDEKTSV4RRFFQ69G5FAV]]</code>"},
			notWant: []string{"wikilink"},
		},
		{
			name: "attachment URL from the option",
			src:  "![x](attachment:01ARZ3NDEKTSV4RRFFQ69G5FAV)",
			opts: Options{Attachment: func(id string) string { return "https://files.example/" + id }},
			want: []string{`src="https://files.example/01ARZ3NDEKTSV4RRFFQ69G5FAV"`},
		},
		// Sanitising: nothing that runs script survives.
		{name: "script element", src: "<script>alert(1)</script>", notWant: []string{"<script", "alert"}},
		{name: "event handler", src: `<p onclick="alert(1)">x</p>`, want: []string{"<p>x</p>"}, notWant: []string{"onclick"}},
		{name: "javascript link", src: "[x](javascript:alert(1))", notWant: []string{"javascript:"}},
		{name: "javascript link in HTML", src: `<a href="javascript:alert(1)">x</a>`, notWant: []string{"javascript:"}},
		{name: "data URL", src: `<a href="data:text/html,<script>alert(1)</script>">x</a>`, notWant: []string{"data:", "<script"}},
		{name: "iframe", src: `<iframe src="https://evil.example"></iframe>`, notWant: []string{"iframe"}},
		{name: "svg payload", src: `<svg><script>alert(1)</script></svg>`, notWant: []string{"<svg", "<script"}},
		{name: "style element", src: `<style>body{display:none}</style>`, notWant: []string{"<style", "display"}},
		{name: "inline style", src: `<p style="position:fixed">x</p>`, notWant: []string{"style="}},
		{name: "form", src: `<form action="https://evil.example"><input type="password"></form>`, notWant: []string{"<form", "password"}},
		{name: "checkbox only", src: `<input type="text" value="x">`, notWant: []string{"<input"}},
		{name: "class with odd characters", src: `<span class="a&quot;b">x</span>`, notWant: []string{"class="}},
		{name: "id outside footnotes", src: `<p id="app">x</p><sup id="app">y</sup>`, notWant: []string{"id="}},
		{name: "footnote anchors keep their ids", src: "a[^1]\n\n[^1]: n", want: []string{`<sup id="fnref:1">`, `<li id="fn:1">`}},
		{
			name: "highlight classes survive",
			src:  "```go\nfunc f() {}\n```",
			want: []string{`<pre class="chroma">`, `<span class="kd">func</span>`},
		},
	}
	r := New()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := r.HTML(c.src, c.opts)
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("missing %q in:\n%s", w, got)
				}
			}
			for _, w := range c.notWant {
				if strings.Contains(got, w) {
					t.Errorf("unexpected %q in:\n%s", w, got)
				}
			}
		})
	}
}

// One renderer serves the whole app; per-call options must not leak.
func TestConcurrentOptions(t *testing.T) {
	r := New()
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			known := i%2 == 0
			got, err := r.HTML("[[01ARZ3NDEKTSV4RRFFQ69G5FAV]]", Options{Resolve: func(model.Ref) (string, bool) { return "T", known }})
			if err != nil {
				t.Error(err)
				return
			}
			if strings.Contains(got, "broken") == known {
				t.Errorf("call %d: %s", i, got)
			}
		}()
	}
	wg.Wait()
}

func TestCSS(t *testing.T) {
	for _, style := range []string{"github", "github-dark", "no-such-style"} {
		css, err := CSS(style)
		if err != nil || !strings.Contains(css, ".chroma") || !strings.Contains(css, ".kd") {
			t.Errorf("%s: %v\n%.200s", style, err, css)
		}
	}
}

func TestThemedCSS(t *testing.T) {
	const dark = `:root[data-theme="dark"]`
	css, err := ThemedCSS("github", "github-dark", dark)
	if err != nil {
		t.Fatal(err)
	}
	var light, scoped int
	for _, line := range strings.Split(strings.TrimSpace(css), "\n") {
		_, rule, ok := strings.Cut(line, "*/ ")
		switch {
		case !ok:
			t.Errorf("line without a comment: %q", line)
		case strings.HasPrefix(rule, dark+" .chroma"):
			scoped++
		case strings.HasPrefix(rule, ".chroma"):
			light++
		default:
			t.Errorf("rule outside .chroma: %q", line)
		}
	}
	if light == 0 || scoped == 0 {
		t.Errorf("light %d, dark %d rules", light, scoped)
	}
	// github sets punctuation's colour, github-dark does not: reset in dark.
	if !strings.Contains(css, ".chroma .p { color: #1f2328 }") ||
		!strings.Contains(css, dark+" .chroma .p { color: inherit;") {
		t.Errorf("punctuation not reset in the dark theme:\n%s", css)
	}
	// A class both styles set keeps the dark style's rule, unreset.
	if strings.Contains(css, dark+" .chroma .k { color: inherit") {
		t.Errorf("keyword reset in the dark theme")
	}
}
