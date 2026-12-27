package render

import (
	"regexp"
	"slices"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"

	"life/core/model"
)

// Taking an attachment's references out of a body (decision 0134). The
// candidates are found by pattern and each is checked with the parser, so
// what only looks like a reference (in code, escaped) stays.

// probeID stands in for an attachment's ID to ask the parser whether a
// piece of text is a reference.
const probeID = "00000000000000000000000000"

// refLabel is the text of a link or image: escapes, and brackets one level deep.
const refLabel = `((?:\\.|[^\[\]\\]|\[(?:\\.|[^\[\]\\])*\])*)`

var (
	// ownLine is what may stand before a reference alone on its line: block
	// quote signs, a list marker (group 1), a task box.
	ownLine    = regexp.MustCompile(`^[ \t]*(?:>[ \t]*)*((?:[-*+]|\d{1,9}[.)])[ \t]+(?:\[[ xX]\][ \t]+)?)?$`)
	blankStart = regexp.MustCompile(`^[ \t\r]*\n`)
	blankEnd   = regexp.MustCompile(`(?:^|\n)[ \t\r]*\n$`)
	blankLines = regexp.MustCompile(`^(?:[ \t\r]*\n)+`)
)

// RemoveAttachmentRefs returns src without its references to attachment id:
// images, links and shortcodes. One alone on its line goes with the line and
// one blank line next to it; in a sentence, an image goes and a link leaves
// its text. Everything else is kept byte for byte.
func (r *Renderer) RemoveAttachmentRefs(src, id string) string {
	if !model.IsID(id) || !strings.Contains(src, id) {
		return src
	}
	// Groups: 1 "!" of an image, 2 the label; none for a shortcode.
	re := regexp.MustCompile(`(!?)\[` + refLabel + `\]\([ \t]*<?attachment:` + id + `>?[^()\n]*\)|\{\{<[^\n]*?` + id + `[^\n]*?>\}\}`)
	for from := 0; ; {
		m := re.FindStringSubmatchIndex(src[from:])
		if m == nil {
			return src
		}
		start, end := from+m[0], from+m[1]
		probe := src[:start] + strings.ReplaceAll(src[start:end], id, probeID) + src[end:]
		if !slices.Contains(r.AttachmentRefs(probe), probeID) {
			from = end
			continue
		}
		keep := ""
		if m[2] >= 0 && m[2] == m[3] { // a link, not an image
			keep = src[from+m[4] : from+m[5]]
		}
		src, from = cutRef(src, start, end, keep, m[2] < 0)
	}
}

// cutRef takes src[start:end] out of src, leaving keep in its place when it
// is not alone on its line. It returns where to go on looking.
func cutRef(src string, start, end int, keep string, shortcode bool) (string, int) {
	ls := strings.LastIndexByte(src[:start], '\n') + 1
	le := len(src)
	if i := strings.IndexByte(src[end:], '\n'); i >= 0 {
		le = end + i
	}
	before, rest := src[ls:start], src[end:le]
	next := src[min(le+1, len(src)):]
	own := ownLine.FindStringSubmatch(before)
	alone := own != nil && strings.TrimSpace(rest) == ""
	if alone && own[1] != "" && indent(next) > indent(before) {
		alone = false // a list item with more under it stays
	}
	if !alone {
		if keep == "" {
			if strings.TrimSpace(rest) == "" {
				rest = strings.TrimLeft(rest, " \t")
				if strings.TrimSpace(before) != "" && own == nil {
					before = strings.TrimRight(before, " \t")
				}
			} else if before == "" || strings.HasSuffix(before, " ") {
				rest = strings.TrimPrefix(rest, " ")
			}
		}
		head := src[:ls] + before
		return head + keep + rest + src[le:], len(head)
	}

	head := src[:ls]
	switch {
	case strings.TrimSpace(next) == "": // the last line
		head = strings.TrimRight(head, " \t\r\n")
		if head != "" && le < len(src) {
			return head + "\n", len(head)
		}
		return head, len(head)
	case strings.TrimSpace(head) == "": // the first
		next = blankLines.ReplaceAllString(next, "")
	case blankEnd.MatchString(head):
		next = blankStart.ReplaceAllString(next, "")
	case shortcode && before == "" && !blankStart.MatchString(next):
		next = "\n" + next // it kept two paragraphs apart
	}
	return head + next, len(head)
}

// indent counts the spaces and tabs s's first line starts with; 0 for a blank line.
func indent(s string) int {
	line, _, _ := strings.Cut(s, "\n")
	t := strings.TrimLeft(line, " \t")
	if strings.TrimSpace(t) == "" && t != line && len(s) > len(line) {
		return 0
	}
	return len(line) - len(t)
}

// HeadingOffsets are the byte offsets in src of the lines its headings
// start on, by the id each has in the rendered HTML (h-<slug>).
func (r *Renderer) HeadingOffsets(src string) map[string]int {
	doc := r.md.Parser().Parse(text.NewReader([]byte(src)), parser.WithContext(parser.NewContext()))
	out := map[string]int{}
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		h, ok := n.(*ast.Heading)
		if !ok || !entering || h.Lines().Len() == 0 {
			return ast.WalkContinue, nil
		}
		if id, ok := h.AttributeString("id"); ok {
			if b, ok := id.([]byte); ok {
				out[string(b)] = strings.LastIndexByte(src[:h.Lines().At(0).Start], '\n') + 1
			}
		}
		return ast.WalkContinue, nil
	})
	return out
}
