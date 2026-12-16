package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	gosync "sync"
	"time"

	"life/app/locales"
	"life/core/remind"
)

// Notifications (decision 0092): the reminders of core/remind (decision
// 0091) and sync problems become notifications while the app runs. The
// program posts them its own way (Options.Poster): Wails' notifications
// service on the desktop. Their buttons come back to
// App.NotificationAction.

// Notification actions.
const (
	ActionOpen   = "open"   // show the app on what it is about (also a click on the notification)
	ActionSnooze = "snooze" // again in SnoozeFor
	ActionDone   = "done"   // complete the task
)

// SnoozeFor is how long Snooze puts a reminder off.
const SnoozeFor = 10 * time.Minute

// Notification is one notification for the program to show.
type Notification struct {
	ID      string   `json:"id"`                // the reminder's key; NotificationAction gets it back
	Title   string   `json:"title"`             // what it is about
	Body    string   `json:"body"`              // when: "today at 10:00", "due today"
	Actions []string `json:"actions,omitempty"` // the buttons besides opening: snooze, done
	Labels  []string `json:"labels,omitempty"`  // the buttons' words in the apps' language, as Actions
	Route   string   `json:"route,omitempty"`   // the page Open shows: "#/event/<id>"
}

// Poster shows notifications; nil = this device has none.
type Poster interface {
	Post(n Notification) error
}

// NotifyService runs the notifications (decision 0092) and lets the
// frontend list what is coming and try a notification.
type NotifyService struct {
	a     *App
	wake  chan struct{}
	ready chan struct{} // closed by App.NotificationsReady
	once  gosync.Once

	mu     gosync.Mutex
	posted map[string]Notification // by ID: for the buttons
}

func newNotifyService(a *App) *NotifyService {
	return &NotifyService{a: a, wake: make(chan struct{}, 1), ready: make(chan struct{}), posted: map[string]Notification{}}
}

// Available reports whether this device shows notifications.
func (s *NotifyService) Available() bool { return s.a.opts.Poster != nil }

// UpcomingReminder is a reminder for the Notifications page.
type UpcomingReminder struct {
	Kind   string `json:"kind"`
	At     string `json:"at"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	Route  string `json:"route"`
	Count  int    `json:"count,omitempty"`
	AllDay bool   `json:"all_day,omitempty"`
}

// Upcoming lists the reminders of the next days (1 to 14), by time.
func (s *NotifyService) Upcoming(days int) ([]UpcomingReminder, error) {
	days = min(max(days, 1), 14)
	now := s.a.opts.Now()
	rs, err := s.service().Due(context.Background(), now, now.AddDate(0, 0, days))
	if err != nil {
		return nil, err
	}
	out := make([]UpcomingReminder, 0, len(rs))
	for _, r := range rs {
		n := s.notification(r, now)
		out = append(out, UpcomingReminder{Kind: string(r.Kind), At: s.a.ts(r.At), Title: n.Title, Body: n.Body,
			Route: n.Route, Count: r.Count, AllDay: r.AllDay})
	}
	return out, nil
}

// Test shows a notification now, to see that notifications work here.
func (s *NotifyService) Test() error {
	p := s.a.opts.Poster
	if p == nil {
		return ErrNotOnPlatform
	}
	return p.Post(Notification{ID: "test:" + s.a.opts.Now().UTC().Format(time.RFC3339Nano), Title: "Life",
		Body: s.a.t("notify.test.body"), Route: "#/settings/notifications"})
}

func (s *NotifyService) service() *remind.Service {
	return &remind.Service{DB: s.a.c.DB, Options: remind.OptionsFrom(s.a.c.Config().Config.Notify, s.a.loc())}
}

// poke makes the loop look again: data or settings changed. A program
// that plans (QueuePoster) is asked for a new plan.
func (s *NotifyService) poke() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
	if q, ok := s.a.opts.Poster.(*queuePoster); ok {
		q.refresh()
	}
}

// lookAgain is the longest the loop sleeps: config.toml changed by hand,
// the day changed, the clock jumped.
const lookAgain = 15 * time.Minute

// run sends what is due, then sleeps until the next reminder, a change or
// lookAgain, until ctx ends.
func (s *NotifyService) run(ctx context.Context) {
	if s.a.opts.Poster == nil {
		return
	}
	select { // the program's notifications must have started
	case <-ctx.Done():
		return
	case <-s.ready:
	}
	for {
		now := s.a.opts.Now()
		s.deliver(ctx, now)
		wait := lookAgain
		if next, ok := s.next(ctx, now); ok {
			wait = min(wait, max(next.Sub(now), time.Second))
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-s.wake:
			t.Stop()
		case <-t.C:
		}
	}
}

// next is when the loop must look again for a reminder or a snooze.
func (s *NotifyService) next(ctx context.Context, now time.Time) (time.Time, bool) {
	next, ok, err := s.service().Next(ctx, now, lookAgain)
	if err != nil {
		ok = false
	}
	if at, sok := s.nextSnooze(ctx); sok && (!ok || at.Before(next)) {
		next, ok = at, true
	}
	return next, ok
}

// deliver posts the reminders due at now that were not sent, and the
// snoozed ones that are due again.
func (s *NotifyService) deliver(ctx context.Context, now time.Time) {
	_ = s.a.reloadConfig(false) // the [notify] keys, changed in the file by hand
	rs, err := s.service().Pending(ctx, now)
	if err != nil {
		s.a.log.Error("reminders", "error", err)
		return
	}
	var sent []string
	for _, r := range rs {
		if err := s.post(s.notification(r, now)); err != nil {
			s.a.log.Warn("notification", "key", r.Key, "error", err)
			// Marked sent all the same: a device without a notification
			// server would otherwise try every reminder again and again.
		}
		sent = append(sent, r.Key)
	}
	if len(sent) > 0 {
		if err := s.service().MarkSent(ctx, sent, now); err != nil {
			s.a.log.Error("reminders", "error", err)
		}
	}
	s.deliverSnoozed(ctx, now)
}

func (s *NotifyService) post(n Notification) error {
	s.mu.Lock()
	s.posted[n.ID] = n
	if len(s.posted) > 500 { // a long-running app: forget the oldest buttons
		for k := range s.posted {
			delete(s.posted, k)
			if len(s.posted) <= 400 {
				break
			}
		}
	}
	s.mu.Unlock()
	return s.a.opts.Poster.Post(n)
}

// notification words a reminder, in the apps' language.
func (s *NotifyService) notification(r remind.Reminder, now time.Time) Notification {
	loc := s.a.loc()
	lang := s.a.Lang()
	t := func(key string, args ...any) string { return locales.T(lang, key, args...) }
	n := Notification{ID: r.Key, Title: r.Title, Actions: []string{ActionSnooze}}
	day := dayWord(lang, r.When, now, loc)
	clock := r.When.In(loc).Format("15:04")
	switch r.Kind {
	case remind.Event:
		n.Route = "#/event/" + r.Ref
		if r.Untitled {
			n.Title = t("notify.untitled_event")
		}
		if r.AllDay {
			n.Body = t("notify.event.all_day", "day", day)
		} else {
			n.Body = t("notify.event.at", "day", day, "time", clock)
		}
	case remind.Task:
		n.Route = "#/task/" + r.Ref
		n.Actions = append(n.Actions, ActionDone)
		if r.Untitled {
			n.Title = t("notify.untitled_task")
		}
		switch {
		case r.When.IsZero():
			n.Body = t("notify.task")
		case r.AllDay:
			n.Body = t("notify.due", "day", day)
		default:
			n.Body = t("notify.due_at", "day", day, "time", clock)
		}
	case remind.Memo:
		n.Route = "#/item/" + r.Ref
		n.Body = t("notify.due", "day", day)
	case remind.Overdue:
		n.Route = "#/tasks"
		n.Title = t("notify.overdue", "n", r.Count)
		n.Body = t("notify.overdue.body")
		n.Actions = nil
	}
	for _, a := range n.Actions {
		n.Labels = append(n.Labels, t(actionKeys[a]))
	}
	return n
}

// actionKeys are the catalogue keys of the buttons' words.
var actionKeys = map[string]string{ActionSnooze: "notify.action.snooze", ActionDone: "notify.action.done"}

// dayWord names t's day from now's in lang: today, tomorrow, yesterday,
// or the date ("Mon 2 Jan", with the year when it is another).
func dayWord(lang string, t, now time.Time, loc *time.Location) string {
	ty, tm, td := t.In(loc).Date()
	d := time.Date(ty, tm, td, 0, 0, 0, 0, loc)
	ny, nm, nd := now.In(loc).Date()
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, loc)
	switch d.Sub(today).Round(time.Hour) / (24 * time.Hour) {
	case 0:
		return locales.T(lang, "date.today")
	case 1:
		return locales.T(lang, "date.tomorrow")
	case -1:
		return locales.T(lang, "date.yesterday")
	}
	// i18n: date.weekday.*
	// i18n: date.month.*
	wd := locales.T(lang, fmt.Sprintf("date.weekday.%d", d.Weekday()))
	mon := locales.T(lang, fmt.Sprintf("date.month.%d", tm))
	if ty == ny {
		return locales.T(lang, "date.day", "weekday", wd, "day", td, "month", mon)
	}
	return locales.T(lang, "date.day_year", "weekday", wd, "day", td, "month", mon, "year", ty)
}

// action is a notification's button (or a click on it: ActionOpen). open
// shows the app on a page; the program gives it (App.NotificationAction).
func (s *NotifyService) action(id, action string, open func(route string)) error {
	s.mu.Lock()
	n, ok := s.posted[id]
	s.mu.Unlock()
	if !ok {
		n = s.fromKey(id)
	}
	switch action {
	case ActionOpen, "default", "":
		if open != nil && n.Route != "" {
			open(n.Route)
		}
		return nil
	case ActionSnooze:
		return s.snooze(context.Background(), n, s.a.opts.Now().Add(SnoozeFor))
	case ActionDone:
		kind, ref := splitKey(id)
		if kind != string(remind.Task) || ref == "" {
			return errors.New("not a task")
		}
		_, err := s.a.Tasks.Complete(ref)
		return err
	}
	return fmt.Errorf("unknown notification action %q", action)
}

// splitKey reads a reminder key's kind and object (decision 0091). A
// snoozed reminder's key carries the original one after "snooze:".
func splitKey(key string) (kind, ref string) {
	key = strings.TrimPrefix(key, "snooze:")
	parts := strings.SplitN(key, ":", 3)
	if len(parts) < 2 {
		return parts[0], ""
	}
	return parts[0], parts[1]
}

// fromKey rebuilds what a notification opens from its key alone: the app
// was restarted since it was posted.
func (s *NotifyService) fromKey(key string) Notification {
	kind, ref := splitKey(key)
	n := Notification{ID: key}
	switch remind.Kind(kind) {
	case remind.Event:
		n.Route = "#/event/" + ref
	case remind.Task:
		n.Route = "#/task/" + ref
	case remind.Memo:
		n.Route = "#/item/" + ref
	case remind.Overdue:
		n.Route = "#/tasks"
	case "sync":
		n.Route = "#/conflicts"
	}
	return n
}

// snoozePrefix starts the settings that hold snoozed notifications: the
// notification as JSON, with the time it comes again.
const snoozePrefix = "notify.snooze."

type snoozed struct {
	At time.Time    `json:"at"`
	N  Notification `json:"n"`
}

func (s *NotifyService) snooze(ctx context.Context, n Notification, at time.Time) error {
	id := n.ID
	if !strings.HasPrefix(id, "snooze:") {
		id = "snooze:" + id
	}
	n.ID = id
	b, err := json.Marshal(snoozed{At: at, N: n})
	if err != nil {
		return err
	}
	if err := s.a.c.DB.SetSettings(ctx, map[string]string{snoozePrefix + id: string(b)}); err != nil {
		return err
	}
	s.poke()
	return nil
}

func (s *NotifyService) snoozes(ctx context.Context) map[string]snoozed {
	kv, err := s.a.c.DB.SettingsPrefix(ctx, snoozePrefix)
	if err != nil {
		return nil
	}
	out := map[string]snoozed{}
	for k, v := range kv {
		var sn snoozed
		if json.Unmarshal([]byte(v), &sn) == nil {
			out[k] = sn
		}
	}
	return out
}

func (s *NotifyService) nextSnooze(ctx context.Context) (time.Time, bool) {
	var next time.Time
	for _, sn := range s.snoozes(ctx) {
		if next.IsZero() || sn.At.Before(next) {
			next = sn.At
		}
	}
	return next, !next.IsZero()
}

func (s *NotifyService) deliverSnoozed(ctx context.Context, now time.Time) {
	done := map[string]string{}
	for k, sn := range s.snoozes(ctx) {
		if sn.At.After(now) {
			continue
		}
		if err := s.post(sn.N); err != nil {
			s.a.log.Warn("notification", "key", sn.N.ID, "error", err)
		}
		done[k] = ""
	}
	if len(done) > 0 {
		_ = s.a.c.DB.SetSettings(ctx, done)
	}
}

// failingFor is how long sync fails before the user is told.
const failingFor = time.Hour

// The settings that follow sync failures: when the failures in a row began
// (RFC 3339), and "1" once the user was told. In the settings, as a
// background job lives for one sync (decision 0093).
const (
	failedKey = "notify.sync.failed"
	toldKey   = "notify.sync.told"
)

// syncFinished follows sync results: a sync failing for failingFor is told
// once, until one works again.
func (s *NotifyService) syncFinished(res SyncResult) {
	if s.a.opts.Poster == nil || !s.a.c.Config().Config.Notify.Sync {
		return
	}
	ctx := context.Background()
	now := s.a.opts.Now()
	s.mu.Lock()
	kv, err := s.a.c.DB.SettingsPrefix(ctx, "notify.sync.")
	if err != nil {
		s.mu.Unlock()
		return
	}
	if res.State != StateError {
		if kv[failedKey] != "" || kv[toldKey] != "" {
			_ = s.a.c.DB.SetSettings(ctx, map[string]string{failedKey: "", toldKey: ""})
		}
		s.mu.Unlock()
		return
	}
	since, err := time.Parse(time.RFC3339, kv[failedKey])
	if err != nil {
		since = now
		_ = s.a.c.DB.SetSettings(ctx, map[string]string{failedKey: now.UTC().Format(time.RFC3339)})
	}
	tell := kv[toldKey] == "" && now.Sub(since) >= failingFor
	if tell {
		_ = s.a.c.DB.SetSettings(ctx, map[string]string{toldKey: "1"})
	}
	s.mu.Unlock()
	if tell {
		_ = s.post(Notification{ID: "sync:failing:" + since.UTC().Format(time.RFC3339), Title: s.a.t("notify.sync_failing"),
			Body:  s.a.t("notify.sync_failing.body", "time", since.In(s.a.loc()).Format("15:04"), "error", res.Error),
			Route: "#/settings/sync"})
	}
}

// syncConflicts tells new conflicts after a sync.
func (s *NotifyService) syncConflicts(open int) {
	if s.a.opts.Poster == nil || !s.a.c.Config().Config.Notify.Sync || open == 0 {
		return
	}
	_ = s.post(Notification{ID: "sync:conflicts:" + s.a.opts.Now().UTC().Format(time.RFC3339Nano),
		Title: s.a.t("notify.conflicts", "n", open),
		Body:  s.a.t("notify.conflicts.body"), Route: "#/conflicts"})
}

// backupFailed tells a failed scheduled backup, once a day.
func (s *NotifyService) backupFailed(err error) {
	if s.a.opts.Poster == nil || !s.a.c.Config().Config.Notify.Sync {
		return
	}
	ctx := context.Background()
	day := s.a.opts.Now().In(s.a.loc()).Format(time.DateOnly)
	key := "backup:" + day
	told, _ := s.a.c.DB.SettingsPrefix(ctx, "notify.told.backup:")
	if told["notify.told."+key] != "" {
		return
	}
	kv := map[string]string{"notify.told." + key: "1"}
	for k := range told {
		kv[k] = "" // an earlier day's: forgotten
	}
	_ = s.a.c.DB.SetSettings(ctx, kv)
	_ = s.post(Notification{ID: key, Title: s.a.t("notify.backup_failed"), Body: err.Error(), Route: "#/settings/backup"})
}
