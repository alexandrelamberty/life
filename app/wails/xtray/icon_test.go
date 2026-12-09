package xtray

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestPixels(t *testing.T) {
	red := color.NRGBA{R: 255, A: 255}
	halfBlue := color.NRGBA{B: 255, A: 128}
	square := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			if x < 2 {
				square.Set(x, y, red)
			} else {
				square.Set(x, y, halfBlue)
			}
		}
	}
	wide := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := range 2 {
		for x := range 4 {
			wide.Set(x, y, red)
		}
	}
	tests := []struct {
		name string
		img  image.Image
		size int
		want map[[2]int]color.RGBA
	}{
		{"same size", square, 4, map[[2]int]color.RGBA{
			{0, 0}: {R: 255, A: 255},
			{3, 3}: {B: 128, A: 128}, // premultiplied: 255 × 128/255
		}},
		{"halved: an average of 2×2 pixels", square, 2, map[[2]int]color.RGBA{
			{0, 1}: {R: 255, A: 255},
			{1, 0}: {B: 128, A: 128},
		}},
		{"enlarged", square, 8, map[[2]int]color.RGBA{
			{1, 1}: {R: 255, A: 255},
			{7, 0}: {B: 128, A: 128},
		}},
		{"wide: centred, transparent above and below", wide, 4, map[[2]int]color.RGBA{
			{0, 0}: {},
			{0, 1}: {R: 255, A: 255},
			{3, 2}: {R: 255, A: 255},
			{3, 3}: {},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Pixels(tt.img, tt.size)
			if len(p) != tt.size*tt.size*4 {
				t.Fatalf("%d bytes", len(p))
			}
			for at, want := range tt.want {
				if got := pixel(p, tt.size, at[0], at[1]); got != want {
					t.Errorf("%v: %v, want %v", at, got, want)
				}
			}
		})
	}
	if p := Pixels(square, 0); len(p) != 0 {
		t.Errorf("size 0: %d bytes", len(p))
	}
}

func TestDecodeIcon(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	img, err := DecodeIcon(b.Bytes())
	if err != nil || img.Bounds().Dx() != 3 {
		t.Fatalf("%v %v", img, err)
	}
	if _, err := DecodeIcon([]byte("not a png")); err == nil {
		t.Error("no error")
	}
}

func TestPlaceMenu(t *testing.T) {
	const sw, sh, w, h = 3440, 1440, 220, 180
	tests := []struct {
		name         string
		x, y         int
		wantX, wantY int
	}{
		{"bar at the top: below the pointer", 1000, 30, 1000, 36},
		{"bar at the bottom: above it", 1000, 1420, 1000, 1234},
		{"right edge", 3430, 30, 3220, 36},
		{"left edge", 0, 30, 0, 36},
		{"tiny screen", 10, 10, 0, 0},
	}
	for _, tt := range tests {
		scrW, scrH := sw, sh
		if tt.name == "tiny screen" {
			scrW, scrH = 100, 100
		}
		x, y := PlaceMenu(tt.x, tt.y, w, h, scrW, scrH)
		if x != tt.wantX || y != tt.wantY {
			t.Errorf("%s: %d,%d, want %d,%d", tt.name, x, y, tt.wantX, tt.wantY)
		}
	}
}
