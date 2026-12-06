package dav

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

// tracer writes every DAV request and response to a file in dir, without
// the Authorization header: the recordings behind the compatibility tests
// (section 16) and a tool for debugging a client (dav_trace_dir).
type tracer struct {
	dir string
	n   atomic.Int64
}

// maxTraceBody bounds the bytes kept of each body.
const maxTraceBody = 256 << 10

func (t *tracer) start(r *http.Request) (*http.Request, io.Writer, func(status int, h http.Header)) {
	var req bytes.Buffer
	if r.Body != nil {
		b, _ := io.ReadAll(io.LimitReader(r.Body, maxTraceBody+1))
		req.Write(b)
		r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(b), r.Body))
	}
	resp := &limitedBuffer{max: maxTraceBody}
	seq := t.n.Add(1)
	return r, resp, func(status int, h http.Header) {
		var b strings.Builder
		fmt.Fprintf(&b, "%s %s\n", r.Method, r.URL.RequestURI())
		writeHeaders(&b, r.Header)
		b.WriteString("\n")
		b.Write(req.Bytes())
		fmt.Fprintf(&b, "\n\n--- response %d ---\n", status)
		writeHeaders(&b, h)
		b.WriteString("\n")
		b.Write(resp.Bytes())
		name := fmt.Sprintf("%s-%05d-%s.txt", time.Now().Format("20060102T150405"), seq, r.Method)
		if err := os.MkdirAll(t.dir, 0o700); err == nil {
			os.WriteFile(filepath.Join(t.dir, name), []byte(b.String()), 0o600)
		}
	}
}

func writeHeaders(b *strings.Builder, h http.Header) {
	keys := make([]string, 0, len(h))
	for k := range h {
		if strings.EqualFold(k, "Authorization") || strings.EqualFold(k, "Cookie") {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, v := range h[k] {
			fmt.Fprintf(b, "%s: %s\n", k, v)
		}
	}
}

type limitedBuffer struct {
	bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if room := l.max - l.Len(); room > 0 {
		if len(p) > room {
			l.Buffer.Write(p[:room])
		} else {
			l.Buffer.Write(p)
		}
	}
	return len(p), nil
}
