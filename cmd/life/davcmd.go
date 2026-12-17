package main

// Shared code of the event, task, journal and contact commands (section 11,
// "Calendar, tasks, journal, contacts"). The rules live in core/dav.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"life/core/dav"
	"life/core/davdoc"
	"life/core/editflow"
	"life/core/model"
	"life/core/when"
)

// davTitle is the summary (or name) shown for an object.
func davTitle(o *model.DavObject) string {
	if o.Summary != nil && strings.TrimSpace(*o.Summary) != "" {
		return *o.Summary
	}
	return "(untitled)"
}

// noun is how a kind is called in messages.
var noun = map[davdoc.Kind]string{davdoc.Event: "event", davdoc.Task: "task", davdoc.Journal: "journal entry",
	davdoc.Contact: "contact"}

// aNoun is the kind's noun with its article: "an event", "a task".
func aNoun(kind davdoc.Kind) string {
	if strings.ContainsRune("aeiou", rune(noun[kind][0])) {
		return "an " + noun[kind]
	}
	return "a " + noun[kind]
}

// nouns is the kind's noun in the plural: "events", "journal entries".
func nouns(kind davdoc.Kind) string {
	if n := noun[kind]; strings.HasSuffix(n, "y") {
		return strings.TrimSuffix(n, "y") + "ies"
	}
	return noun[kind] + "s"
}

// resolveDav turns a ref into one object of kind; several matches open the
// picker on a terminal, else exit with code 4.
func (e *env) resolveDav(ctx context.Context, a *app, kind davdoc.Kind, ref string) (*model.DavObject, error) {
	o, err := a.dav.Resolve(ctx, kind, ref)
	var amb *dav.AmbiguousError
	if !errors.As(err, &amb) || !e.stdinTTY {
		return o, err
	}
	cs := make([]choice, len(amb.Matches))
	for i, m := range amb.Matches {
		cs[i] = choice{m.ID, string(kind), davTitle(m)}
	}
	i, err := e.choose(amb.Ref, string(kind)+"s", cs)
	if err != nil {
		return nil, err
	}
	return amb.Matches[i], nil
}

// parser reads dates typed on the command line in the local zone.
func (e *env) parser(a *app) when.Parser {
	ws, _ := when.Weekday(a.cfg.Config.WeekStart)
	p := when.Parser{Now: a.dav.Now(), Loc: a.dav.Location(), WeekStart: ws}
	if a.cfg.Config.DateFormat != model.DateLayout {
		p.DateFormat = a.cfg.Config.DateFormat
	}
	return p
}

// parseWhen reads a date flag: the document form (2026-12-01 14:00
// Europe/Brussels) or a word form (tomorrow 9:00, fri, +3d). A time gets the
// local zone.
func (e *env) parseWhen(a *app, flag, s string) (davdoc.When, error) {
	if w, err := davdoc.ParseWhen(s); err == nil {
		if w.HasTime && w.Zone == "" {
			w.Zone = a.dav.ZoneName()
		}
		return w, nil
	}
	v, err := e.parser(a).Parse(s)
	if err != nil {
		return davdoc.When{}, &model.ValidationError{Field: flag, Msg: err.Error()}
	}
	return davdoc.FromTime(v.Time, v.HasTime, a.dav.ZoneName()), nil
}

// whenTime places w in time for display (a date is midnight in loc).
func whenTime(w davdoc.When, loc *time.Location) time.Time {
	z := loc
	if w.HasTime && w.Zone != "" {
		if l, err := time.LoadLocation(w.Zone); err == nil {
			z = l
		}
	}
	return time.Date(w.Year, time.Month(w.Month), w.Day, w.Hour, w.Minute, w.Second, 0, z)
}

// davJSON is the stable JSON form of an event, task, journal entry or
// contact (documented in docs/setup.md): fields as in the document.
type davJSON struct {
	ID         string         `json:"id"`
	Kind       davdoc.Kind    `json:"kind"`
	Collection string         `json:"collection"`
	UID        string         `json:"uid"`
	Href       string         `json:"href"`
	Fields     map[string]any `json:"fields"`
	Body       string         `json:"body"`
	Raw        string         `json:"raw"`
	Updated    string         `json:"updated"`
	Rev        int64          `json:"rev"`
}

func (e *env) davJSON(ctx context.Context, a *app, o *model.DavObject) (davJSON, error) {
	kind, f, _, err := davdoc.Extract(o.Raw)
	if err != nil {
		return davJSON{}, err
	}
	out := davJSON{ID: o.ID, Kind: kind, UID: o.UID, Href: o.Href, Fields: davdoc.Values(kind, f), Body: f.Body,
		Raw: o.Raw, Updated: o.Updated.String(), Rev: o.Rev}
	if c, err := a.db.Collection(ctx, o.CollectionID); err == nil {
		out.Collection = c.Slug
	}
	return out, nil
}

// reportDav prints the ID of a created or changed object on stdout and a
// line for the user on stderr; with --json, the object.
func (e *env) reportDav(ctx context.Context, a *app, verb string, o *model.DavObject) error {
	if e.format == "json" {
		j, err := e.davJSON(ctx, a, o)
		if err != nil {
			return err
		}
		return writeJSON(e.stdout, j)
	}
	fmt.Fprintln(e.stdout, o.ID)
	fmt.Fprintf(e.stderr, "%s %s %q\n", verb, noun[davdoc.KindOf(o.Component)], davTitle(o))
	return nil
}

// saveNew creates an object from fields, through the editor when edit is
// set.
func (e *env) saveNew(ctx context.Context, a *app, kind davdoc.Kind, slug string, f davdoc.Fields, edit bool) error {
	if !edit {
		o, err := a.dav.Create(ctx, kind, slug, f)
		if err != nil {
			return err
		}
		return e.reportDav(ctx, a, "created", o)
	}
	res, err := a.flow.NewDav(ctx, kind, slug, f)
	if err != nil {
		return err
	}
	if res.Outcome != editflow.Saved {
		fmt.Fprintf(e.stderr, "%s: nothing created\n", res.Outcome)
		return nil
	}
	return e.reportDav(ctx, a, "created", res.Object)
}

// readBody reads the body piped on stdin, if any.
func (e *env) readBody() (string, bool, error) {
	if !e.stdinPiped || e.stdinTTY {
		return "", false, nil
	}
	b, err := io.ReadAll(e.stdin)
	if err != nil {
		return "", false, err
	}
	body := strings.TrimRight(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	return body, body != "", nil
}

func (e *env) davShowCmd(kind davdoc.Kind) *cobra.Command {
	var raw bool
	cmd := &cobra.Command{
		Use:               "show <ref>",
		Short:             fmt.Sprintf("Print %s as Life Markdown (--raw: as stored)", aNoun(kind)),
		Args:              exactArgs(1, "<ref>"),
		ValidArgsFunction: e.completeDav(kind),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			o, err := e.resolveDav(ctx, a, kind, args[0])
			if err != nil {
				return err
			}
			switch {
			case e.format == "json":
				j, err := e.davJSON(ctx, a, o)
				if err != nil {
					return err
				}
				return writeJSON(e.stdout, j)
			case raw:
				_, err := io.WriteString(e.stdout, o.Raw)
				return err
			}
			b, _, err := a.dav.Document(ctx, o)
			if err != nil {
				return err
			}
			_, err = e.stdout.Write(b)
			return err
		},
	}
	cmd.Flags().BoolVar(&raw, "raw", false, "print the iCalendar or vCard text, byte for byte")
	return cmd
}

func (e *env) davEditCmd(kind davdoc.Kind) *cobra.Command {
	return &cobra.Command{
		Use:               "edit <ref>",
		Short:             fmt.Sprintf("Edit %s in $EDITOR", aNoun(kind)),
		Args:              exactArgs(1, "<ref>"),
		ValidArgsFunction: e.completeDav(kind),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			o, err := e.resolveDav(ctx, a, kind, args[0])
			if err != nil {
				return err
			}
			return e.editDav(ctx, a, o)
		},
	}
}

func (e *env) editDav(ctx context.Context, a *app, o *model.DavObject) error {
	res, err := a.flow.EditDav(ctx, o)
	if err != nil {
		return err
	}
	if res.Outcome != editflow.Saved {
		fmt.Fprintln(e.stderr, res.Outcome)
		return nil
	}
	return e.reportDav(ctx, a, "saved", res.Object)
}

func (e *env) davRmCmd(kind davdoc.Kind) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:               "rm <ref>",
		Short:             fmt.Sprintf("Delete %s", aNoun(kind)),
		Args:              exactArgs(1, "<ref>"),
		ValidArgsFunction: e.completeDav(kind),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			o, err := e.resolveDav(ctx, a, kind, args[0])
			if err != nil {
				return err
			}
			if !yes {
				if !e.stdinTTY {
					return usagef("rm needs --yes when not run from a terminal")
				}
				if !e.confirm(fmt.Sprintf("Delete %s %q?", noun[kind], davTitle(o))) {
					fmt.Fprintln(e.stderr, "not deleted")
					return nil
				}
			}
			if err := a.dav.Delete(ctx, o.ID); err != nil {
				return err
			}
			fmt.Fprintf(e.stderr, "deleted %s %q\n", noun[kind], davTitle(o))
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

// mvTo names what --to takes for each kind, for the help.
var mvTo = map[davdoc.Kind]string{davdoc.Event: "calendar", davdoc.Task: "task list (a calendar)",
	davdoc.Journal: "journal (a calendar)", davdoc.Contact: "address book"}

// davMvCmd is `life cal|task|journal|contact mv <ref>… --to <slug>`: the
// objects move to another collection of their kind, all or none, their
// iCalendar or vCard text unchanged (decision 0078).
func (e *env) davMvCmd(kind davdoc.Kind) *cobra.Command {
	var to string
	cmd := &cobra.Command{
		Use:               "mv <ref>... --to <slug>",
		Short:             fmt.Sprintf("Move %s to another %s", nouns(kind), mvTo[kind]),
		Args:              minArgs(1, "<ref>..."),
		ValidArgsFunction: e.completeDav(kind),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if strings.TrimSpace(to) == "" {
				return usagef("mv needs --to <slug>: the %s to move to", mvTo[kind])
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			objs := make([]*model.DavObject, 0, len(args))
			for _, ref := range args {
				o, err := e.resolveDav(ctx, a, kind, ref)
				if err != nil {
					return err
				}
				objs = append(objs, o)
			}
			moved, err := a.dav.Move(ctx, objs, to)
			if err != nil {
				return err
			}
			if e.format == "json" {
				out := make([]davJSON, 0, len(objs))
				for _, o := range objs {
					j, err := e.davJSON(ctx, a, o)
					if err != nil {
						return err
					}
					out = append(out, j)
				}
				return writeJSON(e.stdout, out)
			}
			done := map[string]bool{}
			for _, m := range moved {
				done[m.ID] = true
			}
			shown := map[string]bool{}
			for _, o := range objs {
				if shown[o.ID] {
					continue
				}
				shown[o.ID] = true
				fmt.Fprintln(e.stdout, o.ID)
				if done[o.ID] {
					fmt.Fprintf(e.stderr, "moved %s %q to %s\n", noun[kind], davTitle(o), to)
				} else {
					fmt.Fprintf(e.stderr, "%s %q is already in %s\n", noun[kind], davTitle(o), to)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&to, "to", "", "slug of the "+mvTo[kind]+" to move to")
	ck := model.KindCalendar
	if kind == davdoc.Contact {
		ck = model.KindAddressbook
	}
	e.completeCollections(cmd, "to", ck)
	return cmd
}

// checkCollections fails when a slug names no collection of kind, so a
// typo in a filter is not an empty list.
func (e *env) checkCollections(ctx context.Context, a *app, kind model.CollectionKind, slugs []string) error {
	for _, slug := range slugs {
		if _, err := a.db.CollectionBySlug(ctx, kind, slug); err != nil {
			return fmt.Errorf("no %s %q (see: life collections list): %w", kind, slug, err)
		}
	}
	return nil
}

// completeDav suggests object IDs of kind, with summaries as descriptions.
func (e *env) completeDav(kind davdoc.Kind) completeFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		a, err := e.open(cmd.Context())
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		list, err := a.db.FindDav(cmd.Context(), storeFilter(kind, 500))
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		out := make([]string, 0, len(list))
		for _, o := range list {
			out = append(out, o.ID+"\t"+truncate(davTitle(o), 60))
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}

// completeCollections completes a flag with the slugs of calendars (or
// address books).
func (e *env) completeCollections(cmd *cobra.Command, flag string, kind model.CollectionKind) {
	cmd.RegisterFlagCompletionFunc(flag, func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		return e.collectionSlugs(cmd, kind), cobra.ShellCompDirectiveNoFileComp
	})
}

func (e *env) collectionSlugs(cmd *cobra.Command, kind model.CollectionKind) []string {
	a, err := e.open(cmd.Context())
	if err != nil {
		return nil
	}
	cs, err := a.db.Collections(cmd.Context(), kind)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Slug+"\t"+c.DisplayName)
	}
	return out
}
