package api

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"life/core/blobs"
	"life/core/model"
	"life/core/syncapi"
)

// blobReq sends raw bytes (or none) to a blob path.
func (e *env) blobReq(method, sum string, data []byte, token string) (int, []byte) {
	e.t.Helper()
	var body io.Reader
	if data != nil {
		body = bytes.NewReader(data)
	}
	req, _ := http.NewRequest(method, e.srv.URL+syncapi.PathBlobs+sum, body)
	req.Header.Set(syncapi.ProtocolHeader, "1")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func TestBlobPutAndGet(t *testing.T) {
	e := newEnv(t)
	data := []byte("PNG bytes")
	sum := blobs.Sum(data)
	cases := []struct {
		name   string
		method string
		sum    string
		data   []byte
		token  string
		want   int
	}{
		{"no token", "PUT", sum, data, "", http.StatusUnauthorized},
		{"bad digest", "PUT", "ABC", data, e.token, http.StatusBadRequest},
		{"mismatch", "PUT", blobs.Sum([]byte("other")), data, e.token, http.StatusBadRequest},
		{"too large", "PUT", blobs.Sum(bytes.Repeat([]byte("x"), 101)), bytes.Repeat([]byte("x"), 101), e.token, http.StatusRequestEntityTooLarge},
		{"get before put", "GET", sum, nil, e.token, http.StatusNotFound},
		{"put", "PUT", sum, data, e.token, http.StatusNoContent},
		{"put again", "PUT", sum, data, e.token, http.StatusNoContent},
		{"get", "GET", sum, nil, e.token, http.StatusOK},
		{"head", "HEAD", sum, nil, e.token, http.StatusOK},
		{"get without token", "GET", sum, nil, "", http.StatusUnauthorized},
	}
	for _, c := range cases {
		code, body := e.blobReq(c.method, c.sum, c.data, c.token)
		if code != c.want {
			t.Fatalf("%s: HTTP %d (%s), want %d", c.name, code, body, c.want)
		}
		if c.name == "get" && !bytes.Equal(body, data) {
			t.Fatalf("get: body %q", body)
		}
	}
	if err := e.blobs.Verify(sum); err != nil {
		t.Fatal(err)
	}
}

func TestBlobPutAgainRefreshesAge(t *testing.T) {
	e := newEnv(t)
	data := []byte("old bytes")
	sum := blobs.Sum(data)
	e.blobReq("PUT", sum, data, e.token)
	old := time.Now().Add(-72 * time.Hour)
	os.Chtimes(e.blobs.Path(sum), old, old)
	if code, _ := e.blobReq("PUT", sum, data, e.token); code != http.StatusNoContent {
		t.Fatalf("HTTP %d", code)
	}
	if n, _ := e.blobs.RemoveUnused(nil, 24*time.Hour, time.Now()); n != 0 {
		t.Fatal("a file uploaded again was removed as unused")
	}
}

func attachmentFor(data []byte) *model.Attachment {
	return &model.Attachment{ID: model.NewID(), OwnerID: model.NewID(), Filename: "a.png", MIME: "image/png",
		Size: int64(len(data)), SHA256: blobs.Sum(data), Created: ts(0)}
}

func TestPushAttachment(t *testing.T) {
	e := newEnv(t)
	data := []byte("PNG bytes")
	a := attachmentFor(data)

	// The row before its bytes: rejected with code blob, nothing written.
	r := e.push(putOp(model.EntityAttachment, a.ID, 0, a))[0]
	if r.Status != syncapi.Rejected || r.Code != syncapi.CodeBlob {
		t.Fatalf("row before bytes: %+v", r)
	}
	e.blobReq("PUT", a.SHA256, data, e.token)

	wrong := *a
	wrong.ID, wrong.Size = model.NewID(), 3
	bad := *a
	bad.ID, bad.Filename = model.NewID(), "a/b.png"
	big := *a
	big.ID, big.Size = model.NewID(), 101
	res := e.push(putOp(model.EntityAttachment, wrong.ID, 0, &wrong), putOp(model.EntityAttachment, bad.ID, 0, &bad),
		putOp(model.EntityAttachment, big.ID, 0, &big))
	for i, r := range res {
		if r.Status != syncapi.Rejected || r.Code != syncapi.CodeInvalid {
			t.Errorf("op %d: %+v, want rejected/invalid", i, r)
		}
	}

	op := putOp(model.EntityAttachment, a.ID, 0, a)
	r = e.push(op)[0]
	if r.Status != syncapi.Applied || r.Rev == 0 {
		t.Fatalf("put: %+v", r)
	}
	// A lost answer: the replay returns the stored result.
	if again := e.push(op)[0]; again.Status != r.Status || again.Rev != r.Rev {
		t.Fatalf("replay %+v, want %+v", again, r)
	}
	// Another device creating the same ID is stale, with the current row.
	r2 := e.push(putOp(model.EntityAttachment, a.ID, 0, a))[0]
	if r2.Status != syncapi.Stale || !strings.Contains(string(r2.Object), a.SHA256) {
		t.Fatalf("second put: %+v", r2)
	}
	d := e.push(delOp(model.EntityAttachment, a.ID, r.Rev, a))[0]
	if d.Status != syncapi.Applied || d.Rev <= r.Rev {
		t.Fatalf("delete: %+v", d)
	}
	var pulled syncapi.PullResponse
	e.do("GET", syncapi.PathPull+"?since=0", nil, &pulled)
	if len(pulled.Changes) != 1 || pulled.Changes[0].Entity != model.EntityAttachment || pulled.Changes[0].Op != model.OpDelete {
		t.Fatalf("pull: %+v", pulled.Changes)
	}
}

func TestPushAttachmentWithoutBlobStore(t *testing.T) {
	e := newEnv(t)
	e.api = New(e.db, Options{Version: "test"})
	e.srv.Config.Handler = e.api
	data := []byte("x")
	a := attachmentFor(data)
	if r := e.push(putOp(model.EntityAttachment, a.ID, 0, a))[0]; r.Status != syncapi.Rejected || r.Code != syncapi.CodeEntity {
		t.Fatalf("push: %+v", r)
	}
	if code, _ := e.blobReq("PUT", a.SHA256, data, e.token); code != http.StatusNotFound {
		t.Fatalf("PUT: HTTP %d", code)
	}
}
