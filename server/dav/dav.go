// Package dav serves CalDAV (RFC 4791), CardDAV (RFC 6352) and
// sync-collection (RFC 6578) under /dav/ for third-party clients (section 7,
// D5). It is its own handler, not a go-webdav backend: objects are stored
// and served byte for byte (D2), which go-webdav's server cannot do
// (decision 0021). core/ical reads objects; core/store writes them, with
// their changes rows.
package dav

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"life/core/model"
	"life/core/store"
	"life/server/auth"
)

// Options configure a Handler.
type Options struct {
	MaxObjectBytes int64         // limits.dav_object_bytes; 0 = model.MaxDavObjectSize
	Limiter        *auth.Limiter // shared with /api; nil = a new one
	Log            *slog.Logger  // nil = discard
	TraceDir       string        // "" = no request trace (dav_trace_dir)
}

// Handler serves /dav/, the /.well-known redirects, and PROPFIND on / (some
// clients start discovery at the server root).
type Handler struct {
	db      *store.DB
	opts    Options
	log     *slog.Logger
	limiter *auth.Limiter
	tracer  *tracer

	seenMu sync.Mutex
	seen   map[string]time.Time // device ID -> last recorded last_seen
}

// Prefix is where the DAV tree is mounted.
const Prefix = "/dav/"

// New returns the DAV handler over a server database.
func New(db *store.DB, opts Options) *Handler {
	if opts.MaxObjectBytes <= 0 || opts.MaxObjectBytes > model.MaxDavObjectSize {
		opts.MaxObjectBytes = model.MaxDavObjectSize
	}
	log := opts.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	lim := opts.Limiter
	if lim == nil {
		lim = auth.NewLimiter(10, time.Minute)
	}
	h := &Handler{db: db, opts: opts, log: log, limiter: lim, seen: map[string]time.Time{}}
	if opts.TraceDir != "" {
		h.tracer = &tracer{dir: opts.TraceDir}
	}
	return h
}

// Handles reports whether r belongs to the DAV handler rather than /api.
func Handles(r *http.Request) bool {
	p := r.URL.Path
	return strings.HasPrefix(p, Prefix) || p == strings.TrimSuffix(Prefix, "/") ||
		strings.HasPrefix(p, "/.well-known/caldav") || strings.HasPrefix(p, "/.well-known/carddav") ||
		(p == "/" && r.Method == "PROPFIND")
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	var finish func(int, http.Header)
	if h.tracer != nil {
		r, rec.tee, finish = h.tracer.start(r)
	}
	h.serve(rec, r)
	if finish != nil {
		finish(rec.status, rec.Header())
	}
	h.log.Info("dav", "method", r.Method, "path", r.URL.Path, "status", rec.status,
		"ms", time.Since(start).Milliseconds(), "remote", clientIP(r), "agent", r.UserAgent())
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request) {
	switch p := r.URL.Path; {
	case strings.HasPrefix(p, "/.well-known/"):
		http.Redirect(w, r, Prefix, http.StatusMovedPermanently)
		return
	case p == "/dav":
		http.Redirect(w, r, Prefix, http.StatusMovedPermanently)
		return
	}
	dev, ok := h.authenticate(w, r)
	if !ok {
		return
	}
	h.touch(r.Context(), dev)
	res, err := h.resolve(r.Context(), r.URL.Path)
	if err != nil {
		h.internal(w, r, err)
		return
	}
	switch r.Method {
	case http.MethodOptions:
		h.options(w, res)
	case "PROPFIND":
		h.propfind(w, r, res)
	case "PROPPATCH":
		h.proppatch(w, r, res)
	case "REPORT":
		h.report(w, r, res)
	case "MKCALENDAR":
		h.mkcol(w, r, res, true)
	case "MKCOL":
		h.mkcol(w, r, res, false)
	case http.MethodGet, http.MethodHead:
		h.get(w, r, res)
	case http.MethodPut:
		h.put(w, r, res)
	case http.MethodDelete:
		h.delete(w, r, res)
	case "MOVE":
		h.move(w, r, res)
	default:
		w.Header().Set("Allow", allow(res))
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// authenticate checks HTTP Basic credentials against the dav-scope devices
// (per-device app passwords, section 7). The user name is not checked:
// there is one principal. Failures are rate limited per IP, together with
// /api.
func (h *Handler) authenticate(w http.ResponseWriter, r *http.Request) (*store.Device, bool) {
	ip := clientIP(r)
	if h.limiter.Blocked(ip) {
		http.Error(w, "too many failed attempts; try again later", http.StatusTooManyRequests)
		return nil, false
	}
	_, pw, ok := r.BasicAuth()
	if !ok || pw == "" {
		challenge(w)
		return nil, false
	}
	d, err := h.db.DeviceByToken(r.Context(), auth.HashAppPassword(pw), "dav")
	if errors.Is(err, store.ErrNotFound) {
		h.limiter.Fail(ip)
		challenge(w)
		return nil, false
	}
	if err != nil {
		h.internal(w, r, err)
		return nil, false
	}
	return d, true
}

func challenge(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Basic realm="Life Suite", charset="UTF-8"`)
	http.Error(w, "app password required", http.StatusUnauthorized)
}

// touch records last_seen at most once a minute per device, so a burst of
// requests does not write on each one.
func (h *Handler) touch(ctx context.Context, d *store.Device) {
	h.seenMu.Lock()
	last, ok := h.seen[d.ID]
	now := time.Now()
	if ok && now.Sub(last) < time.Minute {
		h.seenMu.Unlock()
		return
	}
	h.seen[d.ID] = now
	h.seenMu.Unlock()
	if err := h.db.TouchDevice(ctx, d.ID, d.LastCursor); err != nil {
		h.log.Warn("touch device", "device", d.ID, "err", err)
	}
}

func (h *Handler) internal(w http.ResponseWriter, r *http.Request, err error) {
	h.log.Error("dav internal error", "method", r.Method, "path", r.URL.Path, "err", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

// kind is the type of a resource in the DAV tree.
type kind int

const (
	kNone       kind = iota // no such resource
	kRoot                   // / and /dav/
	kPrincipals             // /dav/principals/
	kPrincipal              // /dav/principals/me/
	kHome                   // /dav/calendars/me/ or /dav/addressbooks/me/
	kCollection             // a calendar or address book
	kObject                 // a resource in one
	kHomeParent             // /dav/calendars/ or /dav/addressbooks/
)

// resource is a resolved request path.
type resource struct {
	kind     kind
	path     string               // canonical path, escaped, collections ending in /
	ckind    model.CollectionKind // for homes, collections and objects
	slug     string               // collection slug (also for a missing collection)
	coll     *model.Collection    // nil when missing
	href     string               // object name
	obj      *model.DavObject     // nil when missing
	parentOK bool                 // for kObject: the collection exists
}

func (r *resource) exists() bool {
	switch r.kind {
	case kNone:
		return false
	case kCollection:
		return r.coll != nil
	case kObject:
		return r.obj != nil
	}
	return true
}

// homeSegment is the URL segment of each collection kind.
var homeSegment = map[model.CollectionKind]string{model.KindCalendar: "calendars", model.KindAddressbook: "addressbooks"}

func homePath(k model.CollectionKind) string { return Prefix + homeSegment[k] + "/me/" }

func collPath(k model.CollectionKind, slug string) string {
	return homePath(k) + url.PathEscape(slug) + "/"
}

func objPath(k model.CollectionKind, slug, href string) string {
	return collPath(k, slug) + url.PathEscape(href)
}

const principalPath = Prefix + "principals/me/"

// resolve maps a request path onto the DAV tree.
func (h *Handler) resolve(ctx context.Context, p string) (*resource, error) {
	if p == "/" || p == Prefix {
		return &resource{kind: kRoot, path: Prefix}, nil
	}
	rest, ok := strings.CutPrefix(p, Prefix)
	if !ok {
		return &resource{kind: kNone, path: p}, nil
	}
	segs := strings.Split(strings.TrimSuffix(rest, "/"), "/")
	switch {
	case segs[0] == "principals" && len(segs) == 1:
		return &resource{kind: kPrincipals, path: Prefix + "principals/"}, nil
	case segs[0] == "principals" && len(segs) == 2 && segs[1] == "me":
		return &resource{kind: kPrincipal, path: principalPath}, nil
	}
	var k model.CollectionKind
	switch segs[0] {
	case "calendars":
		k = model.KindCalendar
	case "addressbooks":
		k = model.KindAddressbook
	default:
		return &resource{kind: kNone, path: p}, nil
	}
	switch {
	case len(segs) == 1:
		return &resource{kind: kHomeParent, ckind: k, path: Prefix + segs[0] + "/"}, nil
	case segs[1] != "me":
		return &resource{kind: kNone, path: p}, nil
	case len(segs) == 2:
		return &resource{kind: kHome, ckind: k, path: homePath(k)}, nil
	case len(segs) > 4 || model.ValidateSlug(segs[2]) != nil:
		return &resource{kind: kNone, path: p}, nil
	}
	res := &resource{kind: kCollection, ckind: k, slug: segs[2], path: collPath(k, segs[2])}
	c, err := h.db.CollectionBySlug(ctx, k, segs[2])
	switch {
	case errors.Is(err, store.ErrNotFound):
	case err != nil:
		return nil, err
	default:
		res.coll = c
	}
	if len(segs) == 3 {
		return res, nil
	}
	if strings.HasSuffix(p, "/") || model.ValidateSlug(segs[3]) != nil {
		return &resource{kind: kNone, path: p}, nil
	}
	res.kind, res.href, res.path, res.parentOK = kObject, segs[3], objPath(k, segs[2], segs[3]), res.coll != nil
	if res.coll == nil {
		return res, nil
	}
	o, err := h.db.DavObject(ctx, res.coll.ID, segs[3])
	switch {
	case errors.Is(err, store.ErrNotFound):
	case err != nil:
		return nil, err
	default:
		res.obj = o
	}
	return res, nil
}

func allow(res *resource) string {
	switch res.kind {
	case kObject:
		return "OPTIONS, GET, HEAD, PUT, DELETE, PROPFIND, PROPPATCH, MOVE"
	case kCollection:
		if res.coll == nil {
			if res.ckind == model.KindCalendar {
				return "OPTIONS, MKCALENDAR, MKCOL"
			}
			return "OPTIONS, MKCOL"
		}
		return "OPTIONS, PROPFIND, PROPPATCH, REPORT, DELETE"
	}
	return "OPTIONS, PROPFIND"
}

func (h *Handler) options(w http.ResponseWriter, res *resource) {
	w.Header().Set("DAV", "1, 3, extended-mkcol, calendar-access, addressbook")
	w.Header().Set("Allow", allow(res))
	w.Header().Set("Content-Length", "0")
	w.WriteHeader(http.StatusOK)
}

// precondition answers with a DAV error body naming a failed precondition
// (RFC 4918 §16), such as CALDAV:no-uid-conflict.
func precondition(w http.ResponseWriter, status int, cond name, inner string) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(status)
	io.WriteString(w, `<?xml version="1.0" encoding="utf-8"?>`+"\n<d:error"+nsDecl()+">")
	var b strings.Builder
	elem(&b, cond, inner)
	io.WriteString(w, b.String()+"</d:error>\n")
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	tee    io.Writer
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.tee != nil {
		r.tee.Write(b)
	}
	return r.ResponseWriter.Write(b)
}
