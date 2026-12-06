package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"life/core/editflow"
)

func (e *env) recoverCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "recover",
		Short: "Finish edits left behind by a crash: resume, apply or discard each buffer",
		Long: `Edit buffers stay in the state directory until an edit finishes, so a crash
or a killed terminal loses nothing.

Without a subcommand, recover goes through each leftover buffer and asks what to
do with it (on a terminal), or lists them (otherwise).`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			if !e.stdinTTY || e.format == "json" || e.format == "plain" {
				return e.listPending(a)
			}
			return e.recoverInteractive(ctx, a)
		},
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List leftover edit buffers",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			a, err := e.open(cmd.Context())
			if err != nil {
				return err
			}
			return e.listPending(a)
		},
	})
	for _, v := range []struct{ use, short string }{
		{"apply <id>", "Save a leftover buffer as it is"},
		{"resume <id>", "Reopen a leftover buffer in the editor"},
		{"discard <id>", "Delete a leftover buffer"},
	} {
		verb := strings.Fields(v.use)[0]
		cmd.AddCommand(&cobra.Command{
			Use:   v.use,
			Short: v.short,
			Args:  exactArgs(1, "<id>"),
			ValidArgsFunction: func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
				a, err := e.open(cmd.Context())
				if err != nil || len(args) > 0 {
					return nil, cobra.ShellCompDirectiveNoFileComp
				}
				ps, _ := a.flow.Buffers.List()
				var out []string
				for _, p := range ps {
					out = append(out, p.ID+"\t"+p.Title)
				}
				return out, cobra.ShellCompDirectiveNoFileComp
			},
			RunE: func(cmd *cobra.Command, args []string) error {
				ctx := cmd.Context()
				a, err := e.open(ctx)
				if err != nil {
					return err
				}
				p, err := findPending(a, args[0])
				if err != nil {
					return err
				}
				return e.recoverOne(ctx, a, p, verb)
			},
		})
	}
	return cmd
}

func findPending(a *app, ref string) (editflow.Pending, error) {
	ps, err := a.flow.Buffers.List()
	if err != nil {
		return editflow.Pending{}, err
	}
	var found []editflow.Pending
	for _, p := range ps {
		if strings.HasPrefix(p.ID, strings.ToUpper(ref)) {
			found = append(found, p)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return editflow.Pending{}, fmt.Errorf("no edit buffer %q (see: life recover list): %w", ref, errNotFound)
	}
	return editflow.Pending{}, usagef("%q matches %d edit buffers; give more of the ID", ref, len(found))
}

func (e *env) listPending(a *app) error {
	ps, err := a.flow.Buffers.List()
	if err != nil {
		return err
	}
	if e.format == "json" {
		if ps == nil {
			ps = []editflow.Pending{}
		}
		return writeJSON(e.stdout, ps)
	}
	if len(ps) == 0 && e.format != "plain" {
		fmt.Fprintln(e.stderr, "no leftover edits")
		return nil
	}
	tb := e.newTable("ID", "TYPE", "TITLE", "STATE", "STARTED")
	for _, p := range ps {
		tb.row(p.ID, pendingKind(p), p.Title, pendingState(p), p.Started.Local().Format("2006-01-02 15:04"))
	}
	tb.flush()
	return nil
}

// pendingKind is the item type or the DAV kind of a buffer.
func pendingKind(p editflow.Pending) string {
	if p.Kind != "" {
		return string(p.Kind)
	}
	return string(p.Type)
}

func pendingState(p editflow.Pending) string {
	s := "unchanged"
	if p.Changed {
		s = "changed"
	}
	if p.New {
		s += ", new"
	}
	if p.InUse != nil {
		s += ", open in " + p.InUse.String()
	}
	return s
}

func (e *env) recoverInteractive(ctx context.Context, a *app) error {
	ps, err := a.flow.Buffers.List()
	if err != nil {
		return err
	}
	if len(ps) == 0 {
		fmt.Fprintln(e.stderr, "no leftover edits")
		return nil
	}
	for _, p := range ps {
		fmt.Fprintf(e.stderr, "\n%s %s %q (%s, started %s)\n  %s\n", pendingKind(p), p.ID, p.Title, pendingState(p),
			p.Started.Local().Format("2006-01-02 15:04"), p.Path)
		if p.InUse != nil {
			fmt.Fprintf(e.stderr, "Skipped: finish it in %s.\n", p.InUse.Program)
			continue
		}
		fmt.Fprint(e.stderr, "[r]esume in editor, [a]pply as is, [d]iscard, [s]kip? ")
		verb := map[string]string{"r": "resume", "a": "apply", "d": "discard"}[strings.ToLower(strings.TrimSpace(e.readLine()))]
		if verb == "" {
			continue
		}
		if err := e.recoverOne(ctx, a, p, verb); err != nil {
			fmt.Fprintln(e.stderr, "life:", err)
		}
	}
	return nil
}

func (e *env) recoverOne(ctx context.Context, a *app, p editflow.Pending, verb string) error {
	var res editflow.Result
	var err error
	switch verb {
	case "discard":
		if err := a.flow.Discard(p.ID); err != nil {
			return err
		}
		fmt.Fprintf(e.stderr, "discarded %s\n", p.ID)
		return nil
	case "apply":
		res, err = a.flow.Apply(ctx, p.ID)
	case "resume":
		res, err = a.flow.Resume(ctx, p.ID)
	}
	if err != nil {
		return err
	}
	if res.Outcome != editflow.Saved {
		fmt.Fprintf(e.stderr, "%s: %s\n", p.ID, res.Outcome)
		return nil
	}
	if res.Object != nil {
		return e.reportDav(ctx, a, "saved", res.Object)
	}
	return e.reportItem(ctx, a, "saved", res.Item)
}
