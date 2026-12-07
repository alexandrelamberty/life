package sheet

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestCSV(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
		lim  Limits
		rows [][]string
		cut  bool
	}{
		{"comma", "a,b\n1,2\n", Limits{}, [][]string{{"a", "b"}, {"1", "2"}}, false},
		{"semicolon", "a;b\n1,5;2\n", Limits{}, [][]string{{"a", "b"}, {"1,5", "2"}}, false},
		{"tab", "a\tb\n1\t2\n", Limits{}, [][]string{{"a", "b"}, {"1", "2"}}, false},
		{"quoted separator does not count", "\"x;y;z\",b\n1,2\n", Limits{}, [][]string{{"x;y;z", "b"}, {"1", "2"}}, false},
		{"BOM", "\xef\xbb\xbfa,b\n", Limits{}, [][]string{{"a", "b"}}, false},
		{"ragged rows", "a,b,c\n1\n", Limits{}, [][]string{{"a", "b", "c"}, {"1"}}, false},
		{"lazy quotes", "a \"b\" c,d\n", Limits{}, [][]string{{`a "b" c`, "d"}}, false},
		{"rows cut", "1\n2\n3\n", Limits{Rows: 2}, [][]string{{"1"}, {"2"}}, true},
		{"columns cut", "1,2,3\n", Limits{Cols: 2}, [][]string{{"1", "2"}}, true},
		{"exactly the limit", "1\n2\n", Limits{Rows: 2}, [][]string{{"1"}, {"2"}}, false},
		{"empty", "", Limits{}, [][]string{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := Read([]byte(tc.data), "text/csv; charset=utf-8", "", tc.lim)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(b.Rows, tc.rows) || b.Cut != tc.cut || !reflect.DeepEqual(b.Sheets, []string{""}) {
				t.Fatalf("got %q cut=%v sheets=%q, want %q cut=%v", b.Rows, b.Cut, b.Sheets, tc.rows, tc.cut)
			}
		})
	}
}

func workbook(t *testing.T) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	f.SetSheetName("Sheet1", "Budget")
	f.SetCellValue("Budget", "A1", "Item")
	f.SetCellValue("Budget", "B1", "Cost")
	f.SetCellValue("Budget", "A2", "Rent")
	f.SetCellValue("Budget", "B2", 900)
	f.SetCellValue("Budget", "A3", "Food")
	f.SetCellFormula("Budget", "B3", "B2/3")
	f.SetCellValue("Budget", "B3", 300) // the cached value a program would have saved
	f.NewSheet("Notes")
	f.SetCellValue("Notes", "C2", "far")
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestXLSX(t *testing.T) {
	data := workbook(t)
	b, err := Read(data, XLSX, "", Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(b.Sheets, []string{"Budget", "Notes"}) || b.Sheet != "Budget" || b.Cut {
		t.Fatalf("book %+v", b)
	}
	if want := [][]string{{"Item", "Cost"}, {"Rent", "900"}, {"Food", "300"}}; !reflect.DeepEqual(b.Rows, want) {
		t.Fatalf("rows %q, want %q", b.Rows, want)
	}

	b, err = Read(data, XLSX, "Notes", Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{}, {"", "", "far"}}; b.Sheet != "Notes" || !reflect.DeepEqual(b.Rows, want) {
		t.Fatalf("Notes: %q %q, want %q", b.Sheet, b.Rows, want)
	}

	b, err = Read(data, XLSX, "", Limits{Rows: 2, Cols: 1})
	if err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"Item"}, {"Rent"}}; !reflect.DeepEqual(b.Rows, want) || !b.Cut {
		t.Fatalf("limited: %q cut=%v", b.Rows, b.Cut)
	}

	if _, err := Read(data, XLSX, "Nope", Limits{}); err == nil {
		t.Fatal("unknown sheet read")
	}
	if _, err := Read([]byte("not a zip"), XLSX, "", Limits{}); err == nil {
		t.Fatal("garbage read")
	}
}

func TestNotSheet(t *testing.T) {
	if _, err := Read([]byte("x"), "application/vnd.oasis.opendocument.spreadsheet", "", Limits{}); !errors.Is(err, ErrNotSheet) {
		t.Fatalf("err %v", err)
	}
}
