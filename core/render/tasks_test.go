package render

import (
	"errors"
	"regexp"
	"strconv"
	"testing"
)

func TestToggleTask(t *testing.T) {
	r := New()
	cases := []struct {
		name    string
		src     string
		n       int
		checked bool
		want    string
		err     error
	}{
		{"tick", "- [ ] a\n- [ ] b\n", 1, true, "- [ ] a\n- [x] b\n", nil},
		{"untick", "- [x] a\n", 0, false, "- [ ] a\n", nil},
		{"untick capital X", "- [X] a\n", 0, false, "- [ ] a\n", nil},
		{"already ticked: unchanged", "- [X] a\n", 0, true, "- [X] a\n", nil},
		{"already unticked: unchanged", "- [ ] a\n", 0, false, "- [ ] a\n", nil},
		{"tab between the brackets", "- [\t] a\n", 0, true, "- [x] a\n", nil},
		{"ordered list, other markers", "1. [ ] a\n2) [ ] b\n", 0, true, "1. [x] a\n2) [ ] b\n", nil},
		{"star and plus markers", "* [ ] a\n\n+ [ ] b\n", 1, true, "* [ ] a\n\n+ [x] b\n", nil},
		{"nested, document order", "- [ ] a\n  - [ ] a1\n  - [ ] a2\n- [ ] b\n", 2, true, "- [ ] a\n  - [ ] a1\n  - [x] a2\n- [ ] b\n", nil},
		{"loose list", "- [ ] a\n\n- [ ] b\n", 1, true, "- [ ] a\n\n- [x] b\n", nil},
		{"in a block quote", "> - [ ] a\n> - [ ] b\n", 1, true, "> - [ ] a\n> - [x] b\n", nil},
		{"CRLF line ends kept", "- [ ] a\r\n- [ ] b\r\n", 1, true, "- [ ] a\r\n- [x] b\r\n", nil},
		{"unicode before", "# Été 🌞\n\n- [ ] ça\n", 0, true, "# Été 🌞\n\n- [x] ça\n", nil},
		{"code block skipped", "```\n- [ ] code\n```\n- [ ] real\n", 0, true, "```\n- [ ] code\n```\n- [x] real\n", nil},
		{"code span skipped", "`- [ ] x`\n\n- [ ] real\n", 0, true, "`- [ ] x`\n\n- [x] real\n", nil},
		{"indented code skipped", "    - [ ] code\n\n- [ ] real\n", 0, true, "    - [ ] code\n\n- [x] real\n", nil},
		{"not at the start: text", "- a [ ] b\n- [ ] c\n", 0, true, "- a [ ] b\n- [x] c\n", nil},
		{"link after the box", "- [ ] [link](https://x.org)\n", 0, true, "- [x] [link](https://x.org)\n", nil},
		{"wikilink after the box", "- [ ] [[01ABC]]\n", 0, true, "- [x] [[01ABC]]\n", nil},
		{"footnote definition keeps its number", "- [ ] a[^1]\n\n[^1]: - [ ] in note\n\n- [ ] after\n", 2, true, "- [ ] a[^1]\n\n[^1]: - [ ] in note\n\n- [x] after\n", nil},
		{"index past the end", "- [ ] a\n", 1, true, "- [ ] a\n", ErrNoTask},
		{"negative index", "- [ ] a\n", -1, true, "- [ ] a\n", ErrNoTask},
		{"no boxes", "just text\n", 0, true, "just text\n", ErrNoTask},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := r.ToggleTask(c.src, c.n, c.checked)
			if !errors.Is(err, c.err) {
				t.Fatalf("err = %v, want %v", err, c.err)
			}
			if got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

// The numbers ToggleTask takes are the data-task numbers of the HTML, and
// the boxes' state is the same, for every case above's kind of text.
func TestTaskNumbersMatchHTML(t *testing.T) {
	r := New()
	src := "- [ ] a\n  - [x] a1\n> - [ ] q\n\n```\n- [ ] code\n```\n1. [X] o[^1]\n\n[^1]: - [ ] fn\n\n- [ ] last\n"
	html, err := r.HTML(src, Options{})
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`<input data-task="([0-9]+)"( checked="")?`)
	ms := re.FindAllStringSubmatch(html, -1)
	boxes := r.TaskBoxes(src)
	if len(ms) != len(boxes) || len(boxes) != 6 {
		t.Fatalf("html has %d boxes, source %d, want 6\n%s", len(ms), len(boxes), html)
	}
	for _, m := range ms {
		n, _ := strconv.Atoi(m[1])
		b := boxes[n]
		if (m[2] != "") != b.Checked {
			t.Errorf("box %d: html checked %v, source %v", n, m[2] != "", b.Checked)
		}
		if c := src[b.Offset]; c != ' ' && c != 'x' && c != 'X' {
			t.Errorf("box %d: offset %d points at %q", n, b.Offset, c)
		}
	}
}
