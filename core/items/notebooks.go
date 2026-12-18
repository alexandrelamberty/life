package items

import (
	"context"
	"errors"
	"strings"
	"time"

	"life/core/model"
	"life/core/store"
)

// NotebookTx is the notebook slug, made when missing (with its outbox row);
// a new one is named after its slug with a capital. Imports and the types
// with a notebook of their own (bookmarks, feeds) use it.
func NotebookTx(tx *store.Tx, slug string, now time.Time) (*model.Collection, error) {
	nb, err := tx.CollectionBySlug(model.KindNotebook, slug)
	if errors.Is(err, store.ErrNotFound) {
		ts := model.Timestamp{Time: now.UTC().Truncate(time.Millisecond)}
		nb = &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: slug,
			DisplayName: capitalized(slug), Created: ts, Updated: ts}
		err = tx.PutCollection(nb)
	}
	if err != nil {
		return nil, err
	}
	return nb, nil
}

// SaveIn saves a new item in notebook slug, made when missing, in one
// transaction.
func (s *Service) SaveIn(ctx context.Context, it *model.Item, slug string) error {
	return s.DB.Update(ctx, func(tx *store.Tx) error {
		nb, err := NotebookTx(tx, slug, time.Now())
		if err != nil {
			return err
		}
		it.CollectionID = nb.ID
		return s.save(tx, it, "")
	})
}

func capitalized(slug string) string {
	if slug == "" {
		return slug
	}
	return strings.ToUpper(slug[:1]) + slug[1:]
}
