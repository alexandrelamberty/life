package sheet

import (
	"archive/zip"
	"bytes"
	"reflect"
	"strings"
	"testing"
)

// zipOf packs parts into a zip file, as OpenDocument and Office files are.
func zipOf(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range parts {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// ods is an ODS file whose spreadsheet body is tables.
func ods(t *testing.T, tables string) []byte {
	return zipOf(t, map[string]string{
		"mimetype": ODS,
		"content.xml": `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
  xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0"
  xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
  xmlns:dc="http://purl.org/dc/elements/1.1/">
 <office:body>
  <office:spreadsheet>
` + tables + `
  </office:spreadsheet>
 </office:body>
</office:document-content>`,
	})
}

const budget = `<table:table table:name="Budget 2026">
 <table:table-column table:number-columns-repeated="3"/>
 <table:table-row>
  <table:table-cell office:value-type="string"><text:p>Item</text:p></table:table-cell>
  <table:table-cell office:value-type="string"><text:p>Cost</text:p></table:table-cell>
 </table:table-row>
 <table:table-row>
  <table:table-cell office:value-type="string"><text:p>Rent</text:p></table:table-cell>
  <table:table-cell table:formula="of:=[.C2]*2" office:value-type="float" office:value="1200"><text:p>1 200,00 €</text:p></table:table-cell>
 </table:table-row>
 <table:table-row table:number-rows-repeated="2">
  <table:table-cell table:number-columns-repeated="1024"/>
 </table:table-row>
 <table:table-row>
  <table:table-cell table:number-columns-repeated="2"/>
  <table:table-cell office:value-type="string">
   <text:p>Two<text:s text:c="3"/>spaces</text:p>
   <text:p>second<text:tab/>line<text:line-break/>third</text:p>
   <office:annotation><dc:creator>Ada</dc:creator><text:p>a comment</text:p></office:annotation>
  </table:table-cell>
 </table:table-row>
 <table:table-row table:number-rows-repeated="1048570">
  <table:table-cell table:number-columns-repeated="1024"/>
 </table:table-row>
</table:table>
<table:table table:name="Notes">
 <table:table-row><table:table-cell><text:p>Hello <text:span>world</text:span></text:p></table:table-cell></table:table-row>
</table:table>`

func TestODS(t *testing.T) {
	data := ods(t, budget)
	cases := []struct {
		name  string
		sheet string
		lim   Limits
		want  [][]string
		cut   bool
	}{
		{"first sheet: empty runs trimmed, repeats expanded", "", Limits{}, [][]string{
			{"Item", "Cost"},
			{"Rent", "1 200,00 €"},
			{},
			{},
			{"", "", "Two   spaces\nsecond\tline\nthird"},
		}, false},
		{"by name", "Notes", Limits{}, [][]string{{"Hello world"}}, false},
		{"rows cut", "", Limits{Rows: 2, Cols: 50}, [][]string{{"Item", "Cost"}, {"Rent", "1 200,00 €"}}, true},
		{"columns cut", "", Limits{Rows: 500, Cols: 1}, [][]string{{"Item"}, {"Rent"}, {}, {}, {""}}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b, err := Read(data, ODS, c.sheet, c.lim)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(b.Sheets, []string{"Budget 2026", "Notes"}) {
				t.Errorf("sheets %q", b.Sheets)
			}
			want := c.sheet
			if want == "" {
				want = "Budget 2026"
			}
			if b.Sheet != want || b.Cut != c.cut || !reflect.DeepEqual(b.Rows, c.want) {
				t.Errorf("sheet %q cut %v rows\n%q\nwant %q cut %v\n%q", b.Sheet, b.Cut, b.Rows, want, c.cut, c.want)
			}
		})
	}
}

func TestODSErrors(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"unknown sheet", ods(t, budget), `no sheet "Nope"`},
		{"no sheets", ods(t, ""), "no sheets"},
		{"not a zip", []byte("PK nope"), "ODS:"},
		{"no content", zipOf(t, map[string]string{"mimetype": ODS}), "no content.xml"},
		{"broken XML", zipOf(t, map[string]string{"content.xml": "<a><b></a>"}), "ODS:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sheet := ""
			if c.name == "unknown sheet" {
				sheet = "Nope"
			}
			_, err := Read(c.data, ODS, sheet, Limits{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err %v, want %q", err, c.want)
			}
		})
	}
}

// A content.xml larger than the bound is refused, not read into memory.
func TestZipPartBound(t *testing.T) {
	data := zipOf(t, map[string]string{"content.xml": strings.Repeat("a", 2000)})
	if _, err := ZipPart(data, "content.xml", 1000); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("err %v", err)
	}
	if b, err := ZipPart(data, "content.xml", 2000); err != nil || len(b) != 2000 {
		t.Errorf("%d bytes, %v", len(b), err)
	}
}
