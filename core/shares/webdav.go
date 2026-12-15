package shares

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
)

// webdavFS is a WebDAV folder (RFC 4918): Nextcloud, a Synology or QNAP
// WebDAV server, Apache, nginx. Only the methods a file store needs:
// PROPFIND, GET, PUT, MKCOL, DELETE and MOVE.
type webdavFS struct {
	base       *url.URL // ends with /
	user, pass string
	client     *http.Client
}

// webdavClient is the HTTP client of WebDAV shares; tests replace it.
var webdavClient = http.DefaultClient

func openWebDAV(ctx context.Context, t Target, user, pass string) (FS, error) {
	u, err := url.Parse(t.Host)
	if err != nil {
		return nil, err
	}
	w := &webdavFS{base: u, user: user, pass: pass, client: webdavClient}
	e, err := w.Stat(ctx, "")
	if err != nil {
		return nil, err
	}
	if !e.Dir {
		return nil, fmt.Errorf("%w: %s is not a folder", ErrInvalid, u)
	}
	return w, nil
}

// url is the address of p; a folder's ends with /.
func (w *webdavFS) url(p string, dir bool) (string, error) {
	c, err := Clean(p)
	if err != nil {
		return "", err
	}
	u := *w.base
	u.Path = w.base.Path + c
	if dir && c != "" {
		u.Path += "/"
	}
	u.RawPath = ""
	return u.String(), nil
}

// HTTPError is a WebDAV answer that is not a success.
type HTTPError struct {
	Method, Path string
	Status       int
}

func (e *HTTPError) Error() string {
	msg := fmt.Sprintf("WebDAV %s %s: %d %s", e.Method, e.Path, e.Status, http.StatusText(e.Status))
	switch e.Status {
	case http.StatusUnauthorized:
		msg += " (wrong user or password)"
	case http.StatusForbidden:
		msg += " (no access)"
	}
	return msg
}

func (w *webdavFS) do(ctx context.Context, method, p string, dir bool, body io.Reader, size int64,
	hdr map[string]string, ok ...int) (*http.Response, error) {
	u, err := w.url(p, dir)
	if err != nil {
		return nil, err
	}
	if f, isFile := body.(*os.File); isFile {
		// A file body is sent with sendfile, which on Windows races with the
		// connection's background read (Go's net/http; the race detector
		// stops the tests). Hidden behind a plain reader it is copied instead.
		body = struct{ io.Reader }{f}
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	if size >= 0 && body != nil {
		req.ContentLength = size
	}
	if w.user != "" {
		req.SetBasicAuth(w.user, w.pass)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := w.client.Do(req)
	if err != nil {
		return nil, err
	}
	for _, s := range ok {
		if res.StatusCode == s {
			return res, nil
		}
	}
	io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	res.Body.Close()
	herr := &HTTPError{Method: method, Path: "/" + strings.TrimPrefix(p, "/"), Status: res.StatusCode}
	if res.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%w: %w", herr, fs.ErrNotExist)
	}
	return nil, herr
}

const propfindBody = `<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/><d:getcontentlength/><d:getlastmodified/></d:prop></d:propfind>`

type multistatus struct {
	Responses []struct {
		Href     string `xml:"href"`
		Propstat []struct {
			Status string `xml:"status"`
			Prop   struct {
				Type struct {
					Collection *struct{} `xml:"collection"`
				} `xml:"resourcetype"`
				Length   string `xml:"getcontentlength"`
				Modified string `xml:"getlastmodified"`
			} `xml:"prop"`
		} `xml:"propstat"`
	} `xml:"response"`
}

// propfind returns the entries of p (depth 0: p itself; 1: and its
// children), keyed by their path relative to the share.
func (w *webdavFS) propfind(ctx context.Context, p string, depth string) (map[string]Entry, error) {
	res, err := w.do(ctx, "PROPFIND", p, depth == "1", strings.NewReader(propfindBody), int64(len(propfindBody)),
		map[string]string{"Depth": depth, "Content-Type": "application/xml; charset=utf-8"}, http.StatusMultiStatus)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var ms multistatus
	if err := xml.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(&ms); err != nil {
		return nil, fmt.Errorf("WebDAV PROPFIND %s: %w", p, err)
	}
	out := map[string]Entry{}
	for _, r := range ms.Responses {
		h, err := url.Parse(r.Href)
		if err != nil {
			continue
		}
		hp := h.Path
		if !strings.HasPrefix(hp, w.base.Path) && hp+"/" != w.base.Path {
			continue
		}
		rel := strings.Trim(strings.TrimPrefix(hp, w.base.Path), "/")
		e := Entry{Name: path.Base("/" + rel)}
		if rel == "" {
			e.Name = ""
		}
		for _, ps := range r.Propstat {
			if !strings.Contains(ps.Status, " 200") {
				continue
			}
			e.Dir = ps.Prop.Type.Collection != nil
			fmt.Sscan(ps.Prop.Length, &e.Size)
			if t, err := http.ParseTime(ps.Prop.Modified); err == nil {
				e.Modified = t.UTC()
			}
		}
		if e.Dir {
			e.Size = 0
		}
		out[rel] = e
	}
	return out, nil
}

func (w *webdavFS) Stat(ctx context.Context, p string) (Entry, error) {
	c, err := Clean(p)
	if err != nil {
		return Entry{}, err
	}
	m, err := w.propfind(ctx, c, "0")
	if err != nil {
		return Entry{}, err
	}
	if e, ok := m[c]; ok {
		return e, nil
	}
	for _, e := range m { // a server that answers with another form of the path
		return e, nil
	}
	return Entry{}, notExist(c)
}

func (w *webdavFS) List(ctx context.Context, dir string) ([]Entry, error) {
	c, err := Clean(dir)
	if err != nil {
		return nil, err
	}
	m, err := w.propfind(ctx, c, "1")
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	for rel, e := range m {
		if rel == c || path.Dir("/"+rel) != path.Clean("/"+c) {
			continue // the folder itself
		}
		out = append(out, e)
	}
	if len(out) == 0 && len(m) == 1 {
		for _, e := range m {
			if !e.Dir {
				return nil, fmt.Errorf("%w: %s is not a folder", ErrInvalid, c)
			}
		}
	}
	sortEntries(out)
	return out, nil
}

func (w *webdavFS) Open(ctx context.Context, p string) (io.ReadCloser, error) {
	res, err := w.do(ctx, http.MethodGet, p, false, nil, -1, nil, http.StatusOK)
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}

func (w *webdavFS) Write(ctx context.Context, p string, r io.Reader, size int64) error {
	if size < 0 {
		// Some servers refuse a body of unknown length: read it first.
		b, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		r, size = bytes.NewReader(b), int64(len(b))
	}
	res, err := w.do(ctx, http.MethodPut, p, false, r, size, nil, http.StatusCreated, http.StatusNoContent, http.StatusOK)
	if err != nil {
		return err
	}
	res.Body.Close()
	return nil
}

func (w *webdavFS) Mkdir(ctx context.Context, p string) error {
	c, err := Clean(p)
	if err != nil || c == "" {
		return err
	}
	if e, err := w.Stat(ctx, c); err == nil {
		if e.Dir {
			return nil
		}
		return fmt.Errorf("%w: %s is a file", ErrInvalid, c)
	}
	if parent := path.Dir(c); parent != "." {
		if err := w.Mkdir(ctx, parent); err != nil {
			return err
		}
	}
	res, err := w.do(ctx, "MKCOL", c, true, nil, -1, nil, http.StatusCreated, http.StatusOK, http.StatusMethodNotAllowed)
	if err != nil {
		return err
	}
	res.Body.Close()
	return nil
}

func (w *webdavFS) Remove(ctx context.Context, p string) error {
	e, err := w.Stat(ctx, p)
	if err != nil {
		return err
	}
	if e.Dir {
		ents, err := w.List(ctx, p)
		if err != nil {
			return err
		}
		if len(ents) > 0 {
			return fmt.Errorf("remove %s: the folder is not empty", p)
		}
	}
	res, err := w.do(ctx, http.MethodDelete, p, e.Dir, nil, -1, nil, http.StatusNoContent, http.StatusOK)
	if err != nil {
		return err
	}
	res.Body.Close()
	return nil
}

func (w *webdavFS) Rename(ctx context.Context, from, to string) error {
	e, err := w.Stat(ctx, from)
	if err != nil {
		return err
	}
	dst, err := w.url(to, e.Dir)
	if err != nil {
		return err
	}
	res, err := w.do(ctx, "MOVE", from, e.Dir, nil, -1, map[string]string{"Destination": dst, "Overwrite": "F"},
		http.StatusCreated, http.StatusNoContent)
	if err != nil {
		var he *HTTPError
		if errors.As(err, &he) && he.Status == http.StatusPreconditionFailed {
			return fmt.Errorf("rename %s: %s exists", from, to)
		}
		return err
	}
	res.Body.Close()
	return nil
}

func (w *webdavFS) Close() error { return nil }
