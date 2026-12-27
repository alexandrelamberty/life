package items

import (
	"regexp"
	"strings"

	"life/core/model"
	"life/core/render"
)

// Galleries (decision 0132): a gallery's body is its photo list, one image
// line each, ![caption](attachment:id), with any text between them.

// photoLine is an image line of an attachment: the whole line, spaces
// around it allowed.
var photoLine = regexp.MustCompile(`^\s*!\[((?:[^\]\\]|\\.)*)\]\(attachment:([0-9A-HJKMNP-TV-Z]{26})\)\s*$`)

// PhotoLine reads an image line of a gallery body: its caption (Markdown
// escapes undone) and attachment ID.
func PhotoLine(line string) (caption, id string, ok bool) {
	m := photoLine.FindStringSubmatch(line)
	if m == nil {
		return "", "", false
	}
	return unescapeLabel(m[1]), m[2], true
}

// unescapeLabel undoes escapeLabel.
func unescapeLabel(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// AppendPhoto adds a photo line for image a at the end of a gallery's
// body, without a caption: right under the last line when that is a photo,
// so the photos stay one list, else as a paragraph of its own.
func AppendPhoto(body string, a *model.Attachment) string {
	line := "![](" + render.AttachmentScheme + a.ID + ")"
	body = strings.TrimRight(body, "\n")
	if body == "" {
		return line
	}
	last := body[strings.LastIndexByte(body, '\n')+1:]
	if _, _, ok := PhotoLine(last); ok {
		return body + "\n" + line
	}
	return body + "\n\n" + line
}

// IsPhoto reports whether an attachment goes into a gallery's list: a
// picture the app and the site show as an image (an SVG is a drawing they
// render, decision 0058, so it is not one).
func IsPhoto(a *model.Attachment) bool {
	return strings.HasPrefix(a.MIME, "image/") && render.KindOfFile(a.MIME, a.Filename) == "image"
}
