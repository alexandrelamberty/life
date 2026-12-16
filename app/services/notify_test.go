package services

import (
	"errors"
	"strings"
	gosync "sync"
	"testing"
	"time"

	"life/app/locales"
	"life/core/remind"
)

// fakePoster keeps what it is asked to show.
type fakePoster struct {
	mu   gosync.Mutex
	got  []Notification
	fail error
}

func (p *fakePoster) Post(n Notification) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.got = append(p.got, n)
	return p.fail
}

func (p *fakePoster) take() []Notification {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.got
	p.got = nil
	return out
}

func notifyApp(t *testing.T, config string) (*App, *fakePoster, *clock) {
	t.Helper()
	e := newEnv(t)
	e.writeConfig(t, "timezone = \"Europe/Brussels\"\n"+config)
	p := &fakePoster{}
	loc, _ := time.LoadLocation("Europe/Brussels")
	c := &clock{t: time.Date(2026, 12, 7, 9, 0, 0, 0, loc)}
	a, _ := newApp(t, e, func(o *Options) { o.Poster, o.Now = p, c.now })
	must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Home", Holds: []string{"event", "task"}}))
	return a, p, c
}

func TestNotifyDeliver(t *testing.T) {
	a, p, c := notifyApp(t, "")
	task := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{Summary: "Pay rent", Due: When{Date: "2026-12-07", Time: "10:00"}}))
	memo := must[*Item](t)(a.Items.Create(NewItem{Type: "memo", Title: "Call the plumber"}))
	if _, err := a.Items.Set(memo.ID, []string{"due=2026-12-07"}); err != nil {
		t.Fatal(err)
	}

	// 09:30: the memo (09:00) is pending, the task not yet.
	c.set(c.now().Add(30 * time.Minute))
	a.Notify.deliver(ctx, c.now())
	got := p.take()
	if len(got) != 1 || got[0].Title != "Call the plumber" || got[0].Body != "Due today" || got[0].Route != "#/item/"+memo.ID ||
		strings.Join(got[0].Actions, ",") != "snooze" {
		t.Fatalf("09:30: %+v", got)
	}
	// Sent once only.
	a.Notify.deliver(ctx, c.now())
	if got := p.take(); len(got) != 0 {
		t.Fatalf("again: %+v", got)
	}
	// 10:00: the task, with Done.
	c.set(c.now().Add(30 * time.Minute))
	if next, ok := a.Notify.next(ctx, c.now().Add(-time.Minute)); !ok || !next.Equal(c.now()) {
		t.Errorf("next %v %v", next, ok)
	}
	a.Notify.deliver(ctx, c.now())
	got = p.take()
	if len(got) != 1 || got[0].Title != "Pay rent" || got[0].Body != "Due today at 10:00" || got[0].Route != "#/task/"+task.ID ||
		strings.Join(got[0].Actions, ",") != "snooze,done" {
		t.Fatalf("10:00: %+v", got)
	}

	// Snooze: again ten minutes later, once.
	if err := a.NotificationAction(got[0].ID, ActionSnooze, nil); err != nil {
		t.Fatal(err)
	}
	a.Notify.deliver(ctx, c.now())
	if got := p.take(); len(got) != 0 {
		t.Fatalf("snoozed, at once: %+v", got)
	}
	if next, ok := a.Notify.next(ctx, c.now()); !ok || !next.Equal(c.now().Add(SnoozeFor)) {
		t.Errorf("next after snooze %v %v", next, ok)
	}
	c.set(c.now().Add(SnoozeFor))
	a.Notify.deliver(ctx, c.now())
	again := p.take()
	if len(again) != 1 || again[0].Title != "Pay rent" || !strings.HasPrefix(again[0].ID, "snooze:task:") {
		t.Fatalf("after snooze: %+v", again)
	}
	a.Notify.deliver(ctx, c.now())
	if got := p.take(); len(got) != 0 {
		t.Fatalf("snooze twice: %+v", got)
	}

	// Open shows the page; Done completes the task, from the snoozed one too.
	var opened string
	if err := a.NotificationAction(again[0].ID, ActionOpen, func(r string) { opened = r }); err != nil || opened != "#/task/"+task.ID {
		t.Errorf("open: %q %v", opened, err)
	}
	if err := a.NotificationAction(again[0].ID, ActionDone, nil); err != nil {
		t.Fatal(err)
	}
	if d := must[*TaskDetail](t)(a.Tasks.Get(task.ID)); d.Status != "COMPLETED" {
		t.Errorf("done: %s", d.Status)
	}
	if err := a.NotificationAction("memo:"+memo.ID+":2026-12-07", ActionDone, nil); err == nil {
		t.Error("done on a memo")
	}
	// A notification from before a restart still opens from its key.
	opened = ""
	a.NotificationAction("memo:"+memo.ID+":2026-12-01", ActionOpen, func(r string) { opened = r })
	if opened != "#/item/"+memo.ID {
		t.Errorf("open from key: %q", opened)
	}
}

func TestNotifyOff(t *testing.T) {
	a, p, c := notifyApp(t, "[notify]\ntasks = false\n")
	a.Tasks.Save(TaskInput{Summary: "Pay rent", Due: When{Date: "2026-12-07", Time: "10:00"}})
	c.set(c.now().Add(2 * time.Hour))
	a.Notify.deliver(ctx, c.now())
	if got := p.take(); len(got) != 0 {
		t.Fatalf("tasks off: %+v", got)
	}
}

func TestNotifySyncProblems(t *testing.T) {
	a, p, c := notifyApp(t, "")
	fail := SyncResult{State: StateError, Error: "connection refused"}
	a.Notify.syncFinished(fail)
	c.set(c.now().Add(30 * time.Minute))
	a.Notify.syncFinished(fail)
	if got := p.take(); len(got) != 0 {
		t.Fatalf("after 30 min: %+v", got)
	}
	c.set(c.now().Add(31 * time.Minute))
	a.Notify.syncFinished(fail)
	got := p.take()
	if len(got) != 1 || got[0].Title != "Sync is failing" || !strings.Contains(got[0].Body, "connection refused") {
		t.Fatalf("after an hour: %+v", got)
	}
	a.Notify.syncFinished(fail) // told once
	a.Notify.syncFinished(SyncResult{State: StateIdle})
	a.Notify.syncFinished(fail) // a new run of failures starts the hour again
	if got := p.take(); len(got) != 0 {
		t.Fatalf("told twice: %+v", got)
	}

	a.Notify.syncConflicts(2)
	if got := p.take(); len(got) != 1 || got[0].Title != "2 conflicts to resolve" || got[0].Route != "#/conflicts" {
		t.Fatalf("conflicts: %+v", got)
	}
	a.Notify.backupFailed(errors.New("disk full"))
	a.Notify.backupFailed(errors.New("disk full"))
	if got := p.take(); len(got) != 1 || got[0].Title != "Backup failed" {
		t.Fatalf("backup: %+v", got)
	}
	c.set(c.now().Add(24 * time.Hour))
	a.Notify.backupFailed(errors.New("disk full"))
	if got := p.take(); len(got) != 1 {
		t.Fatalf("backup the next day: %+v", got)
	}
}

func TestNotifyUpcomingAndTest(t *testing.T) {
	a, p, _ := notifyApp(t, "")
	a.Tasks.Save(TaskInput{Summary: "Pay rent", Due: When{Date: "2026-12-08"}})
	up := must[[]UpcomingReminder](t)(a.Notify.Upcoming(2))
	if len(up) != 1 || up[0].Kind != "task" || up[0].Body != "Due tomorrow" || up[0].At != "2026-12-08T09:00:00+01:00" {
		t.Fatalf("%+v", up)
	}
	if err := a.Notify.Test(); err != nil || len(p.take()) != 1 {
		t.Fatalf("test: %v", err)
	}
	if !a.Notify.Available() {
		t.Error("available")
	}
}

func TestDayWord(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Brussels")
	now := time.Date(2026, 12, 7, 23, 30, 0, 0, loc)
	for _, c := range []struct {
		t    time.Time
		want string
	}{
		{time.Date(2026, 12, 7, 8, 0, 0, 0, loc), "today"},
		{time.Date(2026, 12, 8, 0, 30, 0, 0, loc), "tomorrow"},
		{time.Date(2026, 12, 6, 12, 0, 0, 0, loc), "yesterday"},
		{time.Date(2026, 12, 10, 12, 0, 0, 0, loc), "Thu 10 Dec"},
		{time.Date(2027, 1, 10, 12, 0, 0, 0, loc), "Sun 10 Jan 2027"},
		{time.Date(2027, 3, 29, 12, 0, 0, 0, loc), "Mon 29 Mar 2027"},
	} {
		if got := dayWord("en", c.t, now, loc); got != c.want {
			t.Errorf("%v: %q, want %q", c.t, got, c.want)
		}
	}
	for _, c := range []struct {
		t    time.Time
		want string
	}{
		{time.Date(2026, 12, 8, 0, 30, 0, 0, loc), "demain"},
		{time.Date(2026, 12, 10, 12, 0, 0, 0, loc), "jeu. 10 déc."},
		{time.Date(2027, 2, 7, 12, 0, 0, 0, loc), "dim. 7 févr. 2027"},
	} {
		if got := dayWord("fr", c.t, now, loc); got != c.want {
			t.Errorf("fr %v: %q, want %q", c.t, got, c.want)
		}
	}
}

func TestNotificationInFrench(t *testing.T) {
	e := newEnv(t)
	e.vars["LANG"] = "fr_BE.UTF-8"
	a, _ := newApp(t, e, nil)
	loc := a.loc()
	now := time.Date(2026, 12, 7, 8, 0, 0, 0, loc)
	n := a.Notify.notification(remind.Reminder{Kind: remind.Task, Title: "Untitled task", Untitled: true,
		When: time.Date(2026, 12, 8, 17, 0, 0, 0, loc), Ref: "t1"}, now)
	if n.Title != "Tâche sans titre" || n.Body != "Échéance demain à 17:00" {
		t.Errorf("task: %q / %q", n.Title, n.Body)
	}
	if len(n.Labels) != 2 || n.Labels[0] != locales.T("fr", "notify.action.snooze") || n.Labels[1] != "Fait" {
		t.Errorf("labels: %q", n.Labels)
	}
	n = a.Notify.notification(remind.Reminder{Kind: remind.Overdue, Title: "3 things past due", Count: 3}, now)
	if n.Title != "3 choses en retard" || n.Labels != nil {
		t.Errorf("overdue: %q %q", n.Title, n.Labels)
	}
}
