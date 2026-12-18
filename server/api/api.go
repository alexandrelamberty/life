// Package api serves /api/v1: pairing and the sync protocol of section 8.
// The server is a compare-and-swap store; it never merges (section 9).
package api

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"life/core/blobs"
	"life/core/model"
	"life/core/store"
	"life/core/syncapi"
	"life/server/auth"
)

// Options configure a Server.
type Options struct {
	Version        string // reported by /health
	ItemBodyBytes  int    // limit per item body (lifed.toml limits.item_body_bytes)
	DavObjectBytes int    // limit per DAV object (limits.dav_object_bytes); 0 = model.MaxDavObjectSize
	// Blobs stores attachment bytes (data_dir/blobs); its limit is
	// limits.blob_bytes. nil = no attachments: blob requests answer 404 and
	// attachment pushes are rejected with code "entity".
	Blobs *blobs.Store
	Log   *slog.Logger // nil = discard
	// Limiter counts failed authentications per IP; share it with /dav so
	// both count together. nil = a new one (10 per minute).
	Limiter *auth.Limiter
	// Backups serves /api/v1/admin/backups; nil = 404 there.
	Backups BackupAdmin
	// FeedsEnabled says whether lifed reads feeds (lifed.toml feeds.enabled);
	// WakeFeeds asks its reader to look now (nil = it looks within a minute).
	FeedsEnabled bool
	WakeFeeds    func()
}

// Server is the /api/v1 handler.
type Server struct {
	db      *store.DB
	opts    Options
	log     *slog.Logger
	limiter *auth.Limiter
	mux     *http.ServeMux
}

// maxPushBytes bounds a push request body.
const maxPushBytes = 64 << 20

// New returns the API over a server database.
func New(db *store.DB, opts Options) *Server {
	if opts.ItemBodyBytes <= 0 {
		opts.ItemBodyBytes = model.MaxBodySize
	}
	if opts.DavObjectBytes <= 0 || opts.DavObjectBytes > model.MaxDavObjectSize {
		opts.DavObjectBytes = model.MaxDavObjectSize
	}
	log := opts.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	lim := opts.Limiter
	if lim == nil {
		lim = auth.NewLimiter(10, time.Minute)
	}
	s := &Server{db: db, opts: opts, log: log, limiter: lim, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET "+syncapi.PathHealth, s.health)
	s.mux.Handle("POST "+syncapi.PathPair, s.protocol(http.HandlerFunc(s.pair)))
	s.mux.Handle("GET "+syncapi.PathPull, s.protocol(s.authed(s.pull)))
	s.mux.Handle("POST "+syncapi.PathPush, s.protocol(s.authed(s.push)))
	s.mux.Handle("GET "+syncapi.PathSnapshot, s.protocol(s.authed(s.snapshot)))
	s.mux.Handle("PUT "+syncapi.PathBlobs+"{sum}", s.protocol(s.authed(s.putBlob)))
	s.mux.Handle("GET "+syncapi.PathBlobs+"{sum}", s.protocol(s.authed(s.getBlob)))
	s.mux.Handle("GET "+syncapi.PathSelf, s.protocol(s.authed(s.self)))
	s.mux.Handle("GET "+syncapi.PathFeeds, s.protocol(s.authed(s.feeds)))
	s.mux.Handle("POST "+syncapi.PathFeedsRefresh, s.protocol(s.authed(s.refreshFeeds)))
	s.mux.Handle("GET "+syncapi.PathAdminDevices, s.protocol(s.admin(s.listDevices)))
	s.mux.Handle("POST "+syncapi.PathAdminDevices+"/{id}/revoke", s.protocol(s.admin(s.revokeDevice)))
	s.mux.Handle("PUT "+syncapi.PathAdminDevices+"/{id}/admin", s.protocol(s.admin(s.setDeviceAdmin)))
	s.mux.Handle("POST "+syncapi.PathPairCodes, s.protocol(s.admin(s.pairCode)))
	s.backupsRoutes()
	return s
}

// Limiter exposes the auth-failure limiter (tests set its clock).
func (s *Server) Limiter() *auth.Limiter { return s.limiter }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	s.mux.ServeHTTP(rec, r)
	s.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status,
		"ms", time.Since(start).Milliseconds(), "remote", clientIP(r))
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	out := io.Writer(w)
	if acceptsGzip(r) {
		w.Header().Set("Content-Encoding", "gzip")
		gz := gzip.NewWriter(w)
		defer gz.Close()
		out = gz
	}
	w.WriteHeader(status)
	json.NewEncoder(out).Encode(v)
}

func writeError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	writeJSON(w, r, status, syncapi.Error{Error: msg})
}

func acceptsGzip(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
}

// body returns the request body, decompressed when sent with gzip.
func body(r *http.Request) (io.Reader, error) {
	if r.Header.Get("Content-Encoding") == "gzip" {
		return gzip.NewReader(r.Body)
	}
	return r.Body, nil
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// protocol checks the Life-Protocol header (section 8).
func (s *Server) protocol(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v, err := strconv.Atoi(r.Header.Get(syncapi.ProtocolHeader))
		if err != nil || v < syncapi.MinProtocol || v > syncapi.Protocol {
			writeError(w, r, http.StatusUpgradeRequired, "unsupported protocol version; this server speaks "+
				strconv.Itoa(syncapi.MinProtocol)+"–"+strconv.Itoa(syncapi.Protocol))
			return
		}
		next.ServeHTTP(w, r)
	})
}

type ctxKey struct{}

func device(ctx context.Context) *store.Device { return ctx.Value(ctxKey{}).(*store.Device) }

// authed checks the bearer device token. Failures are rate limited per IP.
func (s *Server) authed(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if s.limiter.Blocked(ip) {
			writeError(w, r, http.StatusTooManyRequests, "too many failed attempts; try again later")
			return
		}
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || tok == "" {
			s.limiter.Fail(ip)
			writeError(w, r, http.StatusUnauthorized, "missing device token")
			return
		}
		d, err := s.db.DeviceByToken(r.Context(), auth.HashToken(tok), "app")
		if errors.Is(err, store.ErrNotFound) {
			s.limiter.Fail(ip)
			writeError(w, r, http.StatusUnauthorized, "unknown or revoked device token")
			return
		}
		if err != nil {
			s.internal(w, r, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, d)))
	})
}

func (s *Server) internal(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("internal error", "path", r.URL.Path, "err", err)
	writeError(w, r, http.StatusInternalServerError, "internal error")
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	epoch, err := s.db.Epoch(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, syncapi.Health{Version: s.opts.Version, Epoch: epoch,
		ProtocolMin: syncapi.MinProtocol, ProtocolMax: syncapi.Protocol})
}

func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if s.limiter.Blocked(ip) {
		writeError(w, r, http.StatusTooManyRequests, "too many failed attempts; try again later")
		return
	}
	in, err := body(r)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	var req syncapi.PairRequest
	if err := json.NewDecoder(io.LimitReader(in, 4096)).Decode(&req); err != nil {
		writeError(w, r, http.StatusBadRequest, "bad request body: "+err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 100 {
		writeError(w, r, http.StatusBadRequest, "device name must be 1–100 bytes")
		return
	}
	token, hash := auth.NewToken()
	var dev *store.Device
	err = s.db.ServerUpdate(r.Context(), func(tx *store.Tx) error {
		ok, admin, err := tx.UsePairing(auth.HashPairingCode(req.Code))
		if err != nil || !ok {
			return err
		}
		if dev, err = tx.CreateDevice(req.Name, hash, "app"); err != nil || !admin {
			return err
		}
		dev.Admin = true
		return tx.SetAdmin(dev.ID)
	})
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if dev == nil {
		s.limiter.Fail(ip)
		writeError(w, r, http.StatusUnauthorized, "unknown or expired pairing code; run `lifed pair` for a new one")
		return
	}
	epoch, err := s.db.Epoch(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	s.log.Info("device paired", "device", dev.ID, "name", dev.Name, "admin", dev.Admin)
	writeJSON(w, r, http.StatusOK, syncapi.PairResponse{DeviceID: dev.ID, Token: token, Epoch: epoch, Admin: dev.Admin})
}

func (s *Server) pull(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	since, err := strconv.ParseInt(q.Get("since"), 10, 64)
	if err != nil || since < 0 {
		writeError(w, r, http.StatusBadRequest, "since must be a revision >= 0")
		return
	}
	limit := syncapi.DefaultPullLimit
	if v := q.Get("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 {
			writeError(w, r, http.StatusBadRequest, "limit must be a positive number")
			return
		}
	}
	limit = min(limit, syncapi.MaxPullLimit)
	epoch, err := s.db.Epoch(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	objs, more, err := s.db.Changes(r.Context(), since, limit)
	if errors.Is(err, store.ErrGone) {
		writeError(w, r, http.StatusGone, "cursor is older than the tombstone retention; a snapshot resync is needed")
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	resp := syncapi.PullResponse{Epoch: epoch, Changes: []syncapi.Change{}, Cursor: since, HasMore: more}
	for _, o := range objs {
		c, err := change(o)
		if err != nil {
			s.internal(w, r, err)
			return
		}
		resp.Changes = append(resp.Changes, c)
		resp.Cursor = o.Rev
	}
	if err := s.db.TouchDevice(r.Context(), device(r.Context()).ID, resp.Cursor); err != nil {
		s.log.Warn("touch device", "err", err)
	}
	writeJSON(w, r, http.StatusOK, resp)
}

// change converts a stored object to its wire form. Deletes carry no object.
func change(o store.Object) (syncapi.Change, error) {
	c := syncapi.Change{Rev: o.Rev, Entity: o.Entity, ID: o.ID, Op: model.OpPut, OpID: o.OpID}
	if o.Deleted {
		c.Op = model.OpDelete
		return c, nil
	}
	b, err := o.MarshalValue()
	c.Object = b
	return c, err
}

func (s *Server) snapshot(w http.ResponseWriter, r *http.Request) {
	epoch, err := s.db.Epoch(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	out := io.Writer(w)
	if acceptsGzip(r) {
		w.Header().Set("Content-Encoding", "gzip")
		gz := gzip.NewWriter(w)
		defer gz.Close()
		out = gz
	}
	enc := json.NewEncoder(out)
	started := false
	cursor, err := s.db.Snapshot(r.Context(), func(o store.Object) error {
		if !started {
			started = true
			w.WriteHeader(http.StatusOK)
		}
		c, err := change(o)
		if err != nil {
			return err
		}
		return enc.Encode(c)
	})
	if err != nil {
		if !started {
			s.internal(w, r, err)
		} else {
			s.log.Error("snapshot aborted", "err", err) // the client sees a truncated stream without its trailer
		}
		return
	}
	// The trailer tells the client the stream is complete, and gives the
	// cursor of the state just sent.
	enc.Encode(syncapi.SnapshotEnd{Epoch: epoch, Cursor: cursor})
	if err := s.db.TouchDevice(r.Context(), device(r.Context()).ID, cursor); err != nil {
		s.log.Warn("touch device", "err", err)
	}
}

func (s *Server) push(w http.ResponseWriter, r *http.Request) {
	in, err := body(r)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	var req syncapi.PushRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, io.NopCloser(in), maxPushBytes)).Decode(&req); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, r, http.StatusRequestEntityTooLarge, "push body too large")
			return
		}
		writeError(w, r, http.StatusBadRequest, "bad request body: "+err.Error())
		return
	}
	if len(req.Ops) > syncapi.MaxPushOps {
		writeError(w, r, http.StatusRequestEntityTooLarge, "at most "+strconv.Itoa(syncapi.MaxPushOps)+" operations per push")
		return
	}
	dev := device(r.Context())
	epoch, err := s.db.Epoch(r.Context())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	var results []syncapi.PushResult
	err = s.db.ServerUpdate(r.Context(), func(tx *store.Tx) error {
		results = results[:0]
		for _, op := range req.Ops {
			res, err := s.apply(tx, dev, op)
			if err != nil {
				return err
			}
			results = append(results, res)
		}
		return nil
	})
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if err := s.db.TouchDevice(r.Context(), dev.ID, -1); err != nil {
		s.log.Warn("touch device", "err", err)
	}
	writeJSON(w, r, http.StatusOK, syncapi.PushResponse{Epoch: epoch, Results: results})
}
