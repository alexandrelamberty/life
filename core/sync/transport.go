// Package sync is the client sync engine (section 8): it pulls server
// changes, merges them with the outbox (core/merge), pushes the outbox, and
// resyncs from a snapshot when needed. All merging happens here, on the
// client; the server only compares and swaps.
package sync

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"life/core/syncapi"
)

// Transport is the sync protocol as the engine sees it. HTTP implements it;
// tests can plug in a fake.
type Transport interface {
	Health(ctx context.Context) (*syncapi.Health, error)
	Pull(ctx context.Context, since int64, limit int) (*syncapi.PullResponse, error)
	Push(ctx context.Context, ops []syncapi.PushOp) (*syncapi.PushResponse, error)
	// Snapshot calls fn for each change of the full state and returns the
	// trailer. A stream without a trailer is an error.
	Snapshot(ctx context.Context, fn func(syncapi.Change) error) (*syncapi.SnapshotEnd, error)
	// Attachment bytes (decision 0032), addressed by SHA-256.
	HasBlob(ctx context.Context, sum string) (bool, error)
	PutBlob(ctx context.Context, sum string, r io.Reader, size int64) error
	// GetBlob returns the bytes, or ErrNoBlob when the server lacks them.
	GetBlob(ctx context.Context, sum string) (io.ReadCloser, error)
}

// Errors the transport maps from HTTP statuses.
var (
	ErrUnauthorized = errors.New("the server does not accept this device's token; run `life login` again")
	ErrGone         = errors.New("cursor too old: the server purged changes this device has not seen")
	ErrProtocol     = errors.New("the server does not speak this client's protocol version; upgrade life or lifed")
	ErrRateLimited  = errors.New("too many failed attempts; try again in a minute")
	ErrNoBlob       = errors.New("the server does not have this attachment's file (yet)")
	ErrNotAdmin     = errors.New("this device is not an admin of the server; on the server: lifed devices admin <device-id>")
)

// HTTPError is any other non-2xx answer.
type HTTPError struct {
	Status int
	Msg    string
}

func (e *HTTPError) Error() string { return fmt.Sprintf("server: HTTP %d: %s", e.Status, e.Msg) }

// HTTP talks to lifed over HTTPS.
type HTTP struct {
	BaseURL string // e.g. https://lifed.example.ts.net
	Token   string
	Client  *http.Client // nil = http.DefaultClient
}

func (h *HTTP) client() *http.Client {
	if h.Client != nil {
		return h.Client
	}
	return http.DefaultClient
}

// request sends a request and returns the response on 2xx; other statuses
// become errors. The transport asks for gzip and undoes it itself.
func (h *HTTP) request(ctx context.Context, method, path string, in any, auth bool) (*http.Response, error) {
	var body io.Reader
	gzipped := false
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		if len(b) > 8<<10 {
			var buf bytes.Buffer
			gz := gzip.NewWriter(&buf)
			gz.Write(b)
			gz.Close()
			b, gzipped = buf.Bytes(), true
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(h.BaseURL, "/")+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set(syncapi.ProtocolHeader, strconv.Itoa(syncapi.Protocol))
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if gzipped {
		req.Header.Set("Content-Encoding", "gzip")
	}
	if auth {
		req.Header.Set("Authorization", "Bearer "+h.Token)
	}
	resp, err := h.client().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 == 2 {
		return resp, nil
	}
	defer resp.Body.Close()
	var e syncapi.Error
	json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&e)
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		if e.Error != "" && method == http.MethodPost && path == syncapi.PathPair {
			return nil, &HTTPError{Status: resp.StatusCode, Msg: e.Error}
		}
		return nil, ErrUnauthorized
	case http.StatusGone:
		return nil, ErrGone
	case http.StatusUpgradeRequired:
		return nil, ErrProtocol
	case http.StatusTooManyRequests:
		return nil, ErrRateLimited
	case http.StatusForbidden:
		if strings.HasPrefix(path, "/api/v1/admin/") {
			return nil, ErrNotAdmin
		}
	}
	if e.Error == "" {
		e.Error = resp.Status
	}
	return nil, &HTTPError{Status: resp.StatusCode, Msg: e.Error}
}

func (h *HTTP) getJSON(ctx context.Context, method, path string, in, out any, auth bool) error {
	resp, err := h.request(ctx, method, path, in, auth)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("server: bad answer to %s: %w", path, err)
	}
	return nil
}

// Health calls GET /api/v1/health (no token needed).
func (h *HTTP) Health(ctx context.Context) (*syncapi.Health, error) {
	out, _, err := h.HealthAt(ctx)
	return out, err
}

// HealthAt is Health that also returns the server's clock (its Date
// header), for `life doctor` to report clock skew.
func (h *HTTP) HealthAt(ctx context.Context) (*syncapi.Health, time.Time, error) {
	resp, err := h.request(ctx, http.MethodGet, syncapi.PathHealth, nil, false)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer resp.Body.Close()
	var out syncapi.Health
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, time.Time{}, fmt.Errorf("server: bad answer to %s: %w", syncapi.PathHealth, err)
	}
	at, _ := http.ParseTime(resp.Header.Get("Date"))
	return &out, at, nil
}

// Pair exchanges a pairing code for a device token.
func (h *HTTP) Pair(ctx context.Context, code, name string) (*syncapi.PairResponse, error) {
	var out syncapi.PairResponse
	return &out, h.getJSON(ctx, http.MethodPost, syncapi.PathPair, syncapi.PairRequest{Code: code, Name: name}, &out, false)
}

// Pull fetches one page of changes after since.
func (h *HTTP) Pull(ctx context.Context, since int64, limit int) (*syncapi.PullResponse, error) {
	var out syncapi.PullResponse
	path := fmt.Sprintf("%s?since=%d&limit=%d", syncapi.PathPull, since, limit)
	return &out, h.getJSON(ctx, http.MethodGet, path, nil, &out, true)
}

// Push sends operations.
func (h *HTTP) Push(ctx context.Context, ops []syncapi.PushOp) (*syncapi.PushResponse, error) {
	var out syncapi.PushResponse
	if err := h.getJSON(ctx, http.MethodPost, syncapi.PathPush, syncapi.PushRequest{Ops: ops}, &out, true); err != nil {
		return nil, err
	}
	if len(out.Results) != len(ops) {
		return nil, fmt.Errorf("server: %d results for %d operations", len(out.Results), len(ops))
	}
	return &out, nil
}

// Snapshot streams the full state.
func (h *HTTP) Snapshot(ctx context.Context, fn func(syncapi.Change) error) (*syncapi.SnapshotEnd, error) {
	resp, err := h.request(ctx, http.MethodGet, syncapi.PathSnapshot, nil, true)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	dec := json.NewDecoder(resp.Body)
	for {
		var line struct {
			syncapi.Change
			Epoch  string `json:"epoch"`
			Cursor int64  `json:"cursor"`
		}
		if err := dec.Decode(&line); err != nil {
			if errors.Is(err, io.EOF) {
				return nil, errors.New("server: snapshot stream ended without its trailer")
			}
			return nil, fmt.Errorf("server: snapshot: %w", err)
		}
		if line.Epoch != "" {
			return &syncapi.SnapshotEnd{Epoch: line.Epoch, Cursor: line.Cursor}, nil
		}
		if err := fn(line.Change); err != nil {
			return nil, err
		}
	}
}

// blobRequest sends a blob request; body may be nil.
func (h *HTTP) blobRequest(ctx context.Context, method, sum string, body io.Reader, size int64) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(h.BaseURL, "/")+syncapi.PathBlobs+sum, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.ContentLength = size
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	req.Header.Set(syncapi.ProtocolHeader, strconv.Itoa(syncapi.Protocol))
	req.Header.Set("Authorization", "Bearer "+h.Token)
	resp, err := h.client().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 == 2 {
		return resp, nil
	}
	defer resp.Body.Close()
	var e syncapi.Error
	json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&e)
	switch resp.StatusCode {
	case http.StatusNotFound:
		return nil, ErrNoBlob
	case http.StatusUnauthorized:
		return nil, ErrUnauthorized
	case http.StatusUpgradeRequired:
		return nil, ErrProtocol
	case http.StatusTooManyRequests:
		return nil, ErrRateLimited
	}
	if e.Error == "" {
		e.Error = resp.Status
	}
	return nil, &HTTPError{Status: resp.StatusCode, Msg: e.Error}
}

// HasBlob asks whether the server holds the bytes (HEAD).
func (h *HTTP) HasBlob(ctx context.Context, sum string) (bool, error) {
	resp, err := h.blobRequest(ctx, http.MethodHead, sum, nil, 0)
	if errors.Is(err, ErrNoBlob) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	resp.Body.Close()
	return true, nil
}

// PutBlob uploads bytes; the server checks them against sum.
func (h *HTTP) PutBlob(ctx context.Context, sum string, r io.Reader, size int64) error {
	resp, err := h.blobRequest(ctx, http.MethodPut, sum, r, size)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// GetBlob downloads bytes. The caller closes the reader and checks the
// digest (core/blobs does when storing).
func (h *HTTP) GetBlob(ctx context.Context, sum string) (io.ReadCloser, error) {
	resp, err := h.blobRequest(ctx, http.MethodGet, sum, nil, 0)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}
