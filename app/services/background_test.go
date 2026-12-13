package services

import (
	"errors"
	"maps"
	"strings"
	"testing"

	"life/core/client"
	lsync "life/core/sync"
)

func TestTokensFromStore(t *testing.T) {
	got := TokensFromStore(map[string]string{
		TokenKeyPrefix + "https://a.example": "ta",
		TokenKeyPrefix + "https://b.example": "tb",
		TokenKeyPrefix:                       "no url",
		TokenKeyPrefix + "https://empty":     "",
		"life-device-token":                  "the spike's key",
		"other":                              "x",
	})
	want := StaticTokens{"https://a.example": "ta", "https://b.example": "tb"}
	if !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestStaticTokens(t *testing.T) {
	tok := StaticTokens{"https://a.example": "ta"}
	if v, err := tok.Get("https://a.example"); v != "ta" || err != nil {
		t.Fatalf("Get = %q, %v", v, err)
	}
	if _, err := tok.Get("https://b.example"); !errors.Is(err, lsync.ErrNoToken) {
		t.Fatalf("unknown server: %v", err)
	}
	if tok.Set("https://a.example", "new") == nil || tok.Delete("https://a.example") == nil || tok["https://a.example"] != "ta" {
		t.Fatal("static tokens changed")
	}
}

// The Android job (decision 0034): the app is not running, so the job
// opens the database itself, without starting the app's background work,
// and syncs with the tokens Java read; the app's own token store (the Wails
// bridge, dead without an activity) is never asked.
func TestSyncInBackgroundHeadless(t *testing.T) {
	srv := newServer(t)
	e := newEnv(t)
	app, _ := newApp(t, e, srv.withServer)
	must[*SyncResult](t)(app.Settings.Pair(srv.srv.URL, srv.code(t), "phone"))
	token, err := lsync.Keyring{}.Get(srv.srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	app.Close() // the activity is gone

	dead := SecureTokens{Store: &memStore{m: map[string]string{}, err: errors.New("bridge call failed")}}
	job, rec := newApp(t, e, func(o *Options) {
		srv.withServer(o)
		o.Auth.Tokens = dead
	})
	memo := must[*Item](t)(job.Items.Create(NewItem{Type: "memo", Title: "written offline"}))

	auth := client.Auth{Tokens: TokensFromStore(map[string]string{TokenKeyPrefix + srv.srv.URL: token}), HTTP: srv.srv.Client()}
	res := job.SyncInBackground(ctx, auth, "background")
	if res.State != StateIdle || res.Pushed == 0 {
		t.Fatalf("background sync %+v", res)
	}
	if _, err := srv.db.Item(ctx, memo.ID); err != nil {
		t.Fatalf("memo not on the server: %v", err)
	}
	if rec.count(EventSyncFinished) != 1 {
		t.Errorf("events %v", rec.names())
	}

	// Without a token from Java the job reports the problem; nothing waits.
	res = job.SyncInBackground(ctx, client.Auth{Tokens: StaticTokens{}, HTTP: srv.srv.Client()}, "background")
	if res.State != StateError {
		t.Errorf("no token: %+v", res)
	}

	// Both runs are in the app's log (decision 0067), newest first; the
	// opening of the app was logged too.
	es := must[[]LogEntry](t)(job.Logs.Entries("info", 0))
	if len(es) < 3 || es[0].Level != "ERROR" || es[0].Message != "sync" || !strings.Contains(es[0].Attrs, "why=background") ||
		!strings.Contains(es[0].Attrs, "error=") || es[1].Level != "INFO" || strings.Contains(es[1].Attrs, "pushed=0") {
		t.Errorf("log %+v", es)
	}
	if errs := must[[]LogEntry](t)(job.Logs.Entries("error", 0)); len(errs) != 1 {
		t.Errorf("errors %+v", errs)
	}
	if _, err := job.Logs.Entries("loud", 0); err == nil {
		t.Error("an unknown level accepted")
	}
}
