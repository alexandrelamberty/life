package dav

import (
	"bufio"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// A session file holds exchanges in the format dav_trace_dir writes, each
// after a "### <title>" line (text before the first one is a comment):
//
//	### title
//	METHOD /path
//	Header: value
//
//	request body
//
//	--- response 207 ---
//	X-Expect: a substring the response body must contain
//	X-Absent: a substring it must not contain
//
//	recorded response body
//
// Replay sends each request to a fresh server with the test password and
// checks the status, every X-Expect and X-Absent line, and that each <d:href> of the
// recorded body appears in the new one. In requests, {{etag:/path}} becomes
// the current ETag of that resource, and the epoch in a sync-token
// (https://life.local/sync/<epoch>/<rev>) becomes the server's.
type exchange struct {
	title      string
	method     string
	path       string
	header     http.Header
	body       string
	status     int
	expect     []string
	absent     []string
	recordedRe []string
}

func parseSession(t *testing.T, file string) []exchange {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	blocks := strings.Split("\n"+strings.ReplaceAll(string(data), "\r\n", "\n"), "\n### ")[1:]
	var out []exchange
	for _, b := range blocks {
		title, rest, _ := strings.Cut(b, "\n")
		req, res, ok := strings.Cut(rest, "\n--- response ")
		if !ok {
			t.Fatalf("%s: %q has no response section", file, title)
		}
		ex := exchange{title: title, header: http.Header{}}
		head, body, _ := strings.Cut(req, "\n\n")
		sc := bufio.NewScanner(strings.NewReader(head))
		sc.Scan()
		ex.method, ex.path, _ = strings.Cut(strings.TrimSpace(sc.Text()), " ")
		for sc.Scan() {
			if k, v, ok := strings.Cut(sc.Text(), ":"); ok {
				ex.header.Add(strings.TrimSpace(k), strings.TrimSpace(v))
			}
		}
		ex.body = strings.TrimRight(body, "\n")
		statusLine, res, _ := strings.Cut(res, "\n")
		ex.status, err = strconv.Atoi(strings.Fields(statusLine)[0])
		if err != nil {
			t.Fatalf("%s: %q: bad status line %q", file, title, statusLine)
		}
		rhead, rbody, _ := strings.Cut(res, "\n\n")
		for _, line := range strings.Split(rhead, "\n") {
			if v, ok := strings.CutPrefix(line, "X-Expect:"); ok {
				ex.expect = append(ex.expect, strings.TrimSpace(v))
			}
			if v, ok := strings.CutPrefix(line, "X-Absent:"); ok {
				ex.absent = append(ex.absent, strings.TrimSpace(v))
			}
		}
		for _, m := range regexp.MustCompile(`<(?:[A-Za-z]+:)?href>([^<]*)</(?:[A-Za-z]+:)?href>`).FindAllStringSubmatch(rbody, -1) {
			ex.recordedRe = append(ex.recordedRe, m[1])
		}
		out = append(out, ex)
	}
	return out
}

var (
	etagPlaceholder = regexp.MustCompile(`\{\{etag:([^}]+)\}\}`)
	tokenEpoch      = regexp.MustCompile(`https://life\.local/sync/[^/<\s]+/`)
)

func TestClientSessions(t *testing.T) {
	files, _ := filepath.Glob("testdata/sessions/*.txt")
	if len(files) == 0 {
		t.Fatal("no sessions")
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".txt"), func(t *testing.T) {
			e := newEnv(t, Options{})
			epoch, _ := e.db.Epoch(ctx)
			for i, ex := range parseSession(t, file) {
				subst := func(s string) string {
					s = etagPlaceholder.ReplaceAllStringFunc(s, func(m string) string {
						p := etagPlaceholder.FindStringSubmatch(m)[1]
						return e.do(http.MethodHead, p, "").header.Get("ETag")
					})
					return tokenEpoch.ReplaceAllString(s, syncTokenPrefix+epoch+"/")
				}
				var hdr []string
				for k, vs := range ex.header {
					for _, v := range vs {
						hdr = append(hdr, k, subst(v))
					}
				}
				r := e.do(ex.method, ex.path, subst(ex.body), hdr...)
				if r.status != ex.status {
					t.Fatalf("#%d %s: %s %s: status %d, want %d\n%s", i+1, ex.title, ex.method, ex.path, r.status, ex.status, r.body)
				}
				for _, want := range append(ex.expect, ex.recordedRe...) {
					if !strings.Contains(r.body, want) {
						t.Fatalf("#%d %s: response lacks %q\n%s", i+1, ex.title, want, r.body)
					}
				}
				for _, not := range ex.absent {
					if strings.Contains(r.body, not) {
						t.Fatalf("#%d %s: response contains %q\n%s", i+1, ex.title, not, r.body)
					}
				}
			}
		})
	}
}
