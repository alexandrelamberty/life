package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"life/core/blobs"
	"life/core/store"
	"life/internal/buildinfo"
	"life/server/api"
	"life/server/auth"
	"life/server/backup"
	"life/server/config"
	"life/server/dav"
)

// purgeEvery is how often serve removes expired tombstones.
const purgeEvery = 24 * time.Hour

func serveCmd(loadConfig func() (*config.Config, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run the server (migrates the database first)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			log := newLogger(cmd, cfg.LogLevel)
			ctx, stop := signal.NotifyContext(cmd.Context(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			// Held while serving: `lifed restore` refuses to run meanwhile.
			lock, err := lockServer(cfg)
			if err != nil {
				return err
			}
			defer lock.Unlock()
			db, err := openDB(ctx, cfg)
			if err != nil {
				return err
			}
			defer db.Close()
			return serve(ctx, cfg, db, log)
		},
	}
}

func newLogger(cmd *cobra.Command, level string) *slog.Logger {
	var l slog.Level
	l.UnmarshalText([]byte(strings.ToUpper(level))) // validated by config
	return slog.New(slog.NewJSONHandler(cmd.ErrOrStderr(), &slog.HandlerOptions{Level: l}))
}

func serve(ctx context.Context, cfg *config.Config, db *store.DB, log *slog.Logger) error {
	if cfg.MetricsListen != "" {
		log.Warn("metrics_listen is set, but /metrics is not implemented yet; ignoring it")
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	bs := blobs.New(cfg.BlobDir(), cfg.Limits.BlobBytes)
	srv := &http.Server{
		Handler:           handler(cfg, db, bs, log),
		ReadHeaderTimeout: 10 * time.Second,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	epoch, err := db.Epoch(ctx)
	if err != nil {
		return err
	}
	log.Info("listening", "addr", ln.Addr().String(), "tls", cfg.TLS.Mode, "epoch", epoch, "version", buildinfo.String())

	go purgeLoop(ctx, db, bs, cfg.Retention.TombstoneDays, log)
	bm := &backup.Manager{DB: db, Blobs: bs, Cfg: cfg, Log: log}
	go bm.Loop(ctx)

	errc := make(chan error, 1)
	go func() {
		if cfg.TLS.Mode == "files" {
			errc <- srv.ServeTLS(ln, cfg.TLS.CertFile, cfg.TLS.KeyFile)
		} else {
			errc <- srv.Serve(ln)
		}
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// handler serves /api/v1 and, for third-party clients, /dav/ (section 7).
// The two share the limiter of failed authentications, which counts per
// client address: behind a trusted proxy, the one in X-Forwarded-For.
func handler(cfg *config.Config, db *store.DB, bs *blobs.Store, log *slog.Logger) http.Handler {
	proxies, _ := auth.ParseTrustedProxies(cfg.TrustedProxies) // checked by config.Validate
	lim := auth.NewLimiter(10, time.Minute)
	apiH := api.New(db, api.Options{Version: buildinfo.Version, ItemBodyBytes: int(cfg.Limits.ItemBodyBytes),
		DavObjectBytes: int(cfg.Limits.DavObjectBytes), Blobs: bs,
		Log: log, Limiter: lim})
	davH := dav.New(db, dav.Options{MaxObjectBytes: cfg.Limits.DavObjectBytes, Limiter: lim, Log: log,
		TraceDir: cfg.DavTraceDir})
	return proxies.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if dav.Handles(r) {
			davH.ServeHTTP(w, r)
			return
		}
		apiH.ServeHTTP(w, r)
	}))
}

// blobGrace is how long an attachment file nobody names is kept: long enough
// for the row of a fresh upload to arrive (decision 0032).
const blobGrace = 24 * time.Hour

// purgeLoop removes tombstones older than the retention at start and then
// daily (section 6), then the attachment files no row names any more.
func purgeLoop(ctx context.Context, db *store.DB, bs *blobs.Store, days int, log *slog.Logger) {
	t := time.NewTicker(purgeEvery)
	defer t.Stop()
	for {
		s, err := db.Purge(ctx, time.Now().AddDate(0, 0, -days))
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			log.Error("purge tombstones", "err", err)
		case s.Items+s.DavObjects+s.Attachments+s.Collections+s.Ops > 0:
			log.Info("purged tombstones", "items", s.Items, "dav_objects", s.DavObjects, "attachments", s.Attachments,
				"collections", s.Collections, "ops", s.Ops, "horizon", s.Horizon)
		}
		if err == nil {
			if n, err := removeUnusedBlobs(ctx, db, bs); err != nil {
				log.Error("remove unused attachment files", "err", err)
			} else if n > 0 {
				log.Info("removed unused attachment files", "files", n)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// removeUnusedBlobs deletes attachment files that no attachment row names
// and that are older than blobGrace.
func removeUnusedBlobs(ctx context.Context, db *store.DB, bs *blobs.Store) (int, error) {
	refs, err := db.BlobRefs(ctx)
	if err != nil {
		return 0, err
	}
	return bs.RemoveUnused(refs, blobGrace, time.Now())
}
