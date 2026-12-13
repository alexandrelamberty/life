package shares

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"time"

	"github.com/cloudsoda/go-smb2"
)

// timeZero clears a connection deadline.
var timeZero time.Time

// smbFS is a folder in an SMB share (Windows, Samba, a NAS), SMB 2 or 3.
type smbFS struct {
	sess   *smb2.Session
	share  *smb2.Share
	folder string
}

func openSMB(ctx context.Context, t Target, user, pass string) (FS, error) {
	if user == "" {
		user = "guest"
	}
	d := &smb2.Dialer{Initiator: &smb2.NTLMInitiator{User: user, Password: pass, Domain: t.Domain}}
	sess, err := d.Dial(ctx, t.Host)
	if err != nil {
		if strings.Contains(err.Error(), "LOGON_FAILURE") || strings.Contains(err.Error(), "logon failure") {
			return nil, fmt.Errorf("SMB %s: wrong user or password", t.Host)
		}
		return nil, fmt.Errorf("SMB %s: %w", t.Host, err)
	}
	sh, err := sess.Mount(t.Share)
	if err != nil {
		sess.Logoff()
		return nil, fmt.Errorf("SMB %s: share %q: %w", t.Host, t.Share, err)
	}
	f := &smbFS{sess: sess, share: sh, folder: t.Folder}
	if f.folder != "" {
		fi, err := sh.Stat(f.folder)
		if err == nil && !fi.IsDir() {
			err = fmt.Errorf("%w: %s is not a folder", ErrInvalid, f.folder)
		}
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("SMB %s/%s: %w", t.Host, t.Share, smbErr(f.folder, err))
		}
	}
	return f, nil
}

func (f *smbFS) on(ctx context.Context) *smb2.Share { return f.share.WithContext(ctx) }

func (f *smbFS) abs(p string) (string, error) {
	c, err := Clean(p)
	if err != nil {
		return "", err
	}
	return path.Join(f.folder, c), nil
}

func smbErr(p string, err error) error {
	if err != nil && errors.Is(err, os.ErrNotExist) {
		return notExist(p)
	}
	return err
}

func (f *smbFS) List(ctx context.Context, dir string) ([]Entry, error) {
	a, err := f.abs(dir)
	if err != nil {
		return nil, err
	}
	fis, err := f.on(ctx).ReadDir(a)
	if err != nil {
		return nil, smbErr(dir, err)
	}
	out := make([]Entry, 0, len(fis))
	for _, fi := range fis {
		out = append(out, entryOf(fi))
	}
	sortEntries(out)
	return out, nil
}

func (f *smbFS) Stat(ctx context.Context, p string) (Entry, error) {
	a, err := f.abs(p)
	if err != nil {
		return Entry{}, err
	}
	fi, err := f.on(ctx).Stat(a)
	if err != nil {
		return Entry{}, smbErr(p, err)
	}
	e := entryOf(fi)
	if c, _ := Clean(p); c == "" {
		e.Name = ""
	}
	return e, nil
}

func (f *smbFS) Open(ctx context.Context, p string) (io.ReadCloser, error) {
	a, err := f.abs(p)
	if err != nil {
		return nil, err
	}
	r, err := f.on(ctx).Open(a)
	if err != nil {
		return nil, smbErr(p, err)
	}
	return r, nil
}

func (f *smbFS) Write(ctx context.Context, p string, r io.Reader, _ int64) error {
	a, err := f.abs(p)
	if err != nil {
		return err
	}
	w, err := f.on(ctx).Create(a)
	if err != nil {
		return smbErr(p, err)
	}
	_, err = io.Copy(w, r)
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	return err
}

func (f *smbFS) Mkdir(ctx context.Context, p string) error {
	a, err := f.abs(p)
	if err != nil || a == "" {
		return err
	}
	return f.on(ctx).MkdirAll(a, 0o700)
}

func (f *smbFS) Remove(ctx context.Context, p string) error {
	a, err := f.abs(p)
	if err != nil {
		return err
	}
	return smbErr(p, f.on(ctx).Remove(a))
}

func (f *smbFS) Rename(ctx context.Context, from, to string) error {
	a, err := f.abs(from)
	if err != nil {
		return err
	}
	b, err := f.abs(to)
	if err != nil {
		return err
	}
	if _, err := f.on(ctx).Lstat(b); err == nil {
		return fmt.Errorf("rename %s: %s exists", from, to)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return smbErr(from, f.on(ctx).Rename(a, b))
}

func (f *smbFS) Close() error {
	f.share.Umount()
	return f.sess.Logoff()
}
