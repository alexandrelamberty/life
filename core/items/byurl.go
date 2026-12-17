package items

import (
	"context"
	"fmt"
	"strings"

	"life/core/model"
	"life/core/store"
)

// SameURL compares two URLs as the user would: spaces around them and a
// trailing slash do not count. Empty URLs never match.
func SameURL(a, b string) bool {
	norm := func(s string) string { return strings.TrimSuffix(strings.TrimSpace(s), "/") }
	return a != "" && b != "" && norm(a) == norm(b)
}

// ByURL returns the live item of type t (archived ones included) whose URL
// is url, other than the item except; nil when there is none.
func (s *Service) ByURL(ctx context.Context, t model.ItemType, url, except string) (*model.Item, error) {
	if url == "" {
		return nil, nil
	}
	all, err := s.DB.Items(ctx, store.ItemFilter{Type: t, Archived: store.ArchivedInclude})
	if err != nil {
		return nil, err
	}
	for _, it := range all {
		if it.ID != except && SameURL(model.URLOf(it.Meta), url) {
			return it, nil
		}
	}
	return nil, nil
}

// DuplicateURLError says an item of the same type already has the URL.
type DuplicateURLError struct {
	URL   string
	Found *model.Item
}

func (e *DuplicateURLError) Error() string {
	return fmt.Sprintf("a %s with the URL %s is already saved: %s %q", e.Found.Type, e.URL, e.Found.ID, e.Found.DisplayTitle())
}

// NoDuplicateURL refuses a second item of it's type with its URL.
func (s *Service) NoDuplicateURL(ctx context.Context, it *model.Item) error {
	u := model.URLOf(it.Meta)
	found, err := s.ByURL(ctx, it.Type, u, it.ID)
	if err != nil || found == nil {
		return err
	}
	return &DuplicateURLError{URL: u, Found: found}
}
