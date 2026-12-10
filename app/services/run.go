package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	gosync "sync"
	"sync/atomic"
	"time"
)

// Running code blocks (decision 0039). A fenced block marked
// "<language> run" in a saved item gets a Run button on the desktop. Start
// takes the item and the block's number, never code: the code is read again
// from the saved body (render.RunBlocks), so nothing on the page can change
// what runs. The block runs with the language's program from config.toml
// ([app.run], off by default), in the home directory, without input, until
// it exits, is stopped, runs out of time or writes more than MaxRunOutput.
// Its output arrives as events and is not saved.

// Events of a run; their data carries the run's ID.
const (
	EventRunOutput = "run:output" // RunOutput: a chunk of output
	EventRunDone   = "run:done"   // RunDone: the run ended
)

// MaxRunOutput is how much output a run may write before it is stopped.
const MaxRunOutput = 1 << 20

// runWaitDelay is how long a run waits, once its program exited, for
// processes it left running to close the output; then they are killed.
const runWaitDelay = 500 * time.Millisecond

// RunOutput is a chunk of a run's output.
type RunOutput struct {
	ID     string `json:"id"`
	Stream string `json:"stream"` // stdout or stderr
	Text   string `json:"text"`
}

// RunDone ends a run.
type RunDone struct {
	ID       string `json:"id"`
	Exit     int    `json:"exit"`  // the exit code; -1 when killed or not started
	Error    string `json:"error"` // why it did not finish by itself, or could not start
	Millis   int64  `json:"millis"`
	Cut      bool   `json:"cut"`       // stopped after MaxRunOutput
	TimedOut bool   `json:"timed_out"` // stopped after the timeout
	Stopped  bool   `json:"stopped"`   // stopped by Stop
}

// RunService runs code blocks.
type RunService struct {
	a     *App
	mu    gosync.Mutex
	runs  map[string]*run
	next  atomic.Int64
	limit int // MaxRunOutput; smaller in tests
}

type run struct {
	id      string
	cmd     *exec.Cmd
	mu      gosync.Mutex
	written int
	cut     bool
	timeout bool
	stopped bool
}

func newRunService(a *App) *RunService {
	return &RunService{a: a, runs: map[string]*run{}, limit: MaxRunOutput}
}

// ErrRunOff: running code is off in config.toml.
var ErrRunOff = errors.New("running code is off")

// Start runs block (numbered from 0 in the item's saved body) and returns
// the run's ID; output and the end arrive as events.
func (s *RunService) Start(itemID string, block int) (string, error) {
	if !s.a.opts.Platform.RunCode {
		return "", ErrNotOnPlatform
	}
	cfg := s.a.c.Config()
	rc := cfg.Config.App.Run
	if !rc.Enabled {
		return "", fmt.Errorf("%w: set enabled = true under [app.run] in %s", ErrRunOff, cfg.File)
	}
	it, err := s.a.c.DB.Item(context.Background(), itemID)
	if err != nil {
		return "", err
	}
	blocks := s.a.render.RunBlocks(it.Body)
	if block < 0 || block >= len(blocks) {
		return "", fmt.Errorf("the item has no runnable block %d (save the item first?)", block+1)
	}
	b := blocks[block]
	argv, ok := rc.Command(b.Lang)
	if !ok {
		return "", fmt.Errorf("no program runs %q: add it under [app.run.languages] in %s", b.Lang, cfg.File)
	}
	if _, err := exec.LookPath(argv[0]); err != nil {
		return "", fmt.Errorf("%s: %w", argv[0], err)
	}

	r := &run{id: fmt.Sprintf("run-%d", s.next.Add(1))}
	r.cmd = exec.Command(argv[0], append(argv[1:], b.Code)...)
	if home, err := os.UserHomeDir(); err == nil {
		r.cmd.Dir = home
	}
	r.cmd.Stdin = nil // reads from the null device
	r.cmd.Stdout = &runWriter{s: s, r: r, stream: "stdout"}
	r.cmd.Stderr = &runWriter{s: s, r: r, stream: "stderr"}
	r.cmd.WaitDelay = runWaitDelay
	ownGroup(r.cmd)
	start := time.Now()
	if err := r.cmd.Start(); err != nil {
		return "", err
	}
	s.mu.Lock()
	s.runs[r.id] = r
	s.mu.Unlock()

	timer := time.AfterFunc(rc.TimeoutDuration(), func() { s.kill(r, func() { r.timeout = true }) })
	go func() {
		err := r.cmd.Wait()
		timer.Stop()
		killGroup(r.cmd) // whatever it left running
		s.mu.Lock()
		delete(s.runs, r.id)
		s.mu.Unlock()
		r.mu.Lock()
		done := RunDone{ID: r.id, Exit: r.cmd.ProcessState.ExitCode(), Millis: time.Since(start).Milliseconds(),
			Cut: r.cut, TimedOut: r.timeout, Stopped: r.stopped}
		r.mu.Unlock()
		if done.TimedOut || done.Cut || done.Stopped {
			done.Exit = -1 // killed: Unix reports a signal, Windows exit code 1
		}
		switch {
		case done.TimedOut:
			done.Error = "stopped after " + rc.TimeoutDuration().String()
		case done.Cut:
			done.Error = "stopped after 1 MB of output"
		case done.Stopped:
			done.Error = "stopped"
		case err != nil && done.Exit == -1:
			done.Error = err.Error()
		}
		s.a.emit.Emit(EventRunDone, done)
	}()
	return r.id, nil
}

// Stop ends a run and every process it started. A run that already ended
// is no error.
func (s *RunService) Stop(id string) error {
	s.mu.Lock()
	r := s.runs[id]
	s.mu.Unlock()
	if r != nil {
		s.kill(r, func() { r.stopped = true })
	}
	return nil
}

// stopAll ends every run (the app is closing).
func (s *RunService) stopAll() {
	s.mu.Lock()
	runs := make([]*run, 0, len(s.runs))
	for _, r := range s.runs {
		runs = append(runs, r)
	}
	s.mu.Unlock()
	for _, r := range runs {
		s.kill(r, func() { r.stopped = true })
	}
}

func (s *RunService) kill(r *run, why func()) {
	r.mu.Lock()
	why()
	r.mu.Unlock()
	killGroup(r.cmd)
}

// runWriter sends a stream's output as events, up to the run's limit.
type runWriter struct {
	s      *RunService
	r      *run
	stream string
}

func (w *runWriter) Write(p []byte) (int, error) {
	w.r.mu.Lock()
	room := w.s.limit - w.r.written
	if room <= 0 {
		w.r.mu.Unlock()
		return len(p), nil // dropped; the run is being stopped
	}
	chunk := p
	over := len(chunk) > room
	if over {
		chunk = chunk[:room]
		w.r.cut = true
	}
	w.r.written += len(chunk)
	w.r.mu.Unlock()
	w.s.a.emit.Emit(EventRunOutput, RunOutput{ID: w.r.id, Stream: w.stream, Text: string(chunk)})
	if over {
		killGroup(w.r.cmd)
	}
	return len(p), nil
}
