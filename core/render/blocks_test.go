package render

import (
	"strings"
	"testing"
)

func TestBlocks(t *testing.T) {
	r := New()
	cases := []struct {
		name string
		src  string
		want []string // in this order
		not  []string
	}{
		{"note", "> [!NOTE]\n> Read this.\n",
			[]string{`<div class="markdown-alert markdown-alert-note">`, `<p class="markdown-alert-title">Note</p>`, "<p>Read this.</p>", "</div>"},
			[]string{"[!NOTE]", "<blockquote>"}},
		{"lower case, other type", "> [!warning]\n> Hot.\n",
			[]string{`markdown-alert-warning`, `>Warning</p>`, "<p>Hot.</p>"}, nil},
		{"custom title, escaped", "> [!TIP] Use <b>this</b> & that\n> Body.\n",
			[]string{`markdown-alert-tip`, `<p class="markdown-alert-title">Use &lt;b&gt;this&lt;/b&gt; &amp; that</p>`, "<p>Body.</p>"},
			[]string{"[!TIP]", "<b>"}},
		{"title with emphasis dropped from the body", "> [!NOTE] A *b* c\n> Body.\n",
			[]string{`>A *b* c</p>`, "<p>Body.</p>"}, []string{"<em>"}},
		{"fold sign ignored", "> [!caution]-\n> Folded.\n",
			[]string{`markdown-alert-caution`, `>Caution</p>`, "<p>Folded.</p>"}, nil},
		{"marker alone", "> [!IMPORTANT]\n",
			[]string{`markdown-alert-important`, `>Important</p>`}, []string{"<p></p>", "[!"}},
		{"several paragraphs and a list", "> [!NOTE]\n> One.\n>\n> - a\n",
			[]string{`markdown-alert-note`, "<p>One.</p>", "<li>a</li>"}, nil},
		{"CRLF", "> [!NOTE]\r\n> Body.\r\n",
			[]string{`markdown-alert-note`, "<p>Body.</p>"}, []string{"[!NOTE]"}},
		{"marker not on the first line: a quote", "> Hello\n> [!NOTE]\n",
			[]string{"<blockquote>", "[!NOTE]"}, []string{"markdown-alert"}},
		{"text after the marker's bracket is a title, not a type", "> [!NOTE]x\n> b\n",
			[]string{"<blockquote>"}, []string{"markdown-alert"}},
		{"not a quote", "[!NOTE]\n", []string{"<p>[!NOTE]</p>"}, []string{"markdown-alert"}},
		{"in a code block", "```\n> [!NOTE]\n```\n", []string{"&gt; [!NOTE]"}, []string{"markdown-alert"}},
		{"nested quote", "> > [!TIP]\n> > Inner.\n",
			[]string{"<blockquote>", `markdown-alert-tip`, "<p>Inner.</p>"}, nil},

		{"heading ids", "# Set up\n## Set up\n### Été 2026\n",
			[]string{`<h1 id="h-set-up">`, `<h2 id="h-set-up-1">`, `<h3 id="h-`}, nil},
		{"raw HTML ids stay out", "<h2 id=\"app\">x</h2>\n<h2 id=\"h-ok\">y</h2>\n<div id=\"h-x\">z</div>\n",
			[]string{`<h2>x</h2>`, `<h2 id="h-ok">y</h2>`, `<div>z</div>`}, []string{`id="app"`, `id="h-x"`}},

		{"fenced code framed with its language", "```Go\nx := 1\n```\n",
			[]string{`<div class="life-code" data-lang="go">`, `<pre class="chroma">`, "</pre></div>"}, nil},
		{"unknown language still framed", "```zork\nlook\n```\n",
			[]string{`<div class="life-code" data-lang="zork">`, "<pre><code"}, nil},
		{"odd language name left out", "```c#\nx\n```\n",
			[]string{`<div class="life-code">`}, []string{"data-lang"}},
		{"indented code framed", "    code\n", []string{`<div class="life-code">`, "<pre><code>code"}, nil},
		{"run block not framed twice", "```bash run\nls\n```\n",
			[]string{`<div class="life-run" data-lang="bash" data-block="0">`}, []string{"life-code"}},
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

// A run block keeps working inside its frame: RunBlocks still finds it.
func TestRunBlocksUnframed(t *testing.T) {
	r := New()
	got := r.RunBlocks("```go\nx\n```\n\n```bash run\nls\n```\n")
	if len(got) != 1 || got[0].Lang != "bash" || got[0].Code != "ls\n" {
		t.Fatalf("%+v", got)
	}
}
