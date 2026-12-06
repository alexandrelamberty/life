package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"life/core/client"
	"life/core/exportfmt"
)

func (e *env) exportCommand() *cobra.Command {
	var useGit bool
	cmd := &cobra.Command{
		Use:   "export <dir>",
		Short: "Write everything to a folder of Markdown, iCalendar and vCard files",
		Long: `Write a full, readable export to <dir> (section 10 of the spec).

<dir> must be missing, empty, or an earlier export, which is replaced (a .git
folder is kept). The export is one-way: changes made in the folder are not
read back unless you run life import.`,
		Args: exactArgs(1, "<dir>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			now := time.Now()
			if e.now != nil {
				now = e.now().Time
			}
			m, err := exportfmt.Export(ctx, a.db, args[0], now, e.files(a))
			if err != nil {
				return err
			}
			committed := false
			if useGit {
				if committed, err = exportfmt.Commit(ctx, args[0], m); err != nil {
					return err
				}
			}
			if e.format == "json" {
				return writeJSON(e.stdout, struct {
					*exportfmt.Manifest
					Committed bool `json:"committed"`
				}{m, committed})
			}
			fmt.Fprintf(e.stderr, "exported %d items, %d calendar and contact objects, %d attachments, %d notebooks, %d calendars, %d address books to %s\n",
				m.Counts["items"], m.Counts["dav_objects"], m.Counts["attachments"], m.Counts["notebooks"], m.Counts["calendars"], m.Counts["addressbooks"], args[0])
			if n := len(m.MissingFiles); n > 0 {
				fmt.Fprintf(e.stderr, "warning: %d attachment files are not on this device and could not be downloaded; manifest.json lists them\n", n)
			}
			if useGit {
				if committed {
					fmt.Fprintln(e.stderr, "committed to git")
				} else {
					fmt.Fprintln(e.stderr, "git: nothing changed since the last export")
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&useGit, "git", false, "commit the result in <dir> (git init on first use)")
	return cmd
}

var errImportIncomplete = errors.New("some objects were not imported (see above)")

func (e *env) importCommand() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "import <dir>",
		Short: "Read an export folder into the database; never overwrites",
		Long: `Import an export folder. Objects are matched by ID: new ones are added,
identical ones are skipped, and ones that differ from the local copy are reported
and left alone. The exit code is 1 when anything was not imported.`,
		Args: exactArgs(1, "<dir>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			rep, err := exportfmt.Import(ctx, a.db, args[0], dryRun, a.c.Blobs)
			if err != nil {
				return err
			}
			if e.format == "json" {
				if rep.Actions == nil {
					rep.Actions = []exportfmt.Action{}
				}
				if err := writeJSON(e.stdout, rep); err != nil {
					return err
				}
			} else {
				var shown []exportfmt.Action
				for _, act := range rep.Actions {
					if act.Kind != exportfmt.ActSame || dryRun {
						shown = append(shown, act)
					}
				}
				if len(shown) > 0 {
					tb := e.newTable("ACTION", "WHAT", "PATH", "DETAIL")
					for _, act := range shown {
						tb.row(act.Kind, act.Entity, act.Path, act.Detail)
					}
					tb.flush()
				}
				verb := "imported"
				if dryRun {
					verb = "would import"
				}
				fmt.Fprintf(e.stderr, "%s %d, unchanged %d, conflicts %d, skipped %d\n", verb,
					rep.Counts[exportfmt.ActAdd], rep.Counts[exportfmt.ActSame], rep.Counts[exportfmt.ActConflict], rep.Counts[exportfmt.ActSkip])
			}
			if rep.Conflicts() {
				return errImportIncomplete
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the plan without writing")
	return cmd
}

// files gives the export this device's attachment files, downloading the
// missing ones when the device is paired.
func (e *env) files(a *app) exportfmt.Files {
	return exportfmt.Files{Blobs: a.c.Blobs, Fetch: func(ctx context.Context, sum string) error {
		s, err := e.session(ctx, a)
		if err != nil {
			return err
		}
		if s == nil {
			return client.ErrNotLoggedIn
		}
		return a.c.Fetch(ctx, s, sum)
	}}
}
