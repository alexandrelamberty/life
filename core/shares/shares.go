// Package shares reaches folders on other machines (decision 0075): a NAS
// or a server over SMB, WebDAV or SFTP, or a local folder (another disk, a
// mounted share). A Share is how to reach one; Open connects and returns an
// FS, a few file operations on paths relative to the share's folder. Pure
// Go, so it works on every platform the apps build for.
//
// Passwords are not part of a Share: they live in Secrets (the OS keyring,
// the Android Keystore).
package shares

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Kind is a share's protocol.
type Kind string

const (
	Local  Kind = "local"
	SMB    Kind = "smb"
	WebDAV Kind = "webdav"
	SFTP   Kind = "sftp"
)

// Share says how to reach a folder.
type Share struct {
	Name string `json:"name"`
	// URL: smb://[domain;]host[:port]/share[/folder], https://host/folder
	// (WebDAV; http:// too), sftp://host[:port]/folder, or a local folder
	// (/mnt/nas, file:///mnt/nas).
	URL  string `json:"url"`
	User string `json:"user,omitempty"`
	// HostKey is the SFTP server's public key (authorized_keys format),
	// trusted when the share was added; another key is refused.
	HostKey string `json:"host_key,omitempty"`
	// Hidden keeps the share out of the app's Files (the one the backups
	// go to, say); the CLI and the backups still use it.
	Hidden bool `json:"hidden,omitempty"`
}

// Entry is a file or folder in a share.
type Entry struct {
	Name     string    `json:"name"`
	Dir      bool      `json:"dir"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

// FS is an opened share. Paths are slash-separated and relative to the
// share's folder ("" is the folder itself). A missing file or folder gives
// an error wrapping fs.ErrNotExist.
type FS interface {
	// List returns a folder's entries, sorted by name.
	List(ctx context.Context, dir string) ([]Entry, error)
	Stat(ctx context.Context, p string) (Entry, error)
	Open(ctx context.Context, p string) (io.ReadCloser, error)
	// Write creates or replaces a file with r's content; size is its
	// length, or -1 when unknown.
	Write(ctx context.Context, p string, r io.Reader, size int64) error
	// Mkdir creates a folder and its parents; an existing one is fine.
	Mkdir(ctx context.Context, p string) error
	// Remove removes a file or an empty folder.
	Remove(ctx context.Context, p string) error
	// Rename moves a file or folder; to must not exist.
	Rename(ctx context.Context, from, to string) error
	Close() error
}

// Errors.
var (
	ErrInvalid  = errors.New("share")
	ErrPassword = errors.New("no password for this share")
)

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// ValidName reports whether name can name a share: lower-case letters,
// digits and dashes, at most 32.
func ValidName(name string) bool { return nameRE.MatchString(name) }

// Target is a parsed share URL.
type Target struct {
	Kind   Kind
	Host   string // host:port for SMB and SFTP; the base URL for WebDAV
	Share  string // SMB: the share's name
	Folder string // the folder: absolute for local and SFTP, relative to the share for SMB
	Domain string // SMB: the user's domain
	User   string // from the URL, when it names one
}

// fileURLPath is the folder of a file:// URL's path: on Windows,
// file:///C:/Users/me names C:/Users/me, not /C:/Users/me.
func fileURLPath(p string, windows bool) string {
	if windows && len(p) >= 3 && p[0] == '/' && p[2] == ':' {
		return p[1:]
	}
	return p
}

// Parse checks a share's URL.
func Parse(raw string) (Target, error) {
	raw = strings.TrimSpace(raw)
	bad := func(format string, a ...any) (Target, error) {
		return Target{}, fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
	}
	if raw == "" {
		return bad("the URL is empty")
	}
	if filepath.IsAbs(raw) {
		return Target{Kind: Local, Folder: filepath.Clean(raw)}, nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return bad("%v", err)
	}
	if _, has := u.User.Password(); has {
		return bad("put the password in the password field, not in the URL")
	}
	t := Target{User: u.User.Username()}
	port := func(def string) string {
		if u.Port() != "" {
			return u.Host
		}
		return net.JoinHostPort(u.Hostname(), def)
	}
	switch strings.ToLower(u.Scheme) {
	case "file":
		if u.Host != "" && u.Host != "localhost" {
			return bad("file:// URLs name a local folder: file:///mnt/nas")
		}
		return Target{Kind: Local, Folder: filepath.Clean(filepath.FromSlash(fileURLPath(u.Path, runtime.GOOS == "windows")))}, nil
	case "smb":
		if u.Hostname() == "" {
			return bad("smb://host/share: no host")
		}
		parts := strings.SplitN(strings.Trim(u.Path, "/"), "/", 2)
		if parts[0] == "" {
			return bad("smb://host/share: no share name")
		}
		t.Kind, t.Host, t.Share = SMB, port("445"), parts[0]
		if len(parts) == 2 {
			t.Folder = strings.Trim(path.Clean("/"+parts[1]), "/")
		}
		if d, user, ok := strings.Cut(t.User, ";"); ok {
			t.Domain, t.User = d, user
		}
		return t, nil
	case "sftp":
		if u.Hostname() == "" {
			return bad("sftp://host/folder: no host")
		}
		t.Kind, t.Host, t.Folder = SFTP, port("22"), path.Clean("/"+u.Path)
		return t, nil
	case "http", "https", "webdav", "webdavs", "dav", "davs":
		if u.Hostname() == "" {
			return bad("%s: no host", raw)
		}
		scheme := "https"
		if s := strings.ToLower(u.Scheme); s == "http" || s == "webdav" || s == "dav" {
			scheme = "http"
		}
		base := url.URL{Scheme: scheme, Host: u.Host, Path: strings.TrimSuffix(u.Path, "/") + "/"}
		t.Kind, t.Host = WebDAV, base.String()
		return t, nil
	}
	return bad("%q: use smb://, https:// (WebDAV), sftp:// or a folder", u.Scheme)
}

// Check checks a share before it is saved.
func (s Share) Check() error {
	if !ValidName(s.Name) {
		return fmt.Errorf("%w: %q: a name is lower-case letters, digits and dashes", ErrInvalid, s.Name)
	}
	t, err := Parse(s.URL)
	if err != nil {
		return err
	}
	if t.User != "" && s.User != "" && t.User != s.User && !strings.HasSuffix(t.User, ";"+s.User) {
		return fmt.Errorf("%w: the URL names user %q, the user field %q", ErrInvalid, t.User, s.User)
	}
	return nil
}

// user is the share's user: the field, else the URL's.
func (s Share) user(t Target) string {
	if s.User != "" {
		return s.User
	}
	return t.User
}

// NeedsPassword reports whether opening the share takes a password.
func (s Share) NeedsPassword() bool {
	t, err := Parse(s.URL)
	return err == nil && t.Kind != Local && s.user(t) != ""
}

// Kind is the share's protocol ("" for a bad URL).
func (s Share) Kind() Kind {
	t, _ := Parse(s.URL)
	return t.Kind
}

// Open connects to the share.
func Open(ctx context.Context, s Share, password string) (FS, error) {
	t, err := Parse(s.URL)
	if err != nil {
		return nil, err
	}
	user := s.user(t)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second) // to connect, not to use
	defer cancel()
	switch t.Kind {
	case Local:
		return openLocal(t.Folder)
	case SMB:
		return openSMB(ctx, t, user, password)
	case WebDAV:
		return openWebDAV(ctx, t, user, password)
	case SFTP:
		return openSFTP(ctx, t, user, password, s.HostKey)
	}
	return nil, fmt.Errorf("%w: unknown kind %q", ErrInvalid, t.Kind)
}

// Clean makes p a path relative to the share: slash-separated, without
// "..", "" for the share's folder.
func Clean(p string) (string, error) {
	p = strings.ReplaceAll(p, "\\", "/")
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return "", fmt.Errorf("%w: %q: no .. in a path", ErrInvalid, p)
		}
	}
	return strings.Trim(path.Clean("/"+p), "/"), nil
}

// notExist wraps fs.ErrNotExist with the path.
func notExist(p string) error {
	return &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
}

// RemoveAll removes a file or a folder and what it holds; a missing one is
// fine.
func RemoveAll(ctx context.Context, f FS, p string) error {
	e, err := f.Stat(ctx, p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if e.Dir {
		ents, err := f.List(ctx, p)
		if err != nil {
			return err
		}
		for _, c := range ents {
			if err := RemoveAll(ctx, f, path.Join(p, c.Name)); err != nil {
				return err
			}
		}
	}
	return f.Remove(ctx, p)
}

// Exists reports whether p exists.
func Exists(ctx context.Context, f FS, p string) (bool, error) {
	_, err := f.Stat(ctx, p)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// sortEntries sorts by name.
func sortEntries(es []Entry) { sort.Slice(es, func(i, j int) bool { return es[i].Name < es[j].Name }) }
