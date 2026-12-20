package render

import (
	"strings"
	"testing"
)

func TestRemoveAttachmentRefs(t *testing.T) {
	const id, other = "01ARZ3NDEKTSV4RRFFQ69G5FAV", "01ARZ3NDEKTSV4RRFFQ69G5FAW"
	const img, link, pdf = "![a](attachment:ID)", "[the zip](attachment:ID)", "{{< pdf ID >}}"
	tests := []struct{ name, src, want string }{
		{"only text", img, ""},
		{"at the end", "text\n\n" + img, "text"},
		{"at the end, line end kept", "text\n\n" + pdf + "\n", "text\n"},
		{"at the start", pdf + "\n\ntext\n", "text\n"},
		{"between blank lines", "a\n\n" + img + "\n\nb\n", "a\n\nb\n"},
		{"lines of one paragraph", "a\n" + img + "\nb\n", "a\nb\n"},
		{"shortcode between paragraphs", "a\n" + pdf + "\nb\n", "a\n\nb\n"},
		{"shortcode with arguments", "a\n\n{{< video attachment:ID start=1:30 >}}\n\nb", "a\n\nb"},
		{"link alone", "a\n\n" + link + "\n\nb", "a\n\nb"},
		{"link in a sentence leaves its text", "see " + link + " first", "see the zip first"},
		{"image in a sentence", "see " + img + " here", "see here"},
		{"image ends a sentence", "see " + img + "\nb", "see\nb"},
		{"escaped brackets, title", `x ![a \[2\]](attachment:ID "T") y`, "x y"},
		{"list item", "- a\n- " + link + "\n- b\n", "- a\n- b\n"},
		{"list item with children", "- " + link + "\n  - b\n", "- the zip\n  - b\n"},
		{"in a quote", "> a\n> " + img + "\n> b\n", "> a\n> b\n"},
		{"every one", img + "\n\na " + img + " b\n\n" + pdf, "a b"},
		{"image inside a link to it", "a\n\n[" + img + "](attachment:ID)\n\nb", "a\n\nb"},
		{"other attachments stay", "![b](attachment:OTHER)\n\n" + img, "![b](attachment:OTHER)"},
		{"argument of another shortcode", "{{< video OTHER poster=ID >}}", "{{< video OTHER poster=ID >}}"},
		{"code span", "`" + img + "` x", "`" + img + "` x"},
		{"fence, then one that counts", "```\n" + pdf + "\n```\n\n" + pdf + "\n", "```\n" + pdf + "\n```\n"},
		{"CRLF", "a\r\n\r\n" + img + "\r\n\r\nb\r\n", "a\r\n\r\nb\r\n"},
		{"indented code after it", img + "\n\n    code\n", "    code\n"},
		{"none", "plain ID", "plain ID"},
	}
	r := New()
	fill := strings.NewReplacer("ID", id, "OTHER", other)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, want := r.RemoveAttachmentRefs(fill.Replace(tt.src), id), fill.Replace(tt.want); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestHeadingOffsets(t *testing.T) {
	src := "intro\n\n# One\n\n```\n# not one\n```\n\n> ## Two\n\nThree\n=====\n\n## Two\n"
	got := New().HeadingOffsets(src)
	want := map[string]string{"h-one": "# One", "h-two": "> ## Two", "h-three": "Three", "h-two-1": "## Two\n"}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for id, line := range want {
		if off, ok := got[id]; !ok || !strings.HasPrefix(src[off:], line) {
			t.Errorf("%s at %d: want %q", id, off, line)
		}
	}
}
