package site

import (
	"fmt"
	"strconv"
	"strings"

	"life/core/doc"
	"life/core/items"
	"life/core/model"
	"life/core/render"
)

// Galleries and whiteboards on the website (decision 0132). A gallery's
// photo lines become the life-gallery shortcode, a grid of thumbnails
// with a lightbox, one life-photo per photo; consecutive photos (blank
// lines between them included) are one grid, text between them stays
// text. A whiteboard's picture becomes the life-board shortcode, the board
// with pan, zoom and full screen. Both are Life's shortcodes the build
// writes into layouts/, so any theme shows them.

// placeholder stands for a shortcode on its own line while the body goes
// through transformBody, which escapes shortcode syntax.
func placeholder(n int) string { return "\uE000life-picture-" + strconv.Itoa(n) + "\uE000" }

// pictureBlocks is what pictureBody put in the place of photo lines.
type pictureBlocks struct {
	blocks []string // by placeholder number
	first  string   // the bundle name of the first picture: the default cover
}

// restore puts the shortcodes in the place of their placeholders.
func (pb *pictureBlocks) restore(body string) string {
	for i, b := range pb.blocks {
		body = strings.Replace(body, placeholder(i), b, 1)
	}
	return body
}

// rawArg is a shortcode argument as a raw string (backticks cannot be
// escaped in one, so they go; nor can a shortcode's end appear in it).
func rawArg(s string) string {
	return "`" + strings.NewReplacer("`", "", "{{", "{ {", "}}", "} }").Replace(s) + "`"
}

// boardShortcode reads a line that shows one attachment with a Life
// shortcode ({{< attachment id >}}, image or render): its ID.
func boardShortcode(line string) (string, bool) {
	m := shortcodeLine.FindStringSubmatch(line)
	if m == nil || m[2] != "attachment" && m[2] != "image" && m[2] != "render" {
		return "", false
	}
	args, ok := render.SplitArgs(m[3])
	if !ok || len(args) == 0 {
		return "", false
	}
	id := strings.TrimPrefix(args[0], render.AttachmentScheme)
	return id, model.IsID(id)
}

// pictureBody replaces the photo lines of a gallery, or the picture of a
// whiteboard, with placeholders, outside code. Lines whose attachment is
// gone are left to transformBody, which marks them missing.
func pictureBody(it *model.Item, bf *bundleFiles) (string, *pictureBlocks) {
	pb := &pictureBlocks{}
	gallery, board := it.Type == model.TypeGallery, items.IsBoard(it)
	if !gallery && !board {
		return it.Body, pb
	}
	lines := strings.Split(it.Body, "\n")
	fence := ""
	open := -1 // the placeholder of the last photo of the open grid
	closeGrid := func() {
		if open >= 0 {
			pb.blocks[open] += "\n{{< /life-gallery >}}"
			open = -1
		}
	}
	for i, line := range lines {
		if fence != "" {
			if doc.ClosesFence(fence, line) {
				fence = ""
			}
			continue
		}
		if f := doc.FenceMarker(line); f != "" {
			closeGrid()
			fence = f
			continue
		}
		if strings.TrimSpace(line) == "" {
			continue // a blank line keeps the grid open
		}
		caption, id, ok := items.PhotoLine(line)
		if !ok && board {
			id, ok = boardShortcode(line) // how the app refers to the board's SVG
		}
		if ok && len(line)-len(strings.TrimLeft(line, " ")) > 3 {
			ok = false // indented code
		}
		var name string
		var a *model.Attachment
		if ok {
			name, a, ok = bf.add(id)
		}
		if !ok {
			closeGrid()
			continue
		}
		var sc string
		switch {
		case board && a.Filename == items.BoardFile:
			sc = fmt.Sprintf("{{< life-board src=%s title=%s >}}", rawArg(name), rawArg(it.DisplayTitle()))
			board = false // its one picture; later images are images
		case gallery:
			sc = "{{< life-photo src=" + rawArg(name)
			if caption != "" {
				sc += " caption=" + rawArg(caption)
			}
			sc += " >}}"
			if open < 0 {
				sc = "{{< life-gallery >}}\n" + sc
			}
		default:
			continue
		}
		if pb.first == "" {
			pb.first = name
		}
		lines[i] = placeholder(len(pb.blocks))
		pb.blocks = append(pb.blocks, sc)
		if gallery {
			open = len(pb.blocks) - 1
		}
	}
	closeGrid()
	return strings.Join(lines, "\n"), pb
}
