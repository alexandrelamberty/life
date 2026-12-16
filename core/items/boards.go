package items

import (
	"bytes"
	"context"
	"errors"
	"strings"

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

// SaveBoard stores svg as the picture of whiteboard id: in place of the
// one before (ReplaceAttachment, which swaps its ID in the body), or, the
// first time, as a new attachment whose reference goes at the top of the
// body, in the same transaction.
func (s *Service) SaveBoard(ctx context.Context, id string, svg []byte) (*model.Attachment, error) {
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
	if old != nil {
		return s.ReplaceAttachment(ctx, old.ID, BoardFile, bytes.NewReader(svg))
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
	err = s.DB.Update(ctx, func(tx *store.Tx) error {
		if err := tx.PutAttachment(a); err != nil {
			return err
		}
		it, err := tx.Item(id)
		if err != nil {
			return err
		}
		it.Body = PrependReference(it.Body, a)
		return s.save(tx, it, "")
	})
	if err != nil {
		return nil, err
	}
	return a, nil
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
