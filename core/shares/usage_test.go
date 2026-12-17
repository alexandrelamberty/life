package shares

import (
	"encoding/xml"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUsageLocal(t *testing.T) {
	f, err := Open(ctx, Share{Name: "disk", URL: t.TempDir()}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	u, err := UsageOf(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if u.Total <= 0 || u.Used < 0 || u.Used > u.Total {
		t.Errorf("usage %+v", u)
	}
}

func TestUsageOf(t *testing.T) {
	for _, c := range []struct {
		total, avail uint64
		want         Usage
		err          bool
	}{
		{total: 100, avail: 40, want: Usage{Used: 60, Total: 100}},
		{total: 100, avail: 100, want: Usage{Used: 0, Total: 100}},
		{total: 0, avail: 0, err: true},
		{total: 10, avail: 20, err: true},
	} {
		got, err := usageOf(c.total, c.avail)
		if (err != nil) != c.err || got != c.want {
			t.Errorf("usageOf(%d, %d) = %+v, %v", c.total, c.avail, got, err)
		}
	}
}

func TestParseQuota(t *testing.T) {
	ms := func(body string) quotaStatus {
		var q quotaStatus
		if err := xml.Unmarshal([]byte(`<d:multistatus xmlns:d="DAV:">`+body+`</d:multistatus>`), &q); err != nil {
			t.Fatal(err)
		}
		return q
	}
	ok := `<d:status>HTTP/1.1 200 OK</d:status>`
	for _, c := range []struct {
		name, body string
		want       Usage
		err        bool
	}{
		{"both", `<d:response><d:propstat><d:prop><d:quota-available-bytes>600</d:quota-available-bytes><d:quota-used-bytes>400</d:quota-used-bytes></d:prop>` + ok + `</d:propstat></d:response>`,
			Usage{Used: 400, Total: 1000}, false},
		{"no quota set (Nextcloud -3)", `<d:response><d:propstat><d:prop><d:quota-available-bytes>-3</d:quota-available-bytes><d:quota-used-bytes>400</d:quota-used-bytes></d:prop>` + ok + `</d:propstat></d:response>`,
			Usage{}, true},
		{"not found", `<d:response><d:propstat><d:prop><d:quota-available-bytes/><d:quota-used-bytes/></d:prop><d:status>HTTP/1.1 404 Not Found</d:status></d:propstat></d:response>`,
			Usage{}, true},
		{"empty", ``, Usage{}, true},
	} {
		got, err := parseQuota(ms(c.body))
		if (err != nil) != c.err || got != c.want {
			t.Errorf("%s: %+v, %v", c.name, got, err)
		}
		if c.err && !errors.Is(err, ErrNoUsage) {
			t.Errorf("%s: %v is not ErrNoUsage", c.name, err)
		}
	}
}

func TestUsageWebDAV(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PROPFIND" || r.Header.Get("Depth") != "0" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusMultiStatus)
		w.Write([]byte(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:"><d:response><d:href>/dav/</d:href><d:propstat><d:prop>` +
			`<d:resourcetype><d:collection/></d:resourcetype><d:quota-available-bytes>3000</d:quota-available-bytes><d:quota-used-bytes>1000</d:quota-used-bytes>` +
			`</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`))
	}))
	defer srv.Close()
	f, err := Open(ctx, Share{Name: "dav", URL: srv.URL + "/dav"}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	u, err := UsageOf(ctx, f)
	if err != nil || u != (Usage{Used: 1000, Total: 4000}) {
		t.Errorf("usage %+v, %v", u, err)
	}
}
