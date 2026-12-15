package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"life/core/dav"
	"life/core/davdoc"
	"life/core/model"
)

func (e *env) journalCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "journal",
		Short: "Journal entries: today, new, list, show, edit, rm",
		Args:  noArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(e.journalTodayCmd(), e.journalNewCmd(), e.journalListCmd(), e.davShowCmd(davdoc.Journal),
		e.davEditCmd(davdoc.Journal), e.davRmCmd(davdoc.Journal), e.davMvCmd(davdoc.Journal))
	return cmd
}

func (e *env) journalTodayCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "today",
		Short: "Open today's entry in the editor (created if there is none)",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			day := e.today(a)
			o, err := a.dav.JournalOn(ctx, day)
			if err == nil {
				return e.editDav(ctx, a, o)
			}
			if !errors.Is(err, dav.ErrNotFound) {
				return err
			}
			date := davdoc.FromTime(day, false, "")
			return e.saveNew(ctx, a, davdoc.Journal, "", davdoc.Fields{Date: &date}, true)
		},
	}
}

func (e *env) journalNewCmd() *cobra.Command {
	var date, journal string
	var noEdit bool
	cmd := &cobra.Command{
		Use:   "new [summary]",
		Short: "Write a journal entry (opens the editor unless --no-edit or text is piped on stdin)",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			var f davdoc.Fields
			if s := strings.TrimSpace(strings.Join(args, " ")); s != "" {
				f.Summary = &s
			}
			d := davdoc.FromTime(e.today(a), false, "")
			if date != "" {
				if d, err = e.parseWhen(a, "date", date); err != nil {
					return err
				}
				d = davdoc.When{Year: d.Year, Month: d.Month, Day: d.Day}
			}
			f.Date = &d
			edit := !noEdit
			if body, ok, err := e.readBody(); err != nil {
				return err
			} else if ok {
				f.Body, edit = body, false
			}
			return e.saveNew(ctx, a, davdoc.Journal, journal, f, edit)
		},
	}
	cmd.Flags().StringVar(&date, "date", "", "the day of the entry (default today)")
	cmd.Flags().StringVar(&journal, "journal", "", "calendar slug (default: life collections default, or the only one)")
	cmd.Flags().BoolVar(&noEdit, "no-edit", false, "save without opening the editor")
	e.completeCollections(cmd, "journal", model.KindCalendar)
	return cmd
}

func (e *env) journalListCmd() *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "list",
		Short: "Journal entries, newest first",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			objs, err := a.dav.Journals(ctx, limit)
			if err != nil {
				return err
			}
			type row struct {
				ID      string `json:"id"`
				Date    string `json:"date"`
				Summary string `json:"summary"`
				Words   int    `json:"words"`
			}
			rows := []row{}
			for _, o := range objs {
				_, f, _, err := davdoc.Extract(o.Raw)
				if err != nil {
					continue
				}
				r := row{ID: o.ID, Words: len(strings.Fields(f.Body))}
				if f.Summary != nil {
					r.Summary = *f.Summary
				}
				if f.Date != nil {
					r.Date = f.Date.String()
					if !f.Date.HasTime && e.format != "json" {
						r.Date = whenTime(*f.Date, a.dav.Location()).Format("Mon " + a.cfg.Config.DateFormat)
					}
				}
				rows = append(rows, r)
			}
			if e.format == "json" {
				return writeJSON(e.stdout, rows)
			}
			if len(rows) == 0 && e.format != "plain" {
				fmt.Fprintln(e.stderr, "no journal entries")
				return nil
			}
			tb := e.newTable("ID", "DATE", "SUMMARY", "WORDS")
			for _, r := range rows {
				id, s := shortID(r.ID), truncate(r.Summary, 50)
				if tb.plain {
					id, s = r.ID, r.Summary
				}
				tb.row(id, r.Date, s, strconv.Itoa(r.Words))
			}
			tb.flush()
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 30, "show at most n entries (0 = all)")
	return cmd
}
