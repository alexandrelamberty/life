package remind

import (
	"context"
	"strings"
	"time"

	"life/core/config"
	"life/core/ical"
	"life/core/model"
	"life/core/store"
)

// Service finds the reminders of a client database and remembers which
// were sent, in the device's settings (not synced: each device notifies on
// its own).
type Service struct {
	DB      *store.DB
	Options Options
}

// OptionsFrom turns config.toml's [notify] into Options; it was validated
// when loaded.
func OptionsFrom(n config.Notify, loc *time.Location) Options {
	day, err := config.ParseClock(n.DayTime)
	if err != nil {
		day, _ = config.ParseClock("")
	}
	before, _ := config.ParseBefore(n.EventBefore)
	return Options{Events: n.Events, Tasks: n.Tasks, Memos: n.Memos, Overdue: n.Overdue, EventBefore: before,
		DayTime: day, Loc: loc}
}

// Due returns the reminders whose time falls in [from, to), by time.
func (s *Service) Due(ctx context.Context, from, to time.Time) ([]Reminder, error) {
	opt := s.Options
	loc := opt.loc()
	out := []Reminder{}
	if opt.Events {
		cals, err := s.DB.Collections(ctx, model.KindCalendar)
		if err != nil {
			return nil, err
		}
		for _, c := range cals {
			objs, err := s.DB.DavInRange(ctx, c.ID, model.CompEvent, from.Add(-Lag), to.Add(Lead))
			if err != nil {
				return nil, err
			}
			for _, o := range objs {
				p, err := parse(o)
				if err != nil {
					continue // stored by the server, so readable; skip rather than fail
				}
				out = append(out, EventReminders(p, o.ID, from, to, opt)...)
			}
		}
	}
	var due []time.Time
	if opt.Tasks || opt.Overdue {
		objs, err := s.DB.FindDav(ctx, store.DavFilter{Component: model.CompTodo})
		if err != nil {
			return nil, err
		}
		for _, o := range objs {
			p, err := parse(o)
			if err != nil {
				continue
			}
			out = append(out, TaskReminders(p, o.ID, from, to, opt)...)
			if t, ok := openDue(p, to, loc); ok {
				due = append(due, t)
			}
		}
	}
	if opt.Memos || opt.Overdue {
		memos, err := s.DB.Items(ctx, store.ItemFilter{Type: model.TypeMemo, Archived: store.ArchivedExclude,
			DueBy: to.In(loc).Format(model.DateLayout)})
		if err != nil {
			return nil, err
		}
		for _, it := range memos {
			if r, ok := MemoReminder(it, from, to, opt); ok {
				out = append(out, r)
			}
			if d, ok := memoDue(it, loc); ok {
				due = append(due, d)
			}
		}
	}
	out = append(out, OverdueReminders(due, from, to, opt)...)
	Sort(out)
	return out, nil
}

// openDue is the earliest due time, up to until, of an open occurrence of
// a task, for the overdue count; a due day is its midnight in loc.
func openDue(p *ical.Object, until time.Time, loc *time.Location) (time.Time, bool) {
	var first time.Time
	p.Instances(loc, until, func(inst ical.Instance) bool {
		if inst.HasDue && !done(inst.Comp) && inst.Due.Before(until) && (first.IsZero() || inst.Due.Before(first)) {
			first = inst.Due
		}
		return true
	})
	return first, !first.IsZero()
}

func parse(o *model.DavObject) (*ical.Object, error) {
	return ical.Parse([]byte(o.Raw), strings.TrimSuffix(o.Href, ".ics"))
}

// CatchUp is how long a missed reminder is still sent: one that came while
// the app was closed shows when it opens, up to this long after.
const CatchUp = 12 * time.Hour

// sentPrefix starts the settings that record sent reminders: the key of the
// reminder after it, the time it was sent as the value.
const sentPrefix = "remind.sent."

// keepSent is how long a sent reminder is remembered: longer than CatchUp,
// so a reminder is never sent twice.
const keepSent = 3 * 24 * time.Hour

// Pending returns the reminders to send at now: those of the last CatchUp
// not sent yet and still current (an event that has ended is skipped).
func (s *Service) Pending(ctx context.Context, now time.Time) ([]Reminder, error) {
	rs, err := s.Due(ctx, now.Add(-CatchUp), now.Add(time.Nanosecond))
	if err != nil {
		return nil, err
	}
	sent, err := s.DB.SettingsPrefix(ctx, sentPrefix)
	if err != nil {
		return nil, err
	}
	out := rs[:0]
	for _, r := range rs {
		if _, ok := sent[sentPrefix+r.Key]; ok || (!r.Until.IsZero() && !now.Before(r.Until)) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// Upcoming returns the reminders after now, within horizon, that were not
// sent: what a program that sets alarms schedules (decision 0093).
func (s *Service) Upcoming(ctx context.Context, now time.Time, horizon time.Duration) ([]Reminder, error) {
	rs, err := s.Due(ctx, now.Add(time.Nanosecond), now.Add(horizon))
	if err != nil {
		return nil, err
	}
	sent, err := s.DB.SettingsPrefix(ctx, sentPrefix)
	if err != nil {
		return nil, err
	}
	out := rs[:0]
	for _, r := range rs {
		if _, ok := sent[sentPrefix+r.Key]; !ok {
			out = append(out, r)
		}
	}
	return out, nil
}

// MarkSent records keys as sent at now, and forgets those sent more than
// keepSent ago.
func (s *Service) MarkSent(ctx context.Context, keys []string, now time.Time) error {
	sent, err := s.DB.SettingsPrefix(ctx, sentPrefix)
	if err != nil {
		return err
	}
	kv := map[string]string{}
	for k, v := range sent {
		if t, err := time.Parse(time.RFC3339, v); err != nil || now.Sub(t) > keepSent {
			kv[k] = "" // deletes it
		}
	}
	for _, k := range keys {
		kv[sentPrefix+k] = now.UTC().Format(time.RFC3339)
	}
	if len(kv) == 0 {
		return nil
	}
	return s.DB.SetSettings(ctx, kv)
}

// Next returns the time of the first reminder after now, within horizon;
// false when there is none. The apps sleep until then (or a change).
func (s *Service) Next(ctx context.Context, now time.Time, horizon time.Duration) (time.Time, bool, error) {
	rs, err := s.Due(ctx, now.Add(time.Nanosecond), now.Add(horizon))
	if err != nil {
		return time.Time{}, false, err
	}
	if len(rs) == 0 {
		return time.Time{}, false, nil
	}
	return rs[0].At, true, nil
}
