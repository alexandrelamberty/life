package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"life/core/model"
	"life/core/search"
	"life/core/store"
)

func (e *env) searchCommand() *cobra.Command {
	var types, tags []string
	var limit int
	cmd := &cobra.Command{
		Use:   "search <query>…",
		Short: "Full-text search (filters: type: tag: status: is:archived is:pinned before: after: in:)",
		Long: `Search titles, bodies and tags of all items.

Free text is matched with diacritics removed (ete finds été). Use "a phrase"
in quotes and prefix* queries. Filters narrow the results:

  type:idea  tag:dev  status:active  is:archived  is:pinned
  before:2026-01-01  after:2025-06-01  in:<notebook>

Archived items are left out unless is:archived is given.`,
		Args: minArgs(1, "<query>…"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			q, err := search.Parse(strings.Join(args, " "))
			if err != nil {
				return err
			}
			for _, t := range types {
				typ, err := model.ParseItemType(t)
				if err != nil {
					return usageError{err}
				}
				q.Types = append(q.Types, typ)
			}
			for _, t := range tags {
				q.Tags = append(q.Tags, model.NormalizeTag(t))
			}
			q.Limit = limit
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			res, err := search.Run(ctx, a.db, q)
			if err != nil {
				return err
			}
			if e.format == "json" {
				return writeJSON(e.stdout, res)
			}
			tb := e.newTable("ID", "TYPE", "TITLE", "MATCH")
			for _, r := range res {
				id, title, snip := shortID(r.Ref), truncate(r.Title, 50), truncate(r.Snippet, 60)
				if tb.plain {
					id, title, snip = r.Ref, r.Title, r.Snippet
				}
				tb.row(id, r.Kind, title, snip)
			}
			tb.flush()
			return nil
		},
	}
	cmd.Flags().StringArrayVar(&types, "type", nil, "only this item type (repeatable)")
	cmd.Flags().StringArrayVar(&tags, "tag", nil, "only items with this tag (repeatable)")
	cmd.Flags().IntVar(&limit, "limit", 50, "show at most n results (0 = all)")
	e.completeTags(cmd)
	cmd.RegisterFlagCompletionFunc("type", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		var out []string
		for _, t := range model.ItemTypes {
			out = append(out, string(t))
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	})
	return cmd
}

type linkRow struct {
	Direction string `json:"direction"` // out | in
	Kind      string `json:"kind"`
	Ref       string `json:"ref"`
	Title     string `json:"title"`
	Missing   bool   `json:"missing"`
}

func (e *env) linksCommand() *cobra.Command {
	return &cobra.Command{
		Use:               "links <ref>",
		Short:             "Outgoing links and backlinks of an item",
		Args:              exactArgs(1, "<ref>"),
		ValidArgsFunction: e.completeRefs(""),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			it, err := e.resolve(ctx, a, "", args[0])
			if err != nil {
				return err
			}
			out, err := a.db.Outgoing(ctx, it.ID)
			if err != nil {
				return err
			}
			in, err := a.db.Backlinks(ctx, it.ID)
			if err != nil {
				return err
			}
			rows := []linkRow{}
			for _, l := range out {
				r := linkRow{Direction: "out", Kind: l.Kind, Ref: l.Dst}
				ref, perr := model.ParseRef(l.Dst)
				switch {
				case perr == nil && !ref.IsDav():
					if dst, err := a.db.Item(ctx, ref.ItemID); err == nil {
						r.Title = dst.DisplayTitle()
					} else {
						r.Missing = true
					}
				default:
					r.Title = "(calendar or contact; shown from M4)"
				}
				rows = append(rows, r)
			}
			for _, l := range in {
				r := linkRow{Direction: "in", Kind: l.Kind, Ref: l.Src}
				if src, err := a.db.Item(ctx, l.Src); err == nil {
					r.Title = src.DisplayTitle()
				}
				rows = append(rows, r)
			}
			if e.format == "json" {
				return writeJSON(e.stdout, rows)
			}
			tb := e.newTable("DIR", "KIND", "REF", "TITLE")
			for _, r := range rows {
				dir := map[string]string{"out": "→", "in": "←"}[r.Direction]
				if tb.plain {
					dir = r.Direction
				}
				title := r.Title
				if r.Missing {
					title = "(missing: deleted or not synced yet)"
				}
				ref := r.Ref
				if !tb.plain && model.IsID(ref) {
					ref = shortID(ref)
				}
				tb.row(dir, r.Kind, ref, title)
			}
			tb.flush()
			return nil
		},
	}
}

func (e *env) tagsCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "tags",
		Short: "List tags with the number of items that carry them",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := e.open(cmd.Context())
			if err != nil {
				return err
			}
			tags, err := a.db.Tags(cmd.Context())
			if err != nil {
				return err
			}
			if e.format == "json" {
				return writeJSON(e.stdout, tags)
			}
			tb := e.newTable("TAG", "ITEMS")
			for _, t := range tags {
				tb.row(t.Tag, strconv.Itoa(t.Count))
			}
			tb.flush()
			return nil
		},
	}
}

func (e *env) collectionsCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "collections",
		Aliases: []string{"collection"},
		Short:   "Notebooks (calendars and address books arrive in M4)",
		Args:    noArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List collections",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			cs, err := a.db.Collections(ctx, "")
			if err != nil {
				return err
			}
			type row struct {
				*model.Collection
				Items int `json:"items"`
			}
			rows := []row{}
			for _, c := range cs {
				n := 0
				if c.Kind == model.KindNotebook {
					list, err := a.db.Items(ctx, store.ItemFilter{CollectionID: c.ID, Archived: store.ArchivedInclude})
					if err != nil {
						return err
					}
					n = len(list)
				}
				rows = append(rows, row{c, n})
			}
			if e.format == "json" {
				return writeJSON(e.stdout, rows)
			}
			tb := e.newTable("KIND", "SLUG", "NAME", "ITEMS")
			for _, r := range rows {
				tb.row(string(r.Kind), r.Slug, r.DisplayName, strconv.Itoa(r.Items))
			}
			tb.flush()
			return nil
		},
	})

	var name, desc, color string
	newCmd := &cobra.Command{
		Use:   "new <slug>",
		Short: "Create a notebook",
		Args:  exactArgs(1, "<slug>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			now := model.Now()
			if e.now != nil {
				now = e.now()
			}
			c := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: args[0], DisplayName: name,
				Description: desc, Color: color, Created: now, Updated: now}
			if c.DisplayName == "" {
				c.DisplayName = args[0]
			}
			err = a.db.Update(ctx, func(tx *store.Tx) error { return tx.PutCollection(c) })
			if errors.Is(err, store.ErrSlugTaken) {
				return &model.ValidationError{Field: "slug", Msg: err.Error()}
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(e.stderr, "created notebook %q\n", c.Slug)
			return nil
		},
	}
	newCmd.Flags().StringVar(&name, "name", "", "display name (default: the slug)")
	newCmd.Flags().StringVar(&desc, "description", "", "description")
	newCmd.Flags().StringVar(&color, "color", "", "colour as #RRGGBB")
	cmd.AddCommand(newCmd)

	var newName string
	renameCmd := &cobra.Command{
		Use:   "rename <slug> <new-slug>",
		Short: "Rename a notebook (its items move with it)",
		Args:  exactArgs(2, "<slug> <new-slug>"),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return e.notebookSlugs(cmd), cobra.ShellCompDirectiveNoFileComp
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			err = a.db.Update(ctx, func(tx *store.Tx) error {
				c, err := tx.CollectionBySlug(model.KindNotebook, args[0])
				if err != nil {
					return fmt.Errorf("notebook %q: %w", args[0], err)
				}
				if c.DisplayName == c.Slug {
					c.DisplayName = args[1]
				}
				if newName != "" {
					c.DisplayName = newName
				}
				c.Slug = args[1]
				c.Updated = model.Now()
				return tx.PutCollection(c)
			})
			if errors.Is(err, store.ErrSlugTaken) {
				return &model.ValidationError{Field: "slug", Msg: err.Error()}
			}
			if err != nil {
				return err
			}
			if a.cfg.Config.Defaults.Notebook == args[0] {
				fmt.Fprintf(e.stderr, "life: note: %q is still the default notebook in %s; a new %q will be created on next use unless you change defaults.notebook\n",
					args[0], a.cfg.File, args[0])
			}
			fmt.Fprintf(e.stderr, "renamed notebook %q to %q\n", args[0], args[1])
			return nil
		},
	}
	renameCmd.Flags().StringVar(&newName, "name", "", "new display name")
	cmd.AddCommand(renameCmd)

	cmd.AddCommand(&cobra.Command{
		Use:   "rm <slug>",
		Short: "Delete an empty notebook",
		Args:  exactArgs(1, "<slug>"),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return e.notebookSlugs(cmd), cobra.ShellCompDirectiveNoFileComp
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			err = a.db.Update(ctx, func(tx *store.Tx) error {
				c, err := tx.CollectionBySlug(model.KindNotebook, args[0])
				if err != nil {
					return fmt.Errorf("notebook %q: %w", args[0], err)
				}
				return tx.DeleteCollection(c.ID, model.Now())
			})
			if errors.Is(err, store.ErrNotEmpty) {
				return fmt.Errorf("%w; move or delete its items first (life <type> set <ref> collection=<other>)", err)
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(e.stderr, "deleted notebook %q\n", args[0])
			return nil
		},
	})
	return cmd
}
