package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"life/core/dav"
	"life/core/davdoc"
	"life/core/model"
	"life/core/store"
	"life/core/when"
)

func storeFilter(kind davdoc.Kind, limit int) store.DavFilter {
	return store.DavFilter{Component: kind.Component(), Limit: limit}
}

func (e *env) calCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "cal",
		Aliases: []string{"event"},
		Short:   "Calendar events: agenda, add, show, edit, rm",
		Args:    noArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(e.agendaCmd(), e.calAddCmd(), e.davShowCmd(davdoc.Event), e.davEditCmd(davdoc.Event),
		e.davRmCmd(davdoc.Event), e.davMvCmd(davdoc.Event))
	return cmd
}

func (e *env) agendaCmd() *cobra.Command {
	var from, to string
	var days int
	var calendars []string
	cmd := &cobra.Command{
		Use:   "agenda",
		Short: "Events from today (or --from) for --days days, recurrences expanded; works offline",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			p := e.parser(a)
			start := p.Parse
			fromV, err := start(orDefault(from, "today"))
			if err != nil {
				return &model.ValidationError{Field: "from", Msg: err.Error()}
			}
			fromT := fromV.Date().Time
			if fromV.HasTime {
				fromT = fromV.Time
			}
			if days < 1 {
				return usagef("--days must be 1 or more")
			}
			toT := fromV.Date().Time.AddDate(0, 0, days)
			if to != "" {
				toV, err := p.Parse(to)
				if err != nil {
					return &model.ValidationError{Field: "to", Msg: err.Error()}
				}
				// --to names the last day shown.
				toT = toV.Date().Time.AddDate(0, 0, 1)
				if toV.HasTime {
					toT = toV.Time
				}
			}
			if !toT.After(fromT) {
				return &model.ValidationError{Field: "to", Msg: "is not after --from"}
			}
			if err := e.checkCollections(ctx, a, model.KindCalendar, calendars); err != nil {
				return err
			}
			occ, err := a.dav.Agenda(ctx, fromT, toT, calendars)
			if err != nil {
				return err
			}
			return e.printAgenda(a, occ)
		},
	}
	f := cmd.Flags()
	f.StringVar(&from, "from", "", "first day (default today): a date, tomorrow, fri, +3d")
	f.StringVar(&to, "to", "", "last day shown (overrides --days)")
	f.IntVar(&days, "days", 7, "number of days")
	f.StringArrayVar(&calendars, "calendar", nil, "only this calendar (repeatable)")
	e.completeCollections(cmd, "calendar", model.KindCalendar)
	return cmd
}

func orDefault(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

// agendaJSON is an occurrence for --json (docs/setup.md).
type agendaJSON struct {
	ID        string `json:"id"`
	Calendar  string `json:"calendar"`
	Summary   string `json:"summary"`
	Location  string `json:"location"`
	Start     string `json:"start"`
	End       string `json:"end"`
	AllDay    bool   `json:"all_day"`
	Recurring bool   `json:"recurring"`
}

func (e *env) printAgenda(a *app, occ []dav.Occurrence) error {
	loc := a.dav.Location()
	if e.format == "json" {
		out := make([]agendaJSON, 0, len(occ))
		for _, o := range occ {
			j := agendaJSON{ID: o.ID, Calendar: o.Calendar, Summary: o.Summary, Location: o.Location, AllDay: o.AllDay,
				Recurring: o.Recurring}
			if o.AllDay {
				// The inclusive last day, as in the document.
				j.Start, j.End = o.Start.In(loc).Format(time.DateOnly), o.End.In(loc).AddDate(0, 0, -1).Format(time.DateOnly)
			} else {
				j.Start, j.End = o.Start.In(loc).Format(time.RFC3339), o.End.In(loc).Format(time.RFC3339)
			}
			out = append(out, j)
		}
		return writeJSON(e.stdout, out)
	}
	if len(occ) == 0 && e.format != "plain" {
		fmt.Fprintln(e.stderr, "no events")
		return nil
	}
	layout := a.cfg.Config.DateFormat
	tb := e.newTable("DAY", "TIME", "SUMMARY", "CALENDAR", "ID")
	last := ""
	for _, o := range occ {
		day := o.Start.In(loc).Format("Mon " + layout)
		clock := o.Start.In(loc).Format("15:04") + "–" + o.End.In(loc).Format("15:04")
		if o.AllDay {
			day = o.Start.In(loc).Format("Mon " + layout) // all-day: midnight in the local zone
			clock = "all day"
			if n := int(o.End.Sub(o.Start).Hours()/24 + 0.5); n > 1 {
				clock = fmt.Sprintf("all day (%d days)", n)
			}
		} else if o.End.Equal(o.Start) {
			clock = o.Start.In(loc).Format("15:04")
		}
		summary := o.Summary
		if o.Location != "" {
			summary += " @ " + o.Location
		}
		id := shortID(o.ID)
		if tb.plain {
			id = o.ID
		} else {
			summary = truncate(summary, 50)
			if day == last {
				day = ""
			} else {
				last = day
			}
		}
		tb.row(day, clock, summary, o.Calendar, id)
	}
	tb.flush()
	return nil
}

type eventOpts struct {
	start, end, duration, rrule, location, calendar string
	categories                                      []string
	edit                                            bool
}

func (e *env) calAddCmd() *cobra.Command {
	var o eventOpts
	cmd := &cobra.Command{
		Use:   "add <summary> --start <when>",
		Short: `Add an event: life cal add "Dentist" --start "tomorrow 14:00" --duration 1h`,
		Long: `Add an event. Dates accept 2026-12-01, 2026-12-01 14:00, tomorrow 9:00,
fri 2pm, next mon, +3d, and the document form 2026-12-01 14:00 Europe/Brussels.
A start without a time makes an all-day event. Without --end or --duration a
timed event lasts one hour and an all-day event one day. --end of an all-day
event is its last day.`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			summary := strings.TrimSpace(strings.Join(args, " "))
			if summary == "" && !o.edit {
				return usagef("usage: life cal add <summary> --start <when> (or --edit)")
			}
			if o.start == "" && !o.edit {
				return usagef("--start is required (or use --edit)")
			}
			if o.end != "" && o.duration != "" {
				return usagef("--end and --duration cannot be combined")
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			f, err := e.eventFields(a, summary, o)
			if err != nil {
				return err
			}
			if body, ok, err := e.readBody(); err != nil {
				return err
			} else if ok {
				f.Body = body
			}
			return e.saveNew(ctx, a, davdoc.Event, o.calendar, f, o.edit)
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&o.start, "start", "", "start: a date (all day) or a date and time")
	fl.StringVar(&o.end, "end", "", "end (the last day for all-day events)")
	fl.StringVar(&o.duration, "duration", "", "length: 30m, 1h30m, 2d")
	fl.StringVar(&o.rrule, "rrule", "", `recurrence rule, e.g. "FREQ=WEEKLY;BYDAY=MO"`)
	fl.StringVar(&o.location, "location", "", "location")
	fl.StringArrayVar(&o.categories, "category", nil, "category (repeatable)")
	fl.StringVar(&o.calendar, "calendar", "", "calendar slug (default: life collections default, or the only one)")
	fl.BoolVar(&o.edit, "edit", false, "open the new event in the editor before saving")
	e.completeCollections(cmd, "calendar", model.KindCalendar)
	return cmd
}

// eventFields builds an event's fields from the add flags.
func (e *env) eventFields(a *app, summary string, o eventOpts) (davdoc.Fields, error) {
	var f davdoc.Fields
	if summary != "" {
		f.Summary = &summary
	}
	if o.location != "" {
		f.Location = &o.location
	}
	if o.rrule != "" {
		r := strings.TrimPrefix(o.rrule, "RRULE:")
		f.RRule = &r
	}
	f.Categories = o.categories
	if o.start == "" {
		// --edit without a start: a placeholder the user changes.
		start := davdoc.FromTime(a.dav.Now().Add(time.Hour).Truncate(time.Hour), true, a.dav.ZoneName())
		o.start = start.String()
	}
	start, err := e.parseWhen(a, "start", o.start)
	if err != nil {
		return f, err
	}
	f.Start, f.AllDay = &start, !start.HasTime
	switch {
	case o.end != "":
		end, err := e.parseWhen(a, "end", o.end)
		if err != nil {
			return f, err
		}
		if f.AllDay && end.HasTime {
			return f, &model.ValidationError{Field: "end", Msg: "an all-day event ends on a date; drop the time"}
		}
		if !f.AllDay && !end.HasTime {
			// A date alone as the end of a timed event: the same time that day.
			end.Hour, end.Minute, end.Second, end.HasTime, end.Zone = start.Hour, start.Minute, start.Second, true, start.Zone
		}
		f.End = &end
	case o.duration != "":
		d, err := when.ParseDuration(o.duration)
		if err != nil {
			return f, &model.ValidationError{Field: "duration", Msg: err.Error()}
		}
		end := endAfter(start, d, a.dav.Location())
		f.End = &end
	case !f.AllDay:
		end := endAfter(start, when.Duration{Time: time.Hour}, a.dav.Location())
		f.End = &end
	}
	return f, nil
}

// endAfter is start + d, in start's zone. For an all-day start it is the
// inclusive last day of a d-long event.
func endAfter(start davdoc.When, d when.Duration, loc *time.Location) davdoc.When {
	t := whenTime(start, loc)
	if !start.HasTime {
		days := d.Days
		if d.Time > 0 {
			days++
		}
		if days < 1 {
			days = 1
		}
		return davdoc.FromTime(t.AddDate(0, 0, days-1), false, "")
	}
	return davdoc.FromTime(d.Add(t), true, start.Zone)
}

// today is the start of the current day in the local zone.
func (e *env) today(a *app) time.Time {
	y, m, d := a.dav.Now().In(a.dav.Location()).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, a.dav.Location())
}
