package sheet

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"unicode/utf16"

	"github.com/xuri/excelize/v2"
)

// XLS is the media type of an Excel 97–2003 workbook.
const XLS = "application/vnd.ms-excel"

// maxXLS bounds the size of an XLS file read.
const maxXLS = 32 << 20

// readXLS reads sheet name ("" = the first) of an Excel 97–2003 workbook
// (BIFF8 in a compound file, decision 0057): the Workbook stream's shared
// strings, number formats, sheets and their cells. Numbers, dates and
// times are formatted as in XLSX: the cells are put, with their number
// formats, into an in-memory workbook that excelize formats as it does an
// XLSX file. Formulas show the result saved with the file. Excel 95 and
// older (BIFF5) files are refused.
func readXLS(data []byte, name string, lim Limits) (*Book, error) {
	if len(data) > maxXLS {
		return nil, fmt.Errorf("XLS: larger than %d MB", maxXLS>>20)
	}
	c, err := openCFB(data)
	if err != nil {
		return nil, fmt.Errorf("XLS: %w", err)
	}
	wb, ok, err := c.stream("Workbook")
	if err != nil {
		return nil, fmt.Errorf("XLS: %w", err)
	}
	if !ok {
		if _, old, _ := c.stream("Book"); old {
			return nil, errors.New("XLS: an Excel 95 or older file; save it as XLSX or a newer XLS")
		}
		return nil, errors.New("XLS: no workbook in the file")
	}
	g, err := readGlobals(wb)
	if err != nil {
		return nil, fmt.Errorf("XLS: %w", err)
	}
	b := &Book{Sheets: []string{}, Rows: [][]string{}}
	var sheet *xlsSheet
	for i := range g.sheets {
		b.Sheets = append(b.Sheets, g.sheets[i].name)
		if sheet == nil && (name == "" || g.sheets[i].name == name) {
			sheet = &g.sheets[i]
		}
	}
	if len(b.Sheets) == 0 {
		return nil, errors.New("XLS: no sheets")
	}
	if sheet == nil {
		return nil, fmt.Errorf("XLS: no sheet %q", name)
	}
	b.Sheet = sheet.name
	cells, err := readCells(wb, sheet.offset, g, lim)
	if err != nil {
		return nil, fmt.Errorf("XLS: %w", err)
	}
	f, err := g.workbook(cells)
	if err != nil {
		return nil, fmt.Errorf("XLS: %w", err)
	}
	defer f.Close()
	if err := readRows(f, "Sheet1", b, lim); err != nil {
		return nil, fmt.Errorf("XLS: %w", err)
	}
	return b, nil
}

// BIFF8 record types.
const (
	recBOF        = 0x0809
	recEOF        = 0x000A
	recBoundSheet = 0x0085
	recSST        = 0x00FC
	recContinue   = 0x003C
	recFormat     = 0x041E
	recXF         = 0x00E0
	recDateMode   = 0x0022
	recLabelSST   = 0x00FD
	recNumber     = 0x0203
	recRK         = 0x027E
	recMulRK      = 0x00BD
	recLabel      = 0x0204
	recBoolErr    = 0x0205
	recFormula    = 0x0006
	recString     = 0x0207
)

var errBIFF = errors.New("damaged workbook")

type record struct {
	typ  int
	data []byte
	next int // offset of the next record
}

// recordAt reads the record at off of stream s.
func recordAt(s []byte, off int) (record, bool) {
	if off < 0 || off+4 > len(s) {
		return record{}, false
	}
	n := le16(s, off+2)
	if off+4+n > len(s) {
		return record{}, false
	}
	return record{typ: le16(s, off), data: s[off+4 : off+4+n], next: off + 4 + n}, true
}

type xlsSheet struct {
	name   string
	offset int
}

type globals struct {
	sst      []string
	formats  map[int]string // custom number formats by index
	xfFormat []int          // number format of each XF
	date1904 bool
	sheets   []xlsSheet
}

func readGlobals(s []byte) (*globals, error) {
	g := &globals{formats: map[int]string{}}
	r, ok := recordAt(s, 0)
	if !ok || r.typ != recBOF || len(r.data) < 4 {
		return nil, errBIFF
	}
	if v := le16(r.data, 0); v != 0x0600 {
		return nil, errors.New("an Excel 95 or older file; save it as XLSX or a newer XLS")
	}
	for off := r.next; ; {
		r, ok := recordAt(s, off)
		if !ok {
			return nil, errBIFF
		}
		off = r.next
		switch r.typ {
		case recEOF:
			return g, nil
		case recBoundSheet:
			if len(r.data) < 8 || r.data[5] != 0 { // a worksheet, not a chart or macro sheet
				continue
			}
			name, _ := shortString(r.data[6:])
			g.sheets = append(g.sheets, xlsSheet{name: name, offset: int(le32(r.data, 0))})
		case recSST:
			segs := [][]byte{r.data}
			for {
				c, ok := recordAt(s, off)
				if !ok || c.typ != recContinue {
					break
				}
				segs = append(segs, c.data)
				off = c.next
			}
			g.sst = readSST(segs)
		case recFormat:
			if len(r.data) >= 2 {
				if f, ok := longString(r.data[2:]); ok {
					g.formats[le16(r.data, 0)] = f
				}
			}
		case recXF:
			if len(r.data) >= 4 {
				g.xfFormat = append(g.xfFormat, le16(r.data, 2))
			}
		case recDateMode:
			g.date1904 = len(r.data) >= 2 && le16(r.data, 0) == 1
		}
	}
}

// shortString reads a ShortXLUnicodeString: a byte count of characters.
func shortString(b []byte) (string, bool) {
	if len(b) < 2 {
		return "", false
	}
	return chars(b[2:], int(b[0]), b[1]&1 != 0)
}

// longString reads an XLUnicodeString: a 16-bit count of characters.
func longString(b []byte) (string, bool) {
	if len(b) < 3 {
		return "", false
	}
	return chars(b[3:], le16(b, 0), b[2]&1 != 0)
}

// chars decodes n characters: UTF-16LE when wide, else one byte each
// (the low byte of UTF-16).
func chars(b []byte, n int, wide bool) (string, bool) {
	if wide {
		if len(b) < 2*n {
			return "", false
		}
		u := make([]uint16, n)
		for i := range u {
			u[i] = uint16(le16(b, 2*i))
		}
		return string(utf16.Decode(u)), true
	}
	if len(b) < n {
		return "", false
	}
	r := make([]rune, n)
	for i := range r {
		r[i] = rune(b[i])
	}
	return string(r), true
}

// segments reads across the SST record and its CONTINUE records. A string
// cut by a record boundary carries on after a new option byte.
type segments struct {
	segs [][]byte
	i    int
	pos  int
	bad  bool
}

func (s *segments) avail() int {
	for s.i < len(s.segs) && s.pos >= len(s.segs[s.i]) {
		s.i++
		s.pos = 0
	}
	if s.i >= len(s.segs) {
		return 0
	}
	return len(s.segs[s.i]) - s.pos
}

func (s *segments) bytes(n int) []byte {
	out := make([]byte, 0, n)
	for n > 0 {
		a := s.avail()
		if a == 0 {
			s.bad = true
			return nil
		}
		k := min(a, n)
		out = append(out, s.segs[s.i][s.pos:s.pos+k]...)
		s.pos += k
		n -= k
	}
	return out
}

func (s *segments) skip(n int) {
	for n > 0 {
		a := s.avail()
		if a == 0 {
			s.bad = true
			return
		}
		k := min(a, n)
		s.pos += k
		n -= k
	}
}

func readSST(segs [][]byte) []string {
	s := &segments{segs: segs}
	head := s.bytes(8)
	if s.bad {
		return nil
	}
	count := int(le32(head, 4))
	out := make([]string, 0, min(count, 1<<20))
	for i := 0; i < count && !s.bad; i++ {
		h := s.bytes(3)
		if s.bad {
			break
		}
		n, opts := le16(h, 0), h[2]
		runs, ext := 0, 0
		if opts&0x08 != 0 {
			runs = le16(s.bytes(2), 0)
		}
		if opts&0x04 != 0 {
			if b := s.bytes(4); !s.bad {
				ext = int(le32(b, 0))
			}
		}
		wide := opts&1 != 0
		u := make([]uint16, 0, n)
		for len(u) < n && !s.bad {
			if s.avail() == 0 {
				s.bad = true
				break
			}
			if s.pos == 0 && len(u) > 0 { // carried on in a CONTINUE: a new option byte
				wide = s.bytes(1)[0]&1 != 0
				continue
			}
			if wide {
				k := min(n-len(u), s.avail()/2)
				if k == 0 {
					s.bad = true
					break
				}
				b := s.bytes(2 * k)
				for j := 0; j < k; j++ {
					u = append(u, uint16(le16(b, 2*j)))
				}
			} else {
				k := min(n-len(u), s.avail())
				for _, c := range s.bytes(k) {
					u = append(u, uint16(c))
				}
			}
		}
		s.skip(4*runs + ext)
		out = append(out, string(utf16.Decode(u)))
	}
	return out
}

// cell is a value of a sheet: a number (with its number format), text, a
// boolean or an error.
type cell struct {
	row, col int
	kind     byte // n number, s string, b boolean, e error
	num      float64
	str      string
	format   int
}

var errorText = map[byte]string{0x00: "#NULL!", 0x07: "#DIV/0!", 0x0F: "#VALUE!", 0x17: "#REF!", 0x1D: "#NAME?", 0x24: "#NUM!", 0x2A: "#N/A"}

// readCells reads the cells of the sheet whose BOF is at off, keeping one
// row and one column past the limits so the cut shows.
func readCells(s []byte, off int, g *globals, lim Limits) ([]cell, error) {
	r, ok := recordAt(s, off)
	if !ok || r.typ != recBOF {
		return nil, errBIFF
	}
	var out []cell
	keep := func(row, col int) bool {
		return row <= lim.Rows && col <= lim.Cols && len(out) < (lim.Rows+1)*(lim.Cols+1)
	}
	format := func(xf int) int {
		if xf >= 0 && xf < len(g.xfFormat) {
			return g.xfFormat[xf]
		}
		return 0
	}
	var pending *cell // a formula whose text result is in the next STRING record
	for off = r.next; ; {
		r, ok := recordAt(s, off)
		if !ok {
			return out, nil // a sheet cut short: what was read
		}
		off = r.next
		d := r.data
		cellAt := func(min int) (row, col int, ok bool) {
			if len(d) < min {
				return 0, 0, false
			}
			return le16(d, 0), le16(d, 2), true
		}
		switch r.typ {
		case recEOF:
			return out, nil
		case recLabelSST:
			if row, col, ok := cellAt(10); ok && keep(row, col) {
				if i := int(le32(d, 6)); i < len(g.sst) {
					out = append(out, cell{row: row, col: col, kind: 's', str: g.sst[i]})
				}
			}
		case recLabel:
			if row, col, ok := cellAt(9); ok && keep(row, col) {
				if t, ok := longString(d[6:]); ok {
					out = append(out, cell{row: row, col: col, kind: 's', str: t})
				}
			}
		case recNumber:
			if row, col, ok := cellAt(14); ok && keep(row, col) {
				out = append(out, cell{row: row, col: col, kind: 'n', num: math.Float64frombits(binary.LittleEndian.Uint64(d[6:])), format: format(le16(d, 4))})
			}
		case recRK:
			if row, col, ok := cellAt(10); ok && keep(row, col) {
				out = append(out, cell{row: row, col: col, kind: 'n', num: rk(le32(d, 6)), format: format(le16(d, 4))})
			}
		case recMulRK:
			if row, first, ok := cellAt(6); ok {
				for i, col := 0, first; 4+6*i+6 <= len(d)-2; i, col = i+1, col+1 {
					if keep(row, col) {
						out = append(out, cell{row: row, col: col, kind: 'n', num: rk(le32(d, 4+6*i+2)), format: format(le16(d, 4+6*i))})
					}
				}
			}
		case recBoolErr:
			if row, col, ok := cellAt(8); ok && keep(row, col) {
				if d[7] == 0 {
					out = append(out, cell{row: row, col: col, kind: 'b', num: float64(d[6])})
				} else {
					out = append(out, cell{row: row, col: col, kind: 'e', str: errorText[d[6]]})
				}
			}
		case recFormula:
			if row, col, ok := cellAt(14); ok && keep(row, col) {
				res := d[6:14]
				c := cell{row: row, col: col, format: format(le16(d, 4))}
				if res[6] == 0xFF && res[7] == 0xFF {
					switch res[0] {
					case 0: // text, in the STRING record that follows
						c.kind = 's'
						out = append(out, c)
						pending = &out[len(out)-1]
						continue
					case 1:
						c.kind, c.num = 'b', float64(res[2])
					case 2:
						c.kind, c.str = 'e', errorText[res[2]]
					default:
						continue // empty
					}
				} else {
					c.kind, c.num = 'n', math.Float64frombits(binary.LittleEndian.Uint64(res))
				}
				out = append(out, c)
			}
		case recString:
			if pending != nil {
				pending.str, _ = longString(d)
			}
		}
		if r.typ != recFormula {
			pending = nil
		}
	}
}

// rk decodes an RK number: a 30-bit integer or the top of a double,
// either divided by 100.
func rk(v uint32) float64 {
	var f float64
	if v&2 != 0 {
		f = float64(int32(v) >> 2)
	} else {
		f = math.Float64frombits(uint64(v&^3) << 32)
	}
	if v&1 != 0 {
		f /= 100
	}
	return f
}

// workbook puts cells into an in-memory workbook with their number
// formats, for excelize to format as in an XLSX file.
func (g *globals) workbook(cells []cell) (*excelize.File, error) {
	f := excelize.NewFile()
	if g.date1904 {
		t := true
		if err := f.SetWorkbookProps(&excelize.WorkbookPropsOptions{Date1904: &t}); err != nil {
			return nil, err
		}
	}
	styles := map[int]int{}
	for _, c := range cells {
		ref, err := excelize.CoordinatesToCellName(c.col+1, c.row+1)
		if err != nil {
			continue
		}
		switch c.kind {
		case 's', 'e':
			err = f.SetCellStr("Sheet1", ref, c.str)
		case 'b':
			err = f.SetCellBool("Sheet1", ref, c.num != 0)
		case 'n':
			if err = f.SetCellFloat("Sheet1", ref, c.num, -1, 64); err == nil && c.format != 0 {
				id, ok := styles[c.format]
				if !ok {
					st := &excelize.Style{NumFmt: c.format}
					if custom, isCustom := g.formats[c.format]; isCustom && c.format >= 50 {
						st = &excelize.Style{CustomNumFmt: &custom}
					}
					if id, err = f.NewStyle(st); err != nil {
						id, err = 0, nil // a format excelize does not take: General
					}
					styles[c.format] = id
				}
				err = f.SetCellStyle("Sheet1", ref, ref, id)
			}
		}
		if err != nil {
			return nil, err
		}
	}
	return f, nil
}
