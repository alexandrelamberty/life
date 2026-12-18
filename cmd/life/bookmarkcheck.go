package main

// life bookmark check and merge (decision 0119).

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"life/core/bookmarks"
	"life/core/model"
)

// checkJSON is one address of `life bookmark check --format json`.
type checkJSON struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Status   string `json:"status"`
	Code     int    `json:"code,omitempty"`
	FinalURL string `json:"final_url,omitempty"`
	Error    string `json:"error,omitempty"`
}

func (e *env) bookmarkCheckCmd() *cobra.Command {
	var all bool
	var category string
	cmd := &cobra.Command{
		Use:   "check [ref]...",
		Short: "Check whether bookmarked links still work",
		Long: `Check bookmarked links (decision 0119): a request to each address, redirects followed,
reading at most the first MiB of the page for its description and preview picture.

Without refs, the links due are checked: never checked, or checked more than 30 days ago
(a day for one that failed); --all checks every one, refs and --category pick some. One
site is asked one address at a time, two sites at once. What is found is kept on this
device only (the desktop app shows it in Bookmarks: Broken links, moved links); a link
counts as broken when it is gone (404, 410) or failed twice in a row.

Then the links that are broken or moved are listed.`,
		ValidArgsFunction: e.completeRefs(model.TypeBookmark),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			l, err := bookmarks.LoadLibrary(ctx, a.db)
			if err != nil {
				return err
			}
			var pick []bookmarks.Saved
			force := all || len(args) > 0
			if len(args) > 0 {
				for _, ref := range args {
					it, err := e.resolve(ctx, a, model.TypeBookmark, ref)
					if err != nil {
						return err
					}
					pick = append(pick, l.Row(it.ID).Saved)
				}
			} else {
				cat := strings.ToLower(model.NormalizeCategory(category))
				for _, s := range l.Saved() {
					c := strings.ToLower(s.Category)
					if cat == "" || c == cat || strings.HasPrefix(c, cat+" / ") {
						pick = append(pick, s)
					}
				}
			}
			states, err := a.db.BookmarkStates(ctx)
			if err != nil {
				return err
			}
			targets := bookmarks.Due(pick, states, time.Now(), 0, force)
			quiet := e.format == "json"
			if !quiet {
				fmt.Fprintf(e.stderr, "checking %d address(es)…\n", len(targets))
			}
			c := &bookmarks.Checker{DB: a.db, Client: &http.Client{Timeout: 15 * time.Second}, Pause: time.Second}
			sum, err := c.Run(ctx, targets, func(done, total int) {
				if !quiet && (done%25 == 0 || done == total) {
					fmt.Fprintf(e.stderr, "  %d/%d\n", done, total)
				}
			})
			if err != nil {
				return err
			}
			// What the checked addresses came to, worst first.
			checked := map[string]bool{}
			for _, t := range targets {
				checked[t.Key] = true
			}
			l, err = bookmarks.LoadLibrary(ctx, a.db)
			if err != nil {
				return err
			}
			var bad []*bookmarks.Row
			for _, r := range l.Rows {
				if !r.Archived && checked[r.Key] && (r.Broken() || r.State.Status == string(bookmarks.LinkMoved)) {
					bad = append(bad, r)
				}
			}
			sort.SliceStable(bad, func(i, j int) bool {
				if bad[i].Broken() != bad[j].Broken() {
					return bad[i].Broken()
				}
				return strings.ToLower(bad[i].Title) < strings.ToLower(bad[j].Title)
			})
			if e.format == "json" {
				out := []checkJSON{}
				for _, r := range bad {
					out = append(out, checkJSON{ID: r.ID, Title: r.Title, URL: r.URL, Status: r.State.Status, Code: r.State.Code,
						FinalURL: r.State.FinalURL, Error: r.State.Error})
				}
				return writeJSON(e.stdout, out)
			}
			var parts []string
			for _, s := range []bookmarks.LinkStatus{bookmarks.LinkOK, bookmarks.LinkMoved, bookmarks.LinkGone, bookmarks.LinkError,
				bookmarks.LinkRestricted, bookmarks.LinkSkipped} {
				if n := sum.Status[s]; n > 0 {
					parts = append(parts, fmt.Sprintf("%d %s", n, s))
				}
			}
			if len(parts) == 0 {
				parts = []string{"nothing due"}
			}
			fmt.Fprintf(e.stderr, "checked %d: %s\n", sum.Checked, strings.Join(parts, ", "))
			if len(bad) == 0 {
				return nil
			}
			tb := e.newTable("ID", "TITLE", "LINK", "URL")
			for _, r := range bad {
				id, title, link := shortID(r.ID), truncate(r.Title, 50), r.State.Status
				if tb.plain {
					id = r.ID
				}
				switch {
				case r.State.Status == string(bookmarks.LinkMoved):
					link = "moved → " + r.State.FinalURL
				case r.State.Code > 0:
					link = fmt.Sprintf("%s %d", r.State.Status, r.State.Code)
				case r.State.Error != "":
					link = r.State.Status + ": " + r.State.Error
				}
				tb.row(id, title, link, r.URL)
			}
			tb.flush()
			return nil
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "check every link, however recently it was checked")
	cmd.Flags().StringVar(&category, "category", "", "only the bookmarks in this category or below")
	cmd.RegisterFlagCompletionFunc("category", e.completeCategories(model.TypeBookmark))
	return cmd
}

func (e *env) bookmarkMergeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "merge <keep> <ref>...",
		Short: "Merge copies of one bookmark into the first",
		Long: `Merge bookmarks of the same address (decision 0119): keep gets their tags, links and
notes (below its own), their read status when it is further along, and their category
when it has none; the others are deleted. Bookmarks of other addresses are refused
(http and https, "www." and a trailing slash count as the same address).
life bookmark list --view duplicates lists the copies.`,
		Args:              cobra.MinimumNArgs(2),
		ValidArgsFunction: e.completeRefs(model.TypeBookmark),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			var ids []string
			for _, ref := range args {
				it, err := e.resolve(ctx, a, model.TypeBookmark, ref)
				if err != nil {
					return err
				}
				ids = append(ids, it.ID)
			}
			it, err := bookmarks.MergeInto(ctx, a.items, ids[0], ids[1:])
			if err != nil {
				return err
			}
			if e.format == "json" {
				slug, err := a.items.CollectionSlug(ctx, it.CollectionID)
				if err != nil {
					return err
				}
				return writeJSON(e.stdout, toJSON(it, slug))
			}
			fmt.Fprintf(e.stderr, "merged %d bookmark(s) into %s %s\n", len(ids)-1, shortID(it.ID), it.Title)
			return nil
		},
	}
}
