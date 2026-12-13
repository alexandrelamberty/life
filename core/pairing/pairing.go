// Package pairing is the QR code of a pairing (decision 0071): a link with
// the server URL and a one-time code, the QR that shows it (SVG for the app,
// block characters for a terminal), and reading it back from a camera frame.
package pairing

import (
	"errors"
	"fmt"
	"image"
	"net/url"
	"strings"

	"github.com/makiuchi-d/gozxing"
	gqr "github.com/makiuchi-d/gozxing/qrcode"
	"rsc.io/qr"
)

// Scheme is the link's scheme: life://pair?server=<url>&code=<code>.
const Scheme = "life"

// Link is what a pairing QR code holds.
type Link struct {
	Server string // https URL of lifed
	Code   string // XXXXX-XXXXX
}

// String returns the link, e.g. life://pair?server=https%3A%2F%2Fhost&code=7KQ2M-X9D4F.
func (l Link) String() string {
	q := url.Values{"server": {l.Server}, "code": {l.Code}}
	return Scheme + "://pair?" + q.Encode()
}

// ErrNotLink: the text is not a pairing link.
var ErrNotLink = errors.New("not a Life pairing link (life://pair?server=…&code=…)")

// Parse reads a pairing link. The server must be an https URL (or http on
// a loopback address, for tests and a local server behind a proxy) and the
// code must be present.
func Parse(s string) (Link, error) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || !strings.EqualFold(u.Scheme, Scheme) || u.Host != "pair" {
		return Link{}, ErrNotLink
	}
	q := u.Query()
	l := Link{Server: strings.TrimSpace(q.Get("server")), Code: strings.ToUpper(strings.TrimSpace(q.Get("code")))}
	if l.Code == "" {
		return Link{}, fmt.Errorf("%w: no code", ErrNotLink)
	}
	su, err := url.Parse(l.Server)
	if err != nil || su.Host == "" || (su.Scheme != "https" && !(su.Scheme == "http" && loopback(su.Hostname()))) {
		return Link{}, fmt.Errorf("%w: the server must be an https URL", ErrNotLink)
	}
	return l, nil
}

func loopback(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// IsLink reports whether s looks like a pairing link (to accept one pasted
// into a server URL field).
func IsLink(s string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), Scheme+"://pair")
}

func encode(text string) (*qr.Code, error) {
	// Level M: room for errors from a camera at an angle, still small.
	return qr.Encode(text, qr.M)
}

// SVG returns the QR code of text as an SVG document: black modules on
// white with the standard 4-module quiet zone, scaled by the viewer.
func SVG(text string) (string, error) {
	c, err := encode(text)
	if err != nil {
		return "", err
	}
	const quiet = 4
	n := c.Size + 2*quiet
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, n, n)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, n, n)
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; x++ {
			if c.Black(x, y) {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}

// Terminal returns the QR code of text drawn with block characters, two
// modules per character cell, dark on light whatever the terminal's theme.
func Terminal(text string) (string, error) {
	c, err := encode(text)
	if err != nil {
		return "", err
	}
	const quiet = 2
	black := func(x, y int) bool {
		x, y = x-quiet, y-quiet
		return x >= 0 && y >= 0 && x < c.Size && y < c.Size && c.Black(x, y)
	}
	n := c.Size + 2*quiet
	var b strings.Builder
	for y := 0; y < n; y += 2 {
		b.WriteString("\x1b[30;47m") // black on white
		for x := 0; x < n; x++ {
			top, bottom := black(x, y), black(x, y+1)
			switch {
			case top && bottom:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bottom:
				b.WriteString("▄")
			default:
				b.WriteString(" ")
			}
		}
		b.WriteString("\x1b[0m\n")
	}
	return b.String(), nil
}

// ErrNoCode: no QR code was found in the picture.
var ErrNoCode = errors.New("no QR code in the picture")

// Decode reads the QR code in a picture (a camera frame) and returns its
// text.
func Decode(img image.Image) (string, error) {
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", err
	}
	hints := map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true}
	res, err := gqr.NewQRCodeReader().Decode(bmp, hints)
	if err != nil {
		// gozxing misses some valid codes in one orientation (about 4% of
		// pairing links, which zbar reads); turned a quarter, it reads them.
		if bmp, err = gozxing.NewBinaryBitmapFromImage(quarter(img)); err != nil {
			return "", err
		}
		res, err = gqr.NewQRCodeReader().Decode(bmp, hints)
	}
	if err != nil {
		return "", ErrNoCode
	}
	return res.GetText(), nil
}

// quarter turns a picture a quarter clockwise, in grey.
func quarter(img image.Image) image.Image {
	b := img.Bounds()
	out := image.NewGray(image.Rect(0, 0, b.Dy(), b.Dx()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			out.Set(b.Dy()-1-y, x, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return out
}
