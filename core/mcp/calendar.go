package mcp

import (
	"context"
	"fmt"
	"slices"
	"time"

	"life/core/davdoc"
	"life/core/model"
)

// The calendar toolset: events, read as an agenda with recurrences
// expanded, and created and changed like the other DAV objects. A change to
// a recurring event changes the series.

var eventKind = davKind{Kind: davdoc.Event, One: "event", Many: "events",
	Fields: "summary, start and end (a date for an all-day event, whose end is its last day; else a time), " +
		"all_day (true or false; set false with a start time to make an all-day event timed), location, " +
		"rrule (an RFC 5545 rule such as FREQ=WEEKLY;BYDAY=MO; null ends the repetition), categories (list), " +
		"status (tentative, confirmed or cancelled)"}

type agendaInput struct {
	From      string   `json:"from,omitempty" jsonschema:"first day (or time): YYYY-MM-DD, today, tomorrow, fri, +3d; default today"`
	To        string   `json:"to,omitempty" jsonschema:"last day shown (or an end time); default: 7 days from the first"`
	Calendars []string `json:"calendars,omitempty" jsonschema:"only these calendars (slugs)"`
	Limit     int      `json:"limit,omitempty" jsonschema:"at most this many occurrences; default 50, at most 200"`
}

type occurrence struct {
	ID        string `json:"id" jsonschema:"the event's ID; every occurrence of a recurring event has the same"`
	Calendar  string `json:"calendar"`
	Summary   string `json:"summary"`
	Location  string `json:"location,omitempty"`
	Start     string `json:"start" jsonschema:"YYYY-MM-DD for all-day, else YYYY-MM-DD HH:MM in the user's time zone"`
	End       string `json:"end" jsonschema:"all-day: the last day; else the end time"`
	AllDay    bool   `json:"all_day"`
	Recurring bool   `json:"recurring"`
}

type agendaOutput struct {
	Events []occurrence `json:"events" jsonschema:"by start"`
	More   bool         `json:"more" jsonschema:"more occurrences fall in the range than the limit allowed"`
	From   string       `json:"from"`
	To     string       `json:"to" jsonschema:"the range ends before this time"`
	Now    string       `json:"now" jsonschema:"the user's current local time"`
}

// instant reads a day or a time for the agenda: a date is the start of that
// day in the local zone.
func instant(env *Env, field, s string) (t time.Time, hasTime bool, err error) {
	loc := env.C.Dav.Location()
	if w, err := davdoc.ParseWhen(s); err == nil && w.Year > 0 {
		if !w.HasTime {
			return time.Date(w.Year, time.Month(w.Month), w.Day, 0, 0, 0, 0, loc), false, nil
		}
		z := loc
		if w.Zone != "" {
			if z, err = time.LoadLocation(w.Zone); err != nil {
				return t, false, &model.ValidationError{Field: field, Msg: fmt.Sprintf("unknown time zone %q", w.Zone)}
			}
		}
		return time.Date(w.Year, time.Month(w.Month), w.Day, w.Hour, w.Minute, w.Second, 0, z), true, nil
	}
	v, err := env.parser().Parse(s)
	if err != nil {
		return t, false, &model.ValidationError{Field: field, Msg: err.Error()}
	}
	if !v.HasTime {
		return v.Date().Time, false, nil
	}
	return v.Time, true, nil
}

func checkCalendars(ctx context.Context, env *Env, want []string) error {
	sl, err := slugs(ctx, env, model.KindCalendar)
	if err != nil {
		return err
	}
	have := []string{}
	for _, s := range sl {
		have = append(have, s)
	}
	for _, w := range want {
		if !slices.Contains(have, w) {
			return &model.ValidationError{Field: "calendars", Msg: fmt.Sprintf("no calendar %q; calendars_list lists them", w)}
		}
	}
	return nil
}

var agendaTool = NewTool(Tool{Name: "events_agenda", Title: "Show the agenda", Access: Read,
	Description: "List the events between two days, recurring events expanded into their occurrences, by start. Default: the 7 days from today."},
	func(ctx context.Context, env *Env, in agendaInput) (agendaOutput, error) {
		n, err := limit(in.Limit)
		if err != nil {
			return agendaOutput{}, err
		}
		if in.From == "" {
			in.From = "today"
		}
		from, _, err := instant(env, "from", in.From)
		if err != nil {
			return agendaOutput{}, err
		}
		y, m, d := from.Date()
		to := time.Date(y, m, d, 0, 0, 0, 0, from.Location()).AddDate(0, 0, 7)
		if in.To != "" {
			t, hasTime, err := instant(env, "to", in.To)
			if err != nil {
				return agendaOutput{}, err
			}
			to = t
			if !hasTime {
				to = t.AddDate(0, 0, 1) // to names the last day shown
			}
		}
		if !to.After(from) {
			return agendaOutput{}, &model.ValidationError{Field: "to", Msg: "is not after from"}
		}
		if err := checkCalendars(ctx, env, in.Calendars); err != nil {
			return agendaOutput{}, err
		}
		occ, err := env.C.Dav.Agenda(ctx, from, to, in.Calendars)
		if err != nil {
			return agendaOutput{}, err
		}
		loc := env.C.Dav.Location()
		const day, minute = "2006-01-02", "2006-01-02 15:04"
		out := agendaOutput{Events: []occurrence{}, More: len(occ) > n, From: from.In(loc).Format(minute),
			To: to.In(loc).Format(minute), Now: env.now().In(loc).Format(minute + " Monday")}
		for _, o := range occ[:min(n, len(occ))] {
			e := occurrence{ID: o.ID, Calendar: o.Calendar, Summary: o.Summary, Location: o.Location,
				AllDay: o.AllDay, Recurring: o.Recurring}
			if o.AllDay {
				e.Start, e.End = o.Start.In(loc).Format(day), o.End.In(loc).AddDate(0, 0, -1).Format(day)
			} else {
				e.Start, e.End = o.Start.In(loc).Format(minute), o.End.In(loc).Format(minute)
			}
			out.Events = append(out.Events, e)
		}
		return out, nil
	})

// oneHour gives a timed event without an end one hour, as `life cal add`
// does.
func oneHour(f *davdoc.Fields) {
	if f.Start == nil || !f.Start.HasTime || f.End != nil || f.AllDay {
		return
	}
	s := *f.Start
	t := time.Date(s.Year, time.Month(s.Month), s.Day, s.Hour, s.Minute, s.Second, 0, time.UTC).Add(time.Hour)
	end := davdoc.When{Year: t.Year(), Month: int(t.Month()), Day: t.Day(), Hour: t.Hour(), Minute: t.Minute(),
		Second: t.Second(), HasTime: true, Zone: s.Zone}
	f.End = &end
}

func init() {
	register(Toolset{
		Name:        "calendar",
		Description: "Calendar: events in calendars, the agenda with recurrences expanded.",
		Tools: []Tool{
			agendaTool,
			davGetTool(eventKind),
			davCreateTool(eventKind, "A start without an end lasts one hour; a date as start makes an all-day event. ", nil, oneHour),
			davUpdateTool(eventKind, nil),
			calendarsTool,
		},
	})
}
