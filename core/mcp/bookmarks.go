package mcp

import (
	"fmt"

	"life/core/model"
	"life/core/store"
)

// The bookmarks and feeds toolsets (decision 0112): web links with the
// folder they are kept in, and the feeds the server reads, with their
// entries (feedentries.go, decision 0117).

var bookmarkKind = itemKind{Type: model.TypeBookmark, One: "bookmark", Many: "bookmarks",
	Fields: "url (absolute: http, https, file, a javascript: bookmarklet…), site (the site's http(s) address), " + categoryField +
		" (the browser folder, e.g. Toolbar / Dev), read_status (empty for a plain bookmark; unread puts it on the read-later list, then reading or read)"}

var feedKind = itemKind{Type: model.TypeFeed, One: "feed", Many: "feeds",
	Fields: "url (the feed's http(s) address), kind (rss, atom, json or youtube; empty until known), site (the site's http(s) address), " +
		categoryField + ", refresh (minutes between reads, 15 to 10080; empty = the server's default), " +
		"open (reader or original: the view its entries open in), muted (true or false: left out of the unread lists), " +
		"hide (words separated by spaces: a new entry whose title contains one arrives read)"}

type bookmarksListInput struct {
	listCommon
	categoryFilter
	ReadStatus string `json:"read_status,omitempty" jsonschema:"only bookmarks in this reading state: unread (the read-later list), reading or read"`
}

type feedsListInput struct {
	listCommon
	categoryFilter
}

// readStatus checks a bookmark's reading state filter.
func readStatus(s string) error {
	switch model.ReadStatus(s) {
	case model.ReadUnread, model.ReadReading, model.ReadRead:
		return nil
	}
	return &model.ValidationError{Field: "read_status", Msg: fmt.Sprintf("%q: want unread, reading or read", s)}
}

func init() {
	register(Toolset{
		Name:        "bookmarks",
		Description: "Bookmarks: web links with their folder (category), tags and a read-later state.",
		Tools: []Tool{
			listTool(bookmarkKind, "Filter by notebook, tags, title, reading state, category or archive state.",
				func(in bookmarksListInput, f *store.ItemFilter) error {
					if in.ReadStatus != "" {
						if err := readStatus(in.ReadStatus); err != nil {
							return err
						}
					}
					f.Status = in.ReadStatus
					f.Category = in.Category
					return nil
				}),
			searchTool(bookmarkKind),
			getTool(bookmarkKind),
			categoriesTool(bookmarkKind),
			createTool(bookmarkKind, noDuplicateURL),
			updateTool(bookmarkKind),
			archiveTool(bookmarkKind),
			notebooksTool,
			tagsTool,
		},
	})
	register(Toolset{
		Name:        "feeds",
		Description: "Feeds: the RSS, Atom, JSON Feed and YouTube feeds the server reads, by category, and their entries to read.",
		Tools: []Tool{
			listTool(feedKind, "Filter by notebook, tags, title, category or archive state.",
				func(in feedsListInput, f *store.ItemFilter) error {
					f.Category = in.Category
					return nil
				}),
			searchTool(feedKind),
			getTool(feedKind),
			categoriesTool(feedKind),
			createTool(feedKind, noDuplicateURL),
			updateTool(feedKind),
			archiveTool(feedKind),
			entriesListTool,
			entryGetTool,
			entriesMarkTool,
			notebooksTool,
			tagsTool,
		},
	})
}
