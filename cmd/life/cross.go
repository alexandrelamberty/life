package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"life/core/davdoc"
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
		Long: `Search titles, bodies and tags of all items, and the summaries,
descriptions and categories of events, tasks and journal entries, and the
names, e-mails and phone numbers of contacts.

Free text is matched with diacritics removed (ete finds été). Use "a phrase"
in quotes and prefix* queries. Filters narrow the results:

  type:idea  tag:dev  status:active  is:archived  is:pinned
  before:2026-01-01  after:2025-06-01  in:<notebook>

type: also takes event, task, journal and contact; tag: matches their
categories. status:, is: and in: apply to items only. Archived items are
left out unless is:archived is given.`,
		Args: minArgs(1, "<query>…"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			q, err := search.Parse(strings.Join(args, " "))
			if err != nil {
				return err
			}
			for _, t := range types {
				if err := q.AddType(t); err != nil {
					return usageError{err}
				}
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
	cmd.Flags().StringArrayVar(&types, "type", nil, "only this item type, or event, task, journal, contact (repeatable)")
	cmd.Flags().StringArrayVar(&tags, "tag", nil, "only items with this tag (repeatable)")
	cmd.Flags().IntVar(&limit, "limit", 50, "show at most n results (0 = all)")
	e.completeTags(cmd)
	cmd.RegisterFlagCompletionFunc("type", func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		var out []string
		for _, t := range model.ItemTypes {
			out = append(out, string(t))
		}
		return append(out, search.DavKinds...), cobra.ShellCompDirectiveNoFileComp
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

// linkTarget is what `life links` shows links of: an item, or an event,
// task, journal entry or contact (by ID or ID prefix).
type linkTarget struct {
	id  string
	ref string // what links to it point at
}

func (e *env) linkTarget(ctx context.Context, a *app, ref string) (linkTarget, error) {
	it, err := e.resolve(ctx, a, "", ref)
	if err == nil {
		return linkTarget{it.ID, it.ID}, nil
	}
	if !errors.Is(err, store.ErrNotFound) || len(ref) < 4 {
		return linkTarget{}, err
	}
	objs, ferr := a.db.FindDav(ctx, store.DavFilter{IDPrefix: strings.ToUpper(ref), Limit: 2})
	if ferr != nil || len(objs) != 1 {
		return linkTarget{}, err
	}
	o := objs[0]
	c, cerr := a.db.Collection(ctx, o.CollectionID)
	if cerr != nil {
		return linkTarget{}, cerr
	}
	return linkTarget{o.ID, model.Ref{Kind: c.Kind, Slug: c.Slug, UID: o.UID}.String()}, nil
}

// davByRef finds the object a dav: ref points at.
func davByRef(ctx context.Context, a *app, r model.Ref) (*model.DavObject, error) {
	c, err := a.db.CollectionBySlug(ctx, r.Kind, r.Slug)
	if err != nil {
		return nil, err
	}
	objs, err := a.db.FindDav(ctx, store.DavFilter{CollectionID: c.ID, UID: r.UID, Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(objs) == 0 {
		return nil, store.ErrNotFound
	}
	return objs[0], nil
}

func (e *env) linksCommand() *cobra.Command {
	return &cobra.Command{
		Use:               "links <ref>",
		Short:             "Outgoing links and backlinks of an item, event, task, journal entry or contact",
		Args:              exactArgs(1, "<ref>"),
		ValidArgsFunction: e.completeRefs(""),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			target, err := e.linkTarget(ctx, a, args[0])
			if err != nil {
				return err
			}
			out, err := a.db.Outgoing(ctx, target.id)
			if err != nil {
				return err
			}
			in, err := a.db.Backlinks(ctx, target.ref)
			if err != nil {
				return err
			}
			rows := []linkRow{}
			for _, l := range out {
				r := linkRow{Direction: "out", Kind: l.Kind, Ref: l.Dst}
				ref, perr := model.ParseRef(l.Dst)
				switch {
				case perr != nil:
					r.Missing = true
				case !ref.IsDav():
					if dst, err := a.db.Item(ctx, ref.ItemID); err == nil {
						r.Title = dst.DisplayTitle()
					} else {
						r.Missing = true
					}
				default:
					if o, err := davByRef(ctx, a, ref); err == nil {
						r.Title = davTitle(o)
					} else {
						r.Missing = true
					}
				}
				rows = append(rows, r)
			}
			for _, l := range in {
				r := linkRow{Direction: "in", Kind: l.Kind, Ref: l.Src}
				if src, err := a.db.Item(ctx, l.Src); err == nil {
					r.Title = src.DisplayTitle()
				} else if o, err := a.db.DavByID(ctx, l.Src); err == nil {
					r.Title = davTitle(o)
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

// kindArg reads --kind for collections ("" = any).
func kindArg(s string) (model.CollectionKind, error) {
	switch strings.ToLower(s) {
	case "":
		return "", nil
	case "notebook", "notebooks":
		return model.KindNotebook, nil
	case "calendar", "calendars":
		return model.KindCalendar, nil
	case "addressbook", "addressbooks", "address-book":
		return model.KindAddressbook, nil
	}
	return "", usagef("--kind %q: want notebook, calendar or addressbook", s)
}

// findCollection finds a live collection by slug, of kind or of any kind
// when that is unique.
func (e *env) findCollection(cmd *cobra.Command, a *app, slug string, kind model.CollectionKind) (*model.Collection, error) {
	cs, err := a.db.Collections(cmd.Context(), kind)
	if err != nil {
		return nil, err
	}
	var found []*model.Collection
	for _, c := range cs {
		if c.Slug == slug {
			found = append(found, c)
		}
	}
	switch len(found) {
	case 0:
		what := "collection"
		if kind != "" {
			what = string(kind)
		}
		return nil, fmt.Errorf("%s %q: %w", what, slug, store.ErrNotFound)
	case 1:
		return found[0], nil
	}
	return nil, usagef("a notebook, calendar or address book is called %q; choose one with --kind", slug)
}

// countIn counts the items (notebook) or objects of a collection.
func countIn(cmd *cobra.Command, a *app, c *model.Collection) (int, error) {
	if c.Kind == model.KindNotebook {
		list, err := a.db.Items(cmd.Context(), store.ItemFilter{CollectionID: c.ID, Archived: store.ArchivedInclude})
		return len(list), err
	}
	list, err := a.db.FindDav(cmd.Context(), store.DavFilter{CollectionID: c.ID})
	return len(list), err
}

var componentNames = map[string]model.Component{"event": model.CompEvent, "events": model.CompEvent,
	"task": model.CompTodo, "tasks": model.CompTodo, "journal": model.CompJournal}

func (e *env) collectionsCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "collections",
		Aliases: []string{"collection"},
		Short:   "Notebooks, calendars and address books",
		Args:    noArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	var listKind string
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List collections",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			kind, err := kindArg(listKind)
			if err != nil {
				return err
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			cs, err := a.db.Collections(ctx, kind)
			if err != nil {
				return err
			}
			type row struct {
				*model.Collection
				Items int `json:"items"` // items of a notebook, objects of a calendar or address book
			}
			rows := []row{}
			for _, c := range cs {
				n, err := countIn(cmd, a, c)
				if err != nil {
					return err
				}
				rows = append(rows, row{c, n})
			}
			if e.format == "json" {
				return writeJSON(e.stdout, rows)
			}
			tb := e.newTable("KIND", "SLUG", "NAME", "ITEMS", "HOLDS")
			for _, r := range rows {
				holds := ""
				if r.Kind == model.KindCalendar {
					var names []string
					for _, comp := range r.Components {
						names = append(names, noun[davdoc.KindOf(comp)])
					}
					holds = strings.Join(names, ", ")
				}
				tb.row(string(r.Kind), r.Slug, r.DisplayName, strconv.Itoa(r.Items), holds)
			}
			tb.flush()
			return nil
		},
	}
	listCmd.Flags().StringVar(&listKind, "kind", "", "only notebook, calendar or addressbook")
	cmd.AddCommand(listCmd)

	var name, desc, color, newKind string
	var comps []string
	newCmd := &cobra.Command{
		Use:   "new <slug>",
		Short: "Create a notebook (or --kind calendar, --kind addressbook)",
		Args:  exactArgs(1, "<slug>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			kind, err := kindArg(newKind)
			if err != nil {
				return err
			}
			if kind == "" {
				kind = model.KindNotebook
			}
			var components []model.Component
			if len(comps) > 0 && kind != model.KindCalendar {
				return usagef("--components is for calendars")
			}
			for _, part := range comps {
				for _, n := range strings.Split(part, ",") {
					c, ok := componentNames[strings.ToLower(strings.TrimSpace(n))]
					if !ok {
						return usagef("--components %q: want event, task or journal", n)
					}
					if !slices.Contains(components, c) {
						components = append(components, c)
					}
				}
			}
			if kind == model.KindCalendar && len(components) == 0 {
				components = []model.Component{model.CompEvent, model.CompTodo, model.CompJournal}
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			now := model.Now()
			if e.now != nil {
				now = e.now()
			}
			c := &model.Collection{ID: model.NewID(), Kind: kind, Slug: args[0], DisplayName: name,
				Description: desc, Color: color, Components: components, Created: now, Updated: now}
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
			fmt.Fprintf(e.stderr, "created %s %q\n", kind, c.Slug)
			return nil
		},
	}
	newCmd.Flags().StringVar(&name, "name", "", "display name (default: the slug)")
	newCmd.Flags().StringVar(&desc, "description", "", "description")
	newCmd.Flags().StringVar(&color, "color", "", "colour as #RRGGBB")
	newCmd.Flags().StringVar(&newKind, "kind", "notebook", "notebook, calendar or addressbook")
	newCmd.Flags().StringSliceVar(&comps, "components", nil, "what a calendar holds: event, task, journal (default all three)")
	cmd.AddCommand(newCmd)

	slugArgs := func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		if len(args) == 0 {
			return e.collectionSlugs(cmd, ""), cobra.ShellCompDirectiveNoFileComp
		}
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var newName, renameKind string
	renameCmd := &cobra.Command{
		Use:               "rename <slug> <new-slug>",
		Short:             "Rename a collection (its contents move with it)",
		Args:              exactArgs(2, "<slug> <new-slug>"),
		ValidArgsFunction: slugArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			kind, err := kindArg(renameKind)
			if err != nil {
				return err
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			c, err := e.findCollection(cmd, a, args[0], kind)
			if err != nil {
				return err
			}
			if c.DisplayName == c.Slug {
				c.DisplayName = args[1]
			}
			if newName != "" {
				c.DisplayName = newName
			}
			c.Slug = args[1]
			c.Updated = model.Now()
			err = a.db.Update(ctx, func(tx *store.Tx) error { return tx.PutCollection(c) })
			if errors.Is(err, store.ErrSlugTaken) {
				return &model.ValidationError{Field: "slug", Msg: err.Error()}
			}
			if err != nil {
				return err
			}
			d := a.cfg.Config.Defaults
			for key, v := range map[string]string{"notebook": d.Notebook, "calendar": d.Calendar,
				"task_list": d.TaskList, "journal": d.Journal, "addressbook": d.Addressbook} {
				k := model.KindCalendar
				switch key {
				case "notebook":
					k = model.KindNotebook
				case "addressbook":
					k = model.KindAddressbook
				}
				if v == args[0] && k == c.Kind {
					fmt.Fprintf(e.stderr, "life: note: %q is still defaults.%s in %s; change it to %q\n",
						args[0], key, a.cfg.File, args[1])
				}
			}
			fmt.Fprintf(e.stderr, "renamed %s %q to %q\n", c.Kind, args[0], args[1])
			return nil
		},
	}
	renameCmd.Flags().StringVar(&newName, "name", "", "new display name")
	renameCmd.Flags().StringVar(&renameKind, "kind", "", "notebook, calendar or addressbook, when several have the slug")
	cmd.AddCommand(renameCmd)

	var rmKind string
	rmCmd := &cobra.Command{
		Use:               "rm <slug>",
		Short:             "Delete an empty collection",
		Args:              exactArgs(1, "<slug>"),
		ValidArgsFunction: slugArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			kind, err := kindArg(rmKind)
			if err != nil {
				return err
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			c, err := e.findCollection(cmd, a, args[0], kind)
			if err != nil {
				return err
			}
			err = a.db.Update(ctx, func(tx *store.Tx) error { return tx.DeleteCollection(c.ID, model.Now()) })
			if errors.Is(err, store.ErrNotEmpty) {
				if c.Kind == model.KindNotebook {
					return fmt.Errorf("%w; move or delete its items first (life <type> set <ref> collection=<other>)", err)
				}
				key := "calendar"
				if c.Kind == model.KindAddressbook {
					key = "addressbook"
				}
				return fmt.Errorf("%w; delete its entries, or move them by changing `%s:` in `life <cal|task|journal|contact> edit`", err, key)
			}
			if err != nil {
				return err
			}
			fmt.Fprintf(e.stderr, "deleted %s %q\n", c.Kind, c.Slug)
			return nil
		},
	}
	rmCmd.Flags().StringVar(&rmKind, "kind", "", "notebook, calendar or addressbook, when several have the slug")
	cmd.AddCommand(rmCmd)
	return cmd
}
