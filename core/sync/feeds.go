package sync

import (
	"context"
	"net/http"

	"life/core/syncapi"
)

// The feeds the server reads (decision 0116).

// Feeds returns how the server last read each feed.
func (h *HTTP) Feeds(ctx context.Context) (*syncapi.Feeds, error) {
	var out syncapi.Feeds
	return &out, h.getJSON(ctx, http.MethodGet, syncapi.PathFeeds, nil, &out, true)
}

// RefreshFeeds asks the server to read a feed now (its item ID), or every
// feed when id is "".
func (h *HTTP) RefreshFeeds(ctx context.Context, id string) (*syncapi.FeedRefresh, error) {
	var out syncapi.FeedRefresh
	return &out, h.getJSON(ctx, http.MethodPost, syncapi.PathFeedsRefresh, syncapi.FeedRefresh{FeedID: id}, &out, true)
}
