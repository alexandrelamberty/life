package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"life/core/feeds"
	"life/core/model"
	"life/core/store"
)

// feedCommands are `life feed discover|import|export|status|refresh`
// (decision 0116), `entries|read|mark` (decision 0117) and `play` (decision 0120).
func (e *env) feedCommands() []*cobra.Command {
	return []*cobra.Command{e.feedDiscoverCmd(), e.feedImportCmd(), e.feedExportCmd(), e.feedStatusCmd(), e.feedRefreshCmd(),
		e.feedEntriesCmd(), e.feedReadCmd(), e.feedPlayCmd(), e.feedMarkCmd()}
}

// webClient reads feeds and pages: the env's client (tests), else one with
// a 20 s timeout.
func (e *env) webClient() *http.Client {
	if e.httpClient != nil {
		return e.httpClient
	}
	return &http.Client{Timeout: 20 * time.Second}
}

// discoverFeed finds the feed of raw for `life feed add` and fills it in on
// it. A page with no feed is an error; a network failure only a warning,
// and the feed is added as given (its first read tells its kind).
func (e *env) discoverFeed(ctx context.Context, it *model.Item, raw string) error {
	if i := strings.Index(raw, "://"); i >= 0 && !strings.EqualFold(raw[:i], "http") && !strings.EqualFold(raw[:i], "https") {
		return nil // not a web address: validation says so
	}
	cands, err := feeds.Discover(ctx, e.webClient(), raw)
	switch {
	case errors.Is(err, feeds.ErrNoFeed):
		return &model.ValidationError{Field: "url", Msg: fmt.Sprintf("%s: no feed found there (--no-fetch adds the URL as given)", raw)}
	case err != nil:
		fmt.Fprintf(e.stderr, "warning: could not read %s (%v); added as given\n", raw, err)
		return nil
	}
	feeds.Fill(it, cands[0])
	for _, c := range cands[1:] {
		fmt.Fprintf(e.stderr, "also found: %s (%s)\n", c.URL, c.Title)
	}
	return nil
}

func (e *env) feedDiscoverCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "discover <url>",
		Short: "List the feeds a page or site has (or check a feed's address)",
		Long: `List the feeds of a web page or site, the best first, each read once to check it:
the page's own feed links, a YouTube channel's or playlist's videos, or else the
addresses sites usually keep their feed at (/feed, /rss.xml, /atom.xml…). An address
that is a feed itself lists just that feed. https:// is added when no scheme is given.
Nothing is saved: life feed add <url> adds the first one.`,
		Args: exactArgs(1, "<url>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			cands, err := feeds.Discover(cmd.Context(), e.webClient(), args[0])
			if errors.Is(err, feeds.ErrNoFeed) {
				return fmt.Errorf("%w: %v", store.ErrNotFound, err)
			}
			if err != nil {
				return err
			}
			if e.format == "json" {
				return writeJSON(e.stdout, cands)
			}
			tb := e.newTable("URL", "KIND", "ENTRIES", "TITLE")
			for _, c := range cands {
				tb.row(c.URL, c.Kind, strconv.Itoa(c.Entries), c.Title)
			}
			tb.flush()
			return nil
		},
	}
}

func (e *env) feedImportCmd() *cobra.Command {
	var notebook string
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "import <file.opml>",
		Short: "Import feeds from an OPML file, as feed readers export them",
		Long: `Import the feeds of an OPML file (what feed readers export) as feed items (decision 0116).

Folders become categories ("Dev / Go"). A URL a feed already has (archived ones too) is not
added again; http and https, "www.", a trailing slash and tracking parameters do not count.
New feeds go to the notebook "feeds" (made when missing) unless --notebook names another.
Nothing is fetched: each feed's kind is known after its first read.`,
		Args: exactArgs(1, "<file.opml>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			f, err := os.Open(args[0])
			if err != nil {
				return usagef("%v", err)
			}
			outs, err := feeds.ReadOPML(f)
			f.Close()
			if err != nil {
				return &model.ValidationError{Field: "file", Msg: err.Error()}
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			rep, err := feeds.Import(ctx, a.items, outs, feeds.ImportOptions{Notebook: notebook, DryRun: dryRun})
			if err != nil {
				return err
			}
			if e.format == "json" {
				return writeJSON(e.stdout, rep)
			}
			var shown []feeds.ImportEntry
			for _, en := range rep.Entries {
				if dryRun || en.Action == feeds.ActionFailed {
					shown = append(shown, en)
				}
			}
			if len(shown) > 0 {
				tb := e.newTable("ACTION", "TITLE", "CATEGORY", "URL", "DETAIL")
				for _, en := range shown {
					tb.row(string(en.Action), en.Title, en.Category, en.URL, en.Detail)
				}
				tb.flush()
			}
			verb := "imported"
			if dryRun {
				verb = "would import"
			}
			fmt.Fprintf(e.stderr, "%s %d feed(s) from %s into %s; %d there already, %d duplicate(s), %d failed\n",
				verb, rep.Added, args[0], rep.Notebook, rep.Existing, rep.Duplicates, rep.Failed)
			return nil
		},
	}
	cmd.Flags().StringVar(&notebook, "notebook", feeds.DefaultNotebook, "the notebook new feeds go to (made when missing)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "list what would be imported, write nothing")
	e.completeNotebooks(cmd, "notebook")
	return cmd
}

func (e *env) feedExportCmd() *cobra.Command {
	var archived bool
	cmd := &cobra.Command{
		Use:   "export [file]",
		Short: "Write the feeds as an OPML file that feed readers import (stdout without a file)",
		Long: `Write the feeds as an OPML 2.0 file, which feed readers import. Categories become
folders, sorted with their feeds by title. Archived feeds are left out unless --archived.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			f := store.ItemFilter{Type: model.TypeFeed, Sort: "created-asc"}
			if archived {
				f.Archived = store.ArchivedInclude
			}
			its, err := a.db.Items(ctx, f)
			if err != nil {
				return err
			}
			var w io.Writer = e.stdout
			var file *os.File
			if len(args) == 1 && args[0] != "-" {
				if file, err = os.Create(args[0]); err != nil {
					return err
				}
				w = file
			}
			outs := feeds.FromItems(its)
			feeds.SortOutlines(outs)
			if err := feeds.WriteOPML(w, "Life feeds", outs, time.Now()); err != nil {
				if file != nil {
					file.Close()
				}
				return err
			}
			if file != nil {
				if err := file.Close(); err != nil {
					return err
				}
				fmt.Fprintf(e.stderr, "wrote %d feed(s) to %s\n", len(outs), args[0])
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&archived, "archived", false, "include archived feeds")
	return cmd
}

func (e *env) feedStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show how the server last read each feed, and its entries",
		Long: `Show how the server last read each feed (decision 0116): when, when it reads it next,
how many entries it keeps (and how many are unread), and the last error. The server reads
feeds; this device gets their entries when it syncs. Needs the server (life login).`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			s, err := e.adminSession(ctx)
			if err != nil {
				return err
			}
			fs, err := s.Transport.Feeds(ctx)
			if err != nil {
				return adminError(err)
			}
			if e.format == "json" {
				return writeJSON(e.stdout, fs)
			}
			if !fs.Enabled {
				fmt.Fprintln(e.stderr, "the server does not read feeds (feeds.enabled = false in lifed.toml)")
			}
			if len(fs.Feeds) == 0 {
				fmt.Fprintln(e.stdout, "No feeds. Add one with `life feed add <url>`.")
				return nil
			}
			when := func(t *time.Time) string {
				if t == nil {
					return "-"
				}
				return t.Local().Format("2006-01-02 15:04")
			}
			tb := e.newTable("TITLE", "LAST READ", "NEXT", "ENTRIES", "STATE")
			for _, f := range fs.Feeds {
				state := "ok"
				switch {
				case f.Archived:
					state = "archived: not read"
				case f.Gone:
					state = "gone (410): not read until its URL changes"
				case f.LastError != "":
					state = fmt.Sprintf("failing (%d): %s", f.Errors, f.LastError)
				case f.LastFetch == nil:
					state = "not read yet"
				}
				next := when(f.NextFetch)
				if f.NextFetch == nil && !f.Archived && !f.Gone {
					next = "now"
				}
				tb.row(f.Title, when(f.LastOK), next, fmt.Sprintf("%d (%d unread)", f.Entries, f.Unread), state)
			}
			tb.flush()
			return nil
		},
	}
}

func (e *env) feedRefreshCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "refresh [ref]",
		Short:             "Ask the server to read a feed now, or every feed",
		Long:              `Ask the server to read a feed now, or every feed when none is named (decision 0116). New entries arrive with the next sync (life sync).`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: e.completeRefs(model.TypeFeed),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			id := ""
			if len(args) == 1 {
				a, err := e.open(ctx)
				if err != nil {
					return err
				}
				it, err := e.resolve(ctx, a, model.TypeFeed, args[0])
				if err != nil {
					return err
				}
				if it.Rev == 0 {
					return usagef("%s is not on the server yet: run life sync first", it.Title)
				}
				id = it.ID
			}
			s, err := e.adminSession(ctx)
			if err != nil {
				return err
			}
			res, err := s.Transport.RefreshFeeds(ctx, id)
			if err != nil {
				return adminError(err)
			}
			if e.format == "json" {
				return writeJSON(e.stdout, res)
			}
			what := "every feed"
			if id != "" {
				what = "the feed"
			}
			fmt.Fprintf(e.stderr, "the server reads %s now; new entries arrive with the next sync (life sync)\n", what)
			return nil
		},
	}
}
