package services

import (
	"context"
	"errors"
	"log/slog"
	gosync "sync"
	"time"

	"life/core/client"
	lsync "life/core/sync"
)

// Sync states shown in the status bar.
const (
	StateNotPaired = "not-paired"
	StateLocal     = "local" // not paired on purpose: "This device only" (decision 0074)
	StateIdle      = "idle"
	StateSyncing   = "syncing"
	StateLocked    = "locked" // another process (the CLI) was syncing
	StateError     = "error"  // the last sync failed; changes wait in the outbox
)

// SyncService runs and reports sync (section 8). It emits sync:started,
// sync:finished (SyncResult), sync:conflict (open conflicts) and
// data:changed.
type SyncService struct {
	a *App

	run1  gosync.Mutex // one sync at a time in this process
	mu    gosync.Mutex // guards the fields below
	p     *planner
	last  *SyncResult
	state string
	poke  chan struct{} // a write by this app: check the database now
	wake  chan struct{} // the plan changed (pause, resume, network)
}

func newSyncService(a *App) *SyncService {
	return &SyncService{a: a, p: newPlanner(a.opts.Schedule), state: StateIdle, poke: make(chan struct{}, 1),
		wake: make(chan struct{}, 1)}
}

// SyncResult is the outcome of one sync.
type SyncResult struct {
	State          string   `json:"state"`
	Error          string   `json:"error,omitempty"`
	At             string   `json:"at"`
	Pulled         int      `json:"pulled"`
	Pushed         int      `json:"pushed"`
	Merged         int      `json:"merged"`
	Conflicts      int      `json:"conflicts"`
	ConflictCopies int      `json:"conflict_copies"`
	Rejected       int      `json:"rejected"`
	Pending        int      `json:"pending"`
	Resync         string   `json:"resync,omitempty"`
	Notices        []string `json:"notices"`
}

// SyncStatus is the sync state of the device (as `life sync status`) plus
// what the app is doing.
type SyncStatus struct {
	client.Status
	State string      `json:"state"`
	Last  *SyncResult `json:"last,omitempty"` // the last sync this app ran
}

// Status reports the server, the outbox, open conflicts and the state.
func (s *SyncService) Status() (*SyncStatus, error) {
	st, err := s.a.c.Status(context.Background())
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := &SyncStatus{Status: *st, State: s.state, Last: s.last}
	if st.Server == "" {
		out.State = StateNotPaired
		if on, _ := s.a.c.LocalOnly(context.Background()); on {
			out.State = StateLocal
		}
	}
	return out, nil
}

// SyncNow syncs at once. full replaces the incremental pull with a snapshot
// (life sync --full).
func (s *SyncService) SyncNow(full bool) (*SyncResult, error) {
	why := "now"
	if full {
		why = "full"
	}
	res := s.syncOnce(context.Background(), full, s.a.auth, why)
	if res.State == StateError || res.State == StateLocked || res.State == StateNotPaired || res.State == StateLocal {
		return res, errors.New(res.Error)
	}
	return res, nil
}

// RetryRejected clears the rejected mark of the changes the server
// refused, as `life sync retry` does, and syncs now so they go again: for
// example once the server is updated (decision 0121). It returns how many;
// a change the server still refuses is rejected again.
func (s *SyncService) RetryRejected() (int, error) {
	n, err := s.a.c.DB.RetryRejected(context.Background())
	if err != nil || n == 0 {
		return n, err
	}
	s.a.log.Info("rejected changes sent again", "changes", n)
	s.localChange()
	return n, nil
}

// foreground records that the app came back to the screen (true) or left
// it (false), and wakes the loop so it plans again.
func (s *SyncService) foreground(on bool) {
	s.mu.Lock()
	if on {
		s.p.resume(s.a.opts.Now())
	} else {
		s.p.pause(s.a.opts.Now())
	}
	s.mu.Unlock()
	s.wakeLoop()
}

// network records a change of the device's network.
func (s *SyncService) network() {
	s.mu.Lock()
	s.p.network(s.a.opts.Now())
	s.mu.Unlock()
	s.wakeLoop()
}

func (s *SyncService) wakeLoop() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// localChange is called after a write by a service.
func (s *SyncService) localChange() {
	s.a.emit.Emit(EventDataChanged, nil)
	select {
	case s.poke <- struct{}{}:
	default:
	}
}

// syncOnce runs one sync cycle with auth and reports it, and writes it to
// the log with why it ran (decision 0067).
func (s *SyncService) syncOnce(ctx context.Context, full bool, auth client.Auth, why string) *SyncResult {
	s.run1.Lock()
	defer s.run1.Unlock()
	s.mu.Lock()
	s.p.begin()
	s.state = StateSyncing
	s.mu.Unlock()
	s.a.emit.Emit(EventSyncStarted, nil)

	start := s.a.opts.Now()
	res, outcome := s.attempt(ctx, full, auth)
	s.logRun(why, res, s.a.opts.Now().Sub(start))

	s.mu.Lock()
	s.p.done(s.a.opts.Now(), outcome)
	s.state, s.last = res.State, res
	s.mu.Unlock()
	s.a.emit.Emit(EventSyncFinished, *res) // a value: the type it is registered with
	if res.Conflicts+res.ConflictCopies > 0 {
		if cs, err := s.a.c.Conflicts(ctx, false); err == nil {
			s.a.emit.Emit(EventSyncConflict, len(cs))
		}
	}
	return res
}

// logRun writes a sync run to the log: an error as an error; conflicts,
// rejected changes and a locked database as warnings; a run that changed
// something as information. A run that changed nothing, and one without a
// server ("not paired"), are debug lines, which the log leaves out, so a
// sync every few minutes does not fill it.
func (s *SyncService) logRun(why string, res *SyncResult, took time.Duration) {
	level := slog.LevelInfo
	switch {
	case res.State == StateError:
		level = slog.LevelError
	case res.State == StateLocked || res.Conflicts+res.ConflictCopies+res.Rejected > 0:
		level = slog.LevelWarn
	case res.State == StateNotPaired, res.State == StateLocal,
		res.Pulled+res.Pushed+res.Merged == 0 && len(res.Notices) == 0 && res.Resync == "":
		level = slog.LevelDebug
	}
	attrs := []any{"why", why, "state", res.State, "took", took.Round(time.Millisecond).String()}
	if res.Error != "" {
		attrs = append(attrs, "error", res.Error)
	} else {
		attrs = append(attrs, "pulled", res.Pulled, "pushed", res.Pushed, "merged", res.Merged,
			"conflicts", res.Conflicts+res.ConflictCopies, "rejected", res.Rejected, "pending", res.Pending)
	}
	if res.Resync != "" {
		attrs = append(attrs, "resync", res.Resync)
	}
	for _, n := range res.Notices {
		attrs = append(attrs, "notice", n)
	}
	s.a.log.Log(context.Background(), level, "sync", attrs...)
}

func (s *SyncService) attempt(ctx context.Context, full bool, auth client.Auth) (*SyncResult, Outcome) {
	res := &SyncResult{At: s.a.ts(s.a.opts.Now()), Notices: []string{}}
	sess, err := s.a.c.Session(ctx, auth)
	if notPaired(err) {
		res.State, res.Error = StateNotPaired, "not paired with a server: pair this device in Settings"
		if on, _ := s.a.c.LocalOnly(ctx); on {
			res.State, res.Error = StateLocal, "this device is used without a server: pair it in Settings → Sync to sync"
		}
		return res, OutcomeNotPaired
	}
	if err != nil {
		res.State, res.Error = StateError, err.Error()
		return res, OutcomeFailed
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	r, err := s.a.c.Sync(ctx, sess, full)
	if errors.Is(err, lsync.ErrLocked) {
		res.State, res.Error = StateLocked, err.Error()
		return res, OutcomeLocked
	}
	if err != nil {
		res.State, res.Error = StateError, err.Error()
		return res, OutcomeFailed
	}
	res.State = StateIdle
	res.Pulled, res.Pushed, res.Merged = r.Pulled, r.Pushed, r.Merged
	res.Conflicts, res.ConflictCopies, res.Rejected, res.Pending = r.Conflicts, r.ConflictCopies, r.Rejected, r.Pending
	res.Resync = r.Resync
	res.Notices = append(res.Notices, r.Notices...)
	return res, OutcomeOK
}

// run is the background loop: it watches the database, plans syncs and
// runs them when due.
func (s *SyncService) run(ctx context.Context, w *client.Watcher) {
	seq, _ := s.a.c.OutboxSeq(ctx)
	s.mu.Lock()
	s.p.start(s.a.opts.Now())
	if seq > 0 {
		// Changes written before the loop started (a phone app paused at
		// once) are not seen as new below: plan them, or a paused app,
		// which skips the sync on start, would keep them until resume.
		s.p.change(s.a.opts.Now())
	}
	s.mu.Unlock()
	poll := time.NewTicker(s.a.opts.Poll)
	defer poll.Stop()
	timer := time.NewTimer(0)
	defer timer.Stop()
	check := func() {
		if ok, err := w.Changed(ctx); err == nil && ok {
			s.a.emit.Emit(EventDataChanged, nil)
		}
		// New outbox rows mean something to send, whoever wrote them.
		if n, err := s.a.c.OutboxSeq(ctx); err == nil && n > seq {
			seq = n
			s.mu.Lock()
			s.p.change(s.a.opts.Now())
			s.mu.Unlock()
		}
	}
	for {
		s.mu.Lock()
		due := s.p.due(s.a.opts.Now())
		next := s.p.next()
		paused := s.p.paused
		s.mu.Unlock()
		if due {
			s.syncOnce(ctx, false, s.a.auth, "auto")
			if ctx.Err() != nil {
				return
			}
			continue
		}
		wait := time.Hour
		if !next.IsZero() {
			wait = max(next.Sub(s.a.opts.Now()), 0)
		}
		timer.Reset(wait)
		// While paused (a phone app off the screen) the database is not
		// polled: nobody else writes it but the background job, whose
		// changes show on resume (wake checks once).
		var polls <-chan time.Time
		if !paused {
			polls = poll.C
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-polls:
			check()
		case <-s.poke:
			check()
		case <-s.wake:
			// Pausing right after a write: the outbox may have grown before
			// the poke was handled; look now so the change syncs at once.
			check()
		}
	}
}
