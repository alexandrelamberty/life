package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"life/core/model"
	"life/core/store"
	"life/core/syncapi"
)

// feeds answers GET /api/v1/feeds: every feed item with how the server
// last read it and its entry counts (decision 0116).
func (s *Server) feeds(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	its, err := s.db.Items(ctx, store.ItemFilter{Type: model.TypeFeed, Archived: store.ArchivedInclude})
	if err != nil {
		s.internal(w, r, err)
		return
	}
	states, err := s.db.FeedStates(ctx)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	counts, err := s.db.EntryCounts(ctx)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	out := syncapi.Feeds{Enabled: s.opts.FeedsEnabled, Feeds: make([]syncapi.FeedStatus, 0, len(its))}
	for _, it := range its {
		fs := syncapi.FeedStatus{FeedID: it.ID, Title: it.Title, URL: model.URLOf(it.Meta), Archived: it.Archived,
			Entries: counts[it.ID].Total, Unread: counts[it.ID].Unread}
		if st := states[it.ID]; st != nil {
			fs.LastFetch, fs.LastOK, fs.NextFetch = timePtr(st.LastFetch), timePtr(st.LastOK), timePtr(st.NextFetch)
			fs.LastError, fs.Errors, fs.Gone = st.LastError, st.Errors, st.Gone
		}
		out.Feeds = append(out.Feeds, fs)
	}
	writeJSON(w, r, http.StatusOK, out)
}

func timePtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// refreshFeeds answers POST /api/v1/feeds/refresh: the feed named, or every
// feed, is made due, and the reader is woken.
func (s *Server) refreshFeeds(w http.ResponseWriter, r *http.Request) {
	var req syncapi.FeedRefresh
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, r, http.StatusBadRequest, "body: "+err.Error())
		return
	}
	if req.FeedID != "" {
		it, err := s.db.Item(r.Context(), req.FeedID)
		if errors.Is(err, store.ErrNotFound) || (err == nil && it.Type != model.TypeFeed) {
			writeError(w, r, http.StatusNotFound, "no feed "+req.FeedID)
			return
		}
		if err != nil {
			s.internal(w, r, err)
			return
		}
	}
	n, err := s.db.FeedStateDue(r.Context(), req.FeedID)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if s.opts.WakeFeeds != nil {
		s.opts.WakeFeeds()
	}
	req.Due = n
	writeJSON(w, r, http.StatusOK, req)
}
