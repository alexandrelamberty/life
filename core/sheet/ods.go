package sheet

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ODS is the media type of an OpenDocument spreadsheet (LibreOffice Calc).
const ODS = "application/vnd.oasis.opendocument.spreadsheet"

// OpenDocument namespaces.
const (
	nsTable  = "urn:oasis:names:tc:opendocument:xmlns:table:1.0"
	nsText   = "urn:oasis:names:tc:opendocument:xmlns:text:1.0"
	nsOffice = "urn:oasis:names:tc:opendocument:xmlns:office:1.0"
)

// maxXML bounds what is read of an unpacked XML part: a small file can
// unpack to a lot (a zip bomb).
const maxXML = 64 << 20

// ZipPart reads one part of a zip package (an OpenDocument or Office Open
// XML file), at most max bytes unpacked.
func ZipPart(data []byte, name string, max int64) ([]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	for _, f := range z.File {
		if f.Name != name {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		b, err := io.ReadAll(io.LimitReader(r, max+1))
		if err != nil {
			return nil, err
		}
		if int64(len(b)) > max {
			return nil, fmt.Errorf("%s is larger than %d MB unpacked", name, max>>20)
		}
		return b, nil
	}
	return nil, fmt.Errorf("no %s in the file", name)
}

// readODS reads sheet name ("" = the first) of an ODS file: the text each
// cell shows (formulas as last computed), trailing empty rows and cells
// left out. Repeated rows and cells (table:number-*-repeated, which
// LibreOffice writes for runs of empty ones up to the sheet's end) are
// expanded only up to the limits.
func readODS(data []byte, name string, lim Limits) (*Book, error) {
	content, err := ZipPart(data, "content.xml", maxXML)
	if err != nil {
		return nil, fmt.Errorf("ODS: %w", err)
	}
	b := &Book{Sheets: []string{}, Rows: [][]string{}}
	d := xml.NewDecoder(bytes.NewReader(content))
	reading := false // inside the sheet being read
	done := false    // that sheet was read
	var row []string
	pendingRows := 0  // empty rows not written yet: written before a row with text
	pendingCells := 0 // likewise, empty cells in the row
	rowRepeat := 1
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("ODS: %w", err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			if ee, ok := tok.(xml.EndElement); ok && reading {
				switch {
				case ee.Name.Space == nsTable && ee.Name.Local == "table":
					reading, done = false, true
				case ee.Name.Space == nsTable && ee.Name.Local == "table-row":
					if len(row) == 0 {
						pendingRows += rowRepeat
						continue
					}
					for i := 0; i < pendingRows+rowRepeat; i++ {
						if len(b.Rows) == lim.Rows {
							b.Cut = true
							break
						}
						if i < pendingRows {
							b.Rows = append(b.Rows, []string{})
						} else {
							b.Rows = append(b.Rows, cut(append([]string(nil), row...), lim.Cols, &b.Cut))
						}
					}
					pendingRows = 0
				}
			}
			continue
		}
		switch {
		case se.Name.Space == nsTable && se.Name.Local == "table":
			n := attr(se, nsTable, "name")
			b.Sheets = append(b.Sheets, n)
			if done || (name != "" && n != name) || (name == "" && len(b.Sheets) > 1) {
				if err := d.Skip(); err != nil {
					return nil, fmt.Errorf("ODS: %w", err)
				}
				continue
			}
			b.Sheet = n
			reading = true
		case !reading:
		case se.Name.Space == nsTable && se.Name.Local == "table-row":
			row, pendingCells = nil, 0
			rowRepeat = repeat(se, "number-rows-repeated", lim.Rows+1)
		case se.Name.Space == nsTable && (se.Name.Local == "table-cell" || se.Name.Local == "covered-table-cell"):
			n := repeat(se, "number-columns-repeated", lim.Cols+1)
			text, err := cellText(d)
			if err != nil {
				return nil, fmt.Errorf("ODS: %w", err)
			}
			if text == "" {
				pendingCells += n
				continue
			}
			for i := 0; i < pendingCells && len(row) <= lim.Cols; i++ {
				row = append(row, "")
			}
			pendingCells = 0
			for i := 0; i < n && len(row) <= lim.Cols; i++ {
				row = append(row, text)
			}
		}
	}
	if len(b.Sheets) == 0 {
		return nil, errors.New("ODS: no sheets")
	}
	if !done && !reading {
		return nil, fmt.Errorf("ODS: no sheet %q", name)
	}
	return b, nil
}

// repeat is a table:number-*-repeated attribute, 1 when absent, at most max.
func repeat(se xml.StartElement, local string, max int) int {
	n, err := strconv.Atoi(attr(se, nsTable, local))
	if err != nil || n < 1 {
		return 1
	}
	return min(n, max)
}

func attr(se xml.StartElement, space, local string) string {
	for _, a := range se.Attr {
		if a.Name.Space == space && a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// cellText reads a cell's paragraphs, after its start tag, to its end:
// paragraphs joined by newlines, text:s as spaces, text:tab as a tab,
// text:line-break as a newline; annotations (comments) left out.
func cellText(d *xml.Decoder) (string, error) {
	var b strings.Builder
	paras, inP := 0, 0
	for depth := 1; depth > 0; {
		tok, err := d.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch {
			case t.Name.Space == nsOffice && t.Name.Local == "annotation":
				if err := d.Skip(); err != nil {
					return "", err
				}
				depth--
			case t.Name.Space == nsText && t.Name.Local == "p":
				if paras > 0 {
					b.WriteByte('\n')
				}
				paras++
				inP++
			case t.Name.Space == nsText && t.Name.Local == "s":
				n, err := strconv.Atoi(attr(t, nsText, "c"))
				if err != nil || n < 1 {
					n = 1
				}
				b.WriteString(strings.Repeat(" ", min(n, 1000)))
			case t.Name.Space == nsText && t.Name.Local == "tab":
				b.WriteByte('\t')
			case t.Name.Space == nsText && t.Name.Local == "line-break":
				b.WriteByte('\n')
			}
		case xml.EndElement:
			depth--
			if t.Name.Space == nsText && t.Name.Local == "p" {
				inP--
			}
		case xml.CharData:
			if inP > 0 {
				b.Write(t)
			}
		}
	}
	return b.String(), nil
}
