package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"life/core/feeds"
	"life/core/model"
	"life/core/render"
	"life/core/store"
)

// `life feed entries|read|mark` (decision 0117): the entries the server read
// and this device synced. Entry IDs of one read share their start, so tables
// show their end, which is a ref too.

// entryRef is how tables show an entry's ID.
func entryRef(id string) string {
	if len(id) > 10 {
		return strings.ToLower(id[len(id)-10:])
	}
	return id
}

// entryOut is an entry in JSON lists: no content, an excerpt.
type entryOut struct {
	ID        string          `json:"id"`
	FeedID    string          `json:"feed_id"`
	Feed      string          `json:"feed"`
	Title     string          `json:"title"`
	URL       string          `json:"url,omitempty"`
	Author    string          `json:"author,omitempty"`
	Published model.Timestamp `json:"published"`
	Read      bool            `json:"read"`
	Starred   bool            `json:"starred"`
	Excerpt   string          `json:"excerpt,omitempty"`
}

// feedSelection reads feed refs and --category into feed IDs. none = every
// feed but the muted ones, or every feed (nil) for starred entries
// (feeds.Scope, decision 0118); a category with no feed is not found.
func (e *env) feedSelection(ctx context.Context, a *app, refs []string, category string, starred bool) ([]string, map[string]feeds.Subscription, error) {
	subs, err := feeds.Subscriptions(ctx, a.db, true)
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[string]feeds.Subscription, len(subs))
	for _, s := range subs {
		byID[s.ID] = s
	}
	var ids []string
	for _, r := range refs {
		it, err := e.resolve(ctx, a, model.TypeFeed, r)
		if err != nil {
			return nil, nil, err
		}
		ids = append(ids, it.ID)
	}
	if category != "" {
		in := feeds.InCategory(subs, category)
		if len(in) == 0 {
			return nil, nil, fmt.Errorf("%w: no feed in category %q", store.ErrNotFound, category)
		}
		ids = append(ids, in...)
	}
	return feeds.Scope(subs, ids, starred), byID, nil
}

func (e *env) feedEntriesCmd() *cobra.Command {
	var all, starred bool
	var category string
	var limit int
	cmd := &cobra.Command{
		Use:   "entries [feed...]",
		Short: "List the unread entries of the feeds, newest first",
		Long: `List the entries of every feed, or of the feeds named, newest first (decision 0117):
the unread ones unless --all or --starred. The first column is the entry's ref for
life feed read and life feed mark. The server reads the feeds; entries arrive with
each sync.`,
		ValidArgsFunction: e.completeRefs(model.TypeFeed),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			ids, subs, err := e.feedSelection(ctx, a, args, category, starred)
			if err != nil {
				return err
			}
			list, err := a.db.Entries(ctx, store.EntryFilter{FeedIDs: ids, Unread: !all && !starred, Starred: starred, Limit: limit})
			if err != nil {
				return err
			}
			if e.format == "json" {
				out := make([]entryOut, 0, len(list))
				for _, en := range list {
					out = append(out, entryOut{ID: en.ID, FeedID: en.FeedID, Feed: subs[en.FeedID].Title, Title: en.Title, URL: en.URL,
						Author: en.Author, Published: en.Published, Read: en.Read, Starred: en.Starred, Excerpt: feeds.Excerpt(en, 200)})
				}
				return writeJSON(e.stdout, out)
			}
			if len(list) == 0 {
				switch {
				case len(subs) == 0:
					fmt.Fprintln(e.stdout, "No feeds. Add one with `life feed add <url>`.")
				case !all && !starred:
					fmt.Fprintln(e.stdout, "No unread entries (--all lists the read ones).")
				default:
					fmt.Fprintln(e.stdout, "No entries.")
				}
				return nil
			}
			tb := e.newTable("REF", "", "DATE", "FEED", "TITLE")
			for _, en := range list {
				mark := ""
				if !en.Read {
					mark = "•"
				}
				if en.Starred {
					mark += "★"
				}
				tb.row(entryRef(en.ID), mark, e.formatDate(en.Published), truncate(subs[en.FeedID].Title, 24), truncate(en.Title, 80))
			}
			tb.flush()
			return nil
		},
	}
	cmd.Flags().BoolVarP(&all, "all", "a", false, "read entries too")
	cmd.Flags().BoolVar(&starred, "starred", false, "only starred entries, read or not")
	cmd.Flags().StringVar(&category, "category", "", "only feeds in this category (and below it)")
	cmd.Flags().IntVarP(&limit, "limit", "n", 50, "at most this many (0 = all)")
	return cmd
}

func (e *env) feedReadCmd() *cobra.Command {
	var keep bool
	cmd := &cobra.Command{
		Use:   "read <entry>",
		Short: "Show an entry's text and mark it read",
		Long: `Show an entry as text: its title, feed, date, address and content (or summary when the
feed gives no content), and mark it read unless --keep-unread (decision 0117). <entry> is
the ref life feed entries shows, or any 4 or more characters from the start or end of its ID.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			en, err := a.db.EntryByRef(ctx, args[0])
			if err != nil {
				return entryError(args[0], err)
			}
			feed := ""
			if it, err := a.db.ItemAny(ctx, en.FeedID); err == nil {
				feed = it.Title
			}
			if !keep && !en.Read {
				yes := true
				if _, err := feeds.MarkEntries(ctx, a.db, []string{en.ID}, feeds.Mark{Read: &yes}); err != nil {
					return err
				}
				en.Read = true
			}
			if e.format == "json" {
				return writeJSON(e.stdout, struct {
					*model.Entry
					Feed string `json:"feed"`
					Text string `json:"text"`
				}{en, feed, entryText(en)})
			}
			fmt.Fprintln(e.stdout, en.Title)
			meta := []string{feed, e.formatDate(en.Published)}
			if en.Author != "" {
				meta = append(meta, en.Author)
			}
			if en.Starred {
				meta = append(meta, "★ starred")
			}
			fmt.Fprintln(e.stdout, strings.Join(meta, " · "))
			if en.URL != "" {
				fmt.Fprintln(e.stdout, en.URL)
			}
			if en.Enclosure != nil {
				fmt.Fprintf(e.stdout, "Attached: %s (%s)\n", en.Enclosure.URL, en.Enclosure.Type)
			}
			if t := entryText(en); t != "" {
				fmt.Fprintln(e.stdout)
				fmt.Fprintln(e.stdout, t)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&keep, "keep-unread", false, "do not mark it read")
	return cmd
}

// entryText is an entry's content as text, else its summary.
func entryText(en *model.Entry) string {
	if t := render.FeedText(en.Content, en.URL); t != "" {
		return t
	}
	return render.FeedText(en.Summary, en.URL)
}

// entryError names the ref in a lookup error.
func entryError(ref string, err error) error {
	switch err {
	case store.ErrNotFound:
		return fmt.Errorf("%w: no entry %q (refs come from life feed entries)", store.ErrNotFound, ref)
	case store.ErrAmbiguous:
		return fmt.Errorf("%w: entry %q", store.ErrAmbiguous, ref)
	}
	return err
}

var (
	entryStates = map[string]feeds.Mark{}
	markedAs    = map[string]string{"read": "read", "unread": "unread", "star": "starred", "unstar": "not starred"}
)

func init() {
	yes, no := true, false
	entryStates["read"] = feeds.Mark{Read: &yes}
	entryStates["unread"] = feeds.Mark{Read: &no}
	entryStates["star"] = feeds.Mark{Starred: &yes}
	entryStates["unstar"] = feeds.Mark{Starred: &no}
}

func (e *env) feedMarkCmd() *cobra.Command {
	var all bool
	var feedRefs []string
	var category, olderThan string
	cmd := &cobra.Command{
		Use:   "mark <read|unread|star|unstar> [entry...]",
		Short: "Mark entries read, unread, starred or not",
		Long: `Mark entries read, unread, starred or not starred (decision 0117). With --all, mark
every entry read: of every feed, of the --feed ones, of a --category, or only those
older than --older-than (a number of days, e.g. 7d). The change reaches the server
and your other devices with the next sync.`,
		Args:      cobra.MinimumNArgs(1),
		ValidArgs: []string{"read", "unread", "star", "unstar"},
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			m, ok := entryStates[args[0]]
			if !ok {
				return usagef("unknown state %q: read, unread, star or unstar", args[0])
			}
			refs := args[1:]
			switch {
			case all && args[0] != "read":
				return usagef("--all only marks entries read")
			case all && len(refs) > 0:
				return usagef("--all takes no entries; name feeds with --feed")
			case !all && len(refs) == 0:
				return usagef("name the entries to mark, or use --all")
			case !all && (len(feedRefs) > 0 || category != "" || olderThan != ""):
				return usagef("--feed, --category and --older-than go with --all")
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			var n int
			if all {
				ids, _, err := e.feedSelection(ctx, a, feedRefs, category, false)
				if err != nil {
					return err
				}
				f := store.EntryFilter{FeedIDs: ids}
				if olderThan != "" {
					d, err := days(olderThan)
					if err != nil {
						return err
					}
					f.Before = e.clock().Add(-d)
				}
				if n, err = feeds.MarkAllRead(ctx, a.db, f); err != nil {
					return err
				}
			} else {
				ids := make([]string, 0, len(refs))
				for _, r := range refs {
					en, err := a.db.EntryByRef(ctx, r)
					if err != nil {
						return entryError(r, err)
					}
					ids = append(ids, en.ID)
				}
				if n, err = feeds.MarkEntries(ctx, a.db, ids, m); err != nil {
					return err
				}
			}
			if e.format == "json" {
				return writeJSON(e.stdout, map[string]int{"changed": n})
			}
			fmt.Fprintf(e.stderr, "%d %s marked %s\n", n, plural(n, "entry", "entries"), markedAs[args[0]])
			return nil
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "mark every entry read (of the --feed ones, a --category, or --older-than)")
	cmd.Flags().StringArrayVar(&feedRefs, "feed", nil, "with --all: only this feed (repeat for more)")
	cmd.Flags().StringVar(&category, "category", "", "with --all: only feeds in this category")
	cmd.Flags().StringVar(&olderThan, "older-than", "", "with --all: only entries older than this many days (7d)")
	return cmd
}

// days reads "7d" or "7" as a number of days.
func days(s string) (time.Duration, error) {
	var n int
	if _, err := fmt.Sscanf(strings.TrimSuffix(strings.TrimSpace(s), "d"), "%d", &n); err != nil || n < 0 {
		return 0, usagef("--older-than %q: a number of days, e.g. 7d", s)
	}
	return time.Duration(n) * 24 * time.Hour, nil
}

// plural is one or many by n.
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
