package merge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func lines(s ...string) string { return strings.Join(s, "\n") }

func TestText(t *testing.T) {
	base := lines("# Title", "", "one", "two", "three", "four", "five")
	cases := []struct {
		name                string
		base, local, remote string
		want                string
		ok                  bool
	}{
		{"nothing changed", base, base, base, base, true},
		{"local only", base, lines("# Title", "", "ONE", "two", "three", "four", "five"), base,
			lines("# Title", "", "ONE", "two", "three", "four", "five"), true},
		{"remote only", base, base, lines("# Title", "", "one", "two", "three", "four", "FIVE"),
			lines("# Title", "", "one", "two", "three", "four", "FIVE"), true},
		{"same change both sides", base, lines("# T2", "", "one", "two", "three", "four", "five"),
			lines("# T2", "", "one", "two", "three", "four", "five"), lines("# T2", "", "one", "two", "three", "four", "five"), true},
		{"separate regions", base,
			lines("# Title", "", "ONE", "two", "three", "four", "five"),
			lines("# Title", "", "one", "two", "three", "four", "FIVE"),
			lines("# Title", "", "ONE", "two", "three", "four", "FIVE"), true},
		{"insertions in separate places", base,
			lines("# Title", "", "zero", "one", "two", "three", "four", "five"),
			lines("# Title", "", "one", "two", "three", "four", "five", "six"),
			lines("# Title", "", "zero", "one", "two", "three", "four", "five", "six"), true},
		{"delete and edit elsewhere", base,
			lines("# Title", "", "two", "three", "four", "five"),
			lines("# Title", "", "one", "two", "three", "FOUR", "five"),
			lines("# Title", "", "two", "three", "FOUR", "five"), true},
		{"same line changed differently", base,
			lines("# Title", "", "one", "TWO", "three", "four", "five"),
			lines("# Title", "", "one", "Two", "three", "four", "five"), "", false},
		{"adjacent lines count as overlapping", base,
			lines("# Title", "", "one", "TWO", "three", "four", "five"),
			lines("# Title", "", "one", "two", "THREE", "four", "five"), "", false},
		{"different insertions at the same place", base,
			lines("# Title", "", "one", "a", "two", "three", "four", "five"),
			lines("# Title", "", "one", "b", "two", "three", "four", "five"), "", false},
		{"same insertion at the same place", base,
			lines("# Title", "", "one", "a", "two", "three", "four", "five"),
			lines("# Title", "", "one", "a", "two", "three", "four", "five"),
			lines("# Title", "", "one", "a", "two", "three", "four", "five"), true},
		{"delete versus edit of a line", base,
			lines("# Title", "", "one", "three", "four", "five"),
			lines("# Title", "", "one", "TWO", "three", "four", "five"), "", false},
		{"both delete the same line", base,
			lines("# Title", "", "one", "three", "four", "five"),
			lines("# Title", "", "one", "three", "four", "five"),
			lines("# Title", "", "one", "three", "four", "five"), true},
		{"empty base, different text", "", "a", "b", "", false},
		{"empty base, one side", "", "a", "", "a", true},
		{"both emptied", "x", "", "", "", true},
		{"local emptied, remote unchanged", "x\ny", "", "x\ny", "", true},
		{"trailing blank line kept", "a\nb", "a\nb\n", "A\nb", "A\nb\n", true},
	}
	for _, c := range cases {
		got, ok := Text(c.base, c.local, c.remote)
		if ok != c.ok || got != c.want {
			t.Errorf("%s: got %q, %v; want %q, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

// Fixtures in testdata/diff3/<case>/: base.md, local.md, remote.md and
// either want.md or a file named conflict.
func TestTextFixtures(t *testing.T) {
	dirs, err := filepath.Glob("testdata/diff3/*")
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	read := func(dir, name string) (string, bool) {
		b, err := os.ReadFile(filepath.Join(dir, name))
		return strings.TrimSuffix(string(b), "\n"), err == nil
	}
	for _, dir := range dirs {
		base, _ := read(dir, "base.md")
		local, _ := read(dir, "local.md")
		remote, _ := read(dir, "remote.md")
		got, ok := Text(base, local, remote)
		if want, has := read(dir, "want.md"); has {
			if !ok || got != want {
				t.Errorf("%s: got %v\n%s\nwant\n%s", dir, ok, got, want)
			}
		} else if _, conflict := read(dir, "conflict"); !conflict || ok {
			t.Errorf("%s: ok=%v; want a conflict (and a conflict file)", dir, ok)
		}
	}
}

func FuzzText(f *testing.F) {
	f.Add("a\nb\nc", "a\nB\nc", "a\nb\nC")
	f.Add("", "x", "y")
	f.Add("a\nb", "b", "a")
	f.Fuzz(func(t *testing.T, base, local, remote string) {
		if len(base)+len(local)+len(remote) > 2000 {
			return
		}
		got, ok := Text(base, local, remote)
		// Deterministic.
		if got2, ok2 := Text(base, local, remote); got2 != got || ok2 != ok {
			t.Fatal("not deterministic")
		}
		// Symmetric when it merges.
		got3, ok3 := Text(base, remote, local)
		if ok3 != ok || (ok && got3 != got) {
			t.Fatalf("not symmetric: %q %v / %q %v", got, ok, got3, ok3)
		}
		// One-sided changes always merge to that side.
		if r, ok := Text(base, local, base); !ok || r != local {
			t.Fatalf("merge(b, l, b) = %q, %v", r, ok)
		}
		if r, ok := Text(base, base, remote); !ok || r != remote {
			t.Fatalf("merge(b, b, r) = %q, %v", r, ok)
		}
		if r, ok := Text(base, local, local); !ok || r != local {
			t.Fatalf("merge(b, x, x) = %q, %v", r, ok)
		}
		// Merging the result again with either side changes nothing more.
		if ok {
			if r, ok := Text(local, got, got); !ok || r != got {
				t.Fatal("idempotence")
			}
		}
	})
}
