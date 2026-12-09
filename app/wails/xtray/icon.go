// Package xtray puts an icon in an X11 system tray with the XEmbed system
// tray protocol (freedesktop System Tray Specification 0.3), for panels
// that have no StatusNotifierItem host: polybar, i3bar, tint2… (decision
// 0046). It speaks X11 through xgb, in pure Go, so it shares nothing with
// the GTK4 the windows use.
//
// This file is pure: it turns the icon into the pixels X wants.
package xtray

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// DecodeIcon reads a PNG icon.
func DecodeIcon(b []byte) (image.Image, error) {
	return png.Decode(bytes.NewReader(b))
}

// Pixels scales img to a size×size square (keeping its proportions,
// centred, transparent around) and returns premultiplied 32-bit pixels in
// X's ZPixmap order for an ARGB32 picture on a little-endian client: B, G,
// R, A per pixel, rows top to bottom.
func Pixels(img image.Image, size int) []byte {
	out := make([]byte, size*size*4)
	if size <= 0 {
		return out
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return out
	}
	// The scaled image's size, and where it starts in the square.
	sw, sh := size, size
	if w > h {
		sh = max(1, size*h/w)
	} else if h > w {
		sw = max(1, size*w/h)
	}
	ox, oy := (size-sw)/2, (size-sh)/2
	for y := range sh {
		// The source rows and columns this pixel covers (an area average,
		// so a large icon shrinks without aliasing).
		y0, y1 := b.Min.Y+y*h/sh, b.Min.Y+max((y+1)*h/sh, y*h/sh+1)
		for x := range sw {
			x0, x1 := b.Min.X+x*w/sw, b.Min.X+max((x+1)*w/sw, x*w/sw+1)
			var r, g, bl, a, n uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					// RGBA() is already premultiplied, 16 bits per channel.
					pr, pg, pb, pa := img.At(sx, sy).RGBA()
					r, g, bl, a, n = r+uint64(pr), g+uint64(pg), bl+uint64(pb), a+uint64(pa), n+1
				}
			}
			i := ((oy+y)*size + ox + x) * 4
			out[i+0] = byte(bl / n >> 8)
			out[i+1] = byte(g / n >> 8)
			out[i+2] = byte(r / n >> 8)
			out[i+3] = byte(a / n >> 8)
		}
	}
	return out
}

// pixel reads one pixel of Pixels' output back, for tests.
func pixel(p []byte, size, x, y int) color.RGBA {
	i := (y*size + x) * 4
	return color.RGBA{R: p[i+2], G: p[i+1], B: p[i], A: p[i+3]}
}
