package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"life/core/blobs"
	"life/core/store"
	"life/core/syncapi"
	"life/server/config"
	"life/server/live"
)

// Behind a reverse proxy every request comes from the proxy's address. With
// the proxy trusted, failed logins count against the client in
// X-Forwarded-For, so one client failing does not lock out the others.
func TestLimiterBehindProxy(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(context.Background(), filepath.Join(dir, "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	bs := blobs.New(filepath.Join(dir, "blobs"), 0)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	pair := func(h http.Handler, client string) int {
		r := httptest.NewRequest("POST", syncapi.PathPair, strings.NewReader(`{"code":"wrong","name":"x"}`))
		r.RemoteAddr = "192.168.1.55:40000"
		r.Header.Set(syncapi.ProtocolHeader, strconv.Itoa(syncapi.Protocol))
		r.Header.Set("X-Forwarded-For", client)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}

	for _, tc := range []struct {
		name    string
		proxies []string
		other   int // what a second client gets once the first is blocked
	}{
		{"proxy trusted", []string{"192.168.1.55"}, http.StatusUnauthorized},
		{"proxy not trusted: one key for all", nil, http.StatusTooManyRequests},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.TrustedProxies = tc.proxies
			h := live.New(&cfg, db, bs, nil, log)
			for i := range 10 {
				if code := pair(h, "192.168.1.239"); code != http.StatusUnauthorized {
					t.Fatalf("attempt %d: %d", i+1, code)
				}
			}
			if code := pair(h, "192.168.1.239"); code != http.StatusTooManyRequests {
				t.Fatalf("eleventh attempt: %d, want 429", code)
			}
			if code := pair(h, "192.168.1.240"); code != tc.other {
				t.Fatalf("other client: %d, want %d", code, tc.other)
			}
		})
	}
}
