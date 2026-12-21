package main

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"life/core/bookmarks"
	"life/core/doc"
	"life/core/editflow"
	"life/core/feeds"
	"life/core/items"
	"life/core/model"
	"life/core/store"
)

var typeHelp = map[model.ItemType]string{
	model.TypeMemo:     "Quick captures; `life memo \"text\"` saves one in one line",
	model.TypeNote:     "Long-lived reference notes",
	model.TypeProject:  "Projects that group notes and ideas",
	model.TypeIdea:     "Ideas with a lifecycle (seed → growing → ready → done)",
	model.TypeArticle:  "Articles: your own writing for the website, published by their status",
	model.TypePage:     "Pages of the website: the home page, about, a CV; each in its section, at its path",
	model.TypeNews:     "News for the website: short announcements, published by their status",
	model.TypeWork:     "Work for the website's portfolio: what you made, which may show one of your projects",
	model.TypeGallery:  "Galleries of photos for the website: the body is the photo list; attach photos to add them",
	model.TypeBookmark: "Bookmarks: web links, kept in folders (categories), with a read-later list",
	model.TypeFeed:     "Feeds (RSS, Atom, JSON Feed, YouTube) the server reads",
}

// many is a type's plural in messages: news and work are their own
// plurals, "news items" and "work items" reading better than "news".
func many(t model.ItemType) string {
	switch t {
	case model.TypeNews, model.TypeWork:
		return string(t) + " items"
	}
	return string(t) + "s"
}

func (e *env) itemCommand(t model.ItemType) *cobra.Command {
	cmd := &cobra.Command{
		Use:   string(t),
		Short: typeHelp[t],
		Args:  noArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	if t == model.TypeMemo {
		cmd.Use = "memo [text]"
		cmd.Args = cobra.ArbitraryArgs
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			return e.createItem(cmd.Context(), t, args, newOpts{noEdit: true})
		}
	}
	cmd.AddCommand(e.newCmd(t), e.listCmd(t), e.showCmd(t), e.editCmd(t), e.setCmd(t), e.rmCmd(t),
		e.archiveCmd(t, true), e.archiveCmd(t, false), e.convertCmd(t), e.attachCmd(t), e.attachmentsCmd(t))
	if model.Publishable(t) {
		cmd.AddCommand(e.publishCmd(t, true), e.publishCmd(t, false))
	}
	if model.Categorized(t) {
		cmd.AddCommand(e.categoriesCmd(t))
	}
	switch t {
	case model.TypeNote:
	case model.TypeIdea:
		cmd.AddCommand(e.promoteCmd())
	case model.TypeProject:
		cmd.AddCommand(e.makeWorkCmd())
	case model.TypeBookmark, model.TypeFeed:
		cmd.AddCommand(e.urlAddCmd(t))
	case model.TypeArticle:
		cmd.AddCommand(articleAddGone())
	}
	if t == model.TypeBookmark {
		cmd.AddCommand(e.bookmarkCommands()...)
	}
	if t == model.TypeFeed {
		cmd.AddCommand(e.feedCommands()...)
	}
	return cmd
}

type newOpts struct {
	tags       []string
	collection string
	noEdit     bool
	title      string // add <url>
	noFetch    bool   // feed add <url>
	later      bool   // bookmark add <url>: on the read-later list
}

func (e *env) newCmd(t model.ItemType) *cobra.Command {
	var o newOpts
	cmd := &cobra.Command{
		Use:   "new [title]",
		Short: fmt.Sprintf("Create a %s (opens the editor unless --no-edit or text is piped on stdin)", t),
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return e.createItem(cmd.Context(), t, args, o)
		},
	}
	cmd.Flags().StringArrayVar(&o.tags, "tag", nil, "add a tag (repeatable)")
	cmd.Flags().StringVar(&o.collection, "collection", "", "notebook slug (default: life collections default, else inbox)")
	cmd.Flags().BoolVar(&o.noEdit, "no-edit", false, "save without opening the editor")
	e.completeTags(cmd)
	e.completeNotebooks(cmd, "collection")
	return cmd
}

// createItem builds a new item from the template, the arguments and stdin,
// then saves it directly or through the editor.
func (e *env) createItem(ctx context.Context, t model.ItemType, args []string, o newOpts) error {
	a, err := e.open(ctx)
	if err != nil {
		return err
	}
	it, slug, err := a.c.NewItem(t)
	if err != nil {
		return err
	}
	text := strings.TrimSpace(strings.Join(args, " "))
	switch {
	case t == model.TypeMemo && text != "":
		it.Body = text
	case text != "":
		it.Title = text
	}
	if o.title != "" {
		it.Title = o.title
	}
	it.Tags = model.NormalizeTags(append(it.Tags, o.tags...))
	if o.collection != "" {
		slug = o.collection
	}
	noEdit := o.noEdit
	if e.stdinPiped && !e.stdinTTY && !noEdit {
		// Text piped on stdin becomes the body, without the editor.
		b, err := io.ReadAll(e.stdin)
		if err != nil {
			return err
		}
		if body := strings.TrimRight(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n"); body != "" {
			it.Body, noEdit = body, true
		}
	}
	if noEdit {
		if err := a.items.Save(ctx, it, slug); err != nil {
			return err
		}
		return e.reportItem(ctx, a, "created", it)
	}
	res, err := a.flow.New(ctx, it, slug)
	if err != nil {
		return err
	}
	if res.Outcome != editflow.Saved {
		fmt.Fprintf(e.stderr, "%s: nothing created\n", res.Outcome)
		return nil
	}
	return e.reportItem(ctx, a, "created", res.Item)
}

// reportItem prints the ID of a created or changed item on stdout (for
// scripts) and a line for the user on stderr; with --json, the item.
func (e *env) reportItem(ctx context.Context, a *app, verb string, it *model.Item) error {
	if e.format == "json" {
		slug, err := a.items.CollectionSlug(ctx, it.CollectionID)
		if err != nil {
			return err
		}
		return writeJSON(e.stdout, toJSON(it, slug))
	}
	fmt.Fprintln(e.stdout, it.ID)
	fmt.Fprintf(e.stderr, "%s %s %q\n", verb, it.Type, it.DisplayTitle())
	return nil
}

type listOpts struct {
	tags        []string
	status      string
	archived    bool
	all         bool
	sort        string
	limit       int
	collection  string
	category    string
	pinnedFirst bool
	view        string // bookmarks: a library view (decision 0119)
}

func (e *env) listCmd(t model.ItemType) *cobra.Command {
	var o listOpts
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   fmt.Sprintf("List %s", many(t)),
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return e.listItems(cmd.Context(), t, o)
		},
	}
	f := cmd.Flags()
	f.StringArrayVar(&o.tags, "tag", nil, "only items with this tag or a child of it (repeatable)")
	statusHelp := "only this status (ideas, projects)"
	switch {
	case model.WebType(t):
		statusHelp = "only " + string(t) + " items in this state: draft, scheduled (published on a later day) or published"
	case t == model.TypeBookmark:
		statusHelp = "only this reading state: unread, reading or read"
	}
	f.StringVar(&o.status, "status", "", statusHelp)
	f.BoolVar(&o.archived, "archived", false, "list archived items instead of active ones")
	f.BoolVar(&o.all, "all", false, "list active and archived items")
	f.StringVar(&o.sort, "sort", "updated", "updated or created (newest first), title (A to Z); updated-asc, created-asc or title-desc the other way round")
	f.BoolVar(&o.pinnedFirst, "pinned-first", false, "list pinned items before the others")
	f.IntVar(&o.limit, "limit", 0, "show at most n items")
	f.StringVar(&o.collection, "collection", "", "only items in this notebook")
	if model.Categorized(t) {
		f.StringVar(&o.category, "category", "", fmt.Sprintf(`only %s in this category or a lower level of it ("Software" includes "Software / Tools")`, many(t)))
		cmd.RegisterFlagCompletionFunc("category", e.completeCategories(t))
	}
	if t == model.TypeBookmark {
		f.StringVar(&o.view, "view", "", "only the bookmarks of a view: unsorted, later, week, duplicates, broken (as checked on this device) or archived")
		cmd.RegisterFlagCompletionFunc("view", cobra.FixedCompletions(bookmarks.Views, cobra.ShellCompDirectiveNoFileComp))
	}
	e.completeTags(cmd)
	e.completeNotebooks(cmd, "collection")
	cmd.RegisterFlagCompletionFunc("sort", cobra.FixedCompletions(store.ItemSorts, cobra.ShellCompDirectiveNoFileComp))
	return cmd
}

func (e *env) listItems(ctx context.Context, t model.ItemType, o listOpts) error {
	a, err := e.open(ctx)
	if err != nil {
		return err
	}
	f := store.ItemFilter{Type: t, Status: o.status, Sort: o.sort, PinnedFirst: o.pinnedFirst, Limit: o.limit, Category: o.category}
	for _, tag := range o.tags {
		f.Tags = append(f.Tags, model.NormalizeTag(tag))
	}
	switch {
	case o.all:
		f.Archived = store.ArchivedInclude
	case o.archived:
		f.Archived = store.ArchivedOnly
	}
	var inView map[string]bool // bookmarks of o.view (decision 0119)
	if o.view != "" {
		if bookmarks.CheckView(o.view) != nil {
			return usagef("--view %q: want %s", o.view, strings.Join(bookmarks.Views, ", "))
		}
		l, err := bookmarks.LoadLibrary(ctx, a.db)
		if err != nil {
			return err
		}
		inView = map[string]bool{}
		for _, r := range l.View(o.view, time.Now()) {
			inView[r.ID] = true
		}
		f.Archived = store.ArchivedInclude // the view decides
		f.Limit = 0                        // applied after the view
	}
	if o.collection != "" {
		c, err := a.db.CollectionBySlug(ctx, model.KindNotebook, o.collection)
		if err != nil {
			return fmt.Errorf("notebook %q: %w", o.collection, err)
		}
		f.CollectionID = c.ID
	}
	list, err := a.db.Items(ctx, f)
	if err != nil {
		return err
	}
	if inView != nil {
		kept := list[:0]
		for _, it := range list {
			if inView[it.ID] && (o.limit == 0 || len(kept) < o.limit) {
				kept = append(kept, it)
			}
		}
		list = kept
	}
	if e.format == "json" {
		out := []itemJSON{}
		for _, it := range list {
			slug, err := a.items.CollectionSlug(ctx, it.CollectionID)
			if err != nil {
				return err
			}
			out = append(out, toJSON(it, slug))
		}
		return writeJSON(e.stdout, out)
	}
	fourth := "STATUS"
	if t == model.TypeNote {
		fourth = "CATEGORY"
	}
	tb := e.newTable("ID", "TITLE", "TAGS", fourth, "UPDATED")
	for _, it := range list {
		title := it.DisplayTitle()
		if it.Pinned {
			title = "* " + title
		}
		if it.Archived && f.Archived != store.ArchivedOnly {
			title += " (archived)"
		}
		id := shortID(it.ID)
		if tb.plain {
			id = it.ID
		} else {
			title = truncate(title, 60)
		}
		tb.row(id, title, strings.Join(it.Tags, " "), statusOf(it), e.formatDate(it.Updated))
	}
	tb.flush()
	return nil
}

func (e *env) showCmd(t model.ItemType) *cobra.Command {
	var raw, render bool
	cmd := &cobra.Command{
		Use:               "show <ref>",
		Short:             fmt.Sprintf("Print a %s as Life Markdown", t),
		Args:              exactArgs(1, "<ref>"),
		ValidArgsFunction: e.completeRefs(t),
		RunE: func(cmd *cobra.Command, args []string) error {
			if raw && render {
				return usagef("--raw and --render cannot be combined")
			}
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			it, err := e.resolve(ctx, a, t, args[0])
			if err != nil {
				return err
			}
			slug, err := a.items.CollectionSlug(ctx, it.CollectionID)
			if err != nil {
				return err
			}
			switch {
			case e.format == "json":
				return writeJSON(e.stdout, toJSON(it, slug))
			case raw:
				if it.Body != "" {
					fmt.Fprintln(e.stdout, it.Body)
				}
				return nil
			case render:
				return e.renderItem(ctx, a, it, slug)
			}
			b, err := doc.Render(it, slug, doc.Options{})
			if err != nil {
				return err
			}
			_, err = e.stdout.Write(b)
			return err
		},
	}
	cmd.Flags().BoolVar(&raw, "raw", false, "print only the Markdown body")
	cmd.Flags().BoolVar(&render, "render", false, "format for the terminal")
	return cmd
}

func (e *env) editCmd(t model.ItemType) *cobra.Command {
	return &cobra.Command{
		Use:               "edit <ref>",
		Short:             fmt.Sprintf("Edit a %s in $EDITOR", t),
		Args:              exactArgs(1, "<ref>"),
		ValidArgsFunction: e.completeRefs(t),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			it, err := e.resolve(ctx, a, t, args[0])
			if err != nil {
				return err
			}
			res, err := a.flow.Edit(ctx, it)
			if err != nil {
				return err
			}
			if res.Outcome != editflow.Saved {
				fmt.Fprintln(e.stderr, res.Outcome)
				return nil
			}
			return e.reportItem(ctx, a, "saved", res.Item)
		},
	}
}

func (e *env) setCmd(t model.ItemType) *cobra.Command {
	return &cobra.Command{
		Use:   "set <ref> key=value…",
		Short: fmt.Sprintf("Change fields of a %s without the editor (status=active, tags+=go, due=)", t),
		Long: `Change fields without opening the editor.

  key=value    set a field; an empty value clears it (due=)
  key+=value   add to tags or links; several values separated by commas
  key-=value   remove from tags or links

Keys are frontmatter names. Unknown keys are kept as extra fields, their value
read as YAML (count=3 is a number, flag=true a bool).`,
		Args:              minArgs(2, "<ref> key=value…"),
		ValidArgsFunction: e.completeRefs(t),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			it, err := e.resolve(ctx, a, t, args[0])
			if err != nil {
				return err
			}
			res, err := items.Apply(it, args[1:])
			if err != nil {
				return err
			}
			if err := a.items.Save(ctx, it, res.Collection); err != nil {
				return err
			}
			return e.reportItem(ctx, a, "saved", it)
		},
	}
}

func (e *env) rmCmd(t model.ItemType) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:               "rm <ref>",
		Short:             fmt.Sprintf("Delete a %s", t),
		Args:              exactArgs(1, "<ref>"),
		ValidArgsFunction: e.completeRefs(t),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			it, err := e.resolve(ctx, a, t, args[0])
			if err != nil {
				return err
			}
			if !yes {
				if !e.stdinTTY {
					return usagef("rm needs --yes when not run from a terminal")
				}
				if !e.confirm(fmt.Sprintf("Delete %s %q?", it.Type, it.DisplayTitle())) {
					fmt.Fprintln(e.stderr, "not deleted")
					return nil
				}
			}
			if err := a.items.Delete(ctx, it.ID); err != nil {
				return err
			}
			fmt.Fprintf(e.stderr, "deleted %s %q\n", it.Type, it.DisplayTitle())
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

func (e *env) archiveCmd(t model.ItemType, archive bool) *cobra.Command {
	use, short := "archive <ref>", fmt.Sprintf("Archive a %s (hidden from default lists)", t)
	if !archive {
		use, short = "unarchive <ref>", fmt.Sprintf("Unarchive a %s", t)
	}
	return &cobra.Command{
		Use:               use,
		Short:             short,
		Args:              exactArgs(1, "<ref>"),
		ValidArgsFunction: e.completeRefs(t),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			it, err := e.resolve(ctx, a, t, args[0])
			if err != nil {
				return err
			}
			changed, err := a.items.SetArchived(ctx, it, archive)
			if err != nil {
				return err
			}
			if !changed {
				fmt.Fprintf(e.stderr, "%s %q is already %s\n", it.Type, it.DisplayTitle(), map[bool]string{true: "archived", false: "active"}[archive])
				return nil
			}
			return e.reportItem(ctx, a, strings.Fields(use)[0]+"d", it)
		},
	}
}

func (e *env) convertCmd(t model.ItemType) *cobra.Command {
	return &cobra.Command{
		Use:   "convert <ref> <new-type>",
		Short: fmt.Sprintf("Change a %s into another type; fields the new type lacks move to extra", t),
		Args:  exactArgs(2, "<ref> <new-type>"),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, s string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 1 {
				var names []string
				for _, n := range model.ItemTypes {
					if n != t {
						names = append(names, string(n))
					}
				}
				return names, cobra.ShellCompDirectiveNoFileComp
			}
			return e.completeRefs(t)(cmd, args, s)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			to, err := model.ParseItemType(args[1])
			if err != nil {
				return usageError{err}
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			it, err := e.resolve(ctx, a, t, args[0])
			if err != nil {
				return err
			}
			if err := items.Convert(it, to); err != nil {
				return err
			}
			if err := a.items.Save(ctx, it, ""); err != nil {
				return err
			}
			return e.reportItem(ctx, a, "converted to", it)
		},
	}
}

func (e *env) promoteCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "promote <ref>",
		Short:             "Create a project from an idea and link both",
		Args:              exactArgs(1, "<ref>"),
		ValidArgsFunction: e.completeRefs(model.TypeIdea),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			idea, err := e.resolve(ctx, a, model.TypeIdea, args[0])
			if err != nil {
				return err
			}
			p, err := a.items.Promote(ctx, idea)
			if err != nil {
				return err
			}
			return e.reportItem(ctx, a, "created", p)
		},
	}
}

func (e *env) makeWorkCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "make-work <ref>",
		Short:             "Create a draft work item for the website from a project, linked to it",
		Args:              exactArgs(1, "<ref>"),
		ValidArgsFunction: e.completeRefs(model.TypeProject),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			p, err := e.resolve(ctx, a, model.TypeProject, args[0])
			if err != nil {
				return err
			}
			w, err := a.items.MakeWork(ctx, p)
			if err != nil {
				return err
			}
			return e.reportItem(ctx, a, "created", w)
		},
	}
}

// articleAddGone is `life article add`, which saved a web page to read
// later until articles became your own writing (decision 0127): it says
// where that went.
func articleAddGone() *cobra.Command {
	return &cobra.Command{
		Use:    "add <url>",
		Short:  "Gone: save a page to read later with life bookmark add --later",
		Hidden: true,
		Args:   cobra.ArbitraryArgs,
		// Any flag of the old command still reaches the hint.
		DisableFlagParsing: true,
		RunE: func(*cobra.Command, []string) error {
			return usagef("articles are your own writing now: save a page to read later with life bookmark add --later <url>, or write one with life article new")
		},
	}
}

var addHelp = map[model.ItemType]string{
	model.TypeBookmark: "Bookmark a URL; a URL already bookmarked is refused",
	model.TypeFeed:     "Add a feed by its address or its site's; a feed already added is refused",
}

// urlAddCmd is `life bookmark|feed add <url>`: a new item of type t with
// its url field set (decision 0112), refused when one of its type has the
// URL already.
func (e *env) urlAddCmd(t model.ItemType) *cobra.Command {
	var o newOpts
	cmd := &cobra.Command{
		Use:   "add <url>",
		Short: addHelp[t],
		Args:  exactArgs(1, "<url>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			it, err := a.items.NewItem(t)
			if err != nil {
				return err
			}
			url := strings.TrimSpace(args[0])
			if f, ok := model.MetaFieldByName(it.Meta, "url"); ok {
				if err := f.Set(url); err != nil {
					return err
				}
			}
			if t == model.TypeFeed && !o.noFetch { // find the feed and its title (decision 0116)
				if err := e.discoverFeed(ctx, it, url); err != nil {
					return err
				}
			}
			if err := a.items.NoDuplicateURL(ctx, it); err != nil {
				return err
			}
			if o.title != "" {
				it.Title = o.title
			}
			if it.Title == "" {
				it.Title = model.URLOf(it.Meta)
			}
			it.Tags = model.NormalizeTags(o.tags)
			save := a.items.Save
			switch t {
			case model.TypeBookmark: // in the notebook bookmarks by default (decision 0114)
				it.Meta.(*model.BookmarkMeta).AddedVia = model.ViaCLI // decision 0119
				if o.later {
					it.Meta.(*model.BookmarkMeta).ReadStatus = model.ReadUnread
				}
				save = func(ctx context.Context, it *model.Item, slug string) error {
					return bookmarks.Save(ctx, a.items, it, slug)
				}
			case model.TypeFeed: // in the notebook feeds by default (decision 0116)
				save = func(ctx context.Context, it *model.Item, slug string) error {
					return feeds.Save(ctx, a.items, it, slug)
				}
			}
			if err := save(ctx, it, o.collection); err != nil {
				return err
			}
			return e.reportItem(ctx, a, "created", it)
		},
	}
	cmd.Flags().StringVar(&o.title, "title", "", "title (default: the URL; a feed's own title for feeds)")
	if t == model.TypeFeed {
		cmd.Flags().BoolVar(&o.noFetch, "no-fetch", false, "add the URL as given, without finding the feed or its title")
	}
	if t == model.TypeBookmark {
		cmd.Flags().BoolVar(&o.later, "later", false, "put it on the read-later list (read_status unread)")
	}
	cmd.Flags().StringArrayVar(&o.tags, "tag", nil, "add a tag (repeatable)")
	cmd.Flags().StringVar(&o.collection, "collection", "", "notebook slug")
	e.completeTags(cmd)
	e.completeNotebooks(cmd, "collection")
	return cmd
}

// categoriesCmd lists the categories of items of type t with their counts
// (decisions 0041, 0080).
func (e *env) categoriesCmd(t model.ItemType) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "categories",
		Short: fmt.Sprintf("List the categories of %s, with how many each has; manage them", many(t)),
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := e.open(cmd.Context())
			if err != nil {
				return err
			}
			cats, err := a.db.Categories(cmd.Context(), t)
			if err != nil {
				return err
			}
			if e.format == "json" {
				return writeJSON(e.stdout, cats)
			}
			tb := e.newTable("CATEGORY", strings.ToUpper(string(t))+"S")
			for _, c := range cats {
				tb.row(c.Category, strconv.Itoa(c.Count))
			}
			tb.flush()
			return nil
		},
	}
	cmd.AddCommand(e.categoryTreeCmd(t), e.categoryAddCmd(t), e.categoryMvCmd(t), e.categoryRmCmd(t))
	return cmd
}

// categoryTreeCmd shows the category tree of type t (decision 0081).
func (e *env) categoryTreeCmd(t model.ItemType) *cobra.Command {
	return &cobra.Command{
		Use:   "tree",
		Short: fmt.Sprintf("Show the categories of %s as a tree, with how many each holds, lower levels included", many(t)),
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := e.open(cmd.Context())
			if err != nil {
				return err
			}
			tree, err := a.items.Categories(cmd.Context(), t)
			if err != nil {
				return err
			}
			if e.format == "json" {
				return writeJSON(e.stdout, tree)
			}
			tb := e.newTable("CATEGORY", strings.ToUpper(string(t))+"S")
			var walk func(ns []*items.CategoryNode, depth int)
			walk = func(ns []*items.CategoryNode, depth int) {
				for _, n := range ns {
					count := strconv.Itoa(n.Total)
					if n.Empty {
						count += " (empty)"
					}
					tb.row(strings.Repeat("  ", depth)+n.Name, count)
					walk(n.Children, depth+1)
				}
			}
			walk(tree, 0)
			tb.flush()
			return nil
		},
	}
}

func (e *env) categoryAddCmd(t model.ItemType) *cobra.Command {
	return &cobra.Command{
		Use:   "add <category>",
		Short: fmt.Sprintf("Make an empty %s category, kept on this device until a %s has it", t, t),
		Args:  exactArgs(1, "<category>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := e.open(cmd.Context())
			if err != nil {
				return err
			}
			added, err := a.items.AddCategory(cmd.Context(), t, args[0])
			if err != nil {
				return err
			}
			c := model.NormalizeCategory(args[0])
			if !added {
				fmt.Fprintf(e.stderr, "category %q exists already\n", c)
			} else {
				fmt.Fprintf(e.stderr, "added category %q\n", c)
			}
			return nil
		},
		ValidArgsFunction: cobra.NoFileCompletions,
	}
}

// categoryResult is the JSON output of mv and rm.
type categoryResult struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Items int    `json:"items"`
}

func (e *env) categoryDone(verb string, t model.ItemType, r categoryResult) error {
	if e.format == "json" {
		return writeJSON(e.stdout, r)
	}
	noun := many(t)
	if r.Items == 1 {
		noun = string(t)
	}
	to := fmt.Sprintf("%q", r.To)
	if r.To == "" {
		to = "no category"
	}
	fmt.Fprintf(e.stderr, "%s category %q: %d %s now in %s\n", verb, r.From, r.Items, noun, to)
	return nil
}

func (e *env) categoryMvCmd(t model.ItemType) *cobra.Command {
	return &cobra.Command{
		Use:   "mv <category> <new>",
		Short: fmt.Sprintf("Rename or move a %s category and its lower levels; an existing category is merged into", t),
		Long: fmt.Sprintf(`Rename or move a %[1]s category, with its lower levels. Every %[1]s in it or below
it gets the new category, in one change that syncs like an edit:

  life %[1]s categories mv Home House            Home / Garden becomes House / Garden
  life %[1]s categories mv "Home / Garden" Garden  moves Garden to the top`, t),
		Args: exactArgs(2, "<category> <new>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := e.open(cmd.Context())
			if err != nil {
				return err
			}
			n, err := a.items.MoveCategory(cmd.Context(), t, args[0], args[1])
			if err != nil {
				return err
			}
			return e.categoryDone("moved", t, categoryResult{model.NormalizeCategory(args[0]), model.NormalizeCategory(args[1]), n})
		},
		ValidArgsFunction: e.completeCategoryArgs(t, 2),
	}
}

func (e *env) categoryRmCmd(t model.ItemType) *cobra.Command {
	var to string
	var none bool
	cmd := &cobra.Command{
		Use:   "rm <category>",
		Short: fmt.Sprintf("Remove a %s category: its %s go to the category above (or --to, --none)", t, many(t)),
		Long: fmt.Sprintf(`Remove a %[1]s category. No %[1]s is deleted: the %[1]ss in it go to the category
above it, to the category given with --to, or to no category with --none, and its lower levels
move up with them:

  life %[1]s categories rm "Home / Garden"     Home / Garden / Tools becomes Home / Tools
  life %[1]s categories rm Home --none         Home / Garden becomes Garden`, t),
		Args: exactArgs(1, "<category>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			c := model.NormalizeCategory(args[0])
			dest := model.CategoryParent(c)
			switch {
			case none && to != "":
				return usagef("--to and --none go apart")
			case none:
				dest = ""
			case to != "":
				dest = model.NormalizeCategory(to)
				if dest == "" {
					return usagef("--to: empty category; use --none for no category")
				}
			}
			a, err := e.open(cmd.Context())
			if err != nil {
				return err
			}
			n, err := a.items.RemoveCategory(cmd.Context(), t, c, dest)
			if err != nil {
				return err
			}
			return e.categoryDone("removed", t, categoryResult{c, dest, n})
		},
		ValidArgsFunction: e.completeCategoryArgs(t, 1),
	}
	cmd.Flags().StringVar(&to, "to", "", "category the items go to (default: the one above)")
	cmd.Flags().BoolVar(&none, "none", false, "leave the items without a category")
	_ = cmd.RegisterFlagCompletionFunc("to", e.completeCategoryArgs(t, 1))
	return cmd
}

// completeCategoryArgs offers every category of type t in the tree,
// implied levels and empty categories included, for the first n arguments.
func (e *env) completeCategoryArgs(t model.ItemType, n int) completeFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		a, err := e.open(cmd.Context())
		if err != nil || len(args) >= n {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		tree, _ := a.items.Categories(cmd.Context(), t)
		var out []string
		var walk func(ns []*items.CategoryNode)
		walk = func(ns []*items.CategoryNode) {
			for _, n := range ns {
				out = append(out, n.Path)
				walk(n.Children)
			}
		}
		walk(tree)
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}

// completeCategories offers the categories of items of type t.
func (e *env) completeCategories(t model.ItemType) completeFunc {
	return func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		a, err := e.open(cmd.Context())
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		cats, _ := a.db.Categories(cmd.Context(), t)
		var out []string
		for _, c := range cats {
			out = append(out, c.Category)
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}
