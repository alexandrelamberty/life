package services

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	gosync "sync"
	"time"
)

// Notifications on a device whose program schedules them itself (decision
// 0093): the Android app cannot keep a loop running while it is closed, so
// it asks for a plan (what to post now, what to post later) and sets
// alarms; an alarm posts its notification and tells ReminderShown. The
// notifications the app makes on its own (sync problems, a test) wait in
// the settings for the next plan: QueuePoster.

// queuePrefix starts the settings that hold notifications waiting for the
// program to post them.
const queuePrefix = "notify.queue."

// queuePoster keeps notifications in the settings for the next plan, and
// asks the program for one (kick).
type queuePoster struct {
	a    *App
	kick func()
}

// QueuePoster is the Poster of a program that posts notifications from
// plans (NotificationPlan). kick asks the program for a plan soon; nil =
// it asks on its own (a background job).
func QueuePoster(kick func()) Poster { return &queuePoster{kick: kick} }

func (q *queuePoster) Post(n Notification) error {
	if q.a == nil {
		return ErrNotOnPlatform
	}
	b, err := json.Marshal(n)
	if err != nil {
		return err
	}
	if err := q.a.c.DB.SetSettings(context.Background(), map[string]string{queuePrefix + n.ID: string(b)}); err != nil {
		return err
	}
	q.refresh()
	return nil
}

func (q *queuePoster) refresh() {
	if q.kick != nil {
		q.kick()
	}
}

// ScheduledNotification is a notification to post at a time.
type ScheduledNotification struct {
	At   time.Time    `json:"-"`
	AtMS int64        `json:"at_ms"` // At in Unix milliseconds, for Java's AlarmManager
	N    Notification `json:"n"`
}

func scheduled(at time.Time, n Notification) ScheduledNotification {
	return ScheduledNotification{At: at, AtMS: at.UnixMilli(), N: n}
}

// NotificationPlan is what a program posts now and what it schedules.
type NotificationPlan struct {
	Now   []Notification          `json:"now"`
	Later []ScheduledNotification `json:"later"`
}

// planMu makes plans one at a time: the app and a background job in one
// process must not both post the same reminder.
var planMu gosync.Mutex

// NotificationPlan returns the notifications to post now (they count as
// sent) and those of the next horizon, by time. The program replaces the
// alarms it set with the plan's.
func (a *App) NotificationPlan(ctx context.Context, horizon time.Duration) (NotificationPlan, error) {
	planMu.Lock()
	defer planMu.Unlock()
	s := a.Notify
	_ = a.reloadConfig(false)
	now := a.opts.Now()
	plan := NotificationPlan{Now: []Notification{}, Later: []ScheduledNotification{}}

	rs, err := s.service().Pending(ctx, now)
	if err != nil {
		return plan, err
	}
	var sent []string
	for _, r := range rs {
		plan.Now = append(plan.Now, s.notification(r, now))
		sent = append(sent, r.Key)
	}
	if len(sent) > 0 {
		if err := s.service().MarkSent(ctx, sent, now); err != nil {
			return plan, err
		}
	}

	done := map[string]string{}
	queued, err := a.c.DB.SettingsPrefix(ctx, queuePrefix)
	if err != nil {
		return plan, err
	}
	for k, v := range queued {
		var n Notification
		if json.Unmarshal([]byte(v), &n) == nil {
			plan.Now = append(plan.Now, n)
		}
		done[k] = ""
	}
	for k, sn := range s.snoozes(ctx) {
		switch {
		case !sn.At.After(now):
			plan.Now = append(plan.Now, sn.N)
			done[k] = ""
		case sn.At.Before(now.Add(horizon)):
			plan.Later = append(plan.Later, scheduled(sn.At, sn.N))
		}
	}
	if len(done) > 0 {
		if err := a.c.DB.SetSettings(ctx, done); err != nil {
			return plan, err
		}
	}

	later, err := s.service().Upcoming(ctx, now, horizon)
	if err != nil {
		return plan, err
	}
	for _, r := range later {
		plan.Later = append(plan.Later, scheduled(r.At, s.notification(r, r.At)))
	}
	sortScheduled(plan.Later)
	return plan, nil
}

func sortScheduled(l []ScheduledNotification) {
	slices.SortStableFunc(l, func(a, b ScheduledNotification) int { return a.At.Compare(b.At) })
}

// ReminderShown records that the program posted a planned notification
// from an alarm: a reminder is sent, a snooze is over.
func (a *App) ReminderShown(ctx context.Context, id string) error {
	planMu.Lock()
	defer planMu.Unlock()
	if strings.HasPrefix(id, "snooze:") {
		return a.c.DB.SetSettings(ctx, map[string]string{snoozePrefix + id: ""})
	}
	return a.Notify.service().MarkSent(ctx, []string{id}, a.opts.Now())
}

// NotificationActionFor is NotificationAction for a program that keeps the
// notification itself (the Android app: the process that posted it may be
// gone).
func (a *App) NotificationActionFor(n Notification, action string) error {
	a.Notify.mu.Lock()
	a.Notify.posted[n.ID] = n
	a.Notify.mu.Unlock()
	return a.Notify.action(n.ID, action, nil)
}
