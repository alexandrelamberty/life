package doc

import (
	"regexp"
	"strings"

	"life/core/model"
)

var wikilink = regexp.MustCompile(`\[\[([^\[\]|\n]+)(?:\|[^\[\]\n]*)?\]\]`)

// WikiLinks returns the targets of `[[ref]]` and `[[ref|label]]` links in a
// Markdown body, in order of first appearance and without duplicates. Links
// inside fenced code blocks and inline code spans are ignored, and so are
// targets that are not valid refs (section 13).
func WikiLinks(body string) []model.Ref {
	var out []model.Ref
	seen := map[model.Ref]bool{}
	fence := ""
	for _, line := range strings.Split(body, "\n") {
		if f := fenceMarker(line); f != "" {
			switch {
			case fence == "":
				fence = f
				continue
			case strings.HasPrefix(f, fence) && strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), f[:1])) == "":
				fence = ""
				continue
			}
		}
		if fence != "" {
			continue
		}
		for _, m := range wikilink.FindAllStringSubmatch(stripCodeSpans(line), -1) {
			ref, err := model.ParseRef(strings.TrimSpace(m[1]))
			if err != nil || seen[ref] {
				continue
			}
			seen[ref] = true
			out = append(out, ref)
		}
	}
	return out
}

// fenceMarker returns the run of ``` or ~~~ (3 or more) that opens a fenced
// code block on this line, indented at most 3 spaces; "" if none.
func fenceMarker(line string) string {
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) > 3 || len(t) < 3 || (t[0] != '`' && t[0] != '~') {
		return ""
	}
	n := 0
	for n < len(t) && t[n] == t[0] {
		n++
	}
	if n < 3 || (t[0] == '`' && strings.ContainsRune(t[n:], '`')) {
		return ""
	}
	return t[:n]
}

// stripCodeSpans removes inline code spans: a run of n backticks opens a
// span that the next run of exactly n backticks closes (CommonMark). An
// unmatched run is kept as text.
func stripCodeSpans(line string) string {
	var b strings.Builder
	for i := 0; i < len(line); {
		if line[i] != '`' {
			b.WriteByte(line[i])
			i++
			continue
		}
		n := backticks(line, i)
		closeAt := -1
		for j := i + n; j < len(line); {
			if line[j] != '`' {
				j++
				continue
			}
			m := backticks(line, j)
			if m == n {
				closeAt = j
				break
			}
			j += m
		}
		if closeAt < 0 {
			b.WriteString(line[i : i+n])
			i += n
			continue
		}
		i = closeAt + n
	}
	return b.String()
}

func backticks(s string, i int) int {
	n := 0
	for i+n < len(s) && s[i+n] == '`' {
		n++
	}
	return n
}

// FenceMarker returns the run of ``` or ~~~ that opens or closes a fenced
// code block on line, "" if none. Callers that walk a body line by line use
// it to skip code, as WikiLinks does.
func FenceMarker(line string) string { return fenceMarker(line) }

// ClosesFence reports whether line closes the block opened by fence.
func ClosesFence(fence, line string) bool {
	f := fenceMarker(line)
	return f != "" && strings.HasPrefix(f, fence) && strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), f[:1])) == ""
}
