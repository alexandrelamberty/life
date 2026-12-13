package render

import (
	"reflect"
	"strings"
	"testing"
)

const (
	song  = "01ARZ3NDEKTSV4RRFFQ69G5FA1"
	clip  = "01ARZ3NDEKTSV4RRFFQ69G5FA2"
	doc   = "01ARZ3NDEKTSV4RRFFQ69G5FA3"
	table = "01ARZ3NDEKTSV4RRFFQ69G5FA4"
	notes = "01ARZ3NDEKTSV4RRFFQ69G5FA5"
	photo = "01ARZ3NDEKTSV4RRFFQ69G5FA6"
	blob  = "01ARZ3NDEKTSV4RRFFQ69G5FA7"
	evil  = "01ARZ3NDEKTSV4RRFFQ69G5FA8"
	gone  = "01ARZ3NDEKTSV4RRFFQ69G5FA9"
	part  = "01ARZ3NDEKTSV4RRFFQ69G5FAA"
	old   = "01ARZ3NDEKTSV4RRFFQ69G5FAB"
)

func info(id string) (AttachmentMeta, bool) {
	m, ok := map[string]AttachmentMeta{
		song:  {"song.mp3", "audio/mpeg", 4_200_000},
		clip:  {"clip.webm", "video/webm", 9_000_000},
		doc:   {"paper.pdf", "application/pdf", 300_000},
		table: {"budget.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", 20_000},
		notes: {"notes.txt", "text/plain; charset=utf-8", 1_000},
		photo: {"photo.png", "image/png", 50_000},
		blob:  {"archive.zip", "application/zip", 123_456},
		evil:  {`<img src=x onerror=alert(1)>.mp3`, "audio/mpeg", 1},
		part:  {"bracket.stl", "model/stl", 200_000},
		old:   {"gear.STL", "application/octet-stream", 32_000},
	}[id]
	return m, ok
}

func TestEmbed(t *testing.T) {
	r := New()
	opts := Options{AttachmentInfo: info}
	for _, tc := range []struct {
		name    string
		src     string
		want    []string
		notWant []string
	}{
		{
			name: "attachment picks the viewer from the type",
			src:  "{{< attachment " + song + " >}}",
			want: []string{`<div class="life-embed" data-kind="audio" data-id="` + song + `" data-mime="audio/mpeg" data-size="4200000">` +
				`<a href="/attachment/` + song + `" class="life-file" data-mime="audio/mpeg" data-size="4200000">song.mp3</a></div>`},
		},
		{name: "video", src: "{{< attachment " + clip + " >}}", want: []string{`data-kind="video"`, `data-mime="video/webm"`}},
		{name: "pdf", src: "{{< attachment " + doc + " >}}", want: []string{`data-kind="pdf"`}},
		{name: "spreadsheet", src: "{{< attachment " + table + " >}}", want: []string{`data-kind="sheet"`}},
		{name: "text, parameters dropped from the type", src: "{{< attachment " + notes + " >}}", want: []string{`data-kind="text"`, `data-mime="text/plain"`}},
		{name: "image", src: "{{< attachment " + photo + " >}}", want: []string{`data-kind="image"`}},
		{name: "other files are a link", src: "{{< attachment " + blob + " >}}", want: []string{`data-kind="file"`, `>archive.zip</a>`}},
		{name: "3D model", src: "{{< attachment " + part + " >}}", want: []string{`data-kind="model"`, `data-mime="model/stl"`}},
		{name: "an STL stored with a generic type", src: "{{< attachment " + old + " >}}", want: []string{`data-kind="model"`, `>gear.STL</a>`}},
		{name: "stl is another name for model", src: "{{< stl " + part + " view=top >}}", want: []string{`data-kind="model"`, `data-args="view=top"`}},
		{name: "a named viewer wins over the type", src: "{{< text " + table + " >}}", want: []string{`data-kind="text"`}},
		{name: "attachment: prefix", src: "{{< audio attachment:" + song + " >}}", want: []string{`data-id="` + song + `"`}},
		{
			name: "arguments, quoted and bare",
			src:  `{{< sheet ` + table + ` sheet="Budget \"26\"" rows=200 header >}}`,
			want: []string{`data-args="header=&amp;rows=200&amp;sheet=Budget+%2226%22"`},
		},
		{name: "no spaces inside the brackets", src: "{{<audio " + song + ">}}", want: []string{`data-kind="audio"`}},
		{name: "indented up to three spaces", src: "   {{< audio " + song + " >}}", want: []string{`data-kind="audio"`}},
		{name: "in a list item", src: "- {{< audio " + song + " >}}", want: []string{"<li>", `data-kind="audio"`}},
		{
			name: "interrupts a paragraph",
			src:  "Listen:\n{{< audio " + song + " >}}\nthen read.",
			want: []string{"<p>Listen:</p>", `data-kind="audio"`, "<p>then read.</p>"},
		},
		{name: "unknown shortcode", src: "{{< hologram " + song + " >}}", want: []string{`<p class="life-embed-error">Unknown shortcode “hologram”</p>`}, notWant: []string{"life-embed\""}},
		{name: "no attachment", src: "{{< audio >}}", want: []string{"names no attachment"}},
		{name: "not an ID", src: "{{< audio notanid >}}", want: []string{"names no attachment"}},
		{name: "missing attachment", src: "{{< audio " + gone + " >}}", want: []string{"Missing attachment " + gone}, notWant: []string{"data-kind"}},
		{name: "unclosed quote stays text", src: `{{< audio ` + song + ` title="x >}}`, want: []string{"<p>{{&lt; audio"}, notWant: []string{"data-kind"}},
		{name: "inline stays text", src: "see {{< audio " + song + " >}} here", want: []string{"<p>see {{&lt; audio"}, notWant: []string{"data-kind"}},
		{name: "in code stays text", src: "```\n{{< audio " + song + " >}}\n```", want: []string{"<code>{{&lt; audio"}, notWant: []string{"data-kind"}},
		{name: "four spaces is code", src: "    {{< audio " + song + " >}}", want: []string{"<pre><code>{{&lt; audio"}, notWant: []string{"data-kind"}},
		// Sanitising: names and arguments are escaped; a hand-written placeholder gets nothing more.
		{name: "file name escaped", src: "{{< attachment " + evil + " >}}", want: []string{`&lt;img src=x onerror=alert(1)&gt;.mp3</a>`}, notWant: []string{"<img"}},
		{name: "argument escaped", src: `{{< audio ` + song + ` x="<script>alert(1)</script>" >}}`, notWant: []string{"<script", "alert(1)<"}},
		{name: "odd key is a flag", src: `{{< audio ` + song + ` on"click"=x >}}`, notWant: []string{" onclick="}},
		{
			name:    "hand-written placeholder with bad attributes",
			src:     `<div class="life-embed" data-kind="pdf" data-id="x" data-args="<b>" onclick="alert(1)"></div>`,
			want:    []string{`<div class="life-embed" data-kind="pdf">`},
			notWant: []string{"data-id", "data-args", "onclick"},
		},
		{name: "data attributes only on div", src: `<span data-kind="pdf">x</span>`, notWant: []string{"data-kind"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := r.HTML(tc.src, opts)
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Errorf("missing %q in\n%s", w, got)
				}
			}
			for _, nw := range tc.notWant {
				if strings.Contains(got, nw) {
					t.Errorf("unexpected %q in\n%s", nw, got)
				}
			}
		})
	}
}

func TestEmbedWithoutInfoIsMissing(t *testing.T) {
	got, err := New().HTML("{{< audio "+song+" >}}", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "Missing attachment") {
		t.Fatal(got)
	}
}

func TestEmbedAttachmentURL(t *testing.T) {
	got, err := New().HTML("{{< audio "+song+" >}}", Options{AttachmentInfo: info, Attachment: func(id string) string { return "https://files.example/" + id }})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `href="https://files.example/`+song+`"`) {
		t.Fatal(got)
	}
}

func TestSplitArgs(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []string
		ok   bool
	}{
		{"", nil, true},
		{"  a  b ", []string{"a", "b"}, true},
		{`k="a b" c`, []string{"k=a b", "c"}, true},
		{`k="say \"hi\"" x`, []string{`k=say "hi"`, "x"}, true},
		{`k="a\\b"`, []string{`k=a\b`}, true},
		{`k=""`, []string{"k="}, true},
		{`""`, []string{""}, true},
		{"a\tb", []string{"a", "b"}, true},
		{`k="open`, nil, false},
	} {
		got, ok := splitArgs(tc.in)
		if ok != tc.ok || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("splitArgs(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestKindOf(t *testing.T) {
	for mt, want := range map[string]string{
		"image/png": "image", "image/svg+xml": "render", "audio/ogg": "audio", "video/mp4": "video",
		"application/pdf": "pdf", "text/csv; charset=utf-8": "sheet",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":       "sheet",
		"application/vnd.oasis.opendocument.spreadsheet":                          "sheet",
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document": "doc",
		"application/vnd.oasis.opendocument.text":                                 "doc",
		"application/msword":        KindFile, // .doc: not read
		"application/vnd.ms-excel":  "sheet",
		"text/plain; charset=utf-8": "text", "text/markdown": "text", "application/json": "text", "text/html": "render",
		"application/zip": KindFile, "": KindFile, "nonsense": KindFile,
		"model/stl": "model", "application/sla": "model", "model/x.stl-binary": "model", "model/obj": KindFile, // later
	} {
		if got := KindOf(mt); got != want {
			t.Errorf("KindOf(%q) = %q, want %q", mt, got, want)
		}
	}
}

func TestFileLink(t *testing.T) {
	r := New()
	opts := Options{AttachmentInfo: info}
	for _, tc := range []struct{ name, src, want string }{
		{"a file", "[the zip](attachment:" + blob + ")",
			`<p><a href="/attachment/` + blob + `" class="life-file" data-mime="application/zip" data-size="123456">the zip</a></p>`},
		{"text inside is kept", "[**bold** name](attachment:" + blob + ` "A title")`,
			`<p><a href="/attachment/` + blob + `" class="life-file" data-mime="application/zip" data-size="123456" title="A title"><strong>bold</strong> name</a></p>`},
		{"type parameters dropped", "[n](attachment:" + notes + ")", `data-mime="text/plain" data-size="1000"`},
		{"a deleted attachment", "[gone](attachment:" + gone + ")", `<p><a href="/attachment/` + gone + `" class="life-file missing">gone</a></p>`},
		{"other links stay plain", "[site](https://example.com)", `<p><a href="https://example.com">site</a></p>`},
		{"images stay images", "![p](attachment:" + photo + ")", `<p><img src="/attachment/` + photo + `" alt="p"></p>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := r.HTML(tc.src, opts)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, tc.want) {
				t.Fatalf("missing %q in\n%s", tc.want, got)
			}
		})
	}
}

func TestKindOfFile(t *testing.T) {
	for _, tc := range []struct{ mt, name, want string }{
		{"model/stl", "part.stl", "model"},
		{"application/octet-stream", "part.stl", "model"},
		{"application/octet-stream", "PART.STL", "model"},
		{"", "part.stl", "model"},
		{"text/plain; charset=utf-8", "part.stl", "model"}, // an ASCII STL sniffed as text
		{"application/octet-stream", "part.obj", KindFile},
		{"application/zip", "part.stl", KindFile}, // a real type wins over the name
		{"audio/mpeg", "song.stl", "audio"},
	} {
		if got := KindOfFile(tc.mt, tc.name); got != tc.want {
			t.Errorf("KindOfFile(%q, %q) = %q, want %q", tc.mt, tc.name, got, tc.want)
		}
	}
}

func TestAttachmentRefs(t *testing.T) {
	r := New()
	tests := []struct {
		name string
		src  string
		want []string
	}{
		{"none", "Just text and [a link](https://example.com).", nil},
		{"shortcode", "{{< audio " + song + " start=1:30 >}}", []string{song}},
		{"shortcode with scheme", "{{< pdf attachment:" + doc + " >}}", []string{doc}},
		{"image and link", "![map](attachment:" + photo + ") and [zip](attachment:" + blob + ")", []string{photo, blob}},
		{"each once", "{{< attachment " + gone + " >}}\n\n[again](attachment:" + gone + ")", []string{gone}},
		{"in order", "{{< video " + clip + " >}}\n\n{{< sheet " + table + " >}}", []string{clip, table}},
		{"fenced code is text", "```\n{{< audio " + song + " >}}\n![x](attachment:" + photo + ")\n```", nil},
		{"code span is text", "`[x](attachment:" + photo + ")`", nil},
		{"not an ID", "{{< audio nope >}} [x](attachment:nope)", nil},
		{"unknown shortcode still names it", "{{< hologram " + notes + " >}}", []string{notes}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := r.AttachmentRefs(tt.src); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("AttachmentRefs(%q) = %v, want %v", tt.src, got, tt.want)
			}
		})
	}
}
