package site

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
)

// Where a photo was taken does not go on the website (decision 0132): the
// copy of a JPEG, PNG or WebP picture that a build puts in a page bundle
// has its GPS data removed. The EXIF block keeps its size and offsets: the
// GPS IFD is emptied and its entries and values overwritten with zeros, so
// the orientation, the camera and the date stay. An XMP packet that names
// GPS is dropped as a whole. The attachment itself is not changed.

// stripGPS returns data without its location, and whether it changed.
// A file it cannot read is returned as it is.
func stripGPS(data []byte, mime string) ([]byte, bool) {
	switch mime {
	case "image/jpeg":
		return stripJPEG(data)
	case "image/png":
		return stripPNG(data)
	case "image/webp":
		return stripWebP(data)
	}
	return data, false
}

// gpsTag is the IFD0 entry that points at the GPS IFD.
const gpsTag = 0x8825

// tiffTypeSize is the size of one value of each TIFF field type.
var tiffTypeSize = map[uint16]int{1: 1, 2: 1, 3: 2, 4: 4, 5: 8, 6: 1, 7: 1, 8: 2, 9: 4, 10: 8, 11: 4, 12: 8, 13: 4}

// zeroGPS empties the GPS IFD of the TIFF block t (an EXIF payload) in
// place; true when there was GPS data to remove.
func zeroGPS(t []byte) bool {
	if len(t) < 8 {
		return false
	}
	var bo binary.ByteOrder
	switch string(t[:4]) {
	case "II*\x00":
		bo = binary.LittleEndian
	case "MM\x00*":
		bo = binary.BigEndian
	default:
		return false
	}
	ifd := int(bo.Uint32(t[4:]))
	if ifd < 8 || ifd+2 > len(t) {
		return false
	}
	n := int(bo.Uint16(t[ifd:]))
	gps := -1
	for i := range n {
		e := ifd + 2 + 12*i
		if e+12 > len(t) {
			return false
		}
		if bo.Uint16(t[e:]) == gpsTag {
			gps = int(bo.Uint32(t[e+8:]))
		}
	}
	if gps < 8 || gps+2 > len(t) {
		return false
	}
	m := int(bo.Uint16(t[gps:]))
	if m == 0 {
		return false
	}
	if gps+2+12*m > len(t) {
		return false
	}
	for i := range m {
		e := gps + 2 + 12*i
		typ, count := bo.Uint16(t[e+2:]), int64(bo.Uint32(t[e+4:]))
		if size := int64(tiffTypeSize[typ]) * count; size > 4 {
			if off := int64(bo.Uint32(t[e+8:])); off >= 8 && off+size <= int64(len(t)) {
				clear(t[off : off+size])
			}
		}
		clear(t[e : e+12])
	}
	bo.PutUint16(t[gps:], 0) // no entries: the next-IFD offset reads as the zeros after it
	return true
}

var (
	exifHeader   = []byte("Exif\x00\x00")
	xmpHeader    = []byte("http://ns.adobe.com/xap/1.0/\x00")
	xmpExtHeader = []byte("http://ns.adobe.com/xmp/extension/\x00")
	gpsWord      = []byte("GPS")
)

// stripJPEG walks the segments before the image data: APP1 EXIF is
// emptied of GPS in place, an APP1 XMP packet naming GPS is left out.
func stripJPEG(data []byte) ([]byte, bool) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return data, false
	}
	out := bytes.NewBuffer(make([]byte, 0, len(data)))
	out.Write(data[:2])
	changed := false
	i := 2
	for i+4 <= len(data) {
		if data[i] != 0xFF {
			return data, false
		}
		marker := data[i+1]
		if marker == 0xFF { // fill byte
			out.WriteByte(0xFF)
			i++
			continue
		}
		if marker == 0xDA || marker == 0xD9 { // the image data, or its end: the rest as it is
			break
		}
		if marker == 0x01 || marker >= 0xD0 && marker <= 0xD7 {
			out.Write(data[i : i+2])
			i += 2
			continue
		}
		end := i + 2 + int(binary.BigEndian.Uint16(data[i+2:]))
		if end > len(data) || end < i+4 {
			return data, false
		}
		seg := data[i:end]
		body := seg[4:]
		if marker == 0xE1 {
			switch {
			case bytes.HasPrefix(body, exifHeader):
				seg = bytes.Clone(seg)
				if zeroGPS(seg[4+len(exifHeader):]) {
					changed = true
				}
			case (bytes.HasPrefix(body, xmpHeader) || bytes.HasPrefix(body, xmpExtHeader)) && bytes.Contains(body, gpsWord):
				changed = true
				i = end
				continue
			}
		}
		out.Write(seg)
		i = end
	}
	if !changed {
		return data, false
	}
	out.Write(data[i:])
	return out.Bytes(), true
}

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

// stripPNG empties an eXIf chunk of GPS (and sets its CRC again) and
// leaves out a text chunk holding XMP or raw EXIF that names GPS, or that
// is compressed, which cannot be checked.
func stripPNG(data []byte) ([]byte, bool) {
	if !bytes.HasPrefix(data, pngSignature) {
		return data, false
	}
	out := bytes.NewBuffer(make([]byte, 0, len(data)))
	out.Write(pngSignature)
	changed := false
	for i := len(pngSignature); i < len(data); {
		if i+12 > len(data) {
			return data, false
		}
		n := int(binary.BigEndian.Uint32(data[i:]))
		end := i + 12 + n
		if n < 0 || end > len(data) {
			return data, false
		}
		typ, body := string(data[i+4:i+8]), data[i+8:i+8+n]
		switch typ {
		case "eXIf":
			chunk := bytes.Clone(data[i:end])
			if zeroGPS(chunk[8 : 8+n]) {
				binary.BigEndian.PutUint32(chunk[8+n:], crc32.ChecksumIEEE(chunk[4:8+n]))
				changed = true
			}
			out.Write(chunk)
			i = end
			continue
		case "iTXt", "tEXt", "zTXt":
			if pngMetaWithGPS(typ, body) {
				changed = true
				i = end
				continue
			}
		}
		out.Write(data[i:end])
		i = end
		if typ == "IEND" {
			break
		}
	}
	if !changed {
		return data, false
	}
	return out.Bytes(), true
}

// pngMetaWithGPS: a text chunk with XMP or a raw EXIF profile that names
// GPS or is compressed.
func pngMetaWithGPS(typ string, body []byte) bool {
	k := bytes.IndexByte(body, 0)
	if k < 0 {
		return false
	}
	key := string(body[:k])
	if key != "XML:com.adobe.xmp" && key != "Raw profile type exif" && key != "Raw profile type xmp" {
		return false
	}
	switch typ {
	case "zTXt":
		return true
	case "iTXt":
		if k+1 < len(body) && body[k+1] != 0 { // compressed
			return true
		}
	}
	if key == "Raw profile type exif" {
		return true // hex-coded EXIF: GPS cannot be told apart, the camera's own copy is in eXIf
	}
	return bytes.Contains(body, gpsWord)
}

// stripWebP empties the EXIF chunk of GPS in place and leaves out an XMP
// chunk naming GPS (the RIFF size and the VP8X flags follow).
func stripWebP(data []byte) ([]byte, bool) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return data, false
	}
	out := bytes.NewBuffer(make([]byte, 0, len(data)))
	out.Write(data[:12])
	changed, droppedXMP := false, false
	vp8x := -1 // where the VP8X chunk's flags are in out
	for i := 12; i < len(data); {
		if i+8 > len(data) {
			return data, false
		}
		n := int(binary.LittleEndian.Uint32(data[i+4:]))
		end := i + 8 + n + n%2
		if n < 0 || i+8+n > len(data) {
			return data, false
		}
		end = min(end, len(data))
		fourcc := string(data[i : i+4])
		switch fourcc {
		case "VP8X":
			vp8x = out.Len() + 8
		case "EXIF":
			chunk := bytes.Clone(data[i:end])
			t := chunk[8 : 8+n]
			t = bytes.TrimPrefix(t, exifHeader) // some writers keep the JPEG header
			if zeroGPS(t) {
				changed = true
			}
			out.Write(chunk)
			i = end
			continue
		case "XMP ":
			if bytes.Contains(data[i+8:i+8+n], gpsWord) {
				changed, droppedXMP = true, true
				i = end
				continue
			}
		}
		out.Write(data[i:end])
		i = end
	}
	if !changed {
		return data, false
	}
	b := out.Bytes()
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
	if droppedXMP && vp8x >= 0 && vp8x < len(b) {
		b[vp8x] &^= 0x04 // the XMP flag
	}
	return b, true
}
