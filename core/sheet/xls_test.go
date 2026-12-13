package sheet

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// testdata/*.xls come from github.com/extrame/xls (Apache-2.0) with the
// .xlsx the same sheets were saved as: an XLS reads as its XLSX twin.
func TestXLSMatchesXLSX(t *testing.T) {
	for _, name := range []string{"float", "negatives", "times"} {
		t.Run(name, func(t *testing.T) {
			x, err := os.ReadFile(filepath.Join("testdata", name+".xls"))
			if err != nil {
				t.Fatal(err)
			}
			y, err := os.ReadFile(filepath.Join("testdata", name+".xlsx"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := Read(x, XLS, "", Limits{})
			if err != nil {
				t.Fatal(err)
			}
			want, err := Read(y, XLSX, "", Limits{})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Sheets, want.Sheets) || len(got.Rows) == 0 {
				t.Fatalf("sheets %q, want %q (%d rows)", got.Sheets, want.Sheets, len(got.Rows))
			}
			if name == "times" {
				// The two files differ in A1's format: the XLS has H:"12";@ (the
				// hour and a literal 12), the XLSX was saved with HH:MM:SS.
				want.Rows[0][0] = "8:12"
			}
			if !reflect.DeepEqual(got.Rows, want.Rows) {
				t.Errorf("rows\n got %q\nwant %q", got.Rows, want.Rows)
			}
		})
	}
}

func TestXLSErrors(t *testing.T) {
	x, _ := os.ReadFile(filepath.Join("testdata", "float.xls"))
	cases := []struct {
		name, sheet string
		data        []byte
		want        string
	}{
		{"unknown sheet", "Nope", x, `no sheet "Nope"`},
		{"not an XLS", "", []byte("not a workbook at all, just text"), "XLS:"},
		{"cut short", "", x[:len(x)/2], "XLS:"},
		{"too large", "", make([]byte, maxXLS+1), "larger than"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Read(c.data, XLS, c.sheet, Limits{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err %v, want %q", err, c.want)
			}
		})
	}
}

// Damaged files must not crash the app: every truncation and a run of
// corrupted bytes either reads or returns an error.
func TestXLSDamaged(t *testing.T) {
	x, _ := os.ReadFile(filepath.Join("testdata", "negatives.xls"))
	for n := 0; n < len(x); n += 509 {
		Read(x[:n], XLS, "", Limits{})
	}
	for off := 512; off < len(x); off += 997 {
		bad := append([]byte(nil), x...)
		for i := off; i < off+64 && i < len(bad); i++ {
			bad[i] ^= 0xa5
		}
		Read(bad, XLS, "", Limits{})
	}
}

func TestMediaType(t *testing.T) {
	for _, c := range []struct{ mt, name, want string }{
		{"application/octet-stream", "Old.XLS", XLS},
		{"", "a.ods", ODS},
		{"text/plain; charset=utf-8", "list.csv", "text/csv"},
		{"application/zip", "b.xlsx", XLSX},
		{XLS, "renamed.bin", XLS}, // a known type stays
		{"application/octet-stream", "x.doc", "application/octet-stream"},
	} {
		if got := MediaType(c.mt, c.name); got != c.want {
			t.Errorf("MediaType(%q, %q) = %q, want %q", c.mt, c.name, got, c.want)
		}
	}
}
