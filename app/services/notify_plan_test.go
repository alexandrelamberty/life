package services

import (
	"strings"
	gosync "sync"
	"testing"
	"time"
)

// planApp is an app whose notifications are planned (decision 0093), as on
// Android.
func planApp(t *testing.T, e *env) (*App, *clock, func() int) {
	t.Helper()
	e.writeConfig(t, "timezone = \"Europe/Brussels\"\n")
	loc, _ := time.LoadLocation("Europe/Brussels")
	c := &clock{t: time.Date(2026, 12, 7, 9, 30, 0, 0, loc)}
	var mu gosync.Mutex
	kicks := 0
	kick := func() { mu.Lock(); kicks++; mu.Unlock() }
	a, _ := newApp(t, e, func(o *Options) { o.Poster, o.Now = QueuePoster(kick), c.now })
	return a, c, func() int { mu.Lock(); defer mu.Unlock(); n := kicks; kicks = 0; return n }
}

func ids(ns []Notification) string {
	var out []string
	for _, n := range ns {
		out = append(out, n.Title)
	}
	return strings.Join(out, ",")
}

func TestNotificationPlan(t *testing.T) {
	a, c, kicks := planApp(t, newEnv(t))
	if !a.Notify.Available() {
		t.Error("a planning program shows notifications")
	}
	must[*CollectionInfo](t)(a.Collections.Create(CollectionInput{Kind: "calendar", Name: "Home", Holds: []string{"event", "task"}}))
	task := must[*TaskDetail](t)(a.Tasks.Save(TaskInput{Summary: "Pay rent", Due: When{Date: "2026-12-07", Time: "10:00"}}))
	memo := must[*Item](t)(a.Items.Create(NewItem{Type: "memo", Title: "Call the plumber"}))
	if _, err := a.Items.Set(memo.ID, []string{"due=2026-12-07"}); err != nil {
		t.Fatal(err)
	}
	kicks()

	// 09:30: the memo (09:00) now, the task at 10:00.
	p := must[NotificationPlan](t)(a.NotificationPlan(ctx, 36*time.Hour))
	if ids(p.Now) != "Call the plumber" || len(p.Later) == 0 || p.Later[0].N.Title != "Pay rent" ||
		!p.Later[0].At.Equal(time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)) || p.Later[0].N.Body != "Due today at 10:00" ||
		strings.Join(p.Later[0].N.Actions, ",") != "snooze,done" {
		t.Fatalf("plan: now %+v later %+v", p.Now, p.Later)
	}
	for i := 1; i < len(p.Later); i++ {
		if p.Later[i].At.Before(p.Later[i-1].At) {
			t.Errorf("later not by time: %+v", p.Later)
		}
	}
	taskN := p.Later[0].N
	// The memo counts as sent; the task stays planned.
	p = must[NotificationPlan](t)(a.NotificationPlan(ctx, 36*time.Hour))
	if len(p.Now) != 0 || len(p.Later) == 0 || p.Later[0].N.ID != taskN.ID {
		t.Fatalf("again: now %+v later %+v", p.Now, p.Later)
	}

	// 10:00: the alarm posted the task; it is no longer planned.
	c.set(c.now().Add(30 * time.Minute))
	if err := a.ReminderShown(ctx, taskN.ID); err != nil {
		t.Fatal(err)
	}
	p = must[NotificationPlan](t)(a.NotificationPlan(ctx, 36*time.Hour))
	if len(p.Now) != 0 || (len(p.Later) > 0 && p.Later[0].N.ID == taskN.ID) {
		t.Fatalf("after the alarm: now %+v later %+v", p.Now, p.Later)
	}

	// Snooze, from a process that did not post it: planned at 10:10, asks
	// for a plan.
	if err := a.NotificationActionFor(taskN, ActionSnooze); err != nil {
		t.Fatal(err)
	}
	if kicks() == 0 {
		t.Error("snooze asked for no plan")
	}
	p = must[NotificationPlan](t)(a.NotificationPlan(ctx, 36*time.Hour))
	if len(p.Later) == 0 || p.Later[0].N.ID != "snooze:"+taskN.ID || p.Later[0].N.Title != "Pay rent" ||
		!p.Later[0].At.Equal(c.now().Add(SnoozeFor)) {
		t.Fatalf("snoozed: %+v", p.Later)
	}
	// Its alarm posted it: gone.
	if err := a.ReminderShown(ctx, "snooze:"+taskN.ID); err != nil {
		t.Fatal(err)
	}
	p = must[NotificationPlan](t)(a.NotificationPlan(ctx, 36*time.Hour))
	if len(p.Later) > 0 && strings.HasPrefix(p.Later[0].N.ID, "snooze:") {
		t.Fatalf("snooze shown, still planned: %+v", p.Later)
	}
	// A snooze whose time passed while nothing ran comes now, once.
	a.NotificationActionFor(taskN, ActionSnooze)
	c.set(c.now().Add(time.Hour))
	if p = must[NotificationPlan](t)(a.NotificationPlan(ctx, time.Hour)); ids(p.Now) != "Pay rent" {
		t.Fatalf("late snooze: %+v", p.Now)
	}
	if p = must[NotificationPlan](t)(a.NotificationPlan(ctx, time.Hour)); len(p.Now) != 0 {
		t.Fatalf("late snooze twice: %+v", p.Now)
	}

	// Done from the notification.
	if err := a.NotificationActionFor(taskN, ActionDone); err != nil {
		t.Fatal(err)
	}
	if d := must[*TaskDetail](t)(a.Tasks.Get(task.ID)); d.Status != "COMPLETED" {
		t.Errorf("done: %s", d.Status)
	}

	// The app's own notifications wait for the plan.
	kicks()
	if err := a.Notify.Test(); err != nil {
		t.Fatal(err)
	}
	if kicks() == 0 {
		t.Error("test asked for no plan")
	}
	if p = must[NotificationPlan](t)(a.NotificationPlan(ctx, time.Hour)); ids(p.Now) != "Life" {
		t.Fatalf("queued: %+v", p.Now)
	}
	if p = must[NotificationPlan](t)(a.NotificationPlan(ctx, time.Hour)); len(p.Now) != 0 {
		t.Fatalf("queued twice: %+v", p.Now)
	}
}

// A background job opens the app for one sync: the failures in a row are
// counted across apps.
func TestNotifySyncFailingAcrossRuns(t *testing.T) {
	e := newEnv(t)
	fail := SyncResult{State: StateError, Error: "connection refused"}
	a, c, _ := planApp(t, e)
	a.Notify.syncFinished(fail)

	b, cb, _ := planApp(t, e)
	cb.set(c.now().Add(time.Hour))
	b.Notify.syncFinished(fail)
	p := must[NotificationPlan](t)(b.NotificationPlan(ctx, time.Hour))
	if ids(p.Now) != "Sync is failing" || !strings.Contains(p.Now[0].Body, "Since 09:30") {
		t.Fatalf("failing: %+v", p.Now)
	}
	b.Notify.syncFinished(fail)
	if p = must[NotificationPlan](t)(b.NotificationPlan(ctx, time.Hour)); len(p.Now) != 0 {
		t.Fatalf("told twice: %+v", p.Now)
	}
	// Works again, then fails: a new run of failures.
	b.Notify.syncFinished(SyncResult{State: StateIdle})
	b.Notify.syncFinished(fail)
	cb.set(cb.now().Add(time.Hour))
	b.Notify.syncFinished(fail)
	if p = must[NotificationPlan](t)(b.NotificationPlan(ctx, time.Hour)); ids(p.Now) != "Sync is failing" {
		t.Fatalf("new run: %+v", p.Now)
	}
}
