package dav

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"life/core/ical"
	"life/core/model"
	"life/core/store"
	"life/server/auth"
)

var ctx = context.Background()

const testPassword = "abcdef-ghjkmn-pqrstv-wxyz01"

type env struct {
	t   *testing.T
	db  *store.DB
	h   *Handler
	srv *httptest.Server
}

func newEnv(t *testing.T, opts Options) *env {
	t.Helper()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := db.ServerUpdate(ctx, func(tx *store.Tx) error {
		_, err := tx.CreateDevice("phone", auth.HashAppPassword(testPassword), "dav")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	h := New(db, opts)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !Handles(r) {
			http.NotFound(w, r)
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return &env{t: t, db: db, h: h, srv: srv}
}

type resp struct {
	status int
	header http.Header
	body   string
}

func (e *env) do(method, path, body string, hdr ...string) resp {
	e.t.Helper()
	return e.doAuth(testPassword, method, path, body, hdr...)
}

func (e *env) doAuth(password, method, path, body string, hdr ...string) resp {
	e.t.Helper()
	req, err := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	if err != nil {
		e.t.Fatal(err)
	}
	if password != "" {
		req.SetBasicAuth("me", password)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return resp{status: res.StatusCode, header: res.Header, body: string(b)}
}

func (e *env) want(r resp, status int, contains ...string) {
	e.t.Helper()
	if r.status != status {
		e.t.Fatalf("status %d, want %d\n%s", r.status, status, r.body)
	}
	for _, c := range contains {
		if !strings.Contains(r.body, c) {
			e.t.Fatalf("response lacks %q:\n%s", c, r.body)
		}
	}
}

func ics(uid string, lines ...string) string {
	all := []string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//test//EN", "BEGIN:VEVENT", "UID:" + uid, "DTSTAMP:20240101T000000Z"}
	all = append(all, lines...)
	return strings.Join(append(all, "END:VEVENT", "END:VCALENDAR", ""), "\r\n")
}

const mkcalendarBody = `<?xml version="1.0" encoding="utf-8"?>
<C:mkcalendar xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:A="http://apple.com/ns/ical/">
  <D:set><D:prop>
    <D:displayname>Work</D:displayname>
    <A:calendar-color>#FF8800FF</A:calendar-color>
    <C:supported-calendar-component-set><C:comp name="VEVENT"/></C:supported-calendar-component-set>
  </D:prop></D:set>
</C:mkcalendar>`

func (e *env) mkcalendar(slug string) {
	e.t.Helper()
	e.want(e.do("MKCALENDAR", "/dav/calendars/me/"+slug+"/", mkcalendarBody), http.StatusCreated)
}

func TestAuth(t *testing.T) {
	e := newEnv(t, Options{})
	r := e.doAuth("", "PROPFIND", "/dav/", "")
	e.want(r, http.StatusUnauthorized)
	if !strings.HasPrefix(r.header.Get("WWW-Authenticate"), "Basic") {
		t.Errorf("challenge %q", r.header.Get("WWW-Authenticate"))
	}
	e.want(e.doAuth("wrong", "PROPFIND", "/dav/", ""), http.StatusUnauthorized)
	// The password as typed: upper case, spaces instead of dashes.
	typed := strings.ToUpper(strings.ReplaceAll(testPassword, "-", " "))
	e.want(e.doAuth(typed, "PROPFIND", "/dav/", "", "Depth", "0"), http.StatusMultiStatus)

	// An app-scope device token is not a DAV password.
	tok, hash := auth.NewToken()
	e.db.ServerUpdate(ctx, func(tx *store.Tx) error { _, err := tx.CreateDevice("cli", hash, "app"); return err })
	e.want(e.doAuth(tok, "PROPFIND", "/dav/", ""), http.StatusUnauthorized)

	// A revoked password stops working.
	ds, _ := e.db.Devices(ctx)
	if _, err := e.db.RevokeDevice(ctx, ds[0].ID); err != nil {
		t.Fatal(err)
	}
	e.want(e.do("PROPFIND", "/dav/", ""), http.StatusUnauthorized)
	// Ten failures from one address block it.
	for i := 0; i < 10; i++ {
		e.doAuth("wrong", "PROPFIND", "/dav/", "")
	}
	e.want(e.doAuth("wrong", "PROPFIND", "/dav/", ""), http.StatusTooManyRequests)
}

func TestDiscovery(t *testing.T) {
	e := newEnv(t, Options{})
	for _, p := range []string{"/.well-known/caldav", "/.well-known/carddav", "/dav"} {
		r := e.doAuth("", "PROPFIND", p, "")
		if r.status != http.StatusMovedPermanently || r.header.Get("Location") != "/dav/" {
			t.Errorf("%s: %d %q", p, r.status, r.header.Get("Location"))
		}
	}
	r := e.do(http.MethodOptions, "/dav/calendars/me/", "")
	e.want(r, http.StatusOK)
	if dav := r.header.Get("DAV"); !strings.Contains(dav, "calendar-access") || !strings.Contains(dav, "addressbook") {
		t.Errorf("DAV header %q", dav)
	}
	const cup = `<d:propfind xmlns:d="DAV:"><d:prop><d:current-user-principal/></d:prop></d:propfind>`
	e.want(e.do("PROPFIND", "/", cup, "Depth", "0"), http.StatusMultiStatus,
		"<d:href>/</d:href>", "<d:current-user-principal><d:href>/dav/principals/me/</d:href>")
	e.want(e.do("PROPFIND", "/dav/principals/me/", `<propfind xmlns="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"
		xmlns:R="urn:ietf:params:xml:ns:carddav"><prop><C:calendar-home-set/><R:addressbook-home-set/><displayname/>
		<C:calendar-user-address-set/></prop></propfind>`, "Depth", "0"), http.StatusMultiStatus,
		"<c:calendar-home-set><d:href>/dav/calendars/me/</d:href>", "<card:addressbook-home-set><d:href>/dav/addressbooks/me/</d:href>",
		"HTTP/1.1 404 Not Found", "<c:calendar-user-address-set/>")
	e.want(e.do("PROPFIND", "/dav/nothing/", ""), http.StatusNotFound)
}

func TestCollectionsAndProperties(t *testing.T) {
	e := newEnv(t, Options{})
	e.mkcalendar("work")
	e.want(e.do("MKCALENDAR", "/dav/calendars/me/work/", ""), http.StatusMethodNotAllowed)
	e.want(e.do("MKCALENDAR", "/dav/addressbooks/me/x/", ""), http.StatusForbidden)
	r := e.do("PROPFIND", "/dav/calendars/me/", "", "Depth", "1")
	e.want(r, http.StatusMultiStatus, "<d:href>/dav/calendars/me/work/</d:href>", "<c:calendar/>",
		"<d:displayname>Work</d:displayname>", "<ical:calendar-color>#FF8800FF</ical:calendar-color>",
		`<c:comp name="VEVENT"/>`, "<cs:getctag>1</cs:getctag>")
	if strings.Contains(r.body, `name="VTODO"`) {
		t.Error("components not taken from MKCALENDAR")
	}

	// Extended MKCOL for an address book; a wrong resourcetype is refused.
	book := `<D:mkcol xmlns:D="DAV:" xmlns:R="urn:ietf:params:xml:ns:carddav"><D:set><D:prop>
		<D:resourcetype><D:collection/><R:addressbook/></D:resourcetype><D:displayname>People</D:displayname>
		</D:prop></D:set></D:mkcol>`
	e.want(e.do("MKCOL", "/dav/addressbooks/me/people/", book), http.StatusCreated)
	e.want(e.do("MKCOL", "/dav/addressbooks/me/other/", strings.ReplaceAll(book, "<R:addressbook/>", "")),
		http.StatusForbidden, "valid-resourcetype")

	// PROPPATCH: live and dead properties.
	patch := `<D:propertyupdate xmlns:D="DAV:" xmlns:A="http://apple.com/ns/ical/" xmlns:X="urn:x"><D:set><D:prop>
		<D:displayname>Office</D:displayname><A:calendar-order>3</A:calendar-order><X:thing><X:a>1</X:a></X:thing>
		</D:prop></D:set></D:propertyupdate>`
	e.want(e.do("PROPPATCH", "/dav/calendars/me/work/", patch), http.StatusMultiStatus, "HTTP/1.1 200 OK")
	r = e.do("PROPFIND", "/dav/calendars/me/work/", `<D:propfind xmlns:D="DAV:" xmlns:A="http://apple.com/ns/ical/" xmlns:X="urn:x">
		<D:prop><D:displayname/><A:calendar-order/><X:thing/></D:prop></D:propfind>`, "Depth", "0")
	e.want(r, http.StatusMultiStatus, "<d:displayname>Office</d:displayname>", "<ical:calendar-order>3</ical:calendar-order>",
		`<a xmlns="urn:x">1</a>`)
	// A protected property fails the whole update.
	bad := `<D:propertyupdate xmlns:D="DAV:"><D:set><D:prop><D:displayname>X</D:displayname><D:getetag>"1"</D:getetag>
		</D:prop></D:set></D:propertyupdate>`
	e.want(e.do("PROPPATCH", "/dav/calendars/me/work/", bad), http.StatusMultiStatus, "403 Forbidden", "424 Failed Dependency")
	c, _ := e.db.CollectionBySlug(ctx, model.KindCalendar, "work")
	if c.DisplayName != "Office" || c.Color != "#FF8800FF" {
		t.Errorf("collection after failed PROPPATCH: %+v", c)
	}
	rm := `<D:propertyupdate xmlns:D="DAV:" xmlns:A="http://apple.com/ns/ical/"><D:remove><D:prop><A:calendar-order/>
		</D:prop></D:remove></D:propertyupdate>`
	e.want(e.do("PROPPATCH", "/dav/calendars/me/work/", rm), http.StatusMultiStatus, "200 OK")
	c, _ = e.db.CollectionBySlug(ctx, model.KindCalendar, "work")
	if _, ok := c.Props["{http://apple.com/ns/ical/}calendar-order"]; ok {
		t.Error("dead property not removed")
	}
}

func TestPutGetDeleteAndWriteRules(t *testing.T) {
	e := newEnv(t, Options{MaxObjectBytes: 2000})
	e.mkcalendar("work")
	raw := ics("e1", "DTSTART:20240101T100000Z", "SUMMARY:Lunch", " folded", "X-ODD;X=1:keep  me")
	r := e.do(http.MethodPut, "/dav/calendars/me/work/e1.ics", raw, "If-None-Match", "*", "Content-Type", "text/calendar")
	e.want(r, http.StatusCreated)
	etag := r.header.Get("ETag")
	if etag != ical.ETag([]byte(raw)) {
		t.Errorf("ETag %q", etag)
	}
	g := e.do(http.MethodGet, "/dav/calendars/me/work/e1.ics", "")
	e.want(g, http.StatusOK)
	if g.body != raw || g.header.Get("ETag") != etag || !strings.HasPrefix(g.header.Get("Content-Type"), "text/calendar") {
		t.Errorf("GET returned other bytes or headers: %q %v", g.body, g.header)
	}
	e.want(e.do(http.MethodGet, "/dav/calendars/me/work/e1.ics", "", "If-None-Match", etag), http.StatusNotModified)
	e.want(e.do(http.MethodPut, "/dav/calendars/me/work/e1.ics", raw, "If-None-Match", "*"), http.StatusPreconditionFailed)
	e.want(e.do(http.MethodPut, "/dav/calendars/me/work/e1.ics", raw, "If-Match", `"nope"`), http.StatusPreconditionFailed)
	e.want(e.do(http.MethodPut, "/dav/calendars/me/work/new.ics", ics("n"), "If-Match", etag), http.StatusPreconditionFailed)
	raw2 := ics("e1", "DTSTART:20240102T100000Z")
	r = e.do(http.MethodPut, "/dav/calendars/me/work/e1.ics", raw2, "If-Match", etag)
	e.want(r, http.StatusNoContent)
	if r.header.Get("ETag") == etag {
		t.Error("ETag did not change")
	}

	// Write rules.
	e.want(e.do(http.MethodPut, "/dav/calendars/me/work/dup.ics", ics("e1")), http.StatusForbidden,
		"<c:no-uid-conflict><d:href>/dav/calendars/me/work/e1.ics</d:href>")
	todo := "BEGIN:VCALENDAR\r\nBEGIN:VTODO\r\nUID:t\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"
	e.want(e.do(http.MethodPut, "/dav/calendars/me/work/t.ics", todo), http.StatusForbidden, "supported-calendar-component")
	e.want(e.do(http.MethodPut, "/dav/calendars/me/work/bad.ics", "BEGIN:VCALENDAR\r\nnonsense"), http.StatusForbidden, "valid-calendar-data")
	e.want(e.do(http.MethodPut, "/dav/calendars/me/work/two.ics", strings.Replace(ics("a"), "END:VCALENDAR",
		"BEGIN:VEVENT\r\nUID:b\r\nEND:VEVENT\r\nEND:VCALENDAR", 1)), http.StatusForbidden, "valid-calendar-object-resource")
	e.want(e.do(http.MethodPut, "/dav/calendars/me/work/big.ics", ics("big", "DESCRIPTION:"+strings.Repeat("x", 2000))),
		http.StatusRequestEntityTooLarge, "max-resource-size")
	e.want(e.do(http.MethodPut, "/dav/calendars/me/nowhere/x.ics", ics("x")), http.StatusConflict)
	e.want(e.do(http.MethodPut, "/dav/calendars/me/work/", ics("x")), http.StatusMethodNotAllowed)

	var n int
	var dev any
	e.db.QueryRowContext(ctx, `SELECT count(*), max(device_id) FROM changes WHERE entity = 'dav'`).Scan(&n, &dev)
	if n != 2 || dev != nil {
		t.Errorf("%d dav changes (want 2: refused writes log nothing), device %v", n, dev)
	}

	// DELETE honours If-Match.
	cur := e.do(http.MethodGet, "/dav/calendars/me/work/e1.ics", "").header.Get("ETag")
	e.want(e.do(http.MethodDelete, "/dav/calendars/me/work/e1.ics", "", "If-Match", `"old"`), http.StatusPreconditionFailed)
	e.want(e.do(http.MethodDelete, "/dav/calendars/me/work/e1.ics", "", "If-Match", cur), http.StatusNoContent)
	e.want(e.do(http.MethodGet, "/dav/calendars/me/work/e1.ics", ""), http.StatusNotFound)
	e.want(e.do(http.MethodDelete, "/dav/calendars/me/work/e1.ics", ""), http.StatusNotFound)
}

const multistatusHref = `<d:href>([^<]*)</d:href>`

func hrefs(body string) []string {
	var out []string
	for _, m := range regexp.MustCompile(multistatusHref).FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	return out
}

func TestCalendarQueryAndMultiget(t *testing.T) {
	e := newEnv(t, Options{})
	e.want(e.do("MKCALENDAR", "/dav/calendars/me/c/", ""), http.StatusCreated)
	put := func(href, raw string) {
		t.Helper()
		e.want(e.do(http.MethodPut, "/dav/calendars/me/c/"+href, raw), http.StatusCreated)
	}
	put("jan.ics", ics("jan", "DTSTART:20240115T100000Z", "DTEND:20240115T110000Z"))
	put("weekly.ics", ics("weekly", "DTSTART:20231204T090000Z", "RRULE:FREQ=WEEKLY", "EXDATE:20240311T090000Z"))
	put("mar.ics", ics("mar", "DTSTART;TZID=Europe/Brussels:20240312T100000", "SUMMARY:Dentist"))
	put("todo.ics", "BEGIN:VCALENDAR\r\nBEGIN:VTODO\r\nUID:t\r\nSUMMARY:Pay\r\nEND:VTODO\r\nEND:VCALENDAR\r\n")

	query := func(comp, start, end string) []string {
		body := `<C:calendar-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:prop><D:getetag/></D:prop>
			<C:filter><C:comp-filter name="VCALENDAR"><C:comp-filter name="` + comp + `">
			<C:time-range start="` + start + `" end="` + end + `"/></C:comp-filter></C:comp-filter></C:filter></C:calendar-query>`
		r := e.do("REPORT", "/dav/calendars/me/c/", body, "Depth", "1")
		e.want(r, http.StatusMultiStatus)
		return hrefs(r.body)
	}
	// 11 March holds only an excluded weekly occurrence; 12 March the dentist.
	if got := query("VEVENT", "20240311T000000Z", "20240312T000000Z"); len(got) != 0 {
		t.Errorf("11 March: %v", got)
	}
	got := query("VEVENT", "20240312T000000Z", "20240313T000000Z")
	if strings.Join(got, " ") != "/dav/calendars/me/c/mar.ics" {
		t.Errorf("12 March: %v", got)
	}
	got = query("VEVENT", "20240318T085959Z", "20240318T090001Z")
	if strings.Join(got, " ") != "/dav/calendars/me/c/weekly.ics" {
		t.Errorf("weekly on 18 March: %v", got)
	}
	if got = query("VTODO", "20240101T000000Z", "20250101T000000Z"); len(got) != 1 {
		t.Errorf("undated task: %v", got)
	}

	// Text match and calendar-data.
	r := e.do("REPORT", "/dav/calendars/me/c/", `<C:calendar-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">
		<D:prop><D:getetag/><C:calendar-data/></D:prop><C:filter><C:comp-filter name="VCALENDAR"><C:comp-filter name="VEVENT">
		<C:prop-filter name="SUMMARY"><C:text-match>dentist</C:text-match></C:prop-filter></C:comp-filter></C:comp-filter>
		</C:filter></C:calendar-query>`, "Depth", "1")
	e.want(r, http.StatusMultiStatus, "<c:calendar-data>BEGIN:VCALENDAR", "SUMMARY:Dentist")
	if len(hrefs(r.body)) != 1 {
		t.Errorf("text match: %v", hrefs(r.body))
	}
	e.want(e.do("REPORT", "/dav/calendars/me/c/", `<C:calendar-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">
		<C:filter><C:comp-filter name="VCALENDAR"><C:comp-filter name="VEVENT"><C:prop-filter name="SUMMARY">
		<C:text-match collation="i;klingon">x</C:text-match></C:prop-filter></C:comp-filter></C:comp-filter></C:filter>
		</C:calendar-query>`), http.StatusForbidden, "supported-collation")

	// Multiget: absolute and relative hrefs, one missing.
	r = e.do("REPORT", "/dav/calendars/me/c/", `<C:calendar-multiget xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">
		<D:prop><D:getetag/><C:calendar-data/></D:prop><D:href>/dav/calendars/me/c/jan.ics</D:href>
		<D:href>`+e.srv.URL+`/dav/calendars/me/c/mar.ics</D:href><D:href>/dav/calendars/me/c/gone.ics</D:href>
		</C:calendar-multiget>`)
	e.want(r, http.StatusMultiStatus, "UID:jan", "UID:mar", "HTTP/1.1 404 Not Found")

	// An unknown report.
	e.want(e.do("REPORT", "/dav/calendars/me/c/", `<D:expand-property xmlns:D="DAV:"/>`), http.StatusForbidden, "supported-report")
}

var tokenRe = regexp.MustCompile(`<d:sync-token>([^<]*)</d:sync-token>`)

func TestSyncCollection(t *testing.T) {
	e := newEnv(t, Options{})
	e.mkcalendar("w")
	for _, uid := range []string{"a", "b"} {
		e.want(e.do(http.MethodPut, "/dav/calendars/me/w/"+uid+".ics", ics(uid, "DTSTART:20240101T100000Z")), http.StatusCreated)
	}
	syncReq := func(tok string) resp {
		return e.do("REPORT", "/dav/calendars/me/w/", `<D:sync-collection xmlns:D="DAV:"><D:sync-token>`+tok+
			`</D:sync-token><D:sync-level>1</D:sync-level><D:prop><D:getetag/></D:prop></D:sync-collection>`)
	}
	r := syncReq("")
	e.want(r, http.StatusMultiStatus, "/dav/calendars/me/w/a.ics", "/dav/calendars/me/w/b.ics")
	tok := tokenRe.FindStringSubmatch(r.body)[1]
	epoch, _ := e.db.Epoch(ctx)
	if tok != syncTokenPrefix+epoch+"/3" {
		t.Errorf("token %q", tok)
	}
	// ctag and sync-token agree with the property.
	e.want(e.do("PROPFIND", "/dav/calendars/me/w/", `<D:propfind xmlns:D="DAV:" xmlns:CS="http://calendarserver.org/ns/">
		<D:prop><D:sync-token/><CS:getctag/></D:prop></D:propfind>`, "Depth", "0"), http.StatusMultiStatus,
		"<cs:getctag>3</cs:getctag>", "<d:sync-token>"+tok+"</d:sync-token>")

	e.want(e.do(http.MethodDelete, "/dav/calendars/me/w/a.ics", ""), http.StatusNoContent)
	e.want(e.do(http.MethodPut, "/dav/calendars/me/w/c.ics", ics("c")), http.StatusCreated)
	r = syncReq(tok)
	e.want(r, http.StatusMultiStatus)
	if strings.Contains(r.body, "b.ics") {
		t.Error("unchanged object in delta")
	}
	if !regexp.MustCompile(`a\.ics</d:href><d:status>HTTP/1.1 404`).MatchString(r.body) || !strings.Contains(r.body, "c.ics") {
		t.Errorf("delta:\n%s", r.body)
	}
	tok2 := tokenRe.FindStringSubmatch(r.body)[1]
	if r = syncReq(tok2); len(hrefs(r.body)) != 0 {
		t.Errorf("empty delta: %v", hrefs(r.body))
	}
	for _, bad := range []string{"junk", syncTokenPrefix + "OTHEREPOCH/3", syncTokenPrefix + epoch + "/999"} {
		e.want(syncReq(bad), http.StatusForbidden, "valid-sync-token")
	}
}

func TestAddressbook(t *testing.T) {
	e := newEnv(t, Options{})
	e.want(e.do("MKCOL", "/dav/addressbooks/me/people/", ""), http.StatusCreated)
	card := "BEGIN:VCARD\r\nVERSION:3.0\r\nUID:ann\r\nFN:Ann Lee\r\nEMAIL:ann@example.com\r\nEND:VCARD\r\n"
	r := e.do(http.MethodPut, "/dav/addressbooks/me/people/ann.vcf", card)
	e.want(r, http.StatusCreated)
	g := e.do(http.MethodGet, "/dav/addressbooks/me/people/ann.vcf", "")
	if g.body != card || !strings.HasPrefix(g.header.Get("Content-Type"), "text/vcard") {
		t.Errorf("GET %q %v", g.body, g.header)
	}
	e.want(e.do(http.MethodPut, "/dav/addressbooks/me/people/x.ics", ics("x")), http.StatusForbidden, "supported-address-data")
	q := func(text string) []string {
		r := e.do("REPORT", "/dav/addressbooks/me/people/", `<C:addressbook-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:carddav">
			<D:prop><D:getetag/><C:address-data/></D:prop><C:filter><C:prop-filter name="EMAIL"><C:text-match match-type="contains">`+
			text+`</C:text-match></C:prop-filter></C:filter></C:addressbook-query>`, "Depth", "1")
		e.want(r, http.StatusMultiStatus)
		return hrefs(r.body)
	}
	if got := q("EXAMPLE"); len(got) != 1 {
		t.Errorf("query: %v", got)
	}
	if got := q("nobody"); len(got) != 0 {
		t.Errorf("query: %v", got)
	}
	e.want(e.do("REPORT", "/dav/addressbooks/me/people/", `<C:addressbook-multiget xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:carddav">
		<D:prop><C:address-data/></D:prop><D:href>/dav/addressbooks/me/people/ann.vcf</D:href></C:addressbook-multiget>`),
		http.StatusMultiStatus, "<card:address-data>BEGIN:VCARD")
}

func TestMoveAndDeleteCollection(t *testing.T) {
	e := newEnv(t, Options{})
	e.mkcalendar("a")
	e.mkcalendar("b")
	e.want(e.do(http.MethodPut, "/dav/calendars/me/a/x.ics", ics("x")), http.StatusCreated)
	e.want(e.do("MOVE", "/dav/calendars/me/a/x.ics", "", "Destination", e.srv.URL+"/dav/calendars/me/b/y.ics"), http.StatusCreated)
	e.want(e.do(http.MethodGet, "/dav/calendars/me/a/x.ics", ""), http.StatusNotFound)
	e.want(e.do(http.MethodGet, "/dav/calendars/me/b/y.ics", ""), http.StatusOK, "UID:x")
	// The UID moved too: it can be used again in a.
	e.want(e.do(http.MethodPut, "/dav/calendars/me/a/x2.ics", ics("x")), http.StatusCreated)
	e.want(e.do("MOVE", "/dav/calendars/me/a/x2.ics", "", "Destination", "/dav/calendars/me/b/y.ics", "Overwrite", "F"),
		http.StatusPreconditionFailed)

	e.want(e.do(http.MethodDelete, "/dav/calendars/me/b/", ""), http.StatusNoContent)
	e.want(e.do("PROPFIND", "/dav/calendars/me/b/", ""), http.StatusNotFound)
	var live int
	e.db.QueryRowContext(ctx, `SELECT count(*) FROM dav_objects WHERE deleted = 0`).Scan(&live)
	if live != 1 {
		t.Errorf("%d live objects after deleting b, want 1", live)
	}
	// The slug can be used again.
	e.mkcalendar("b")
}

func TestTrace(t *testing.T) {
	dir := t.TempDir()
	e := newEnv(t, Options{TraceDir: dir})
	e.want(e.do("PROPFIND", "/dav/", `<D:propfind xmlns:D="DAV:"><D:prop><D:resourcetype/></D:prop></D:propfind>`, "Depth", "0"),
		http.StatusMultiStatus)
	files, _ := os.ReadDir(dir)
	if len(files) != 1 {
		t.Fatalf("%d trace files", len(files))
	}
	b, _ := os.ReadFile(filepath.Join(dir, files[0].Name()))
	s := string(b)
	if strings.Contains(s, "Authorization") || !strings.Contains(s, "--- response 207 ---") || !strings.Contains(s, "<D:resourcetype/>") {
		t.Errorf("trace:\n%s", s)
	}
}

func TestTouchDevice(t *testing.T) {
	e := newEnv(t, Options{})
	e.do("PROPFIND", "/dav/", "", "Depth", "0")
	ds, _ := e.db.Devices(ctx)
	if ds[0].LastSeen == nil || time.Since(ds[0].LastSeen.Time) > time.Minute {
		t.Errorf("last_seen %v", ds[0].LastSeen)
	}
}
