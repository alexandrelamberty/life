package render

import (
	"strings"
	"testing"
)

func TestFeedHTML(t *testing.T) {
	const base = "https://example.org/blog/post"
	cases := []struct {
		name, in string
		want     []string // substrings of the output
		not      []string // must not appear
	}{
		{"empty", "  ", nil, []string{"<"}},
		{"plain text", "First line\nsecond https://go.dev/x.\n\nNext < para",
			[]string{"<p>First line<br>second <a href=\"https://go.dev/x\"", "go.dev/x</a>.</p>", "<p>Next &lt; para</p>"}, nil},
		{"relative links and images", `<p>See <a href="/about">this</a> <img src="img/a.png" alt="A" srcset="b.png 2x"></p>`,
			[]string{`href="https://example.org/about"`, `src="https://example.org/blog/img/a.png"`, `loading="lazy"`,
				`referrerpolicy="no-referrer"`, `rel="noreferrer"`}, []string{"srcset"}},
		{"scripts and handlers", `<p onclick="x()">Hi<script>alert(1)</script><style>p{}</style></p><iframe src="https://evil"></iframe>`,
			[]string{"<p>Hi</p>"}, []string{"script", "onclick", "iframe", "style", "alert"}},
		{"bad schemes", `<a href="javascript:alert(1)">x</a><img src="data:image/png;base64,AAAA">`,
			nil, []string{"javascript", "data:"}},
		{"classes and ids dropped", `<div class="post" id="main" style="color:red"><b>x</b></div>`,
			[]string{"<div><b>x</b></div>"}, []string{"class", "id=", "style"}},
		{"entities only", `Fish &amp; chips`, []string{"Fish &amp; chips"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := FeedHTML(c.in, base)
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("FeedHTML = %q, want it to contain %q", got, w)
				}
			}
			for _, n := range c.not {
				if strings.Contains(got, n) {
					t.Errorf("FeedHTML = %q, must not contain %q", got, n)
				}
			}
		})
	}
}

func TestFeedText(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"empty", "", ""},
		{"plain text kept", "Line one\r\nLine two\n", "Line one\nLine two"},
		{"paragraphs and lists",
			`<h2>Title</h2><p>Some <em>text</em> here.</p><ul><li>one</li><li>two</li></ul><p>End</p>`,
			"Title\n\nSome text here.\n\n- one\n- two\n\nEnd"},
		{"links", `<p>Read <a href="/more">more</a> or <a href="https://go.dev">https://go.dev</a>.</p>`,
			"Read more <https://example.org/more> or https://go.dev."},
		{"images, breaks and scripts", `<p>A<br>B <img src="x.png" alt="cat"> <img src="y.png"></p><script>x</script>`,
			"A\nB [image: cat]"},
		{"pre keeps spacing", "<pre>a  b\n  c</pre>", "a  b\n  c"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := FeedText(c.in, "https://example.org/blog/post"); got != c.want {
				t.Errorf("FeedText = %q, want %q", got, c.want)
			}
		})
	}
}

func TestFeedWords(t *testing.T) {
	in := `<p>Read <a href="https://x.org/more">more</a> <img src="a.png" alt="cat"> here.</p>`
	if got := FeedWords(in); got != "Read more here." {
		t.Errorf("FeedWords = %q", got)
	}
}
