package services

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	gosync "sync"
	"time"

	"life/core/model"
)

// The app's log (decision 0067): what the app tells about itself (the tray,
// windows, sync runs, errors) goes to app.log in the state directory, one
// line per record, and Settings → Logs shows it. The file is capped:
// past LogMaxBytes it becomes app.log.1 (the one before is dropped) and a
// new app.log starts, so the log never takes more than twice that.
//
// A line is the time, the level, the message quoted, then key=value
// attributes, a value quoted when it needs it:
//
//	2026-12-13T09:30:00.123+01:00 INFO "sync" why=auto state=idle pulled=3 pushed=1

// LogFileName is the log's name in the state directory.
const LogFileName = "app.log"

// LogMaxBytes is the size at which the log starts afresh.
const LogMaxBytes = 256 << 10

const logTimeLayout = "2006-01-02T15:04:05.000Z07:00"

// logFile appends to the log, starting a new file past max bytes. Safe for
// use by several goroutines; the file is opened on the first write.
type logFile struct {
	mu   gosync.Mutex
	path string
	max  int64
	f    *os.File
	size int64
}

func (l *logFile) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		if err := l.open(); err != nil {
			return 0, err
		}
	}
	if l.size > 0 && l.size+int64(len(p)) > l.max {
		l.f.Close()
		l.f = nil
		if err := os.Rename(l.path, l.path+".1"); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return 0, err
		}
		if err := l.open(); err != nil {
			return 0, err
		}
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	return n, err
}

func (l *logFile) open() error {
	if err := os.MkdirAll(filepath.Dir(l.path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	l.f, l.size = f, st.Size()
	return nil
}

func (l *logFile) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	err := l.f.Close()
	l.f = nil
	return err
}

// lineHandler is a slog.Handler writing the log's lines.
type lineHandler struct {
	w      io.Writer
	mu     *gosync.Mutex // one line at a time, across WithAttrs copies
	level  slog.Leveler
	attrs  []slog.Attr
	prefix string // the groups, "a.b."
}

func newLineHandler(w io.Writer, level slog.Leveler) *lineHandler {
	return &lineHandler{w: w, mu: &gosync.Mutex{}, level: level}
}

func (h *lineHandler) Enabled(_ context.Context, l slog.Level) bool { return l >= h.level.Level() }

func (h *lineHandler) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder
	t := r.Time
	if t.IsZero() {
		t = time.Now()
	}
	b.WriteString(t.Format(logTimeLayout))
	b.WriteByte(' ')
	b.WriteString(r.Level.String())
	b.WriteByte(' ')
	b.WriteString(strconv.Quote(r.Message))
	for _, a := range h.attrs {
		writeAttr(&b, "", a)
	}
	r.Attrs(func(a slog.Attr) bool {
		writeAttr(&b, h.prefix, a)
		return true
	})
	b.WriteByte('\n')
	h.mu.Lock()
	defer h.mu.Unlock()
	_, err := io.WriteString(h.w, b.String())
	return err
}

func writeAttr(b *strings.Builder, prefix string, a slog.Attr) {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return
	}
	if a.Value.Kind() == slog.KindGroup {
		for _, g := range a.Value.Group() {
			writeAttr(b, prefix+a.Key+".", g)
		}
		return
	}
	v := a.Value.String()
	if a.Value.Kind() == slog.KindTime {
		v = a.Value.Time().Format(logTimeLayout)
	}
	b.WriteByte(' ')
	b.WriteString(prefix + a.Key)
	b.WriteByte('=')
	if v == "" || strings.ContainsAny(v, " =\"\n\t\\") {
		v = strconv.Quote(v)
	}
	b.WriteString(v)
}

func (h *lineHandler) WithAttrs(as []slog.Attr) slog.Handler {
	c := *h
	c.attrs = slices.Clone(h.attrs)
	for _, a := range as {
		if h.prefix != "" {
			a.Key = h.prefix + a.Key
		}
		c.attrs = append(c.attrs, a)
	}
	return &c
}

func (h *lineHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	c := *h
	c.prefix = h.prefix + name + "."
	return &c
}

// LogEntry is a line of the log for Settings → Logs.
type LogEntry struct {
	Time    string `json:"time"`  // RFC 3339 with milliseconds
	Level   string `json:"level"` // DEBUG, INFO, WARN, ERROR
	Message string `json:"message"`
	Attrs   string `json:"attrs"` // the key=value part, as written
}

// parseLogLine reads a line of the log; false for anything else (a line
// cut short, text another program wrote).
func parseLogLine(s string) (LogEntry, bool) {
	ts, rest, ok := strings.Cut(s, " ")
	if !ok {
		return LogEntry{}, false
	}
	if _, err := time.Parse(logTimeLayout, ts); err != nil {
		return LogEntry{}, false
	}
	lvl, rest, ok := strings.Cut(rest, " ")
	if !ok || levelOf(lvl) == nil {
		return LogEntry{}, false
	}
	q, err := strconv.QuotedPrefix(rest)
	if err != nil {
		return LogEntry{}, false
	}
	msg, _ := strconv.Unquote(q)
	return LogEntry{Time: ts, Level: lvl, Message: msg, Attrs: strings.TrimSpace(rest[len(q):])}, true
}

// levelOf reads a level name; nil for none. Levels between the four named
// ones are written as "INFO+2" and the like; they read as the level below.
func levelOf(s string) *slog.Level {
	base, _, _ := strings.Cut(s, "+")
	base, _, _ = strings.Cut(base, "-")
	var l slog.Level
	switch base {
	case "DEBUG":
		l = slog.LevelDebug
	case "INFO":
		l = slog.LevelInfo
	case "WARN":
		l = slog.LevelWarn
	case "ERROR":
		l = slog.LevelError
	default:
		return nil
	}
	return &l
}

// readLog returns the log's entries at minLevel or above, newest first, at
// most limit (0 = all): app.log.1, then app.log.
func readLog(path string, minLevel slog.Level, limit int) ([]LogEntry, error) {
	var all []LogEntry
	for _, p := range []string{path + ".1", path} {
		f, err := os.Open(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			e, ok := parseLogLine(sc.Text())
			if !ok || *levelOf(e.Level) < minLevel {
				continue
			}
			all = append(all, e)
		}
		err = sc.Err()
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	slices.Reverse(all)
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	if all == nil {
		all = []LogEntry{}
	}
	return all, nil
}

// LogTo opens the log in stateDir for a process that has no App, such as
// the Android background job before it opens the database. Close the
// returned closer when done.
func LogTo(stateDir string) (*slog.Logger, io.Closer) {
	lf := &logFile{path: filepath.Join(stateDir, LogFileName), max: LogMaxBytes}
	return slog.New(newLineHandler(lf, slog.LevelInfo)), lf
}

// LogService serves Settings → Logs.
type LogService struct{ a *App }

// Entries lists the log's entries at level or above (debug, info, warn,
// error; "" = info), newest first, at most limit (0 = all).
func (s *LogService) Entries(level string, limit int) ([]LogEntry, error) {
	min := slog.LevelInfo
	if level != "" {
		l := levelOf(strings.ToUpper(level))
		if l == nil {
			return nil, &model.ValidationError{Field: "level", Msg: "want debug, info, warn or error"}
		}
		min = *l
	}
	return readLog(s.File(), min, limit)
}

// File is where the log is.
func (s *LogService) File() string { return filepath.Join(s.a.c.Cfg.Paths.StateDir, LogFileName) }

// Open opens the log in the system's program for text. Not on Android:
// ErrNotOnPlatform.
func (s *LogService) Open() error {
	if !s.a.opts.Platform.OpenFiles {
		return ErrNotOnPlatform
	}
	if _, err := os.Stat(s.File()); err != nil {
		return err
	}
	return s.a.openFile(s.File())
}
