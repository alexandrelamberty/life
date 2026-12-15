package main

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"life/core/doc"
	"life/core/editflow"
	"life/core/items"
	"life/core/model"
	"life/core/store"
)

var typeHelp = map[model.ItemType]string{
	model.TypeMemo:    "Quick captures; `life memo \"text\"` saves one in one line",
	model.TypeNote:    "Long-lived reference notes",
	model.TypeProject: "Projects that group notes and ideas",
	model.TypeIdea:    "Ideas with a lifecycle (seed → growing → ready → done)",
	model.TypeArticle: "Saved or written articles",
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
		e.archiveCmd(t, true), e.archiveCmd(t, false), e.convertCmd(t), e.attachCmd(t), e.attachmentsCmd(t),
		e.publishCmd(t, true), e.publishCmd(t, false))
	if model.Categorized(t) {
		cmd.AddCommand(e.categoriesCmd(t))
	}
	switch t {
	case model.TypeNote:
	case model.TypeIdea:
		cmd.AddCommand(e.promoteCmd())
	case model.TypeArticle:
		cmd.AddCommand(e.articleAddCmd())
	}
	return cmd
}

type newOpts struct {
	tags       []string
	collection string
	noEdit     bool
	title      string // article add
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
}

func (e *env) listCmd(t model.ItemType) *cobra.Command {
	var o listOpts
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   fmt.Sprintf("List %ss", t),
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return e.listItems(cmd.Context(), t, o)
		},
	}
	f := cmd.Flags()
	f.StringArrayVar(&o.tags, "tag", nil, "only items with this tag or a child of it (repeatable)")
	f.StringVar(&o.status, "status", "", "only this status (ideas, projects) or read status (articles)")
	f.BoolVar(&o.archived, "archived", false, "list archived items instead of active ones")
	f.BoolVar(&o.all, "all", false, "list active and archived items")
	f.StringVar(&o.sort, "sort", "updated", "updated or created (newest first), title (A to Z); updated-asc, created-asc or title-desc the other way round")
	f.BoolVar(&o.pinnedFirst, "pinned-first", false, "list pinned items before the others")
	f.IntVar(&o.limit, "limit", 0, "show at most n items")
	f.StringVar(&o.collection, "collection", "", "only items in this notebook")
	if model.Categorized(t) {
		f.StringVar(&o.category, "category", "", fmt.Sprintf(`only %ss in this category or a lower level of it ("Software" includes "Software / Tools")`, t))
		cmd.RegisterFlagCompletionFunc("category", e.completeCategories(t))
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

func (e *env) articleAddCmd() *cobra.Command {
	var o newOpts
	cmd := &cobra.Command{
		Use:   "add <url>",
		Short: "Save an article by URL (fetching its content is a later feature)",
		Args:  exactArgs(1, "<url>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			it, err := a.items.NewItem(model.TypeArticle)
			if err != nil {
				return err
			}
			m := it.Meta.(*model.ArticleMeta)
			m.URL = args[0]
			it.Title = o.title
			if it.Title == "" {
				it.Title = args[0]
			}
			it.Tags = model.NormalizeTags(o.tags)
			if err := a.items.Save(ctx, it, o.collection); err != nil {
				return err
			}
			return e.reportItem(ctx, a, "created", it)
		},
	}
	cmd.Flags().StringVar(&o.title, "title", "", "title (default: the URL)")
	cmd.Flags().StringArrayVar(&o.tags, "tag", nil, "add a tag (repeatable)")
	cmd.Flags().StringVar(&o.collection, "collection", "", "notebook slug")
	e.completeTags(cmd)
	e.completeNotebooks(cmd, "collection")
	return cmd
}

// categoriesCmd lists the categories of items of type t with their counts
// (decisions 0041, 0080).
func (e *env) categoriesCmd(t model.ItemType) *cobra.Command {
	return &cobra.Command{
		Use:   "categories",
		Short: fmt.Sprintf("List the categories of %ss, with how many %ss each has", t, t),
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
