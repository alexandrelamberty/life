// Package live is the running server's handler: /api/v1 and /dav/ over a
// database that a restore from the admin API can replace while lifed runs
// (decision 0073).
package live

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"life/core/blobs"
	"life/core/store"
	"life/core/syncapi"
	"life/internal/buildinfo"
	"life/server/api"
	"life/server/auth"
	"life/server/backup"
	"life/server/config"
	"life/server/dav"
)

// ErrNoDB: the database could not be opened again after a failed restore.
var ErrNoDB = errors.New("no server database")

// Server serves one data directory.
type Server struct {
	cfg     *config.Config
	blobs   *blobs.Store
	log     *slog.Logger
	lim     *auth.Limiter
	proxies auth.TrustedProxies
	backups *backup.Manager

	mu        sync.RWMutex // held to read while serving, to write while swapping
	wakeFeeds func()       // the feed reader's Wake (decision 0116)
	db        *store.DB
	h         http.Handler
	restoring atomic.Bool
}

// New returns the server over db, the opened database of cfg. Backups are
// made and restored by bm (nil = none over the API).
func New(cfg *config.Config, db *store.DB, bs *blobs.Store, bm *backup.Manager, log *slog.Logger) *Server {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	proxies, _ := auth.ParseTrustedProxies(cfg.TrustedProxies) // checked by config.Validate
	s := &Server{cfg: cfg, blobs: bs, log: log, backups: bm, proxies: proxies,
		lim: auth.NewLimiter(10, time.Minute)} // kept across restores
	s.serve(db)
	return s
}

// serve builds the handler over db; nil answers 503.
func (s *Server) serve(db *store.DB) {
	s.db = db
	if db == nil {
		s.h = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "the server database could not be opened after a restore; see the log", http.StatusServiceUnavailable)
		})
		return
	}
	opts := api.Options{Version: buildinfo.Version, ItemBodyBytes: int(s.cfg.Limits.ItemBodyBytes),
		DavObjectBytes: int(s.cfg.Limits.DavObjectBytes), Blobs: s.blobs, Log: s.log, Limiter: s.lim,
		FeedsEnabled: s.cfg.Feeds.Enabled, WakeFeeds: s.wakeFeeds}
	if s.backups != nil {
		opts.Backups = admin{s}
	}
	apiH := api.New(db, opts)
	davH := dav.New(db, dav.Options{MaxObjectBytes: s.cfg.Limits.DavObjectBytes, Limiter: s.lim, Log: s.log,
		TraceDir: s.cfg.DavTraceDir})
	// /api/v1 and, for third-party clients, /dav/ (section 7) share the
	// limiter of failed authentications, which counts per client address:
	// behind a trusted proxy, the one in X-Forwarded-For.
	s.h = s.proxies.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if dav.Handles(r) {
			davH.ServeHTTP(w, r)
			return
		}
		apiH.ServeHTTP(w, r)
	}))
}

// ServeHTTP answers 503 while a restore swaps the database.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.restoring.Load() {
		unavailable(w)
		return
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	s.h.ServeHTTP(w, r)
}

func unavailable(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "5")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusServiceUnavailable)
	io.WriteString(w, `{"error":"the server is restoring a backup; try again shortly"}`+"\n")
}

// SetFeedWake gives POST /api/v1/feeds/refresh the feed reader to wake.
func (s *Server) SetFeedWake(wake func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wakeFeeds = wake
	s.serve(s.db)
}

// Do runs fn on the live database; a restore waits for it. Background jobs
// (tombstone purge, scheduled backups) use it.
func (s *Server) Do(fn func(db *store.DB) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.db == nil {
		return ErrNoDB
	}
	return fn(s.db)
}

// Close waits for a running restore and closes the database.
func (s *Server) Close() error {
	if s.backups != nil {
		s.backups.Wait()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

// Pause and Resume are the backup.Swap of a restore.
func (s *Server) Pause() *store.DB {
	s.restoring.Store(true)
	s.mu.Lock()
	return s.db
}

func (s *Server) Resume(db *store.DB) {
	s.serve(db)
	s.mu.Unlock()
	s.restoring.Store(false)
}

// admin is the api.BackupAdmin of the server.
type admin struct{ s *Server }

func (a admin) Backups(ctx context.Context) (syncapi.Backups, error) { return a.s.backups.Backups(ctx) }
func (a admin) Run(ctx context.Context) (*syncapi.BackupInfo, error) { return a.s.backups.Run(ctx) }
func (a admin) SetSettings(ctx context.Context, set syncapi.BackupSettings) (syncapi.BackupSettings, error) {
	return a.s.backups.SetSettings(ctx, set)
}
func (a admin) WriteTar(ctx context.Context, name string, w io.Writer) error {
	return a.s.backups.WriteTar(ctx, name, w)
}
func (a admin) StartRestore(ctx context.Context, name string) error {
	return a.s.backups.StartRestore(ctx, name, a.s)
}
