package services

import (
	"testing"
	"time"
)

func TestPlanner(t *testing.T) {
	s := Schedule{Debounce: 3 * time.Second, Every: 5 * time.Minute, Retry: 30 * time.Second}
	t0 := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	at := func(d time.Duration) time.Time { return t0.Add(d) }
	type step struct {
		do   string // start, change, begin, ok, failed, locked, unpaired, pause, resume, network, check
		at   time.Duration
		due  bool          // for check: whether a sync is due at `at`
		next time.Duration // for check: expected next() - t0; -1 = none
	}
	none := time.Duration(-1)
	cases := []struct {
		name  string
		steps []step
	}{
		{"sync on start", []step{
			{do: "check", at: 0, due: false, next: none},
			{do: "start", at: 0},
			{do: "check", at: 0, due: true, next: 0},
		}},
		{"periodic after a good sync", []step{
			{do: "start", at: 0}, {do: "begin"}, {do: "ok", at: time.Second},
			{do: "check", at: 2 * time.Minute, due: false, next: 5*time.Minute + time.Second},
			{do: "check", at: 5*time.Minute + time.Second, due: true, next: 5*time.Minute + time.Second},
		}},
		{"debounce: changes push the sync back", []step{
			{do: "start", at: 0}, {do: "begin"}, {do: "ok", at: 0},
			{do: "change", at: 10 * time.Second},
			{do: "check", at: 12 * time.Second, due: false, next: 13 * time.Second},
			{do: "change", at: 12 * time.Second},
			{do: "check", at: 13 * time.Second, due: false, next: 15 * time.Second},
			{do: "check", at: 15 * time.Second, due: true, next: 15 * time.Second},
		}},
		{"a change does not delay a sooner periodic sync", []step{
			{do: "start", at: 0}, {do: "begin"}, {do: "ok", at: 0},
			{do: "change", at: 5*time.Minute - time.Second},
			{do: "check", at: 5 * time.Minute, due: true, next: 5 * time.Minute},
		}},
		{"no second sync while one runs; a change during it plans another", []step{
			{do: "start", at: 0}, {do: "begin"},
			{do: "change", at: time.Second},
			{do: "check", at: 10 * time.Second, due: false, next: 0}, // running
			{do: "ok", at: 10 * time.Second},
			{do: "check", at: 10 * time.Second, due: true, next: 4 * time.Second},
		}},
		{"a change before the sync starts is covered by it", []step{
			{do: "start", at: 0}, {do: "change", at: 0}, {do: "begin"}, {do: "ok", at: time.Second},
			{do: "check", at: 10 * time.Second, due: false, next: 5*time.Minute + time.Second},
		}},
		{"lock busy: retry soon", []step{
			{do: "start", at: 0}, {do: "begin"}, {do: "locked", at: 0},
			{do: "check", at: 29 * time.Second, due: false, next: 30 * time.Second},
			{do: "check", at: 30 * time.Second, due: true, next: 30 * time.Second},
		}},
		{"failure: next period, outbox kept", []step{
			{do: "start", at: 0}, {do: "begin"}, {do: "failed", at: 0},
			{do: "check", at: time.Minute, due: false, next: 5 * time.Minute},
		}},
		{"not paired: nothing planned until a change", []step{
			{do: "start", at: 0}, {do: "begin"}, {do: "unpaired", at: 0},
			{do: "check", at: time.Hour, due: false, next: none},
			{do: "change", at: time.Hour},
			{do: "check", at: time.Hour + 3*time.Second, due: true, next: time.Hour + 3*time.Second},
		}},
		// The phone (decision 0034).
		{"paused: no periodic sync", []step{
			{do: "start", at: 0}, {do: "begin"}, {do: "ok", at: 0},
			{do: "pause", at: time.Minute},
			{do: "check", at: time.Hour, due: false, next: none},
		}},
		{"pause syncs a waiting change at once", []step{
			{do: "start", at: 0}, {do: "begin"}, {do: "ok", at: 0},
			{do: "change", at: 10 * time.Second},
			{do: "pause", at: 11 * time.Second},
			{do: "check", at: 11 * time.Second, due: true, next: 11 * time.Second},
			{do: "begin"}, {do: "ok", at: 12 * time.Second},
			{do: "check", at: time.Hour, due: false, next: none},
		}},
		{"a change while paused is synced at once", []step{
			{do: "start", at: 0}, {do: "begin"}, {do: "ok", at: 0},
			{do: "pause", at: time.Minute},
			{do: "change", at: 2 * time.Minute},
			{do: "check", at: 2 * time.Minute, due: true, next: 2 * time.Minute},
		}},
		{"paused: a busy lock is not retried", []step{
			{do: "start", at: 0}, {do: "pause", at: 0}, {do: "change", at: 0},
			{do: "check", at: 0, due: true, next: 0},
			{do: "begin"}, {do: "locked", at: 3 * time.Second},
			{do: "check", at: time.Hour, due: false, next: none},
		}},
		{"resume syncs at once", []step{
			{do: "start", at: 0}, {do: "begin"}, {do: "ok", at: 0},
			{do: "pause", at: time.Minute},
			{do: "resume", at: time.Hour},
			{do: "check", at: time.Hour, due: true, next: time.Hour},
		}},
		{"resume while a sync runs: another one after it", []step{
			{do: "start", at: 0}, {do: "pause", at: 0}, {do: "change", at: 0},
			{do: "begin"}, {do: "resume", at: 4 * time.Second},
			{do: "check", at: 4 * time.Second, due: false, next: 4 * time.Second}, // running
			{do: "ok", at: 5 * time.Second},
			{do: "check", at: 5 * time.Second, due: false, next: 5*time.Minute + 5*time.Second},
		}},
		{"network back after a failure: sync now", []step{
			{do: "start", at: 0}, {do: "begin"}, {do: "failed", at: 0},
			{do: "network", at: time.Minute},
			{do: "check", at: time.Minute, due: true, next: time.Minute},
		}},
		{"network change after a good sync: keep the period", []step{
			{do: "start", at: 0}, {do: "begin"}, {do: "ok", at: 0},
			{do: "network", at: time.Minute},
			{do: "check", at: time.Minute, due: false, next: 5 * time.Minute},
		}},
		{"network change while paused: wait for resume", []step{
			{do: "start", at: 0}, {do: "begin"}, {do: "failed", at: 0},
			{do: "pause", at: time.Minute}, {do: "network", at: 2 * time.Minute},
			{do: "check", at: 2 * time.Minute, due: false, next: none},
			{do: "resume", at: 3 * time.Minute},
			{do: "check", at: 3 * time.Minute, due: true, next: 3 * time.Minute},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := newPlanner(s)
			for i, st := range c.steps {
				now := at(st.at)
				switch st.do {
				case "start":
					p.start(now)
				case "change":
					p.change(now)
				case "begin":
					p.begin()
				case "ok":
					p.done(now, OutcomeOK)
				case "failed":
					p.done(now, OutcomeFailed)
				case "locked":
					p.done(now, OutcomeLocked)
				case "unpaired":
					p.done(now, OutcomeNotPaired)
				case "pause":
					p.pause(now)
				case "resume":
					p.resume(now)
				case "network":
					p.network(now)
				case "check":
					if got := p.due(now); got != st.due {
						t.Errorf("step %d: due = %v", i, got)
					}
					want := time.Time{}
					if st.next != none {
						want = at(st.next)
					}
					if got := p.next(); !got.Equal(want) {
						t.Errorf("step %d: next = %v, want %v", i, got.Sub(t0), st.next)
					}
				default:
					t.Fatalf("bad step %q", st.do)
				}
			}
		})
	}
}
