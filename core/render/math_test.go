package render

import (
	"strings"
	"testing"
)

func TestMathAt(t *testing.T) {
	cases := []struct {
		line    string
		i       int
		ok      bool
		tex     string
		display bool
	}{
		{"$x$", 0, true, "x", false},
		{"$e^{i\\pi}+1=0$ is", 0, true, "e^{i\\pi}+1=0", false},
		{"$$\\sum_i x_i$$", 0, true, "\\sum_i x_i", true},
		{"$ x$", 0, false, "", false},            // space after the opener
		{"$x $", 0, false, "", false},            // space before the closer
		{"$5 and $10", 0, false, "", false},      // money
		{"$x$5", 0, false, "", false},            // closer before a digit
		{"$a$ and $b$", 8, true, "b", false},     // the second one
		{"$a \\$ b$", 0, true, "a \\$ b", false}, // escaped $ inside
		{"x\\$y$", 2, false, "", false},          // escaped opener
		{"$a `b$` c", 0, false, "", false},       // never across a backtick
		{"$a\nb$", 0, false, "", false},          // one line only
		{"$$", 0, false, "", false},              // empty
		{"$$ $$", 0, false, "", false},           // blank
		{"$$a$ b$$", 0, false, "", false},        // a single $ inside $$
		{"$x", 0, false, "", false},              // not closed
		{"$$", 1, false, "", false},              // $ then end
		{"no", 0, false, "", false},              // not a $
		{"$x$$y$", 0, true, "x", false},          // first closer that fits
	}
	for _, c := range cases {
		s, ok := MathAt(c.line, c.i)
		if ok != c.ok {
			t.Errorf("%q at %d: ok %v, want %v", c.line, c.i, ok, c.ok)
			continue
		}
		if ok && (c.line[s.From:s.To] != c.tex || s.Display != c.display || s.Start != c.i) {
			t.Errorf("%q at %d: %+v (tex %q)", c.line, c.i, s, c.line[s.From:s.To])
		}
	}
}

func TestMathAndDiagrams(t *testing.T) {
	r := New()
	cases := []struct {
		name string
		src  string
		want []string // in this order
		not  []string
	}{
		{"inline", "Euler: $e^{i\\pi} + 1 = 0$.\n",
			[]string{`<p>Euler: <span class="life-math">e^{i\pi} + 1 = 0</span>.</p>`}, nil},
		{"TeX is escaped, not parsed as Markdown", "$a_1 < b_2 * c *d$\n",
			[]string{`<span class="life-math">a_1 &lt; b_2 * c *d</span>`}, []string{"<em>"}},
		{"display in a line", "Sum $$\\sum x$$ here.\n",
			[]string{`<span class="life-math life-math-display">\sum x</span>`}, nil},
		{"money stays text", "It costs $5 and $10.\n", []string{"<p>It costs $5 and $10.</p>"}, []string{"life-math"}},
		{"escaped dollar", "Not \\$x$ math.\n", []string{"<p>Not $x$ math.</p>"}, []string{"life-math"}},
		{"in a code span", "`$x$`\n", []string{"<code>$x$</code>"}, []string{"life-math"}},
		{"block", "$$\n\\int_0^1 x\\,dx\n= \\tfrac12\n$$\n\nAfter.\n",
			[]string{`<div class="life-math life-math-display">\int_0^1 x\,dx` + "\n" + `= \tfrac12</div>`, "<p>After.</p>"}, []string{"$$"}},
		{"block on one line", "$$ a^2 + b^2 $$\n", []string{`<div class="life-math life-math-display">a^2 + b^2</div>`}, nil},
		{"block interrupts a paragraph", "Text\n$$\nx\n$$\n", []string{"<p>Text</p>", `<div class="life-math life-math-display">x</div>`}, nil},
		{"block left open ends with the document", "$$\nx\n", []string{`<div class="life-math life-math-display">x</div>`}, nil},
		{"block in a list item", "- $$\n  y\n  $$\n", []string{"<li>", `<div class="life-math life-math-display">y</div>`}, nil},
		{"$$ followed by text is a paragraph", "$$5 for two\n", []string{"<p>$$5 for two</p>"}, []string{"life-math"}},
		{"indented: code", "    $$\n    x\n    $$\n", []string{"<pre><code>$$"}, []string{"life-math"}},
		{"math fence", "```math\n\\frac{a}{b}\n```\n", []string{`<div class="life-math life-math-display">\frac{a}{b}</div>`}, []string{"life-code", "<pre"}},
		{"HTML in TeX escaped", "$$\n<script>x</script>\n$$\n", []string{`&lt;script&gt;x&lt;/script&gt;`}, []string{"<script"}},

		{"mermaid", "```mermaid\ngraph TD; A-->B\n```\n",
			[]string{`<div class="life-diagram" data-kind="mermaid" data-lang="mermaid">`, "<pre", "A--&gt;B", "</div>"}, []string{"life-code"}},
		{"dot", "```dot\ndigraph { a -> b }\n```\n", []string{`<div class="life-diagram" data-kind="dot" data-lang="dot">`}, nil},
		{"graphviz is dot", "```graphviz\ndigraph { a -> b }\n```\n", []string{`data-kind="dot" data-lang="graphviz"`}, nil},
		{"Mermaid in capitals", "```Mermaid\ngraph TD\n```\n", []string{`data-kind="mermaid"`}, nil},
		{"mermaid run is a run block", "```mermaid run\nx\n```\n", []string{`class="life-run"`}, []string{"life-diagram"}},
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
