// Package sheet reads spreadsheets for the app's sheet viewer (decision
// 0037): CSV, XLSX, ODS and XLS (decision 0057), as text cells. Formulas are not evaluated; an XLSX
// cell shows the value the program that saved it computed, formatted as
// there. Large files are cut to a number of rows and columns.
package sheet

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"mime"
	"path"
	"strings"

	"github.com/xuri/excelize/v2"
)

// XLSX is the media type of an Excel workbook.
const XLSX = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// Book is one sheet of a file, and the names of all its sheets.
type Book struct {
	Sheets []string   `json:"sheets"` // one empty name for a CSV file
	Sheet  string     `json:"sheet"`  // the one in Rows
	Rows   [][]string `json:"rows"`
	// Cut: the sheet has more rows or columns than were read.
	Cut bool `json:"cut"`
}

// Limits keep a large sheet readable and the answer small.
type Limits struct {
	Rows, Cols int
}

// DefaultLimits are used for a zero Limits field.
var DefaultLimits = Limits{Rows: 500, Cols: 50}

// ErrNotSheet is returned for a media type this package does not read.
var ErrNotSheet = errors.New("not a spreadsheet this app can show (CSV, XLSX, ODS or XLS)")

// MediaType is the type to read a file as: mediaType, or, for a file stored
// with a generic type (attached before Life knew its extension), the type
// of its extension.
func MediaType(mediaType, filename string) string {
	mt, _, _ := mime.ParseMediaType(mediaType)
	if mt != "" && mt != "application/octet-stream" && mt != "text/plain" && mt != "application/zip" {
		return mediaType
	}
	switch strings.ToLower(path.Ext(filename)) {
	case ".csv":
		return "text/csv"
	case ".xlsx":
		return XLSX
	case ".ods":
		return ODS
	case ".xls":
		return XLS
	}
	return mediaType
}

// Read reads sheet name ("" = the first) of data, a file of mediaType.
func Read(data []byte, mediaType, name string, lim Limits) (*Book, error) {
	if lim.Rows <= 0 {
		lim.Rows = DefaultLimits.Rows
	}
	if lim.Cols <= 0 {
		lim.Cols = DefaultLimits.Cols
	}
	mt, _, _ := mime.ParseMediaType(mediaType)
	switch mt {
	case "text/csv":
		return readCSV(data, lim)
	case XLSX:
		return readXLSX(data, name, lim)
	case ODS:
		return readODS(data, name, lim)
	case XLS:
		return readXLS(data, name, lim)
	}
	return nil, ErrNotSheet
}

func readCSV(data []byte, lim Limits) (*Book, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) // a BOM, as Excel writes
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma = delimiter(data)
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	b := &Book{Sheets: []string{""}, Rows: [][]string{}}
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("CSV: %w", err)
		}
		if len(b.Rows) == lim.Rows {
			b.Cut = true
			break
		}
		b.Rows = append(b.Rows, cut(rec, lim.Cols, &b.Cut))
	}
	return b, nil
}

// delimiter guesses a CSV file's separator from its first line: the most
// frequent of comma, semicolon (spreadsheets in many European locales) and
// tab, outside quotes; comma on a tie.
func delimiter(data []byte) rune {
	counts := map[byte]int{}
	in := false
	for _, c := range data {
		if c == '"' {
			in = !in
		}
		if !in && c == '\n' {
			break
		}
		if !in {
			counts[c]++
		}
	}
	best, n := ',', counts[',']
	for _, c := range []byte{';', '\t'} {
		if counts[c] > n {
			best, n = rune(c), counts[c]
		}
	}
	return best
}

func readXLSX(data []byte, name string, lim Limits) (*Book, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{
		// A small file can unpack to a lot: bound it (a zip bomb).
		UnzipSizeLimit:    256 << 20,
		UnzipXMLSizeLimit: 64 << 20,
	})
	if err != nil {
		return nil, fmt.Errorf("XLSX: %w", err)
	}
	defer f.Close()
	b := &Book{Sheets: f.GetSheetList(), Rows: [][]string{}}
	if len(b.Sheets) == 0 {
		return nil, errors.New("XLSX: no sheets")
	}
	b.Sheet = b.Sheets[0]
	if name != "" {
		found := false
		for _, s := range b.Sheets {
			found = found || s == name
		}
		if !found {
			return nil, fmt.Errorf("XLSX: no sheet %q", name)
		}
		b.Sheet = name
	}
	if err := readRows(f, b.Sheet, b, lim); err != nil {
		return nil, fmt.Errorf("XLSX: %w", err)
	}
	return b, nil
}

// readRows reads sheet of f into b.Rows, each cell formatted by excelize
// as its number format says, cut at the limits.
func readRows(f *excelize.File, sheet string, b *Book, lim Limits) error {
	rows, err := f.Rows(sheet)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if len(b.Rows) == lim.Rows {
			b.Cut = true
			break
		}
		cols, err := rows.Columns()
		if err != nil {
			return err
		}
		b.Rows = append(b.Rows, cut(cols, lim.Cols, &b.Cut))
	}
	return rows.Error()
}

// cut returns at most n cells of row, never nil.
func cut(row []string, n int, was *bool) []string {
	if len(row) > n {
		*was = true
		row = row[:n]
	}
	if row == nil {
		row = []string{}
	}
	return row
}
