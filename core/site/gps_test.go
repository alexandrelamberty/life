package site

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// tiffWithGPS is an EXIF TIFF block: IFD0 with Make ("Cam", inline),
// Orientation and the GPS pointer, and at 50 a GPS IFD with
// GPSLatitudeRef ("N", inline) and GPSLatitude (3 rationals at 80).
func tiffWithGPS(bo binary.AppendByteOrder) []byte {
	b := make([]byte, 0, 128)
	if bo == binary.LittleEndian {
		b = append(b, "II*\x00"...)
	} else {
		b = append(b, "MM\x00*"...)
	}
	b = bo.AppendUint32(b, 8)
	entry := func(tag, typ uint16, count uint32, value []byte) {
		b = bo.AppendUint16(b, tag)
		b = bo.AppendUint16(b, typ)
		b = bo.AppendUint32(b, count)
		b = append(b, (value[:4:4])...)
	}
	// IFD0 at 8: 3 entries (2+36) and the next-IFD offset (4).
	b = bo.AppendUint16(b, 3)
	entry(0x010F, 2, 4, []byte("Cam\x00"))
	entry(0x0112, 3, 1, append(bo.AppendUint16(nil, 6), 0, 0)) // orientation 6
	entry(gpsTag, 4, 1, bo.AppendUint32(nil, 50))
	b = bo.AppendUint32(b, 0)
	// GPS IFD at 50: 2 entries (2+24) and the next-IFD offset (4).
	b = bo.AppendUint16(b, 2)
	entry(1, 2, 2, []byte("N\x00\x00\x00"))
	entry(2, 5, 3, bo.AppendUint32(nil, 80))
	b = bo.AppendUint32(b, 0)
	for _, v := range []uint32{50, 1, 51, 1, 1234, 100} {
		b = bo.AppendUint32(b, v)
	}
	return b
}

func TestZeroGPS(t *testing.T) {
	for _, bo := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
		tiff := tiffWithGPS(bo)
		before := bytes.Clone(tiff)
		if !zeroGPS(tiff) {
			t.Fatalf("%v: no GPS found", bo)
		}
		if len(tiff) != len(before) || !bytes.Equal(tiff[:50], before[:50]) {
			t.Errorf("%v: IFD0 changed", bo)
		}
		if !bytes.Equal(tiff[50:], make([]byte, len(tiff)-50)) {
			t.Errorf("%v: GPS left: % x", bo, tiff[50:])
		}
		if zeroGPS(tiff) {
			t.Errorf("%v: stripped twice", bo)
		}
	}
	for name, bad := range map[string][]byte{
		"empty": nil, "not TIFF": []byte("JFIF and more bytes"),
		"IFD past the end": append([]byte("II*\x00"), 0xFF, 0, 0, 0),
		"no GPS":           append(append([]byte("II*\x00"), 8, 0, 0, 0), 0, 0, 0, 0, 0, 0),
	} {
		if zeroGPS(bytes.Clone(bad)) {
			t.Errorf("%s: changed", name)
		}
	}
	// A GPS IFD whose values point past the end: the entries go, nothing panics.
	tiff := tiffWithGPS(binary.LittleEndian)
	if !zeroGPS(tiff[:79]) {
		t.Error("cut block: GPS entries kept")
	}
}

func testImage() image.Image {
	m := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range m.Pix {
		m.Pix[i] = byte(i * 7)
	}
	m.Set(0, 0, color.White)
	return m
}

func jpegSegment(marker byte, body []byte) []byte {
	s := []byte{0xFF, marker}
	s = binary.BigEndian.AppendUint16(s, uint16(len(body)+2))
	return append(s, body...)
}

func TestStripJPEG(t *testing.T) {
	var enc bytes.Buffer
	if err := jpeg.Encode(&enc, testImage(), nil); err != nil {
		t.Fatal(err)
	}
	plain := enc.Bytes()
	tiff := tiffWithGPS(binary.BigEndian)
	exif := jpegSegment(0xE1, append(bytes.Clone(exifHeader), tiff...))
	xmpGPS := jpegSegment(0xE1, append(bytes.Clone(xmpHeader), `<x:xmpmeta><rdf:Description exif:GPSLatitude="50,51.2N"/></x:xmpmeta>`...))
	xmp := jpegSegment(0xE1, append(bytes.Clone(xmpHeader), `<x:xmpmeta><rdf:Description xmp:Rating="5"/></x:xmpmeta>`...))
	in := append(append(append(append([]byte{0xFF, 0xD8}, exif...), xmpGPS...), xmp...), plain[2:]...)

	out, changed := stripJPEG(in)
	if !changed {
		t.Fatal("not changed")
	}
	wantExif := bytes.Clone(exif)
	zeroGPS(wantExif[4+len(exifHeader):])
	want := append(append(append([]byte{0xFF, 0xD8}, wantExif...), xmp...), plain[2:]...)
	if !bytes.Equal(out, want) {
		t.Errorf("got %d bytes, want %d", len(out), len(want))
	}
	if _, err := jpeg.Decode(bytes.NewReader(out)); err != nil {
		t.Errorf("stripped JPEG: %v", err)
	}
	if again, changed := stripJPEG(out); changed || !bytes.Equal(again, out) {
		t.Error("stripped twice")
	}
	if got, changed := stripJPEG(plain); changed || !bytes.Equal(got, plain) {
		t.Error("a JPEG without metadata changed")
	}
	if got, changed := stripJPEG([]byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00}); changed || len(got) != 5 {
		t.Error("a cut JPEG changed")
	}
}

func chunk(typ string, body []byte) []byte {
	c := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
	c = append(append(c, typ...), body...)
	return binary.BigEndian.AppendUint32(c, crc32.ChecksumIEEE(c[4:]))
}

func TestStripPNG(t *testing.T) {
	var enc bytes.Buffer
	if err := png.Encode(&enc, testImage()); err != nil {
		t.Fatal(err)
	}
	plain := enc.Bytes()
	ihdrEnd := 8 + 12 + 13
	tiff := tiffWithGPS(binary.LittleEndian)
	exif := chunk("eXIf", tiff)
	xmp := chunk("iTXt", []byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00<rdf exif:GPSLongitude=\"4,21E\"/>"))
	comment := chunk("tEXt", []byte("Comment\x00GPS is fine in a comment"))
	in := append(append(append(append(bytes.Clone(plain[:ihdrEnd]), exif...), xmp...), comment...), plain[ihdrEnd:]...)

	out, changed := stripPNG(in)
	if !changed {
		t.Fatal("not changed")
	}
	wantTIFF := bytes.Clone(tiff)
	zeroGPS(wantTIFF)
	want := append(append(append(bytes.Clone(plain[:ihdrEnd]), chunk("eXIf", wantTIFF)...), comment...), plain[ihdrEnd:]...)
	if !bytes.Equal(out, want) {
		t.Errorf("got %d bytes, want %d", len(out), len(want))
	}
	if _, err := png.Decode(bytes.NewReader(out)); err != nil {
		t.Errorf("stripped PNG: %v", err) // checks every CRC
	}
	if got, changed := stripPNG(plain); changed || !bytes.Equal(got, plain) {
		t.Error("a PNG without metadata changed")
	}
}

func riffChunk(fourcc string, body []byte) []byte {
	c := append([]byte(fourcc), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...)
	c = append(c, body...)
	if len(body)%2 == 1 {
		c = append(c, 0)
	}
	return c
}

func TestStripWebP(t *testing.T) {
	webp := func(chunks ...[]byte) []byte {
		var body []byte
		for _, c := range chunks {
			body = append(body, c...)
		}
		b := append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(body)+4))...)
		return append(append(b, "WEBP"...), body...)
	}
	vp8x := func(flags byte) []byte { return riffChunk("VP8X", []byte{flags, 0, 0, 0, 3, 0, 0, 3, 0, 0}) }
	img := riffChunk("VP8L", []byte{0x2f, 3, 0xc0, 0, 7}) // not a real picture: the chunks around it count
	tiff := tiffWithGPS(binary.LittleEndian)
	xmp := riffChunk("XMP ", []byte(`<rdf exif:GPSAltitude="12/1"/>`))

	out, changed := stripWebP(webp(vp8x(0x0C), img, riffChunk("EXIF", tiff), xmp))
	if !changed {
		t.Fatal("not changed")
	}
	wantTIFF := bytes.Clone(tiff)
	zeroGPS(wantTIFF)
	if want := webp(vp8x(0x08), img, riffChunk("EXIF", wantTIFF)); !bytes.Equal(out, want) {
		t.Errorf("got\n% x\nwant\n% x", out, want)
	}
	// An EXIF chunk that keeps the JPEG "Exif\0\0" header.
	out, changed = stripWebP(webp(vp8x(0x08), img, riffChunk("EXIF", append(bytes.Clone(exifHeader), tiff...))))
	if want := webp(vp8x(0x08), img, riffChunk("EXIF", append(bytes.Clone(exifHeader), wantTIFF...))); !changed || !bytes.Equal(out, want) {
		t.Error("EXIF with its header not stripped")
	}
	plain := webp(img)
	if got, changed := stripWebP(plain); changed || !bytes.Equal(got, plain) {
		t.Error("a WebP without metadata changed")
	}
}

func TestStripGPSOtherTypes(t *testing.T) {
	tiff := tiffWithGPS(binary.LittleEndian)
	if _, changed := stripGPS(tiff, "image/tiff"); changed {
		t.Error("TIFF files are copied as they are")
	}
	if _, changed := stripGPS([]byte("<svg/>"), "image/svg+xml"); changed {
		t.Error("SVG changed")
	}
}
