package dav

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	goical "github.com/emersion/go-ical"

	"life/core/ical"
	"life/core/model"
	"life/core/store"
)

func (h *Handler) report(w http.ResponseWriter, r *http.Request, res *resource) {
	if !res.exists() {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	root, err := parseXML(http.MaxBytesReader(w, r.Body, maxXMLBody))
	if err != nil || root == nil {
		http.Error(w, "bad REPORT body", http.StatusBadRequest)
		return
	}
	coll := res.coll
	if res.kind != kCollection && res.kind != kObject {
		precondition(w, http.StatusForbidden, n(nsDAV, "supported-report"), "")
		return
	}
	cal := coll.Kind == model.KindCalendar
	switch {
	case cal && root.Name == n(nsCalDAV, "calendar-query"):
		h.calendarQuery(w, r, res, root)
	case cal && root.Name == n(nsCalDAV, "calendar-multiget"), !cal && root.Name == n(nsCardDAV, "addressbook-multiget"):
		h.multiget(w, r, res, root)
	case !cal && root.Name == n(nsCardDAV, "addressbook-query"):
		h.addressbookQuery(w, r, res, root)
	case root.Name == n(nsDAV, "sync-collection") && res.kind == kCollection:
		h.syncCollection(w, r, res, root)
	default:
		precondition(w, http.StatusForbidden, n(nsDAV, "supported-report"), "")
	}
}

// candidates returns the objects a report runs on: the one object, or the
// collection's.
func (h *Handler) candidates(r *http.Request, res *resource) ([]*model.DavObject, error) {
	if res.kind == kObject {
		return []*model.DavObject{res.obj}, nil
	}
	return h.db.DavObjects(r.Context(), res.coll.ID)
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, coll *model.Collection, objs []*model.DavObject, pr propRequest, extra func(*multistatus)) {
	pc, err := h.newPropCtx(r.Context())
	if err != nil {
		h.internal(w, r, err)
		return
	}
	var m multistatus
	for _, o := range objs {
		if err := pc.add(&m, objResource(coll, o), pr); err != nil {
			h.internal(w, r, err)
			return
		}
	}
	if extra != nil {
		extra(&m)
	}
	m.write(w)
}

func (h *Handler) calendarQuery(w http.ResponseWriter, r *http.Request, res *resource, root *node) {
	pr := parsePropRequest(root)
	var filter *ical.CompFilter
	if fn := root.child(nsCalDAV, "filter"); fn != nil {
		if cf := fn.child(nsCalDAV, "comp-filter"); cf != nil {
			f, err := compFilter(cf)
			if err != nil {
				precondition(w, http.StatusForbidden, n(nsCalDAV, "valid-filter"), escape(err.Error()))
				return
			}
			filter = &f
		}
	}
	loc := queryLocation(root, res.coll)
	var objs []*model.DavObject
	var err error
	switch {
	case res.kind == kCollection && filter != nil && len(filter.Comps) == 1 && filter.Comps[0].TimeRange != nil:
		// The coarse SQL filter of section 7, then the exact check below.
		// Floating times are widened in the index, so UTC bounds are safe.
		inner := filter.Comps[0]
		objs, err = h.db.DavInRange(r.Context(), res.coll.ID, model.Component(strings.ToUpper(inner.Name)),
			inner.TimeRange.Start, inner.TimeRange.End)
	default:
		objs, err = h.candidates(r, res)
	}
	if err != nil {
		h.internal(w, r, err)
		return
	}
	var hits []*model.DavObject
	for _, o := range objs {
		if filter == nil {
			hits = append(hits, o)
			continue
		}
		parsed, err := ical.Parse([]byte(o.Raw), "")
		if err != nil {
			h.log.Warn("stored object does not parse", "id", o.ID, "err", err)
			continue
		}
		ok, err := parsed.MatchCalendar(*filter, loc)
		var ec ical.ErrCollation
		if errors.As(err, &ec) {
			precondition(w, http.StatusForbidden, n(nsCalDAV, "supported-collation"), escape(string(ec)))
			return
		}
		if err != nil {
			precondition(w, http.StatusForbidden, n(nsCalDAV, "valid-filter"), escape(err.Error()))
			return
		}
		if ok {
			hits = append(hits, o)
		}
	}
	h.respond(w, r, res.coll, hits, pr, nil)
}

// queryLocation is the time zone floating times are read in: the query's
// CALDAV:timezone, else the collection's calendar-timezone, else UTC. Only
// an IANA TZID is used from either.
func queryLocation(root *node, c *model.Collection) *time.Location {
	var vtz string
	if tz := root.child(nsCalDAV, "timezone"); tz != nil {
		vtz = tz.Text
	} else if v, ok := c.Props[key(pCalendarTimezone)]; ok {
		vtz = html.UnescapeString(v)
	}
	if vtz == "" {
		return time.UTC
	}
	cal, err := goical.NewDecoder(bytes.NewReader([]byte(vtz))).Decode()
	if err != nil {
		return time.UTC
	}
	for _, comp := range cal.Children {
		if comp.Name == goical.CompTimezone {
			if p := comp.Props.Get(goical.PropTimezoneID); p != nil {
				if loc, err := time.LoadLocation(p.Value); err == nil && p.Value != "Local" {
					return loc
				}
			}
		}
	}
	return time.UTC
}

func parseUTC(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse("20060102T150405Z", s)
}

func timeRange(n *node) (*ical.TimeRange, error) {
	tr := n.child(nsCalDAV, "time-range")
	if tr == nil {
		return nil, nil
	}
	start, err1 := parseUTC(tr.attr("start"))
	end, err2 := parseUTC(tr.attr("end"))
	if err1 != nil || err2 != nil {
		return nil, fmt.Errorf("time-range: want UTC times like 20240101T000000Z")
	}
	if start.IsZero() && end.IsZero() {
		return nil, fmt.Errorf("time-range: start or end required")
	}
	return &ical.TimeRange{Start: start, End: end}, nil
}

func textMatch(n *node, ns string) *ical.TextMatch {
	tm := n.child(ns, "text-match")
	if tm == nil {
		return nil
	}
	return &ical.TextMatch{Text: tm.Text, Collation: tm.attr("collation"),
		Negate: tm.attr("negate-condition") == "yes", MatchType: tm.attr("match-type")}
}

func compFilter(n *node) (ical.CompFilter, error) {
	f := ical.CompFilter{Name: strings.ToUpper(n.attr("name")), IsNotDefined: n.child(nsCalDAV, "is-not-defined") != nil}
	if f.Name == "" {
		return f, fmt.Errorf("comp-filter without name")
	}
	tr, err := timeRange(n)
	if err != nil {
		return f, err
	}
	f.TimeRange = tr
	for _, pn := range n.all(nsCalDAV, "prop-filter") {
		pf := ical.PropFilter{Name: strings.ToUpper(pn.attr("name")), IsNotDefined: pn.child(nsCalDAV, "is-not-defined") != nil,
			TextMatch: textMatch(pn, nsCalDAV)}
		if pf.TimeRange, err = timeRange(pn); err != nil {
			return f, err
		}
		for _, par := range pn.all(nsCalDAV, "param-filter") {
			pf.Params = append(pf.Params, ical.ParamFilter{Name: strings.ToUpper(par.attr("name")),
				IsNotDefined: par.child(nsCalDAV, "is-not-defined") != nil, TextMatch: textMatch(par, nsCalDAV)})
		}
		f.Props = append(f.Props, pf)
	}
	for _, cn := range n.all(nsCalDAV, "comp-filter") {
		cf, err := compFilter(cn)
		if err != nil {
			return f, err
		}
		f.Comps = append(f.Comps, cf)
	}
	return f, nil
}

func (h *Handler) multiget(w http.ResponseWriter, r *http.Request, res *resource, root *node) {
	pr := parsePropRequest(root)
	pc, err := h.newPropCtx(r.Context())
	if err != nil {
		h.internal(w, r, err)
		return
	}
	var m multistatus
	for _, hn := range root.all(nsDAV, "href") {
		u, err := url.Parse(hn.Text)
		if err != nil {
			m.status(hn.Text, http.StatusBadRequest)
			continue
		}
		target, err := h.resolve(r.Context(), u.Path)
		if err != nil {
			h.internal(w, r, err)
			return
		}
		if target.kind != kObject || target.obj == nil || target.coll.ID != res.coll.ID {
			m.status(hn.Text, http.StatusNotFound)
			continue
		}
		if err := pc.add(&m, target, pr); err != nil {
			h.internal(w, r, err)
			return
		}
	}
	m.write(w)
}

func (h *Handler) addressbookQuery(w http.ResponseWriter, r *http.Request, res *resource, root *node) {
	pr := parsePropRequest(root)
	var f ical.CardFilter
	if fn := root.child(nsCardDAV, "filter"); fn != nil {
		f.AllOf = fn.attr("test") == "allof"
		for _, pn := range fn.all(nsCardDAV, "prop-filter") {
			pf := ical.CardPropFilter{Name: strings.ToUpper(pn.attr("name")), AllOf: pn.attr("test") == "allof",
				IsNotDefined: pn.child(nsCardDAV, "is-not-defined") != nil}
			for _, tm := range pn.all(nsCardDAV, "text-match") {
				pf.TextMatches = append(pf.TextMatches, ical.TextMatch{Text: tm.Text, Collation: tm.attr("collation"),
					Negate: tm.attr("negate-condition") == "yes", MatchType: tm.attr("match-type")})
			}
			for _, par := range pn.all(nsCardDAV, "param-filter") {
				pf.Params = append(pf.Params, ical.ParamFilter{Name: strings.ToUpper(par.attr("name")),
					IsNotDefined: par.child(nsCardDAV, "is-not-defined") != nil, TextMatch: textMatch(par, nsCardDAV)})
			}
			f.Props = append(f.Props, pf)
		}
	}
	limit := 0
	if l := root.child(nsCardDAV, "limit"); l != nil {
		if nr := l.child(nsCardDAV, "nresults"); nr != nil {
			limit, _ = strconv.Atoi(nr.Text)
		}
	}
	objs, err := h.candidates(r, res)
	if err != nil {
		h.internal(w, r, err)
		return
	}
	var hits []*model.DavObject
	truncated := false
	for _, o := range objs {
		parsed, err := ical.Parse([]byte(o.Raw), "x")
		if err != nil {
			continue
		}
		ok, err := parsed.MatchCard(f)
		var ec ical.ErrCollation
		if errors.As(err, &ec) {
			precondition(w, http.StatusForbidden, n(nsCardDAV, "supported-collation"), escape(string(ec)))
			return
		}
		if err != nil {
			precondition(w, http.StatusForbidden, n(nsCardDAV, "supported-filter"), escape(err.Error()))
			return
		}
		if !ok {
			continue
		}
		if limit > 0 && len(hits) == limit {
			truncated = true
			break
		}
		hits = append(hits, o)
	}
	h.respond(w, r, res.coll, hits, pr, func(m *multistatus) {
		if truncated {
			m.status(res.path, http.StatusInsufficientStorage)
		}
	})
}

// parseSyncToken returns the rev of a token issued by this server under
// epoch. An empty token is an initial sync (rev 0, ok).
func parseSyncToken(tok, epoch string) (int64, bool) {
	if tok == "" {
		return 0, true
	}
	rest, ok := strings.CutPrefix(tok, syncTokenPrefix)
	if !ok {
		return 0, false
	}
	e, revS, ok := strings.Cut(rest, "/")
	if !ok || e != epoch {
		return 0, false
	}
	rev, err := strconv.ParseInt(revS, 10, 64)
	return rev, err == nil && rev >= 0
}

func (h *Handler) syncCollection(w http.ResponseWriter, r *http.Request, res *resource, root *node) {
	pr := parsePropRequest(root)
	epoch, err := h.db.Epoch(r.Context())
	if err != nil {
		h.internal(w, r, err)
		return
	}
	tok := ""
	if t := root.child(nsDAV, "sync-token"); t != nil {
		tok = t.Text
	}
	since, ok := parseSyncToken(tok, epoch)
	if !ok {
		precondition(w, http.StatusForbidden, n(nsDAV, "valid-sync-token"), "")
		return
	}
	objs, rev, err := h.db.DavChanges(r.Context(), res.coll.ID, since)
	if errors.Is(err, store.ErrGone) {
		precondition(w, http.StatusForbidden, n(nsDAV, "valid-sync-token"), "")
		return
	}
	if err != nil {
		h.internal(w, r, err)
		return
	}
	pc, err := h.newPropCtx(r.Context())
	if err != nil {
		h.internal(w, r, err)
		return
	}
	var m multistatus
	for _, o := range objs {
		switch {
		case o.Deleted && since == 0:
			// An initial sync lists what exists.
		case o.Deleted:
			m.status(objPath(res.coll.Kind, res.coll.Slug, o.Href), http.StatusNotFound)
		default:
			if err := pc.add(&m, objResource(res.coll, o), pr); err != nil {
				h.internal(w, r, err)
				return
			}
		}
	}
	m.raw(el(nsDAV, "sync-token", escape(syncToken(epoch, rev))))
	m.write(w)
}
