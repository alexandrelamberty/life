package shares

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path"
	"strings"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// HostKeyError: the SFTP server's key is not the one trusted (Changed), or
// none was trusted yet. Key is the server's, in authorized_keys format, to
// show (Fingerprint) and save in Share.HostKey once the user trusts it.
type HostKeyError struct {
	Host        string
	Key         string
	Fingerprint string
	Changed     bool
}

func (e *HostKeyError) Error() string {
	if e.Changed {
		return fmt.Sprintf("the SFTP server %s has another host key (%s) than the one trusted: "+
			"if the server was not reinstalled, someone may be in between", e.Host, e.Fingerprint)
	}
	return fmt.Sprintf("the SFTP server %s is not trusted yet: its host key is %s", e.Host, e.Fingerprint)
}

// Fingerprint is a host key's SHA-256 fingerprint, as ssh shows it.
func Fingerprint(authorizedKey string) string {
	k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(authorizedKey))
	if err != nil {
		return ""
	}
	return ssh.FingerprintSHA256(k)
}

type sftpFS struct {
	ssh  *ssh.Client
	c    *sftp.Client
	root string
}

func openSFTP(ctx context.Context, t Target, user, pass, hostKey string) (FS, error) {
	if user == "" {
		return nil, fmt.Errorf("%w: an SFTP share needs a user", ErrInvalid)
	}
	var trusted ssh.PublicKey
	if hostKey != "" {
		k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(hostKey))
		if err != nil {
			return nil, fmt.Errorf("%w: the saved host key: %v", ErrInvalid, err)
		}
		trusted = k
	}
	var keyErr *HostKeyError
	cfg := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.Password(pass),
			ssh.KeyboardInteractive(func(_, _ string, qs []string, _ []bool) ([]string, error) {
				a := make([]string, len(qs))
				for i := range a {
					a[i] = pass
				}
				return a, nil
			}),
		},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if trusted != nil && bytes.Equal(trusted.Marshal(), key.Marshal()) {
				return nil
			}
			keyErr = &HostKeyError{Host: t.Host, Key: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))),
				Fingerprint: ssh.FingerprintSHA256(key), Changed: trusted != nil}
			return keyErr
		},
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", t.Host)
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	sc, chans, reqs, err := ssh.NewClientConn(conn, t.Host, cfg)
	if err != nil {
		conn.Close()
		if keyErr != nil {
			return nil, keyErr
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			return nil, fmt.Errorf("SFTP %s: wrong user or password", t.Host)
		}
		return nil, fmt.Errorf("SFTP %s: %w", t.Host, err)
	}
	conn.SetDeadline(timeZero)
	client := ssh.NewClient(sc, chans, reqs)
	c, err := sftp.NewClient(client)
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("SFTP %s: %w", t.Host, err)
	}
	f := &sftpFS{ssh: client, c: c, root: t.Folder}
	fi, err := c.Stat(f.root)
	if err == nil && !fi.IsDir() {
		err = fmt.Errorf("%w: %s is not a folder", ErrInvalid, f.root)
	}
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("SFTP %s: %w", t.Host, err)
	}
	return f, nil
}

func (f *sftpFS) abs(p string) (string, error) {
	c, err := Clean(p)
	if err != nil {
		return "", err
	}
	return path.Join(f.root, c), nil
}

// sftpErr makes "no such file" an fs.ErrNotExist.
func sftpErr(p string, err error) error {
	var se *sftp.StatusError
	if errors.As(err, &se) && se.FxCode() == sftp.ErrSSHFxNoSuchFile {
		return notExist(p)
	}
	return err
}

func (f *sftpFS) List(_ context.Context, dir string) ([]Entry, error) {
	a, err := f.abs(dir)
	if err != nil {
		return nil, err
	}
	fis, err := f.c.ReadDir(a)
	if err != nil {
		return nil, sftpErr(dir, err)
	}
	out := make([]Entry, 0, len(fis))
	for _, fi := range fis {
		out = append(out, entryOf(fi))
	}
	sortEntries(out)
	return out, nil
}

func (f *sftpFS) Stat(_ context.Context, p string) (Entry, error) {
	a, err := f.abs(p)
	if err != nil {
		return Entry{}, err
	}
	fi, err := f.c.Stat(a)
	if err != nil {
		return Entry{}, sftpErr(p, err)
	}
	e := entryOf(fi)
	if c, _ := Clean(p); c == "" {
		e.Name = ""
	}
	return e, nil
}

func (f *sftpFS) Open(_ context.Context, p string) (io.ReadCloser, error) {
	a, err := f.abs(p)
	if err != nil {
		return nil, err
	}
	r, err := f.c.Open(a)
	if err != nil {
		return nil, sftpErr(p, err)
	}
	return r, nil
}

func (f *sftpFS) Write(_ context.Context, p string, r io.Reader, _ int64) error {
	a, err := f.abs(p)
	if err != nil {
		return err
	}
	w, err := f.c.OpenFile(a, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return sftpErr(p, err)
	}
	_, err = w.ReadFrom(r)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	return err
}

func (f *sftpFS) Mkdir(_ context.Context, p string) error {
	a, err := f.abs(p)
	if err != nil {
		return err
	}
	return f.c.MkdirAll(a)
}

func (f *sftpFS) Remove(_ context.Context, p string) error {
	a, err := f.abs(p)
	if err != nil {
		return err
	}
	return sftpErr(p, f.c.Remove(a))
}

func (f *sftpFS) Rename(_ context.Context, from, to string) error {
	a, err := f.abs(from)
	if err != nil {
		return err
	}
	b, err := f.abs(to)
	if err != nil {
		return err
	}
	if _, err := f.c.Lstat(b); err == nil {
		return fmt.Errorf("rename %s: %s exists", from, to)
	} else if !errors.Is(sftpErr(to, err), fs.ErrNotExist) {
		return err
	}
	return sftpErr(from, f.c.Rename(a, b))
}

func (f *sftpFS) Close() error {
	f.c.Close()
	return f.ssh.Close()
}
