package items

import (
	"errors"
	"strings"
	"testing"

	"life/core/blobs"
	"life/core/model"
	"life/core/store"
)

func TestIsBoard(t *testing.T) {
	note := func(extra map[string]any) *model.Item { return &model.Item{Type: model.TypeNote, Extra: extra} }
	for _, tc := range []struct {
		name string
		it   *model.Item
		want bool
	}{
		{"board: true", note(map[string]any{"board": true}), true},
		{"board: false", note(map[string]any{"board": false}), false},
		{"board: \"yes\"", note(map[string]any{"board": "yes"}), false},
		{"no key", note(map[string]any{}), false},
		{"not a note", &model.Item{Type: model.TypeIdea, Extra: map[string]any{"board": true}}, false},
		{"nil", nil, false},
	} {
		if got := IsBoard(tc.it); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestBoards(t *testing.T) {
	s := withBlobs(t, newService(t), 0)
	b, err := s.NewBoard(ctx, "  ", "")
	if err != nil {
		t.Fatal(err)
	}
	if b.Title != "Whiteboard" || !IsBoard(b) || b.Body != "" {
		t.Fatalf("new board %+v", b)
	}
	plain := create(t, s, model.TypeNote, "Plain")

	// Lists: only boards, no boards, all.
	ids := func(f store.ItemFilter) []string {
		list, err := s.DB.Items(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range list {
			out = append(out, it.ID)
		}
		return out
	}
	if got := ids(store.ItemFilter{Boards: store.BoardsOnly}); len(got) != 1 || got[0] != b.ID {
		t.Errorf("only boards: %v", got)
	}
	if got := ids(store.ItemFilter{Type: model.TypeNote, Boards: store.BoardsExclude}); len(got) != 1 || got[0] != plain.ID {
		t.Errorf("no boards: %v", got)
	}
	if got := ids(store.ItemFilter{Type: model.TypeNote}); len(got) != 2 {
		t.Errorf("all notes: %v", got)
	}

	// The first save attaches the picture and puts it at the top of the body.
	it, _ := s.Get(ctx, b.ID)
	it.Body = "Ideas from the meeting."
	if err := s.Save(ctx, it, ""); err != nil {
		t.Fatal(err)
	}
	card, _ := s.Attach(ctx, b.ID, "plan.pdf", strings.NewReader("%PDF-1.4"), false)
	first, err := s.SaveBoard(ctx, b.ID, []byte("<svg>1</svg>"), "Roadmap\nDetail drawer")
	if err != nil {
		t.Fatal(err)
	}
	if first.Filename != BoardFile || first.MIME != "image/svg+xml" || first.SHA256 != blobs.Sum([]byte("<svg>1</svg>")) {
		t.Fatalf("picture %+v", first)
	}
	got, _ := s.Get(ctx, b.ID)
	if want := "{{< attachment " + first.ID + " >}}\n\nIdeas from the meeting."; got.Body != want {
		t.Fatalf("body %q, want %q", got.Body, want)
	}

	// The words on the board are kept beside it (decision 0108): the list's
	// filter and search find the board by them.
	if BoardText(got) != "Roadmap\nDetail drawer" {
		t.Errorf("board text %q", BoardText(got))
	}
	if found := ids(store.ItemFilter{Text: "drawer"}); len(found) != 1 || found[0] != b.ID {
		t.Errorf("text filter on board words: %v", found)
	}
	hits, err := s.DB.QueryContext(ctx, `SELECT ref FROM search_fts WHERE search_fts MATCH '"drawer"'`)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for hits.Next() {
		n++
	}
	hits.Close()
	if n != 1 {
		t.Errorf("search index: %d hits for a word on the board", n)
	}

	// Saving again replaces it in place; the board's files stay.
	second, err := s.SaveBoard(ctx, b.ID, []byte("<svg>2</svg>"), "  Roadmap  ")
	if err != nil {
		t.Fatal(err)
	}
	got, _ = s.Get(ctx, b.ID)
	if want := "{{< attachment " + second.ID + " >}}\n\nIdeas from the meeting."; got.Body != want {
		t.Fatalf("body %q, want %q", got.Body, want)
	}
	if BoardText(got) != "Roadmap" {
		t.Errorf("board text after the second save %q", BoardText(got))
	}
	pic, _ := s.BoardPicture(ctx, b.ID)
	if pic == nil || pic.ID != second.ID {
		t.Fatalf("picture %+v, want %s", pic, second.ID)
	}
	list, _ := s.Attachments(ctx, b.ID)
	if len(list) != 2 || (list[0].ID != card.ID && list[1].ID != card.ID) {
		t.Errorf("attachments %v", list)
	}

	// A picture whose reference was taken out of the text goes back at the top.
	got.Body = "Ideas from the meeting."
	if err := s.Save(ctx, got, ""); err != nil {
		t.Fatal(err)
	}
	third, err := s.SaveBoard(ctx, b.ID, []byte("<svg>3</svg>"), "")
	if err != nil {
		t.Fatal(err)
	}
	got, _ = s.Get(ctx, b.ID)
	if want := "{{< attachment " + third.ID + " >}}\n\nIdeas from the meeting."; got.Body != want {
		t.Fatalf("body after removal %q, want %q", got.Body, want)
	}
	if _, ok := got.Extra[BoardTextKey]; ok {
		t.Errorf("an empty board keeps its text key: %v", got.Extra)
	}

	// Not a board.
	if _, err := s.SaveBoard(ctx, plain.ID, []byte("<svg/>"), ""); !errors.Is(err, ErrNotBoard) {
		t.Errorf("plain note: %v", err)
	}
}

func TestClipText(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want string
	}{
		{"short", 10, "short"},
		{"one line\ntwo lines", 12, "one line"},
		{"ééé", 3, "é"},
		{"abcdef", 4, "abcd"},
	} {
		if got := clipText(c.in, c.n); got != c.want {
			t.Errorf("clipText(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

func TestPrependReference(t *testing.T) {
	a := &model.Attachment{ID: "01ARZ3NDEKTSV4RRFFQ69G5FAV", Filename: "board.svg", MIME: "image/svg+xml"}
	ref := "{{< attachment 01ARZ3NDEKTSV4RRFFQ69G5FAV >}}"
	for body, want := range map[string]string{"": ref, "\n\nText": ref + "\n\nText", "Text\n": ref + "\n\nText\n"} {
		if got := PrependReference(body, a); got != want {
			t.Errorf("%q: %q, want %q", body, got, want)
		}
	}
}
