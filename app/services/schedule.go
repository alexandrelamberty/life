package services

import "time"

// Schedule is when the app syncs (section 8, "When clients sync"): on
// start, after local changes once they settle, and periodically.
type Schedule struct {
	Debounce time.Duration // quiet time after the last change before syncing
	Every    time.Duration // periodic sync, counted from the end of the last one
	Retry    time.Duration // next try after another process held the sync lock
}

// DefaultSchedule is the desktop schedule of section 8.
var DefaultSchedule = Schedule{Debounce: 3 * time.Second, Every: 5 * time.Minute, Retry: 30 * time.Second}

// Outcome is how a sync attempt ended, for the planner.
type Outcome int

const (
	OutcomeOK        Outcome = iota
	OutcomeFailed            // network or server error: try again at the next period
	OutcomeLocked            // another process (the CLI) is syncing: try again soon
	OutcomeNotPaired         // not logged in: only changes and SyncNow matter
)

// planner decides when the next sync is due. It is pure: the caller passes
// the time, so tests drive it with a fake clock.
//
// On a phone the app is paused when it leaves the screen (decision 0034):
// then only local changes are synced, at once, because Android may end the
// process at any time; periodic syncs and retries wait for resume, which
// syncs at once. While paused, the background job syncs.
type planner struct {
	s        Schedule
	changeAt time.Time // trailing debounce after the last change; zero = none
	tickAt   time.Time // next periodic (or retry) sync; zero = none
	running  bool
	paused   bool
	failed   bool // the last sync failed (network or server)
}

func newPlanner(s Schedule) *planner { return &planner{s: s} }

// start plans the sync on start.
func (p *planner) start(now time.Time) { p.tickAt = now }

// change records a local change: sync once changes stop for Debounce.
// While paused nobody is typing, so it syncs at once.
func (p *planner) change(now time.Time) {
	if p.paused {
		p.changeAt = now
		return
	}
	p.changeAt = now.Add(p.s.Debounce)
}

// pause: the app left the screen. A change waiting for its debounce is
// synced now; nothing else is planned until resume.
func (p *planner) pause(now time.Time) {
	p.paused = true
	if !p.changeAt.IsZero() {
		p.changeAt = now
	}
}

// resume: the app is back on the screen; sync now.
func (p *planner) resume(now time.Time) {
	p.paused = false
	p.tickAt = now
}

// network: the device's network changed. After a failed sync, try again
// now instead of waiting for the next period.
func (p *planner) network(now time.Time) {
	if p.failed && !p.paused {
		p.tickAt = now
	}
}

// next is when the next sync is due; zero when none is planned.
func (p *planner) next() time.Time {
	if p.paused {
		return p.changeAt
	}
	switch {
	case p.changeAt.IsZero():
		return p.tickAt
	case p.tickAt.IsZero() || p.changeAt.Before(p.tickAt):
		return p.changeAt
	}
	return p.tickAt
}

// due reports whether a sync should start now.
func (p *planner) due(now time.Time) bool {
	n := p.next()
	return !p.running && !n.IsZero() && !n.After(now)
}

// begin marks a sync as started. Changes made from now on plan another one.
func (p *planner) begin() {
	p.running = true
	p.changeAt = time.Time{}
}

// done records how a sync ended and plans the next periodic one.
func (p *planner) done(now time.Time, o Outcome) {
	p.running = false
	p.failed = o == OutcomeFailed
	switch o {
	case OutcomeLocked:
		p.tickAt = now.Add(p.s.Retry)
	case OutcomeNotPaired:
		p.tickAt = time.Time{}
	default:
		p.tickAt = now.Add(p.s.Every)
	}
}
