package pairing

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math/rand/v2"
	"strings"
	"testing"
)

func TestLinkRoundTrip(t *testing.T) {
	l := Link{Server: "https://life.example.ts.net:8443", Code: "7KQ2M-X9D4F"}
	got, err := Parse(l.String())
	if err != nil || got != l {
		t.Fatalf("Parse(%q) = %+v, %v", l.String(), got, err)
	}
	if !IsLink(l.String()) || IsLink("https://life.example") {
		t.Error("IsLink")
	}
}

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Link
		err  bool
	}{
		{"life://pair?server=https%3A%2F%2Fh.example&code=abcde-fghij", Link{"https://h.example", "ABCDE-FGHIJ"}, false},
		{"  LIFE://pair?code=AAAAA-BBBBB&server=https://h.example/  ", Link{"https://h.example/", "AAAAA-BBBBB"}, false},
		{"life://pair?server=http://localhost:5232&code=X", Link{"http://localhost:5232", "X"}, false},
		{"life://pair?server=http://h.example&code=X", Link{}, true},   // plain http to another host
		{"life://pair?server=h.example&code=X", Link{}, true},          // no scheme
		{"life://pair?server=https://h.example", Link{}, true},         // no code
		{"life://login?server=https://h.example&code=X", Link{}, true}, // not pair
		{"https://h.example/?code=X", Link{}, true},
		{"", Link{}, true},
	} {
		got, err := Parse(tc.in)
		if (err != nil) != tc.err || got != tc.want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v, error %v", tc.in, got, err, tc.want, tc.err)
		}
		if err != nil && !errors.Is(err, ErrNotLink) {
			t.Errorf("Parse(%q): error %v is not ErrNotLink", tc.in, err)
		}
	}
}

// picture draws the QR code of text as a camera might see it: scaled,
// off-centre, on a grey background.
func picture(t *testing.T, text string, scale int) image.Image {
	t.Helper()
	c, err := encode(text)
	if err != nil {
		t.Fatal(err)
	}
	const quiet = 4
	side := (c.Size + 2*quiet) * scale
	img := image.NewGray(image.Rect(0, 0, side+120, side+80))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.Gray{Y: 170}}, image.Point{}, draw.Src)
	off := image.Pt(70, 30)
	draw.Draw(img, image.Rect(off.X, off.Y, off.X+side, off.Y+side), image.White, image.Point{}, draw.Src)
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; x++ {
			if c.Black(x, y) {
				r := image.Rect(off.X+(x+quiet)*scale, off.Y+(y+quiet)*scale, off.X+(x+quiet+1)*scale, off.Y+(y+quiet+1)*scale)
				draw.Draw(img, r, image.Black, image.Point{}, draw.Src)
			}
		}
	}
	return img
}

func TestDecode(t *testing.T) {
	text := Link{Server: "https://life.example.ts.net", Code: "7KQ2M-X9D4F"}.String()
	for _, scale := range []int{3, 8} {
		got, err := Decode(picture(t, text, scale))
		if err != nil || got != text {
			t.Errorf("scale %d: Decode = %q, %v", scale, got, err)
		}
	}
	// Many links, as lifed makes them: gozxing alone misses about 4%.
	rng := rand.New(rand.NewPCG(1, 2))
	const alpha = "23456789ABCDEFGHJKMNPQRSTVWXYZ"
	for i := 0; i < 100; i++ {
		code := make([]byte, 11)
		for j := range code {
			code[j] = alpha[rng.IntN(len(alpha))]
		}
		code[5] = '-'
		text := Link{Server: fmt.Sprintf("https://127.0.0.1:%d", 30000+rng.IntN(30000)), Code: string(code)}.String()
		if got, err := Decode(picture(t, text, 6)); err != nil || got != text {
			t.Fatalf("%s: Decode = %q, %v", text, got, err)
		}
	}
	blank := image.NewGray(image.Rect(0, 0, 200, 200))
	if _, err := Decode(blank); !errors.Is(err, ErrNoCode) {
		t.Errorf("blank picture: %v", err)
	}
}

func TestSVGAndTerminal(t *testing.T) {
	svg, err := SVG("life://pair?code=X")
	if err != nil || !strings.HasPrefix(svg, "<svg ") || !strings.Contains(svg, `fill="#000" d="M`) {
		t.Errorf("SVG: %v %.80q", err, svg)
	}
	term, err := Terminal("life://pair?code=X")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(term, "\n"), "\n")
	c, _ := encode("life://pair?code=X")
	if want := (c.Size + 4 + 1) / 2; len(lines) != want {
		t.Errorf("terminal lines = %d, want %d", len(lines), want)
	}
}
