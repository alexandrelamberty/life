package mcp

import (
	"fmt"
	"strings"
	"testing"
)

func TestAtxHeading(t *testing.T) {
	tests := []struct {
		line  string
		level int
		title string
		ok    bool
	}{
		{"# Title\n", 1, "Title", true},
		{"### Deep  \n", 3, "Deep", true},
		{"   ## Indented", 2, "Indented", true},
		{"    # Code", 0, "", false},
		{"## Closed ##\n", 2, "Closed", true},
		{"## C# tips", 2, "C# tips", true},
		{"#", 1, "", true},
		{"#Hashtag", 0, "", false},
		{"####### Seven", 0, "", false},
		{"Text # not", 0, "", false},
		{"## Windows\r\n", 2, "Windows", true},
	}
	for _, tt := range tests {
		level, title, ok := atxHeading(tt.line)
		if level != tt.level || title != tt.title || ok != tt.ok {
			t.Errorf("%q: %d %q %v, want %d %q %v", tt.line, level, title, ok, tt.level, tt.title, tt.ok)
		}
	}
}

func TestOutline(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string // level:title@offset+length, space-separated
	}{
		{"no headings", "Just text.\n", ""},
		{"empty", "", ""},
		{"levels", "# A\nx\n## B\nyy\n## C\n# D\nz", "1:A@0+19 2:B@6+8 2:C@14+5 1:D@19+5"},
		{"code is skipped", "# A\n```sh\n# not a heading\n```\n## B\n", "1:A@0+35 2:B@30+5"},
		{"tilde fence", "~~~\n# no\n~~~\n# Yes\n", "1:Yes@13+6"},
		{"characters, not bytes", "# Été\nça\n# Après\n", "1:Été@0+9 1:Après@9+8"},
		{"deeper first", "### C\n# A\n", "3:C@0+6 1:A@6+4"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, h := range outline(tt.body) {
				got = append(got, fmt.Sprintf("%d:%s@%d+%d", h.Level, h.Title, h.Offset, h.Length))
			}
			if s := strings.Join(got, " "); s != tt.want {
				t.Errorf("outline %q, want %q", s, tt.want)
			}
		})
	}
}

func TestFindSection(t *testing.T) {
	hs := outline("# Setup\na\n## Install\nb\n# Use\nc\n## Install\nd\n")
	tests := []struct {
		title  string
		offset int
		err    string
	}{
		{"setup", 0, ""},
		{" USE ", 23, ""},
		{"Install", 0, `2 sections are called "Install", at offsets 10, 31`},
		{"Missing", 0, `no section "Missing"; the sections are "Setup", "Install", "Use", "Install"`},
	}
	for _, tt := range tests {
		h, err := findSection(hs, tt.title)
		if tt.err != "" {
			if err == nil || !strings.Contains(err.Error(), tt.err) {
				t.Errorf("%q: err %v, want %q", tt.title, err, tt.err)
			}
			continue
		}
		if err != nil || h.Offset != tt.offset {
			t.Errorf("%q: %+v %v", tt.title, h, err)
		}
	}
	if _, err := findSection(outline("text"), "x"); err == nil || !strings.Contains(err.Error(), "no headings") {
		t.Errorf("no headings: %v", err)
	}
}

func TestWindow(t *testing.T) {
	body := "line one\nline two\nline three\n" // 9 + 9 + 11 = 29 characters
	tests := []struct {
		name              string
		body              string
		offset, stop, max int
		text              string
		truncated         bool
		next              int
		err               string
	}{
		{"all of it", body, 0, 29, 100, body, false, 0, ""},
		{"exactly", body, 0, 29, 29, body, false, 0, ""},
		{"cut after a line", body, 0, 29, 20, "line one\nline two\n", true, 18, ""},
		{"from an offset", body, 9, 29, 12, "line two\n", true, 18, ""},
		{"stop at a section end", body, 0, 18, 100, "line one\nline two\n", false, 0, ""},
		{"one long line is cut", "abcdefghij", 0, 10, 4, "abcd", true, 4, ""},
		{"characters, not bytes", "éééé\nàà\n", 0, 8, 6, "éééé\n", true, 5, ""},
		{"at the end", body, 29, 29, 10, "", false, 0, ""},
		{"past the end", body, 30, 29, 10, "", false, 0, "30: the body has 29 characters"},
		{"negative", body, -1, 29, 10, "", false, 0, "the body has 29 characters"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := window(tt.body, tt.offset, tt.stop, tt.max)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("err %v, want %q", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.Text != tt.text || p.Truncated != tt.truncated || p.Next != tt.next || p.Offset != tt.offset {
				t.Errorf("%+v, want %q truncated %v next %d", p, tt.text, tt.truncated, tt.next)
			}
		})
	}
}
