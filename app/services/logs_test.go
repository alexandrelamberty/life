package services

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLogLines(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(newLineHandler(&buf, slog.LevelInfo))
	log.Debug("not written")
	log.Info("sync", "why", "auto", "pulled", 3, "error", "")
	log.With("window", "quick view").Warn("place: \"no screen\"\nretry", "n", 2)
	log.WithGroup("tray").Error("menu", "err", "x=1")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("%d lines:\n%s", len(lines), buf.String())
	}
	cases := []struct {
		line  string
		level string
		msg   string
		attrs string
	}{
		{lines[0], "INFO", "sync", `why=auto pulled=3 error=""`},
		{lines[1], "WARN", "place: \"no screen\"\nretry", `window="quick view" n=2`},
		{lines[2], "ERROR", "menu", `tray.err="x=1"`},
	}
	for _, c := range cases {
		e, ok := parseLogLine(c.line)
		if !ok || e.Level != c.level || e.Message != c.msg || e.Attrs != c.attrs {
			t.Errorf("%q: %+v, %v", c.line, e, ok)
		}
		if _, err := time.Parse(logTimeLayout, e.Time); err != nil {
			t.Errorf("time %q: %v", e.Time, err)
		}
	}
}

func TestParseLogLineRefuses(t *testing.T) {
	for _, s := range []string{
		"",
		"just text",
		"2026-12-13T09:30:00.123+01:00",
		"2026-12-13T09:30:00.123+01:00 LOUD \"x\"",
		"2026-12-13T09:30:00.123+01:00 INFO unquoted",
		"2026-12-13T09:30:00.123+01:00 INFO \"cut short",
		"yesterday INFO \"x\"",
	} {
		if e, ok := parseLogLine(s); ok {
			t.Errorf("%q read as %+v", s, e)
		}
	}
	if e, ok := parseLogLine(`2026-12-13T09:30:00.123+01:00 INFO+2 "between"`); !ok || e.Message != "between" {
		t.Errorf("INFO+2: %+v %v", e, ok)
	}
}

func TestLogFileRotates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state", LogFileName)
	lf := &logFile{path: path, max: 200}
	log := slog.New(newLineHandler(lf, slog.LevelDebug))
	for i := range 12 {
		log.Info("line", "n", i) // about 60 bytes each
	}
	lf.Close()
	cur, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile(path + ".1")
	if err != nil {
		t.Fatal(err)
	}
	if len(cur) > 200 || len(old) > 200 || len(cur) == 0 {
		t.Errorf("sizes %d and %d, want at most 200 each", len(cur), len(old))
	}
	// Newest first, across both files, the oldest dropped with the file before.
	es, err := readLog(path, slog.LevelDebug, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(es) < 4 || es[0].Attrs != "n=11" || es[1].Attrs != "n=10" {
		t.Errorf("entries %+v", es)
	}
	// Opened again, it appends.
	lf2 := &logFile{path: path, max: 200}
	slog.New(newLineHandler(lf2, slog.LevelDebug)).Info("again")
	lf2.Close()
	if es, _ := readLog(path, slog.LevelDebug, 1); len(es) != 1 || es[0].Message != "again" {
		t.Errorf("after reopening: %+v", es)
	}
}

func TestReadLog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, LogFileName)
	if es, err := readLog(path, slog.LevelInfo, 0); err != nil || len(es) != 0 {
		t.Fatalf("no file: %v, %v", es, err)
	}
	os.WriteFile(path+".1", []byte(`2026-12-12T09:00:00.000+01:00 ERROR "old error"`+"\n"), 0o600)
	os.WriteFile(path, []byte(strings.Join([]string{
		`2026-12-13T09:00:00.000+01:00 DEBUG "quiet"`,
		`2026-12-13T09:01:00.000+01:00 INFO "sync" why=auto pulled=1`,
		`garbage that another program wrote`,
		`2026-12-13T09:02:00.000+01:00 WARN "locked"`,
		`2026-12-13T09:03:00.000+01:00 INFO "cut`,
	}, "\n")), 0o600)
	msgs := func(es []LogEntry) string {
		var out []string
		for _, e := range es {
			out = append(out, e.Message)
		}
		return strings.Join(out, ",")
	}
	cases := []struct {
		level slog.Level
		limit int
		want  string
	}{
		{slog.LevelDebug, 0, "locked,sync,quiet,old error"},
		{slog.LevelInfo, 0, "locked,sync,old error"},
		{slog.LevelWarn, 0, "locked,old error"},
		{slog.LevelError, 0, "old error"},
		{slog.LevelInfo, 2, "locked,sync"},
	}
	for _, c := range cases {
		es, err := readLog(path, c.level, c.limit)
		if err != nil || msgs(es) != c.want {
			t.Errorf("%v limit %d: %q, %v; want %q", c.level, c.limit, msgs(es), err, c.want)
		}
	}
}
