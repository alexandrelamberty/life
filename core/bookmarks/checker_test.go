package bookmarks

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"life/core/store"
)

func TestDue(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	bms := []Saved{
		{ID: "1", URL: "https://fresh.org/", Created: day(1)},
		{ID: "2", URL: "https://old.org/", Created: day(2)},
		{ID: "3", URL: "https://never-b.org/", Created: day(5)},
		{ID: "4", URL: "https://never-a.org/", Created: day(3)},
		{ID: "5", URL: "http://www.never-a.org", Created: day(4)}, // same key as 4
		{ID: "6", URL: "javascript:void(0)", Created: day(1)},
		{ID: "7", URL: "https://failed-yesterday.org/", Created: day(1)},
		{ID: "8", URL: "https://failed-now.org/", Created: day(1)},
		{ID: "9", URL: "https://older.org/", Created: day(9)},
	}
	states := map[string]*store.BookmarkState{
		"web://fresh.org":            {Status: "ok", Checked: ago(24 * time.Hour)},
		"web://old.org":              {Status: "ok", Checked: ago(31 * 24 * time.Hour)},
		"web://older.org":            {Status: "gone", Checked: ago(40 * 24 * time.Hour)},
		"web://failed-yesterday.org": {Status: "error", Checked: ago(25 * time.Hour)},
		"web://failed-now.org":       {Status: "error", Checked: ago(time.Hour)},
		"web://never-b.org":          {Opened: ago(time.Hour)}, // opened, never checked
	}
	keys := func(ts []Target) []string {
		var out []string
		for _, t := range ts {
			out = append(out, t.Key)
		}
		return out
	}
	want := []string{"web://never-a.org", "web://never-b.org", "web://older.org", "web://old.org", "web://failed-yesterday.org"}
	if got := keys(Due(bms, states, now, 0, false)); !reflect.DeepEqual(got, want) {
		t.Errorf("due:\n%q\nwant\n%q", got, want)
	}
	if got := keys(Due(bms, states, now, 2, false)); !reflect.DeepEqual(got, want[:2]) {
		t.Errorf("limit: %q", got)
	}
	if got := Due(bms, states, now, 0, false); got[0].URL != "https://never-a.org/" {
		t.Errorf("the first bookmark's URL: %q", got[0].URL)
	}
	wantForced := []string{"web://never-a.org", "web://never-b.org", "web://older.org", "web://old.org",
		"web://failed-yesterday.org", "web://fresh.org", "web://failed-now.org"}
	if got := keys(Due(bms, states, now, 0, true)); !reflect.DeepEqual(got, wantForced) {
		t.Errorf("force:\n%q\nwant\n%q", got, wantForced)
	}
}

func checkDB(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "life.db"), store.RoleClient)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestCheckerRun(t *testing.T) {
	var mu sync.Mutex
	busy := map[string]int{}
	var maxSame, maxAll, all int32
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		busy[r.Host]++
		if int32(busy[r.Host]) > maxSame {
			maxSame = int32(busy[r.Host])
		}
		all++
		if all > maxAll {
			maxAll = all
		}
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		busy[r.Host]--
		all--
		mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/gone") {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(`<head><meta name=description content="d"></head>`))
	})
	// Three sites: two local servers and "localhost" for the first.
	s1, s2, s3 := httptest.NewServer(h), httptest.NewServer(h), httptest.NewServer(h)
	defer s1.Close()
	defer s2.Close()
	defer s3.Close()
	var targets []Target
	for _, s := range []*httptest.Server{s1, s2, s3} {
		for _, p := range []string{"/a", "/b", "/gone"} {
			targets = append(targets, Target{Key: "web://" + strings.TrimPrefix(s.URL, "http://") + p, URL: s.URL + p})
		}
	}
	db := checkDB(t)
	var calls atomic.Int32
	c := &Checker{DB: db, Client: http.DefaultClient, Sites: 2, Now: func() time.Time { return day(1) }}
	// httptest servers share the host 127.0.0.1: one site for the checker.
	sum, err := c.Run(context.Background(), targets, func(done, total int) {
		calls.Add(1)
		if total != 9 {
			t.Errorf("total %d", total)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Checked != 9 || sum.Status[LinkOK] != 6 || sum.Status[LinkGone] != 3 || calls.Load() != 9 {
		t.Errorf("summary %+v, %d calls", sum, calls.Load())
	}
	if maxAll != 1 {
		t.Errorf("one site checked %d at once", maxAll)
	}
	states, _ := db.BookmarkStates(context.Background())
	if s := states[targets[0].Key]; s == nil || s.Status != "ok" || s.Description != "d" || s.Checked != day(1).Format(time.RFC3339) {
		t.Errorf("stored %+v", s)
	}
}

func TestCheckerOffline(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	db := checkDB(t)
	c := &Checker{DB: db, Client: http.DefaultClient}
	var targets []Target
	for _, h := range []string{"a.invalid", "b.invalid", "c.invalid"} {
		targets = append(targets, Target{Key: "web://" + h, URL: "https://" + h + "/"})
	}
	if _, err := c.Run(context.Background(), targets, nil); !errors.Is(err, ErrOffline) {
		t.Fatalf("err %v, want ErrOffline", err)
	}
	if states, _ := db.BookmarkStates(context.Background()); len(states) != 0 {
		t.Errorf("offline run stored %d", len(states))
	}
	// Fewer than offlineAfter: stored as errors.
	if _, err := c.Run(context.Background(), targets[:1], nil); err != nil {
		t.Fatal(err)
	}
	if s, _ := db.BookmarkState(context.Background(), "web://a.invalid"); s.Status != "error" || s.Fails != 1 {
		t.Errorf("one failure: %+v", s)
	}
}

func TestCheckerCancel(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(block)
	db := checkDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	c := &Checker{DB: db, Client: srv.Client()}
	_, err := c.Run(ctx, []Target{{Key: "web://x", URL: srv.URL + "/"}}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err %v", err)
	}
	if states, _ := db.BookmarkStates(context.Background()); len(states) != 0 {
		t.Errorf("a cancelled check was stored: %v", states)
	}
}
