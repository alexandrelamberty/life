package render

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestRenderBlocks(t *testing.T) {
	r := New()
	cases := []struct {
		name string
		src  string
		want []string // in this order
		not  []string
	}{
		{"html", "```html render\n<p>Hi <b>there</b></p>\n```\n",
			[]string{`<div class="life-rendered" data-lang="html">`, `<div class="life-code" data-lang="html">`, `<span class="nt">b</span>`, `<div class="life-rendered-output"><p>Hi <b>there</b></p>`, "</div>\n</div>"}, nil},
		{"html is sanitised", "```html render\n<script>alert(1)</script><img src=x onerror=alert(1)><a href=\"javascript:x\">a</a>\n```\n",
			[]string{`<div class="life-rendered-output"><img src="x"/>a` + "\n</div>"}, []string{"<script>", "onerror=\"", "href=\"javascript"}},
		{"html stays in its box", "```html render\n</div></div><p>x\n```\n\nAfter\n",
			[]string{`<div class="life-rendered-output"><p>x` + "\n</p></div>\n</div>\n<p>After</p>"}, nil},
		{"markdown", "```markdown render\n# Title\n\n- [ ] box\n\n```bash run\nls\n```\n```\n",
			[]string{`data-lang="markdown"`, `<div class="life-rendered-output"><h1 id="h-title">Title</h1>`, `<input disabled="" type="checkbox"/> box`},
			[]string{`life-run`, `data-task="0"`}},
		{"md is markdown, outer boxes still number", "- [ ] outer\n\n```md render\n- [ ] inner\n```\n\n- [ ] outer 2\n",
			[]string{`<input data-task="0"`, `data-lang="markdown"`, `<input disabled="" type="checkbox"/> inner`, `<input data-task="1"`}, []string{`data-task="2"`}},
		{"no render inside render", "````markdown render\n```html render\n<b>x</b>\n```\n````\n",
			[]string{`<div class="life-rendered-output"><div class="life-code" data-lang="html">`}, []string{`life-rendered-output"><div class="life-rendered"`}},
		{"svg as an image", "```svg render\n<svg xmlns=\"http://www.w3.org/2000/svg\"><script>alert(1)</script><circle r=\"5\"/></svg>\n```\n",
			[]string{`<div class="life-rendered-output"><img class="life-svg" alt="" src="data:image/svg+xml;base64,`}, []string{"<svg", "<script"}},
		{"not svg", "```svg render\nhello\n```\n", []string{`<p class="life-embed-error">not an SVG image</p>`}, []string{"life-rendered-output"}},
		{"other languages are code", "```go render\nx\n```\n", []string{`<div class="life-code" data-lang="go">`}, []string{"life-rendered"}},
		{"plain html block is code", "```html\n<b>x</b>\n```\n", []string{`data-lang="html"`}, []string{"life-rendered"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := r.HTML(c.src, Options{})
			if err != nil {
				t.Fatal(err)
			}
			rest := got
			for _, w := range c.want {
				i := strings.Index(rest, w)
				if i < 0 {
					t.Fatalf("missing %q (in order) in\n%s", w, got)
				}
				rest = rest[i+len(w):]
			}
			for _, n := range c.not {
				if strings.Contains(got, n) {
					t.Errorf("has %q in\n%s", n, got)
				}
			}
		})
	}
}

// The run blocks and boxes of the outer body keep their numbers when a
// rendered block holds some: RunBlocks and TaskBoxes see the outer ones.
func TestRenderedKeepsNumbers(t *testing.T) {
	r := New()
	src := "````markdown render\n- [ ] in\n```bash run\nrm -rf x\n```\n````\n\n- [ ] out\n\n```bash run\necho ok\n```\n"
	if b := r.TaskBoxes(src); len(b) != 1 || src[b[0].Offset-1:b[0].Offset+2] != "[ ]" || !strings.HasPrefix(src[b[0].Offset+3:], "out") {
		t.Errorf("boxes %+v", b)
	}
	if rb := r.RunBlocks(src); len(rb) != 1 || rb[0].Code != "echo ok\n" {
		t.Errorf("run blocks %+v", rb)
	}
	html, _ := r.HTML(src, Options{})
	if strings.Count(html, `class="life-run"`) != 1 || strings.Count(html, "data-task=") != 1 {
		t.Errorf("html:\n%s", html)
	}
}

func TestRendered(t *testing.T) {
	r := New()
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"/>`
	got, err := r.Rendered("svg", svg, Options{})
	want := `<img class="life-svg" alt="" src="data:image/svg+xml;base64,` + base64.StdEncoding.EncodeToString([]byte(svg)) + `"/>`
	if err != nil || got != want {
		t.Errorf("svg: %q, %v", got, err)
	}
	if _, err := r.Rendered("pdf", "x", Options{}); err != ErrNotRendered {
		t.Errorf("pdf: %v", err)
	}
	if _, err := r.Rendered("html", strings.Repeat("a", MaxRendered+1), Options{}); err == nil {
		t.Error("too large rendered")
	}
	// A data: URL that is not an image is not a link.
	if got, _ := r.Rendered("html", `<a href="data:text/html,<script>x</script>">a</a>`, Options{}); strings.Contains(got, "data:") {
		t.Errorf("data link kept: %q", got)
	}
	for _, c := range []struct{ mt, name, want string }{
		{"text/markdown", "a", "markdown"}, {"", "notes.MD", "markdown"}, {"text/html; charset=utf-8", "p", "html"},
		{"application/octet-stream", "page.htm", "html"}, {"image/svg+xml", "x", "svg"}, {"", "logo.svg", "svg"},
		{"text/plain", "a.txt", ""}, {"", "noext", ""},
	} {
		if got := RenderFileKind(c.mt, c.name); got != c.want {
			t.Errorf("RenderFileKind(%q, %q) = %q, want %q", c.mt, c.name, got, c.want)
		}
	}
}
