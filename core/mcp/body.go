package mcp

import (
	"fmt"
	"strings"

	"life/core/doc"
	"life/core/model"
)

// Reading a long body in parts: its outline (the Markdown headings), one
// section, or a window of characters. Positions count characters (runes),
// not bytes, from the start of the body.

// Limits of one read.
const (
	defaultMaxChars = 10000
	maxMaxChars     = 50000
)

// heading is one ATX heading of a body and the section it opens: up to the
// next heading of the same or a higher level.
type heading struct {
	Level  int    `json:"level"`
	Title  string `json:"title"`
	Offset int    `json:"offset" jsonschema:"where the heading line starts, in characters"`
	Length int    `json:"length" jsonschema:"characters in the section, its subsections included"`
}

// atxHeading reads a heading line ("## Title ##"); ok is false for any other
// line.
func atxHeading(line string) (level int, title string, ok bool) {
	line = strings.TrimRight(line, "\r\n")
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) > 3 {
		return 0, "", false
	}
	for level < len(t) && t[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || (level < len(t) && t[level] != ' ' && t[level] != '\t') {
		return 0, "", false
	}
	title = strings.TrimSpace(t[level:])
	// A closing run of # is not part of the title when a space precedes it.
	if trimmed := strings.TrimRight(title, "#"); trimmed != title && (trimmed == "" || strings.HasSuffix(trimmed, " ") || strings.HasSuffix(trimmed, "\t")) {
		title = strings.TrimSpace(trimmed)
	}
	return level, title, true
}

// outline lists the headings of body outside fenced code blocks.
func outline(body string) []heading {
	out := []heading{}
	pos, fence := 0, ""
	for _, line := range strings.SplitAfter(body, "\n") {
		switch {
		case fence != "":
			if doc.ClosesFence(fence, line) {
				fence = ""
			}
		case doc.FenceMarker(line) != "":
			fence = doc.FenceMarker(line)
		default:
			if level, title, ok := atxHeading(line); ok {
				out = append(out, heading{Level: level, Title: title, Offset: pos})
			}
		}
		pos += len([]rune(line))
	}
	for i := range out {
		end := pos
		for _, next := range out[i+1:] {
			if next.Level <= out[i].Level {
				end = next.Offset
				break
			}
		}
		out[i].Length = end - out[i].Offset
	}
	return out
}

// findSection finds the heading called title (case and spaces at the ends
// ignored).
func findSection(hs []heading, title string) (heading, error) {
	var found []heading
	for _, h := range hs {
		if strings.EqualFold(h.Title, strings.TrimSpace(title)) {
			found = append(found, h)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		var titles []string
		for _, h := range hs {
			titles = append(titles, fmt.Sprintf("%q", h.Title))
		}
		if len(titles) == 0 {
			return heading{}, &model.ValidationError{Field: "section", Msg: fmt.Sprintf("no section %q: the body has no headings", title)}
		}
		return heading{}, &model.ValidationError{Field: "section", Msg: fmt.Sprintf("no section %q; the sections are %s", title, strings.Join(titles, ", "))}
	}
	var at []string
	for _, h := range found {
		at = append(at, fmt.Sprint(h.Offset))
	}
	return heading{}, &model.ValidationError{Field: "section", Msg: fmt.Sprintf("%d sections are called %q, at offsets %s; read one with offset and max_chars", len(found), title, strings.Join(at, ", "))}
}

// part is a piece of a body.
type part struct {
	Text      string
	Offset    int // where Text starts
	Truncated bool
	Next      int // where to go on reading when Truncated
}

// window returns at most max characters of body from offset, stopping at
// stop (the body's length or a section's end). It cuts after the last line
// break that fits, so lines stay whole unless one line is longer than max.
func window(body string, offset, stop, max int) (part, error) {
	r := []rune(body)
	if offset < 0 || offset > len(r) {
		return part{}, &model.ValidationError{Field: "offset", Msg: fmt.Sprintf("%d: the body has %d characters", offset, len(r))}
	}
	stop = min(stop, len(r))
	end := offset + max
	if end >= stop {
		return part{Text: string(r[offset:stop]), Offset: offset}, nil
	}
	for i := end - 1; i > offset; i-- {
		if r[i] == '\n' {
			end = i + 1
			break
		}
	}
	return part{Text: string(r[offset:end]), Offset: offset, Truncated: true, Next: end}, nil
}
