package sheet

import (
	"encoding/binary"
	"errors"
	"unicode/utf16"
)

// A reader of Compound File Binary files (MS-CFB), the container of XLS
// workbooks: a small file system of sectors, chained through an allocation
// table, with a directory of named streams. Only what reading one stream
// needs; every index is checked, as the file may come from anywhere.

const (
	cfbFree       = 0xFFFFFFFF
	cfbEndOfChain = 0xFFFFFFFE
)

var errCFB = errors.New("not an Excel 97–2003 file (not a compound file)")

type cfb struct {
	data      []byte
	sector    int // sector size
	mini      int // mini sector size
	cutoff    int // streams smaller than this live in the mini stream
	fat       []uint32
	miniFAT   []uint32
	miniData  []byte // the mini stream, from the root entry
	dir       []cfbEntry
	maxChains int
}

type cfbEntry struct {
	name  string
	kind  byte // 1 storage, 2 stream, 5 root
	start uint32
	size  uint64
}

func le16(b []byte, i int) int    { return int(binary.LittleEndian.Uint16(b[i:])) }
func le32(b []byte, i int) uint32 { return binary.LittleEndian.Uint32(b[i:]) }

func openCFB(data []byte) (*cfb, error) {
	if len(data) < 512 || string(data[:8]) != "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1" {
		return nil, errCFB
	}
	shift, miniShift := le16(data, 0x1E), le16(data, 0x20)
	if (shift != 9 && shift != 12) || miniShift != 6 {
		return nil, errCFB
	}
	c := &cfb{data: data, sector: 1 << shift, mini: 1 << miniShift, cutoff: int(le32(data, 0x38))}
	c.maxChains = len(data)/c.sector + 1

	// The FAT's own sectors: 109 in the header, the rest in DIFAT sectors.
	var fatSectors []uint32
	for i := 0; i < 109; i++ {
		if s := le32(data, 0x4C+4*i); s != cfbFree {
			fatSectors = append(fatSectors, s)
		}
	}
	next := le32(data, 0x44)
	for n := 0; next != cfbEndOfChain && next != cfbFree && n < c.maxChains; n++ {
		sec, ok := c.sectorAt(next)
		if !ok {
			return nil, errCFB
		}
		per := c.sector/4 - 1
		for i := 0; i < per; i++ {
			if s := le32(sec, 4*i); s != cfbFree {
				fatSectors = append(fatSectors, s)
			}
		}
		next = le32(sec, 4*per)
	}
	for _, s := range fatSectors {
		sec, ok := c.sectorAt(s)
		if !ok {
			return nil, errCFB
		}
		for i := 0; i < c.sector/4; i++ {
			c.fat = append(c.fat, le32(sec, 4*i))
		}
	}

	dir, err := c.chain(le32(data, 0x30), c.fat, c.sectorAt)
	if err != nil {
		return nil, err
	}
	for i := 0; i+128 <= len(dir); i += 128 {
		e := dir[i : i+128]
		n := le16(e, 64)
		if n < 2 || n > 64 {
			c.dir = append(c.dir, cfbEntry{})
			continue
		}
		u := make([]uint16, n/2-1) // without the terminating 0
		for j := range u {
			u[j] = uint16(le16(e, 2*j))
		}
		c.dir = append(c.dir, cfbEntry{name: string(utf16.Decode(u)), kind: e[66], start: le32(e, 116),
			size: uint64(le32(e, 120)) | uint64(le32(e, 124))<<32})
	}
	if len(c.dir) == 0 || c.dir[0].kind != 5 {
		return nil, errCFB
	}
	if c.sector == 512 { // version 3: the size's high half is not used
		for i := range c.dir {
			c.dir[i].size &= 0xFFFFFFFF
		}
	}

	// The mini stream (the root's data) and its allocation table.
	mf, err := c.chain(le32(data, 0x3C), c.fat, c.sectorAt)
	if err == nil {
		for i := 0; i+4 <= len(mf); i += 4 {
			c.miniFAT = append(c.miniFAT, le32(mf, i))
		}
	}
	if root := c.dir[0]; root.start != cfbEndOfChain {
		if c.miniData, err = c.chain(root.start, c.fat, c.sectorAt); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func (c *cfb) sectorAt(s uint32) ([]byte, bool) {
	off := (int(s) + 1) * c.sector
	if s >= cfbEndOfChain-2 || off < 0 || off+c.sector > len(c.data) {
		return nil, false
	}
	return c.data[off : off+c.sector], true
}

func (c *cfb) miniSectorAt(s uint32) ([]byte, bool) {
	off := int(s) * c.mini
	if off < 0 || off+c.mini > len(c.miniData) {
		return nil, false
	}
	return c.miniData[off : off+c.mini], true
}

// chain reads the sectors from start along table, at most one pass over
// the file (a loop in the table ends it).
func (c *cfb) chain(start uint32, table []uint32, at func(uint32) ([]byte, bool)) ([]byte, error) {
	var out []byte
	for s, n := start, 0; s != cfbEndOfChain; n++ {
		if n > c.maxChains*(c.sector/c.mini) || int(s) >= len(table) {
			return nil, errCFB
		}
		sec, ok := at(s)
		if !ok {
			return nil, errCFB
		}
		out = append(out, sec...)
		s = table[s]
	}
	return out, nil
}

// stream reads the stream named name (in any storage), or ok=false.
func (c *cfb) stream(name string) ([]byte, bool, error) {
	for _, e := range c.dir {
		if e.kind != 2 || e.name != name {
			continue
		}
		if e.size > uint64(len(c.data)) {
			return nil, true, errCFB
		}
		var b []byte
		var err error
		if int(e.size) < c.cutoff {
			b, err = c.chain(e.start, c.miniFAT, c.miniSectorAt)
		} else {
			b, err = c.chain(e.start, c.fat, c.sectorAt)
		}
		if err != nil {
			return nil, true, err
		}
		if uint64(len(b)) < e.size {
			return nil, true, errCFB
		}
		return b[:e.size], true, nil
	}
	return nil, false, nil
}
