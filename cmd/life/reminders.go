package main

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"life/core/model"
	"life/core/remind"
)

// remindersCommand lists the reminders to come (decision 0091): what the apps
// notify, per [notify] in config.toml. It sends nothing.
func (e *env) remindersCommand() *cobra.Command {
	var from string
	var days int
	cmd := &cobra.Command{
		Use:   "reminders",
		Short: "Reminders to come: event and task alarms, tasks and memos due, what is past due; works offline",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			if days < 1 {
				return usagef("--days must be 1 or more")
			}
			loc := a.dav.Location()
			fromT := time.Now()
			if from != "" {
				v, err := e.parser(a).Parse(from)
				if err != nil {
					return &model.ValidationError{Field: "from", Msg: err.Error()}
				}
				fromT = v.Date().Time
				if v.HasTime {
					fromT = v.Time
				}
			}
			s := &remind.Service{DB: a.db, Options: remind.OptionsFrom(a.cfg.Config.Notify, loc)}
			rs, err := s.Due(ctx, fromT, fromT.AddDate(0, 0, days))
			if err != nil {
				return err
			}
			return e.printReminders(a, rs, loc)
		},
	}
	f := cmd.Flags()
	f.StringVar(&from, "from", "", "start (default now): a date or time, tomorrow, fri, +3d")
	f.IntVar(&days, "days", 1, "number of days")
	return cmd
}

// reminderJSON is a reminder for --json (docs/setup.md).
type reminderJSON struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	At     string `json:"at"`
	Title  string `json:"title"`
	When   string `json:"when,omitempty"` // RFC 3339, or a date for all-day
	AllDay bool   `json:"all_day,omitempty"`
	Ref    string `json:"ref,omitempty"`
	Count  int    `json:"count,omitempty"`
}

func (e *env) printReminders(a *app, rs []remind.Reminder, loc *time.Location) error {
	if e.format == "json" {
		out := make([]reminderJSON, 0, len(rs))
		for _, r := range rs {
			j := reminderJSON{Key: r.Key, Kind: string(r.Kind), At: r.At.In(loc).Format(time.RFC3339), Title: r.Title,
				AllDay: r.AllDay, Ref: r.Ref, Count: r.Count}
			if !r.When.IsZero() {
				j.When = r.When.In(loc).Format(time.RFC3339)
				if r.AllDay {
					j.When = r.When.In(loc).Format(time.DateOnly)
				}
			}
			out = append(out, j)
		}
		return writeJSON(e.stdout, out)
	}
	if len(rs) == 0 && e.format != "plain" {
		fmt.Fprintln(e.stderr, "no reminders")
		return nil
	}
	layout := a.cfg.Config.DateFormat
	tb := e.newTable("DAY", "TIME", "KIND", "TITLE", "DUE", "ID")
	last := ""
	for _, r := range rs {
		day := r.At.In(loc).Format("Mon " + layout)
		due := ""
		switch {
		case r.When.IsZero():
		case r.AllDay:
			due = r.When.In(loc).Format(layout)
		default:
			due = r.When.In(loc).Format(layout + " 15:04")
		}
		title, id := r.Title, shortID(r.Ref)
		if tb.plain {
			id = r.Ref
		} else {
			title = truncate(title, 50)
			if day == last {
				day = ""
			} else {
				last = day
			}
		}
		tb.row(day, r.At.In(loc).Format("15:04"), string(r.Kind), title, due, id)
	}
	tb.flush()
	return nil
}
