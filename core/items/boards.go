package items

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"life/core/blobs"
	"life/core/model"
	"life/core/store"
)

// Whiteboards (decision 0089) are notes marked `board: true` in their
// frontmatter (an extra key, so builds before v0.7.0 keep it and show the
// note). The board itself is one SVG attachment named board.svg that draws
// it and carries its Excalidraw scene (decision 0088); its reference opens
// the note's body, so the note, exports and the website show the board.
// Files placed on the board are the note's other attachments.

// BoardKey is the frontmatter key that marks a note as a whiteboard.
const BoardKey = "board"

// BoardFile is the name of a whiteboard's picture attachment.
const BoardFile = "board.svg"

// ErrNotBoard: the item is no whiteboard.
var ErrNotBoard = &model.ValidationError{Field: "board", Msg: "not a whiteboard"}

// IsBoard reports whether it is a whiteboard: a note with board: true.
func IsBoard(it *model.Item) bool {
	if it == nil || it.Type != model.TypeNote {
		return false
	}
	v, ok := it.Extra[BoardKey].(bool)
	return ok && v
}

// NewBoard creates an empty whiteboard titled title ("Whiteboard" when
// empty) in the notebook named by slug ("" = the default one).
func (s *Service) NewBoard(ctx context.Context, title, slug string) (*model.Item, error) {
	it, err := s.NewItem(model.TypeNote)
	if err != nil {
		return nil, err
	}
	it.Title = strings.TrimSpace(title)
	if it.Title == "" {
		it.Title = "Whiteboard"
	}
	it.Extra[BoardKey] = true
	if err := s.Save(ctx, it, slug); err != nil {
		return nil, err
	}
	return it, nil
}

// BoardPicture returns a whiteboard's picture (its board.svg attachment),
// or nil when nothing was saved on it yet.
func (s *Service) BoardPicture(ctx context.Context, id string) (*model.Attachment, error) {
	list, err := s.Attachments(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, a := range list {
		if a.Filename == BoardFile {
			return a, nil
		}
	}
	return nil, nil
}

// BoardTextKey is the frontmatter key that holds the words on a whiteboard
// (decision 0108): its text elements, labels and frame names, one per line,
// so search and the list's filter find a board by what is written on it.
// The scene inside board.svg is compressed and the store's index does not
// read attachments, so the text is kept beside it in the note.
const BoardTextKey = "board_text"

// MaxBoardText caps the stored board text, in bytes: enough for any
// whiteboard, and the note's frontmatter stays small.
const MaxBoardText = 16 << 10

// BoardText returns the words stored on whiteboard it ("" when none).
func BoardText(it *model.Item) string {
	s, _ := it.Extra[BoardTextKey].(string)
	return s
}

// SaveBoard stores svg as the picture of whiteboard id and text as the
// words on it (decision 0108): in place of the picture before (the new
// attachment's ID takes the old one's place in the body), or, the first
// time, as a new attachment whose reference goes at the top of the body.
// The picture, the body and the text change in one transaction.
func (s *Service) SaveBoard(ctx context.Context, id string, svg []byte, text string) (*model.Attachment, error) {
	it, err := s.DB.Item(ctx, id)
	if err != nil {
		return nil, err
	}
	if !IsBoard(it) {
		return nil, ErrNotBoard
	}
	old, err := s.BoardPicture(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.Blobs == nil {
		return nil, ErrNoBlobStore
	}
	sum, size, err := s.Blobs.Put(bytes.NewReader(svg), "")
	if errors.Is(err, blobs.ErrTooLarge) {
		return nil, &TooLargeError{Name: BoardFile, Limit: s.Blobs.Limit()}
	}
	if err != nil {
		return nil, err
	}
	head := svg[:min(len(svg), 512)]
	a := &model.Attachment{ID: model.NewID(), OwnerID: id, Filename: BoardFile, MIME: DetectMIME(BoardFile, head),
		Size: size, SHA256: sum, Created: s.now()}
	text = clipText(strings.TrimSpace(text), MaxBoardText)
	err = s.DB.Update(ctx, func(tx *store.Tx) error {
		if err := s.putAttachment(tx, a); err != nil {
			return err
		}
		it, err := tx.Item(id)
		if err != nil {
			return err
		}
		body := it.Body
		if old != nil {
			body = strings.ReplaceAll(body, old.ID, a.ID)
		}
		if old == nil || body == it.Body { // first save, or its reference was taken out of the text
			body = PrependReference(it.Body, a)
		}
		changed := body != it.Body
		it.Body = body
		if BoardText(it) != text {
			changed = true
			if text == "" {
				delete(it.Extra, BoardTextKey)
			} else {
				if it.Extra == nil {
					it.Extra = map[string]any{}
				}
				it.Extra[BoardTextKey] = text
			}
		}
		if changed {
			if err := s.save(tx, it, ""); err != nil {
				return err
			}
		}
		if old != nil {
			return tx.DeleteAttachment(old.ID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if old != nil {
		s.dropFile(ctx, old)
	}
	return a, nil
}

// clipText cuts s to at most n bytes, at a line or rune boundary.
func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	if i := strings.LastIndexByte(s, '\n'); i > n/2 {
		return s[:i]
	}
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

// PrependReference puts a reference to a at the start of body, as its own
// paragraph.
func PrependReference(body string, a *model.Attachment) string {
	body = strings.TrimLeft(body, "\n")
	if body == "" {
		return Reference(a)
	}
	return Reference(a) + "\n\n" + body
}
