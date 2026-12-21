package api

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"life/core/blobs"
	"life/core/model"
	"life/core/store"
	"life/core/syncapi"
	"life/server/auth"
)

var ctx = context.Background()

type env struct {
	t     *testing.T
	db    *store.DB
	api   *Server
	srv   *httptest.Server
	blobs *blobs.Store
	token string
	dev   *store.Device
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "lifed.db"), store.RoleServer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	e := &env{t: t, db: db, blobs: blobs.New(filepath.Join(t.TempDir(), "blobs"), 100)}
	e.api = New(db, Options{Version: "test", ItemBodyBytes: 1000, Blobs: e.blobs})
	e.srv = httptest.NewServer(e.api)
	t.Cleanup(e.srv.Close)
	e.token, e.dev = e.addDevice("laptop")
	return e
}

func (e *env) addDevice(name string) (string, *store.Device) {
	tok, hash := auth.NewToken()
	var d *store.Device
	if err := e.db.ServerUpdate(ctx, func(tx *store.Tx) error {
		var err error
		d, err = tx.CreateDevice(name, hash, "app")
		return err
	}); err != nil {
		e.t.Fatal(err)
	}
	return tok, d
}

// do sends a request with the protocol header and the env's token, and
// decodes a JSON answer into out (if non-nil).
func (e *env) do(method, path string, in, out any, hdr ...string) int {
	e.t.Helper()
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, body)
	req.Header.Set(syncapi.ProtocolHeader, "1")
	req.Header.Set("Authorization", "Bearer "+e.token)
	for i := 0; i+1 < len(hdr); i += 2 {
		if hdr[i+1] == "" {
			req.Header.Del(hdr[i])
		} else {
			req.Header.Set(hdr[i], hdr[i+1])
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			e.t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return resp.StatusCode
}

func (e *env) push(ops ...syncapi.PushOp) []syncapi.PushResult {
	e.t.Helper()
	var resp syncapi.PushResponse
	if code := e.do("POST", syncapi.PathPush, syncapi.PushRequest{Ops: ops}, &resp); code != 200 {
		e.t.Fatalf("push: HTTP %d", code)
	}
	if len(resp.Results) != len(ops) {
		e.t.Fatalf("results %d, ops %d", len(resp.Results), len(ops))
	}
	return resp.Results
}

func ts(min int) model.Timestamp {
	return model.Timestamp{Time: time.Date(2026, 11, 23, 10, min, 0, 0, time.UTC)}
}

func notebook(slug string) *model.Collection {
	return &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: slug, DisplayName: slug, Created: ts(0), Updated: ts(0)}
}

func note(coll, title string) *model.Item {
	return &model.Item{ID: model.NewID(), Type: model.TypeNote, Title: title, CollectionID: coll, Tags: []string{}, Links: []model.Ref{},
		Meta: &model.NoteMeta{}, Extra: map[string]any{}, SchemaVer: 1, Created: ts(1), Updated: ts(1)}
}

func putOp(entity model.Entity, id string, base int64, obj any) syncapi.PushOp {
	b, _ := json.Marshal(obj)
	return syncapi.PushOp{OpID: model.NewID(), Entity: entity, ID: id, Op: model.OpPut, BaseRev: base, Object: b}
}

func delOp(entity model.Entity, id string, base int64, obj any) syncapi.PushOp {
	op := putOp(entity, id, base, obj)
	op.Op = model.OpDelete
	return op
}

func TestHealthNeedsNoAuth(t *testing.T) {
	e := newEnv(t)
	var h syncapi.Health
	if code := e.do("GET", syncapi.PathHealth, nil, &h, "Authorization", "", syncapi.ProtocolHeader, ""); code != 200 {
		t.Fatalf("HTTP %d", code)
	}
	epoch, _ := e.db.Epoch(ctx)
	if h.Epoch != epoch || h.Version != "test" || h.ProtocolMax != syncapi.Protocol {
		t.Errorf("health %+v", h)
	}
}

func TestProtocolAndAuth(t *testing.T) {
	e := newEnv(t)
	path := syncapi.PathPull + "?since=0"
	cases := []struct {
		name string
		hdr  []string
		want int
	}{
		{"ok", nil, 200},
		{"no protocol header", []string{syncapi.ProtocolHeader, ""}, 426},
		{"future protocol", []string{syncapi.ProtocolHeader, strconv.Itoa(syncapi.Protocol + 1)}, 426},
		{"no token", []string{"Authorization", ""}, 401},
		{"bad token", []string{"Authorization", "Bearer nope"}, 401},
	}
	for _, c := range cases {
		var out syncapi.Error
		if code := e.do("GET", path, nil, &out, c.hdr...); code != c.want {
			t.Errorf("%s: HTTP %d, want %d (%s)", c.name, code, c.want, out.Error)
		}
	}
	if _, err := e.db.RevokeDevice(ctx, e.dev.ID); err != nil {
		t.Fatal(err)
	}
	if code := e.do("GET", path, nil, nil); code != 401 {
		t.Errorf("revoked device: HTTP %d", code)
	}
}

func TestAuthFailuresRateLimited(t *testing.T) {
	e := newEnv(t)
	for range 10 {
		e.do("GET", syncapi.PathPull+"?since=0", nil, nil, "Authorization", "Bearer bad")
	}
	if code := e.do("GET", syncapi.PathPull+"?since=0", nil, nil); code != 429 {
		t.Errorf("after 10 failures, a good token gets HTTP %d, want 429", code)
	}
}

func TestPair(t *testing.T) {
	e := newEnv(t)
	code, hash := auth.NewPairingCode()
	if err := e.db.AddPairingCode(ctx, hash, auth.PairingTTL); err != nil {
		t.Fatal(err)
	}
	var bad syncapi.Error
	if c := e.do("POST", syncapi.PathPair, syncapi.PairRequest{Code: code, Name: ""}, &bad); c != 400 {
		t.Errorf("empty name: HTTP %d", c)
	}
	var resp syncapi.PairResponse
	if c := e.do("POST", syncapi.PathPair, syncapi.PairRequest{Code: strings.ToLower(code), Name: "phone"}, &resp, "Authorization", ""); c != 200 {
		t.Fatalf("pair: HTTP %d", c)
	}
	epoch, _ := e.db.Epoch(ctx)
	if resp.Token == "" || resp.Epoch != epoch || !model.IsID(resp.DeviceID) {
		t.Errorf("pair response %+v", resp)
	}
	e.token = resp.Token
	if c := e.do("GET", syncapi.PathPull+"?since=0", nil, nil); c != 200 {
		t.Errorf("new token: HTTP %d", c)
	}
	if c := e.do("POST", syncapi.PathPair, syncapi.PairRequest{Code: code, Name: "again"}, nil); c != 401 {
		t.Errorf("reused code: HTTP %d", c)
	}
	_, expired := auth.NewPairingCode()
	e.db.AddPairingCode(ctx, expired, -time.Second)
	if c := e.do("POST", syncapi.PathPair, syncapi.PairRequest{Code: "whatever", Name: "x"}, nil); c != 401 {
		t.Errorf("unknown code: HTTP %d", c)
	}
}

func TestPushStatuses(t *testing.T) {
	e := newEnv(t)
	nb := notebook("inbox")
	it := note(nb.ID, "Hello")
	createNB := putOp(model.EntityCollection, nb.ID, 0, nb)
	r := e.push(createNB, putOp(model.EntityItem, it.ID, 0, it))
	if r[0].Status != syncapi.Applied || r[0].Rev != 1 || r[1].Status != syncapi.Applied || r[1].Rev != 2 {
		t.Fatalf("create: %+v", r)
	}

	// Replaying an op ID returns the stored result and writes nothing.
	if r := e.push(createNB); r[0].Status != syncapi.Applied || r[0].Rev != 1 {
		t.Errorf("replay: %+v", r[0])
	}
	if n, _ := e.db.MaxRev(ctx); n != 2 {
		t.Errorf("replay wrote a change: max rev %d", n)
	}

	// base_rev 0 on an existing ID is stale, with the current object.
	r = e.push(putOp(model.EntityItem, it.ID, 0, it))
	var cur model.Item
	json.Unmarshal(r[0].Object, &cur)
	if r[0].Status != syncapi.Stale || r[0].Rev != 2 || cur.Title != "Hello" {
		t.Errorf("new on existing: %+v", r[0])
	}
	// A wrong base is stale too.
	it.Title = "Edited"
	if r := e.push(putOp(model.EntityItem, it.ID, 1, it)); r[0].Status != syncapi.Stale {
		t.Errorf("wrong base: %+v", r[0])
	}
	if r := e.push(putOp(model.EntityItem, it.ID, 2, it)); r[0].Status != syncapi.Applied || r[0].Rev != 3 {
		t.Errorf("edit: %+v", r[0])
	}

	// Delete, then an edit on the old base is gone; a revival on the tombstone's rev applies.
	if r := e.push(delOp(model.EntityItem, it.ID, 3, it)); r[0].Status != syncapi.Applied || r[0].Rev != 4 {
		t.Errorf("delete: %+v", r[0])
	}
	if r := e.push(putOp(model.EntityItem, it.ID, 3, it)); r[0].Status != syncapi.Gone || r[0].Rev != 4 {
		t.Errorf("edit after delete: %+v", r[0])
	}
	if r := e.push(delOp(model.EntityItem, it.ID, 4, it)); r[0].Status != syncapi.Applied || r[0].Rev != 4 {
		t.Errorf("delete of a deleted object: %+v", r[0])
	}
	if r := e.push(putOp(model.EntityItem, it.ID, 4, it)); r[0].Status != syncapi.Applied || r[0].Rev != 5 {
		t.Errorf("revival: %+v", r[0])
	}
	if got, _ := e.db.Item(ctx, it.ID); got == nil || got.Title != "Edited" {
		t.Error("revived item not live")
	}
	// An edit on a base the server never had is gone (purged).
	ghost := note(nb.ID, "x")
	if r := e.push(putOp(model.EntityItem, ghost.ID, 7, ghost)); r[0].Status != syncapi.Gone || r[0].Rev != 0 {
		t.Errorf("unknown with base: %+v", r[0])
	}
}

func TestPushRejects(t *testing.T) {
	e := newEnv(t)
	nb := notebook("inbox")
	it := note(nb.ID, "x")
	e.push(putOp(model.EntityCollection, nb.ID, 0, nb), putOp(model.EntityItem, it.ID, 0, it))

	orphan := note(model.NewID(), "orphan")
	invalid := note(nb.ID, "") // notes need a title
	big := note(nb.ID, "big")
	big.Body = strings.Repeat("x", 1001)
	dup := notebook("inbox")
	mismatch := putOp(model.EntityItem, model.NewID(), 0, note(nb.ID, "y"))
	badOp := putOp(model.EntityItem, it.ID, 0, it)
	badOp.OpID = "nope"
	cases := []struct {
		name string
		op   syncapi.PushOp
		code string
	}{
		{"unknown notebook", putOp(model.EntityItem, orphan.ID, 0, orphan), syncapi.CodeCollection},
		{"invalid item", putOp(model.EntityItem, invalid.ID, 0, invalid), syncapi.CodeInvalid},
		{"body over limit", putOp(model.EntityItem, big.ID, 0, big), syncapi.CodeInvalid},
		{"id mismatch", mismatch, syncapi.CodeInvalid},
		{"bad op id", badOp, syncapi.CodeInvalid},
		{"slug taken", putOp(model.EntityCollection, dup.ID, 0, dup), syncapi.CodeSlugTaken},
		{"notebook not empty", delOp(model.EntityCollection, nb.ID, 1, nb), syncapi.CodeNotEmpty},
		{"unknown entity", putOp("photo-album", model.NewID(), 0, map[string]string{}), syncapi.CodeEntity},
	}
	for _, c := range cases {
		r := e.push(c.op)[0]
		if r.Status != syncapi.Rejected || r.Code != c.code {
			t.Errorf("%s: %+v, want rejected %s", c.name, r, c.code)
		}
	}
	if n, _ := e.db.MaxRev(ctx); n != 2 {
		t.Errorf("rejected ops wrote changes: max rev %d", n)
	}
	// A rejected op is not stored: once the notebook exists, the same op applies.
	op := putOp(model.EntityItem, orphan.ID, 0, orphan)
	if r := e.push(op)[0]; r.Status != syncapi.Rejected {
		t.Fatal(r)
	}
	nb2 := &model.Collection{ID: orphan.CollectionID, Kind: model.KindNotebook, Slug: "later", DisplayName: "later", Created: ts(0), Updated: ts(0)}
	e.push(putOp(model.EntityCollection, nb2.ID, 0, nb2))
	if r := e.push(op)[0]; r.Status != syncapi.Applied {
		t.Errorf("retry: %+v", r)
	}
}

func calendar(slug string, comps ...model.Component) *model.Collection {
	return &model.Collection{ID: model.NewID(), Kind: model.KindCalendar, Slug: slug, DisplayName: slug,
		Components: comps, Created: ts(0), Updated: ts(0)}
}

func event(coll, uid, summary string) *model.DavObject {
	raw := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//EN\r\nBEGIN:VEVENT\r\nUID:" + uid +
		"\r\nDTSTAMP:20240101T000000Z\r\nDTSTART:20240101T100000Z\r\nSUMMARY:" + summary + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	return &model.DavObject{ID: model.NewID(), CollectionID: coll, Href: uid + ".ics", Raw: raw}
}

func davPut(o *model.DavObject) syncapi.PushOp { return putOp(model.EntityDav, o.ID, 0, o) }

// DAV objects and calendars go through push like items (decision 0025).
func TestPushDav(t *testing.T) {
	e := newEnv(t)
	cal := calendar("work", model.CompEvent)
	ev := event(cal.ID, "u1", "Dentist")
	r := e.push(putOp(model.EntityCollection, cal.ID, 0, cal), putOp(model.EntityDav, ev.ID, 0, ev))
	if r[0].Status != syncapi.Applied || r[1].Status != syncapi.Applied {
		t.Fatalf("create: %+v", r)
	}
	stored, err := e.db.DavObject(ctx, cal.ID, "u1.ics")
	if err != nil || stored.Raw != ev.Raw || stored.Rev != r[1].Rev || stored.ID != ev.ID {
		t.Fatalf("stored %+v %v", stored, err)
	}

	// Stale: the object changed since base_rev; the answer carries it.
	edit := event(cal.ID, "u1", "Doctor")
	edit.ID = ev.ID
	if r := e.push(putOp(model.EntityDav, ev.ID, r[1].Rev, edit))[0]; r.Status != syncapi.Applied {
		t.Fatalf("edit: %+v", r)
	}
	res := e.push(putOp(model.EntityDav, ev.ID, 2, ev))[0]
	var cur model.DavObject
	if res.Status != syncapi.Stale || json.Unmarshal(res.Object, &cur) != nil || cur.Raw != edit.Raw {
		t.Fatalf("stale: %+v", res)
	}

	cases := []struct {
		name string
		op   syncapi.PushOp
		code string
	}{
		{"UID taken", davPut(func() *model.DavObject {
			o := event(cal.ID, "u1", "other")
			o.Href = "other.ics"
			return o
		}()), syncapi.CodeUIDTaken},
		{"component", davPut(func() *model.DavObject {
			o := event(cal.ID, "t1", "x")
			o.Raw = strings.ReplaceAll(o.Raw, "VEVENT", "VTODO")
			return o
		}()), syncapi.CodeComponent},
		{"unknown calendar", davPut(event(model.NewID(), "u2", "x")), syncapi.CodeCollection},
		{"invalid iCalendar", davPut(func() *model.DavObject {
			o := event(cal.ID, "u3", "x")
			o.Raw = "BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"
			return o
		}()), syncapi.CodeInvalid},
		{"calendar not empty", delOp(model.EntityCollection, cal.ID, 1, cal), syncapi.CodeNotEmpty},
		{"kind change", putOp(model.EntityCollection, cal.ID, 1, func() *model.Collection {
			c := *cal
			c.Kind, c.Components = model.KindNotebook, nil
			return &c
		}()), syncapi.CodeInvalid},
	}
	for _, c := range cases {
		if r := e.push(c.op)[0]; r.Status != syncapi.Rejected || r.Code != c.code {
			t.Errorf("%s: %+v, want rejected %s", c.name, r, c.code)
		}
	}

	// Delete, then the calendar can go.
	after, _ := e.db.DavObject(ctx, cal.ID, "u1.ics")
	if r := e.push(delOp(model.EntityDav, ev.ID, after.Rev, after))[0]; r.Status != syncapi.Applied {
		t.Fatalf("delete: %+v", r)
	}
	if r := e.push(delOp(model.EntityCollection, cal.ID, 1, cal))[0]; r.Status != syncapi.Applied {
		t.Fatalf("delete calendar: %+v", r)
	}
	// Writing into the deleted calendar is refused.
	if r := e.push(davPut(event(cal.ID, "u9", "x")))[0]; r.Code != syncapi.CodeCollection {
		t.Errorf("into deleted calendar: %+v", r)
	}
}

func TestPushLimitsAndGzip(t *testing.T) {
	e := newEnv(t)
	ops := make([]syncapi.PushOp, syncapi.MaxPushOps+1)
	if code := e.do("POST", syncapi.PathPush, syncapi.PushRequest{Ops: ops}, nil); code != 413 {
		t.Errorf("too many ops: HTTP %d", code)
	}
	nb := notebook("inbox")
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	json.NewEncoder(gz).Encode(syncapi.PushRequest{Ops: []syncapi.PushOp{putOp(model.EntityCollection, nb.ID, 0, nb)}})
	gz.Close()
	req, _ := http.NewRequest("POST", e.srv.URL+syncapi.PathPush, &buf)
	req.Header.Set(syncapi.ProtocolHeader, "1")
	req.Header.Set("Authorization", "Bearer "+e.token)
	req.Header.Set("Content-Encoding", "gzip")
	resp, err := http.DefaultClient.Do(req) // the transport asks for and undoes gzip responses
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out syncapi.PushResponse
	json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != 200 || len(out.Results) != 1 || out.Results[0].Status != syncapi.Applied {
		t.Errorf("gzip push: %d %+v", resp.StatusCode, out)
	}
}

func TestPull(t *testing.T) {
	e := newEnv(t)
	nb := notebook("inbox")
	a, b := note(nb.ID, "A"), note(nb.ID, "B")
	opA := putOp(model.EntityItem, a.ID, 0, a)
	e.push(putOp(model.EntityCollection, nb.ID, 0, nb), opA, putOp(model.EntityItem, b.ID, 0, b))
	e.push(delOp(model.EntityItem, b.ID, 3, b))

	var p syncapi.PullResponse
	if code := e.do("GET", syncapi.PathPull+"?since=0&limit=2", nil, &p); code != 200 {
		t.Fatalf("HTTP %d", code)
	}
	epoch, _ := e.db.Epoch(ctx)
	if p.Epoch != epoch || len(p.Changes) != 2 || !p.HasMore || p.Cursor != 2 {
		t.Fatalf("page 1: %+v", p)
	}
	if p.Changes[1].OpID != opA.OpID || p.Changes[1].Op != model.OpPut || len(p.Changes[1].Object) == 0 {
		t.Errorf("change %+v", p.Changes[1])
	}
	p = syncapi.PullResponse{}
	e.do("GET", syncapi.PathPull+"?since=2", nil, &p)
	if len(p.Changes) != 1 || p.HasMore || p.Cursor != 4 || p.Changes[0].Op != model.OpDelete || p.Changes[0].Object != nil {
		t.Fatalf("page 2: %+v", p)
	}
	p = syncapi.PullResponse{}
	e.do("GET", syncapi.PathPull+"?since=4", nil, &p)
	if len(p.Changes) != 0 || p.Cursor != 4 {
		t.Errorf("empty page: %+v", p)
	}
	ds, _ := e.db.Devices(ctx)
	if ds[0].LastCursor != 4 {
		t.Errorf("device cursor %d", ds[0].LastCursor)
	}
	if code := e.do("GET", syncapi.PathPull+"?since=-1", nil, nil); code != 400 {
		t.Errorf("bad since: HTTP %d", code)
	}
	if _, err := e.db.Purge(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if code := e.do("GET", syncapi.PathPull+"?since=2", nil, nil); code != 410 {
		t.Errorf("cursor below horizon: HTTP %d", code)
	}
}

func TestSnapshot(t *testing.T) {
	e := newEnv(t)
	nb := notebook("inbox")
	a, b := note(nb.ID, "A"), note(nb.ID, "B")
	e.push(putOp(model.EntityItem, a.ID, 0, a)) // rejected: the notebook comes later
	e.push(putOp(model.EntityCollection, nb.ID, 0, nb), putOp(model.EntityItem, a.ID, 0, a), putOp(model.EntityItem, b.ID, 0, b))
	e.push(delOp(model.EntityItem, b.ID, 3, b))

	req, _ := http.NewRequest("GET", e.srv.URL+syncapi.PathSnapshot, nil)
	req.Header.Set(syncapi.ProtocolHeader, "1")
	req.Header.Set("Authorization", "Bearer "+e.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var lines []string
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if len(lines) != 4 {
		t.Fatalf("lines: %q", lines)
	}
	var first syncapi.Change
	json.Unmarshal([]byte(lines[0]), &first)
	if first.Entity != model.EntityCollection {
		t.Errorf("first line %q", lines[0])
	}
	var end syncapi.SnapshotEnd
	json.Unmarshal([]byte(lines[3]), &end)
	epoch, _ := e.db.Epoch(ctx)
	if end.Epoch != epoch || end.Cursor != 4 {
		t.Errorf("trailer %q", lines[3])
	}
}

// TestPushSchema1Article: a client of before v0.11 pushes an article with
// read_status, rating and site and no status (decision 0127). The server
// applies it, stores it as a draft without those keys, and serves that
// form to the other clients.
func TestPushSchema1Article(t *testing.T) {
	e := newEnv(t)
	nb := notebook("inbox")
	id := model.NewID()
	old := json.RawMessage(`{"id":"` + id + `","type":"article","title":"Forgejo runners","collection_id":"` + nb.ID + `",
		"tags":[],"links":[],"pinned":false,"archived":false,
		"meta":{"author":"Ann","published":"2026-12-07","read_status":"unread","rating":4,"site":"Example"},
		"extra":{},"body":"text","schema_ver":1,"created":"2026-12-01T10:00:00.000Z","updated":"2026-12-01T10:00:00.000Z","rev":0}`)
	op := syncapi.PushOp{OpID: model.NewID(), Entity: model.EntityItem, ID: id, Op: model.OpPut, Object: old}
	r := e.push(putOp(model.EntityCollection, nb.ID, 0, nb), op)
	if r[1].Status != syncapi.Applied {
		t.Fatalf("push: %+v", r[1])
	}
	got, err := e.db.Item(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	want := &model.ArticleMeta{WebFields: model.WebFields{Status: model.WebDraft, Published: "2026-12-07"}, Author: "Ann"}
	if !reflect.DeepEqual(got.Meta, want) || len(got.Extra) != 0 {
		t.Errorf("stored meta %+v extra %v", got.Meta, got.Extra)
	}
	var p syncapi.PullResponse
	if code := e.do("GET", syncapi.PathPull+"?since=0", nil, &p); code != 200 || len(p.Changes) != 2 {
		t.Fatalf("pull: HTTP %d %+v", code, p)
	}
	var meta map[string]any
	var obj struct {
		Meta json.RawMessage `json:"meta"`
	}
	if err := json.Unmarshal(p.Changes[1].Object, &obj); err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(obj.Meta, &meta)
	if meta["status"] != "draft" || meta["read_status"] != nil || meta["rating"] != nil || meta["site"] != nil {
		t.Errorf("served meta %s", obj.Meta)
	}
}
