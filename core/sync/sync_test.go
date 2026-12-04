package sync

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"life/core/model"
	"life/core/store"
	"life/core/syncapi"
)

var ctx = context.Background()

// canned serves fixed answers, to test the transport's error mapping
// without a real server (core/ must not import server/).
func canned(status int, body string) *HTTP {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(syncapi.ProtocolHeader) != "1" {
			w.WriteHeader(400)
			return
		}
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	return &HTTP{BaseURL: srv.URL, Token: "t", Client: srv.Client()}
}

func TestTransportErrors(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   error
	}{
		{401, `{"error":"unknown token"}`, ErrUnauthorized},
		{410, `{"error":"gone"}`, ErrGone},
		{426, `{"error":"old"}`, ErrProtocol},
		{429, `{"error":"slow down"}`, ErrRateLimited},
	}
	for _, c := range cases {
		_, err := canned(c.status, c.body).Pull(ctx, 0, 10)
		if !errors.Is(err, c.want) {
			t.Errorf("HTTP %d: %v, want %v", c.status, err, c.want)
		}
	}
	_, err := canned(500, `{"error":"boom"}`).Pull(ctx, 0, 10)
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != 500 || he.Msg != "boom" {
		t.Errorf("500: %v", err)
	}
	// A pairing failure keeps the server's message.
	_, err = canned(401, `{"error":"unknown or expired pairing code"}`).Pair(ctx, "x", "y")
	if !errors.As(err, &he) || he.Msg != "unknown or expired pairing code" {
		t.Errorf("pair: %v", err)
	}
	if _, err := canned(200, `{"results":[]}`).Push(ctx, []syncapi.PushOp{{}}); err == nil {
		t.Error("push with a missing result accepted")
	}
}

func TestSnapshotNeedsTrailer(t *testing.T) {
	line := `{"rev":1,"entity":"item","id":"X","op":"delete"}` + "\n"
	n := 0
	end, err := canned(200, line+`{"epoch":"E","cursor":7}`+"\n").Snapshot(ctx, func(syncapi.Change) error { n++; return nil })
	if err != nil || n != 1 || end.Epoch != "E" || end.Cursor != 7 {
		t.Errorf("snapshot: %v n=%d end=%+v", err, n, end)
	}
	if _, err := canned(200, line).Snapshot(ctx, func(syncapi.Change) error { return nil }); err == nil {
		t.Error("cut-off snapshot accepted")
	}
}

func TestPushable(t *testing.T) {
	ob := []store.OutboxEntry{
		{OpID: "1", Entity: model.EntityItem, EntityID: "A", Attempts: 1},
		{OpID: "2", Entity: model.EntityItem, EntityID: "A"}, // waits for 1
		{OpID: "3", Entity: model.EntityCollection, EntityID: "C"},
		{OpID: "4", Entity: model.EntityItem, EntityID: "B", Rejected: true},
		{OpID: "5", Entity: model.EntityItem, EntityID: "D"},
	}
	ids := func(es []store.OutboxEntry) (out []string) {
		for _, e := range es {
			out = append(out, e.OpID)
		}
		return out
	}
	if got := fmt.Sprint(ids(pushable(ob, map[string]bool{}, false))); got != "[3 1 5]" {
		t.Errorf("pushable = %s, want collections first, one row per object, no rejected", got)
	}
	if got := fmt.Sprint(ids(pushable(ob, map[string]bool{"5": true}, true))); got != "[1]" {
		t.Errorf("in-flight only = %s", got)
	}
}

func TestLockReleasedOnUnlock(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x", "life.db.lock")
	l, err := TryLock(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TryLock(p); !errors.Is(err, ErrLocked) {
		t.Errorf("second lock: %v", err)
	}
	if err := l.Unlock(); err != nil {
		t.Fatal(err)
	}
	if err := l.Unlock(); err != nil {
		t.Error("double unlock")
	}
}
