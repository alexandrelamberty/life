package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"life/core/collections"
	"life/core/model"
)

// componentsArg reads --components: event, task, journal, comma-separated
// or repeated.
func componentsArg(parts []string) ([]model.Component, error) {
	var out []model.Component
	for _, part := range parts {
		for _, n := range strings.Split(part, ",") {
			c, ok := componentNames[strings.ToLower(strings.TrimSpace(n))]
			if !ok {
				return nil, usagef("--components %q: want event, task or journal", n)
			}
			if !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	return out, nil
}

// sourceText describes where a default comes from.
var sourceText = map[collections.Source]string{collections.FromConfig: "config.toml",
	collections.FromStored: "this device", collections.FromOnly: "the only one"}

// defaultCommand is `life collections default` (decision 0033).
func (e *env) defaultCommand(slugArgs cobra.CompletionFunc) *cobra.Command {
	var forList []string
	var clear bool
	var kindFlag string
	cmd := &cobra.Command{
		Use:   "default [<slug>] [--for event,task,journal,contact,notebook]",
		Short: "Show or set the default collections of this device",
		Long: `Without arguments, show the collection new items, events, tasks, journal entries
and contacts go to when a command names none, and where that choice comes from.

With a slug, make that collection the default for the purposes given with --for
(a calendar can serve events, tasks and journal entries; a notebook and an
address book need no --for). --clear removes this device's default for --for.

The defaults are kept in the database, so the desktop app on this machine uses
them too. A default set in config.toml's [defaults] wins over them.`,
		Args:              maxArgs(1, "[<slug>]"),
		ValidArgsFunction: slugArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			var purposes []collections.Purpose
			for _, part := range forList {
				for _, s := range strings.Split(part, ",") {
					p, err := collections.ParsePurpose(s)
					if err != nil {
						return usageError{err}
					}
					purposes = append(purposes, p)
				}
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			cs := a.c.Collections
			switch {
			case clear && len(args) > 0:
				return usagef("--clear takes no slug")
			case clear:
				if len(purposes) == 0 {
					return usagef("--clear needs --for")
				}
				for _, p := range purposes {
					if err := cs.SetDefault(ctx, p, ""); err != nil {
						return err
					}
				}
				fmt.Fprintf(e.stderr, "cleared the default for %s\n", joinPurposes(purposes))
				return e.printDefaults(cmd, a)
			case len(args) == 0:
				if len(purposes) > 0 {
					return usagef("--for needs a slug (or --clear)")
				}
				return e.printDefaults(cmd, a)
			}
			kind, err := kindArg(kindFlag)
			if err != nil {
				return err
			}
			if kind == "" && len(purposes) > 0 {
				kind = purposes[0].Kind()
			}
			c, err := e.findCollection(cmd, a, args[0], kind)
			if err != nil {
				return err
			}
			if len(purposes) == 0 {
				switch c.Kind {
				case model.KindNotebook:
					purposes = []collections.Purpose{collections.Notebook}
				case model.KindAddressbook:
					purposes = []collections.Purpose{collections.Contact}
				default:
					return usagef("%q is a calendar: say what it is the default for with --for event, task or journal", c.Slug)
				}
			}
			for _, p := range purposes {
				if err := cs.SetDefault(ctx, p, c.ID); err != nil {
					return err
				}
				if slug := cs.Config[p]; slug != "" {
					fmt.Fprintf(e.stderr, "life: note: defaults.%s = %q in %s still wins; remove it there to use %q\n",
						p.ConfigKey(), slug, a.cfg.File, c.Slug)
				}
			}
			fmt.Fprintf(e.stderr, "%s %q is the default for %s\n", c.Kind, c.Slug, joinPurposes(purposes))
			return nil
		},
	}
	cmd.Flags().StringSliceVar(&forList, "for", nil, "event, task, journal, contact or notebook (comma-separated)")
	cmd.Flags().BoolVar(&clear, "clear", false, "remove this device's default for --for")
	cmd.Flags().StringVar(&kindFlag, "kind", "", "notebook, calendar or addressbook, when several have the slug")
	return cmd
}

func joinPurposes(ps []collections.Purpose) string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Plural()
	}
	return strings.Join(out, ", ")
}

func (e *env) printDefaults(cmd *cobra.Command, a *app) error {
	ds, err := a.c.Collections.Defaults(cmd.Context())
	if err != nil {
		return err
	}
	if e.format == "json" {
		return writeJSON(e.stdout, ds)
	}
	tb := e.newTable("FOR", "SLUG", "NAME", "FROM")
	for _, d := range ds {
		slug, name, from := "", "", sourceText[d.Source]
		switch {
		case d.Collection != nil:
			slug, name = d.Collection.Slug, d.Collection.DisplayName
		case d.Source == collections.FromConfig:
			slug, name = d.ConfigSlug, "(missing)"
		case d.Purpose == collections.Notebook:
			slug, from = collections.FallbackNotebook, "built in"
		default:
			from = "none: asks when there are several"
		}
		if d.Purpose == collections.Notebook && d.Source == collections.FromConfig && d.Collection == nil {
			name = "(created on first use)"
		}
		tb.row(d.Purpose.Plural(), slug, name, from)
	}
	tb.flush()
	return nil
}
