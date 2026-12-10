package mcp

import (
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func newEvent(t *testing.T, cs *sdk.ClientSession, fields map[string]any) davSummary {
	t.Helper()
	var s davSummary
	decode(t, cs, "event_create", map[string]any{"fields": fields}, &s)
	return s
}

func agendaText(es []occurrence) string {
	var out []string
	for _, e := range es {
		out = append(out, e.Start+" "+e.Summary)
	}
	return strings.Join(out, "; ")
}

func TestEventsAgenda(t *testing.T) {
	c := openDavClient(t) // Tuesday 2026-12-01 10:00 in Brussels
	cs := connect(t, c, Options{Toolsets: []string{"calendar"}})
	dentist := newEvent(t, cs, map[string]any{"summary": "Dentist", "start": "2026-12-02 14:30", "location": "Rue Haute 3"})
	newEvent(t, cs, map[string]any{"summary": "Holiday", "start": "2026-12-04", "end": "2026-12-06"})
	newEvent(t, cs, map[string]any{"summary": "Standup", "start": "2026-12-01 09:00", "end": "2026-12-01 09:15", "rrule": "FREQ=DAILY;COUNT=10"})
	newEvent(t, cs, map[string]any{"summary": "Next year", "start": "2027-01-15"})

	if dentist.Fields["end"] != "2026-12-02 15:30 Europe/Brussels" || dentist.Fields["all_day"] != false {
		t.Errorf("dentist without an end: %v", dentist.Fields)
	}

	tests := []struct {
		name string
		args map[string]any
		want string
		err  string
	}{
		{"one day", map[string]any{"from": "tomorrow", "to": "tomorrow"},
			"2026-12-02 09:00 Standup; 2026-12-02 14:30 Dentist", ""},
		{"times", map[string]any{"from": "2026-12-02 10:00", "to": "2026-12-02 15:00"}, "2026-12-02 14:30 Dentist", ""},
		{"all-day spans", map[string]any{"from": "2026-12-05", "to": "2026-12-05"}, "2026-12-04 Holiday; 2026-12-05 09:00 Standup", ""},
		{"limit", map[string]any{"limit": 2}, "2026-12-01 09:00 Standup; 2026-12-02 09:00 Standup", ""},
		{"later", map[string]any{"from": "2027-01-01", "to": "2027-01-31"}, "2027-01-15 Next year", ""},
		{"unknown calendar", map[string]any{"calendars": []string{"work"}}, "", `no calendar "work"`},
		{"to before from", map[string]any{"from": "2026-12-05", "to": "2026-12-01"}, "", "is not after from"},
		{"bad date", map[string]any{"from": "someday"}, "", `"someday"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.err != "" {
				if got := fails(t, cs, "events_agenda", tt.args); !strings.Contains(got, tt.err) {
					t.Errorf("error %q, want %q", got, tt.err)
				}
				return
			}
			var out agendaOutput
			decode(t, cs, "events_agenda", tt.args, &out)
			if got := agendaText(out.Events); got != tt.want {
				t.Errorf("agenda %q, want %q", got, tt.want)
			}
		})
	}

	var out agendaOutput
	decode(t, cs, "events_agenda", map[string]any{}, &out)
	if out.From != "2026-12-01 00:00" || out.To != "2026-12-08 00:00" || len(out.Events) != 9 {
		t.Errorf("default range %s – %s, %d events", out.From, out.To, len(out.Events))
	}
	for _, e := range out.Events {
		if e.Summary == "Holiday" && (e.End != "2026-12-06" || !e.AllDay) {
			t.Errorf("holiday %+v", e)
		}
		if e.Summary == "Standup" && !e.Recurring {
			t.Errorf("standup %+v", e)
		}
	}
}

func TestEventUpdate(t *testing.T) {
	c := openDavClient(t)
	cs := connect(t, c, Options{Toolsets: []string{"calendar"}})
	made := newEvent(t, cs, map[string]any{"summary": "Dinner", "start": "2026-12-05 19:00", "end": "2026-12-05 21:00"})

	var got davFull
	decode(t, cs, "event_get", map[string]any{"ref": "dinner"}, &got)
	var moved davSummary
	decode(t, cs, "event_update", map[string]any{"ref": made.ID, "updated": got.Updated,
		"fields": map[string]any{"start": "2026-12-06 20:00"}}, &moved)
	// Moving the start keeps the length.
	if moved.Fields["start"] != "2026-12-06 20:00 Europe/Brussels" || moved.Fields["end"] != "2026-12-06 22:00 Europe/Brussels" {
		t.Errorf("moved %v", moved.Fields)
	}
	var allDay davSummary
	decode(t, cs, "event_update", map[string]any{"ref": made.ID, "updated": moved.Updated,
		"fields": map[string]any{"start": "2026-12-06", "end": "2026-12-06", "all_day": true}}, &allDay)
	if allDay.Fields["all_day"] != true || allDay.Fields["start"] != "2026-12-06" {
		t.Errorf("all day %v", allDay.Fields)
	}
	if err := fails(t, cs, "event_update", map[string]any{"ref": made.ID, "updated": allDay.Updated,
		"fields": map[string]any{"rrule": "FREQ=SOMETIMES"}}); !strings.Contains(err, "rrule") {
		t.Errorf("bad rrule: %q", err)
	}
	if err := fails(t, cs, "event_create", map[string]any{"fields": map[string]any{"summary": "No start"}}); !strings.Contains(err, "an event needs a start") {
		t.Errorf("no start: %q", err)
	}
	if err := fails(t, cs, "event_update", map[string]any{"ref": made.ID, "updated": allDay.Updated,
		"fields": map[string]any{"due": "2026-12-07"}}); !strings.Contains(err, `"due": a event has the fields summary, start`) {
		t.Errorf("task field on an event: %q", err)
	}
}

func TestEventOverridesNoted(t *testing.T) {
	c := openDavClient(t)
	cs := connect(t, c, Options{Toolsets: []string{"calendar"}})
	made := newEvent(t, cs, map[string]any{"summary": "Yoga", "start": "2026-12-01 18:00", "rrule": "FREQ=WEEKLY"})
	o, err := c.Dav.Resolve(ctx, eventKind.Kind, made.ID)
	if err != nil {
		t.Fatal(err)
	}
	uid := o.UID
	override := "BEGIN:VEVENT\r\nUID:" + uid + "\r\nRECURRENCE-ID;TZID=Europe/Brussels:20261208T180000\r\n" +
		"DTSTART;TZID=Europe/Brussels:20261208T190000\r\nDTEND;TZID=Europe/Brussels:20261208T200000\r\nSUMMARY:Yoga (late)\r\nEND:VEVENT\r\nEND:VCALENDAR"
	if err := c.Dav.SaveRaw(ctx, o, strings.Replace(o.Raw, "END:VCALENDAR", override, 1), ""); err != nil {
		t.Fatal(err)
	}
	var got davFull
	decode(t, cs, "event_get", map[string]any{"ref": made.ID}, &got)
	if len(got.Notes) != 1 || !strings.Contains(got.Notes[0], "1 changed occurrences") {
		t.Errorf("notes %q", got.Notes)
	}
	var out agendaOutput
	decode(t, cs, "events_agenda", map[string]any{"from": "2026-12-08", "to": "2026-12-08"}, &out)
	if agendaText(out.Events) != "2026-12-08 19:00 Yoga (late)" {
		t.Errorf("agenda %q", agendaText(out.Events))
	}
}
