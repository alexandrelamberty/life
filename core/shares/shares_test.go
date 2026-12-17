package shares

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/net/webdav"
)

var ctx = context.Background()

func TestParse(t *testing.T) {
	// A local folder is written as the system writes one.
	folder, fileURL, folderPath := "/mnt/nas", "file:///mnt/nas/", "/mnt/nas"
	if runtime.GOOS == "windows" {
		folder, fileURL, folderPath = `D:\nas`, "file:///D:/nas/", `D:\nas`
	}
	for _, c := range []struct {
		in   string
		want Target
		err  bool
	}{
		{in: folder, want: Target{Kind: Local, Folder: folderPath}},
		{in: fileURL, want: Target{Kind: Local, Folder: folderPath}},
		{in: "smb://nas.local/backup", want: Target{Kind: SMB, Host: "nas.local:445", Share: "backup"}},
		{in: "smb://WORK;me@nas:1445/backup/life/laptop/", want: Target{Kind: SMB, Host: "nas:1445", Share: "backup",
			Folder: "life/laptop", Domain: "WORK", User: "me"}},
		{in: "sftp://me@nas/volume1/life", want: Target{Kind: SFTP, Host: "nas:22", Folder: "/volume1/life", User: "me"}},
		{in: "sftp://nas:2222", want: Target{Kind: SFTP, Host: "nas:2222", Folder: "/"}},
		{in: "https://cloud.example.org/remote.php/dav/files/me/Life", want: Target{Kind: WebDAV,
			Host: "https://cloud.example.org/remote.php/dav/files/me/Life/"}},
		{in: "davs://nas:5006/life/", want: Target{Kind: WebDAV, Host: "https://nas:5006/life/"}},
		{in: "webdav://nas:5005", want: Target{Kind: WebDAV, Host: "http://nas:5005/"}},
		{in: "", err: true},
		{in: "smb://nas", err: true},
		{in: "smb:///backup", err: true},
		{in: "sftp://me:secret@nas/x", err: true},
		{in: "ftp://nas/x", err: true},
		{in: "file://other/x", err: true},
		{in: "relative/folder", err: true},
	} {
		got, err := Parse(c.in)
		if (err != nil) != c.err {
			t.Errorf("%q: error %v", c.in, err)
			continue
		}
		if err == nil && got != c.want {
			t.Errorf("%q:\n got %+v\nwant %+v", c.in, got, c.want)
		}
		if err != nil && !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v does not wrap ErrInvalid", c.in, err)
		}
	}
}

func TestCheckAndClean(t *testing.T) {
	for _, c := range []struct {
		s  Share
		ok bool
	}{
		{Share{Name: "nas", URL: "smb://nas/backup", User: "me"}, true},
		{Share{Name: "nas-2", URL: "smb://me@nas/backup", User: "me"}, true},
		{Share{Name: "nas", URL: "smb://you@nas/backup", User: "me"}, false},
		{Share{Name: "NAS", URL: "/mnt/nas"}, false},
		{Share{Name: "", URL: "/mnt/nas"}, false},
		{Share{Name: "a b", URL: "/mnt/nas"}, false},
	} {
		if err := c.s.Check(); (err == nil) != c.ok {
			t.Errorf("%+v: %v", c.s, err)
		}
	}
	for in, want := range map[string]string{"": "", "/": "", "a/b/": "a/b", "./a//b": "a/b", `a\b`: "a/b"} {
		if got, err := Clean(in); err != nil || got != want {
			t.Errorf("Clean(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := Clean("a/../../etc"); err == nil {
		t.Error(".. accepted")
	}
	if (Share{URL: "/mnt/x"}).NeedsPassword() || !(Share{URL: "smb://nas/x", User: "me"}).NeedsPassword() {
		t.Error("NeedsPassword")
	}
}

// exercise runs every operation of an FS.
func exercise(t *testing.T, f FS) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	write := func(p, s string, size int64) {
		t.Helper()
		must(f.Write(ctx, p, strings.NewReader(s), size))
	}
	read := func(p string) string {
		t.Helper()
		r, err := f.Open(ctx, p)
		must(err)
		defer r.Close()
		b, err := io.ReadAll(r)
		must(err)
		return string(b)
	}
	root, err := f.Stat(ctx, "")
	must(err)
	if !root.Dir {
		t.Fatalf("root %+v", root)
	}
	must(f.Mkdir(ctx, "a/b c"))
	must(f.Mkdir(ctx, "a/b c")) // again: fine
	write("a/b c/f.txt", "hello", 5)
	write("a/top.txt", "x", -1)
	if got := read("a/b c/f.txt"); got != "hello" {
		t.Errorf("read %q", got)
	}
	write("a/b c/f.txt", "hello again", 11) // replaced
	e, err := f.Stat(ctx, "a/b c/f.txt")
	must(err)
	if e.Dir || e.Size != 11 || e.Name != "f.txt" || e.Modified.IsZero() {
		t.Errorf("stat %+v", e)
	}
	es, err := f.List(ctx, "a")
	must(err)
	if len(es) != 2 || es[0].Name != "b c" || !es[0].Dir || es[1].Name != "top.txt" || es[1].Size != 1 {
		t.Errorf("list %+v", es)
	}
	must(f.Rename(ctx, "a/b c/f.txt", "a/b c/g.txt"))
	if err := f.Rename(ctx, "a/top.txt", "a/b c/g.txt"); err == nil {
		t.Error("rename onto an existing file")
	}
	must(f.Rename(ctx, "a/b c", "a/d"))
	if got := read("a/d/g.txt"); got != "hello again" {
		t.Errorf("after rename %q", got)
	}
	if _, err := f.Stat(ctx, "a/b c/f.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat missing: %v", err)
	}
	if _, err := f.Open(ctx, "nope.txt"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("open missing: %v", err)
	}
	if _, err := f.List(ctx, "nope"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("list missing: %v", err)
	}
	if err := f.Remove(ctx, "a/d"); err == nil {
		t.Error("removed a folder that is not empty")
	}
	if ok, _ := Exists(ctx, f, "a/d/g.txt"); !ok {
		t.Error("Exists")
	}
	must(RemoveAll(ctx, f, "a"))
	must(RemoveAll(ctx, f, "a"))
	if es, err := f.List(ctx, ""); err != nil || len(es) != 0 {
		t.Errorf("after RemoveAll %+v %v", es, err)
	}
	if _, err := f.Stat(ctx, "../x"); err == nil {
		t.Error(".. accepted")
	}
}

func TestLocal(t *testing.T) {
	f, err := Open(ctx, Share{Name: "disk", URL: t.TempDir()}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	exercise(t, f)
	if _, err := Open(ctx, Share{Name: "disk", URL: "/does/not/exist"}, ""); err == nil {
		t.Error("missing folder opened")
	}
}

func TestWebDAV(t *testing.T) {
	dir := t.TempDir()
	h := &webdav.Handler{Prefix: "/dav", FileSystem: webdav.Dir(dir), LockSystem: webdav.NewMemLS()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != "me" || p != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(plainWriter{w}, r)
	}))
	defer srv.Close()
	os.Mkdir(dir+"/life", 0o700)
	s := Share{Name: "dav", URL: srv.URL + "/dav/life", User: "me"}
	f, err := Open(ctx, s, "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	exercise(t, f)

	_, err = Open(ctx, s, "wrong")
	var he *HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusUnauthorized || !strings.Contains(err.Error(), "password") {
		t.Errorf("wrong password: %v", err)
	}
	if _, err := Open(ctx, Share{Name: "dav", URL: srv.URL + "/dav/missing", User: "me"}, "secret"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing folder: %v", err)
	}
}

// sftpServer serves the local file system over SFTP for user me, password
// secret. It returns its address and host key.
func sftpServer(t *testing.T) (string, ssh.Signer) {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		if c.User() == "me" && string(p) == "secret" {
			return nil, nil
		}
		return nil, errors.New("no")
	}}
	cfg.AddHostKey(signer)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
				if err != nil {
					conn.Close()
					return
				}
				go ssh.DiscardRequests(reqs)
				for nc := range chans {
					if nc.ChannelType() != "session" {
						nc.Reject(ssh.UnknownChannelType, "no")
						continue
					}
					ch, rs, err := nc.Accept()
					if err != nil {
						continue
					}
					go func() {
						for r := range rs {
							ok := r.Type == "subsystem" && len(r.Payload) > 4 && string(r.Payload[4:]) == "sftp"
							r.Reply(ok, nil)
							if ok {
								s, err := sftp.NewServer(ch)
								if err == nil {
									s.Serve()
								}
								ch.Close()
							}
						}
					}()
				}
			}()
		}
	}()
	return l.Addr().String(), signer
}

func TestSFTP(t *testing.T) {
	addr, signer := sftpServer(t)
	dir := t.TempDir()
	// The server reads a Windows folder as /C:/Users/….
	s := Share{Name: "box", URL: "sftp://" + addr + "/" + strings.TrimPrefix(filepath.ToSlash(dir), "/"), User: "me"}

	// Not trusted yet: the error carries the key to trust.
	_, err := Open(ctx, s, "secret")
	var ke *HostKeyError
	if !errors.As(err, &ke) || ke.Changed || ke.Fingerprint != ssh.FingerprintSHA256(signer.PublicKey()) {
		t.Fatalf("first open: %v", err)
	}
	if Fingerprint(ke.Key) != ke.Fingerprint {
		t.Error("Fingerprint")
	}
	s.HostKey = ke.Key
	f, err := Open(ctx, s, "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	exercise(t, f)
	// The test server answers statvfs@openssh.com on Linux and macOS.
	if u, err := UsageOf(ctx, f); err != nil && !errors.Is(err, ErrNoUsage) || err == nil && u.Total <= 0 {
		t.Errorf("usage %+v, %v", u, err)
	}

	if _, err := Open(ctx, s, "wrong"); err == nil || !strings.Contains(err.Error(), "password") {
		t.Errorf("wrong password: %v", err)
	}
	// Another key than the trusted one is refused.
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	os2, _ := ssh.NewSignerFromKey(other)
	s.HostKey = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(os2.PublicKey())))
	if _, err := Open(ctx, s, "secret"); !errors.As(err, &ke) || !ke.Changed {
		t.Errorf("changed key: %v", err)
	}
}

// TestSMB runs against a real SMB server when LIFE_TEST_SMB_URL names a
// share folder (smb://user@host/share/folder, an empty folder: the test
// writes and removes "a" in it) and LIFE_TEST_SMB_PASSWORD its password.
func TestSMB(t *testing.T) {
	u := os.Getenv("LIFE_TEST_SMB_URL")
	if u == "" {
		t.Skip("LIFE_TEST_SMB_URL not set")
	}
	f, err := Open(ctx, Share{Name: "smb", URL: u}, os.Getenv("LIFE_TEST_SMB_PASSWORD"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	exercise(t, f)
	if _, err := Open(ctx, Share{Name: "smb", URL: u}, "wrong password"); err == nil {
		t.Error("wrong password accepted")
	}
}

func TestMemorySecrets(t *testing.T) {
	m := Memory{}
	if _, err := m.Get("nas"); !errors.Is(err, ErrPassword) {
		t.Error(err)
	}
	m.Set("nas", "pw")
	if p, _ := m.Get("nas"); p != "pw" {
		t.Error(p)
	}
	m.Delete("nas")
	if _, err := m.Get("nas"); err == nil {
		t.Error("not deleted")
	}
}

func TestFileURLPath(t *testing.T) {
	for _, c := range []struct {
		in      string
		windows bool
		want    string
	}{
		{"/mnt/nas", false, "/mnt/nas"},
		{"/C:/Users/me", true, "C:/Users/me"},
		{"/C:/Users/me", false, "/C:/Users/me"},
		{"/mnt/nas", true, "/mnt/nas"},
	} {
		if got := fileURLPath(c.in, c.windows); got != c.want {
			t.Errorf("%q (windows %v): %q, want %q", c.in, c.windows, got, c.want)
		}
	}
}

// plainWriter hides the response's ReadFrom, so the test server writes a
// file with Write rather than sendfile: on Windows Go's sendfile races with
// the connection's background read (the race detector stops the test).
type plainWriter struct{ http.ResponseWriter }
