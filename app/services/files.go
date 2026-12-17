package services

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	gosync "sync"
	"time"

	"life/core/client"
	"life/core/model"
	"life/core/office"
	"life/core/render"
	"life/core/shares"
	"life/core/sheet"
)

// Files (decision 0076): a file manager over the device's network shares
// (decision 0075), in the side menu. The app lists a share's folders,
// shows the files it has a viewer for through /sharefile/<share>/<path>,
// opens them in their program or saves them elsewhere (desktop), uploads,
// renames and deletes, and attaches a file to an item.

// FileService is the Files screen.
type FileService struct {
	a *App

	mu    gosync.Mutex
	conns map[string]*shareConn
}

// shareConn is an open share, kept between calls: connecting to an SMB or
// SFTP server takes longer than listing a folder.
type shareConn struct {
	fs   shares.FS
	used time.Time
}

// shareIdle is how long an unused connection stays open.
const shareIdle = 5 * time.Minute

// FileEntry is a file or folder of a share.
type FileEntry struct {
	Name     string `json:"name"`
	Path     string `json:"path"` // from the share's root
	Dir      bool   `json:"dir"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"` // RFC 3339 in the user's zone; "" when the share does not say
	MIME     string `json:"mime"`     // from the extension; "" for a folder
	// Viewer: the kind of viewer the app shows the file with, as an
	// attachment's (image, pdf, audio, video, text, sheet, doc, render,
	// model), or "file" when it has none. Markdown is "render": shown as an
	// item's text is.
	Viewer string `json:"viewer"`
	URL    string `json:"url"` // /sharefile/<share>/<path>
	// Tags and Links: what this device keeps about the file (decision
	// 0105); in List only.
	Tags  []string `json:"tags,omitempty"`
	Links int      `json:"links,omitempty"`
}

// FileListing is a folder of a share: folders first, then files, by name.
type FileListing struct {
	Share   string      `json:"share"`
	Path    string      `json:"path"`
	Entries []FileEntry `json:"entries"`
}

// fileTypes are the types of the files Life has a viewer for, by extension:
// the system's table may lack them (Android and Windows have none of their
// own for most), and a share's file has no type but its name.
var fileTypes = map[string]string{
	".md": "text/markdown", ".markdown": "text/markdown", ".txt": "text/plain", ".csv": "text/csv",
	".html": "text/html", ".htm": "text/html", ".svg": "image/svg+xml",
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".pdf": "application/pdf",
	".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".aac": "audio/aac", ".ogg": "audio/ogg", ".opus": "audio/opus",
	".wav": "audio/wav", ".flac": "audio/flac",
	".mp4": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime", ".ogv": "video/ogg",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".ods":  "application/vnd.oasis.opendocument.spreadsheet", ".xls": "application/vnd.ms-excel",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".odt":  "application/vnd.oasis.opendocument.text",
	".json": "application/json", ".xml": "application/xml", ".yaml": "application/yaml", ".yml": "application/yaml",
	".toml": "application/toml",
}

// fileMIME is a file's media type by its extension.
func fileMIME(name string) string {
	ext := strings.ToLower(path.Ext(name))
	if t := fileTypes[ext]; t != "" {
		return t
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return "application/octet-stream"
}

// fileViewer is the viewer for a file of a share: an attachment's, but a
// Markdown file is rendered as an item's text rather than shown as code.
func fileViewer(mt, name string) string {
	if render.RenderFileKind(mt, name) == "markdown" {
		return "render"
	}
	return render.KindOfFile(mt, name)
}

// ShareFileURL is where the app serves a file of a share.
func ShareFileURL(share, p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return "/sharefile/" + url.PathEscape(share) + "/" + strings.Join(segs, "/")
}

func (s *FileService) entry(share, dir string, e shares.Entry) FileEntry {
	p := path.Join(dir, e.Name)
	fe := FileEntry{Name: e.Name, Path: p, Dir: e.Dir, Size: e.Size}
	if !e.Modified.IsZero() {
		fe.Modified = s.a.ts(e.Modified)
	}
	if !e.Dir {
		fe.MIME = fileMIME(e.Name)
		fe.Viewer = fileViewer(fe.MIME, e.Name)
		fe.URL = ShareFileURL(share, p)
	}
	return fe
}

// open returns the share's connection, connecting when there is none.
// Connections unused for shareIdle are closed on the way.
func (s *FileService) open(ctx context.Context, share string) (shares.FS, error) {
	now := time.Now()
	s.mu.Lock()
	for name, c := range s.conns {
		if name != share && now.Sub(c.used) > shareIdle {
			c.fs.Close()
			delete(s.conns, name)
		}
	}
	if c := s.conns[share]; c != nil {
		if now.Sub(c.used) <= shareIdle {
			c.used = now
			s.mu.Unlock()
			return c.fs, nil
		}
		c.fs.Close()
		delete(s.conns, share)
	}
	s.mu.Unlock()
	f, err := s.a.c.OpenShare(ctx, share)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conns == nil {
		s.conns = map[string]*shareConn{}
	}
	if c := s.conns[share]; c != nil { // another call connected meanwhile
		f.Close()
		c.used = now
		return c.fs, nil
	}
	s.conns[share] = &shareConn{fs: f, used: now}
	return f, nil
}

// forget closes a share's connection: it failed, or the share changed.
func (s *FileService) forget(share string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.conns[share]; c != nil {
		c.fs.Close()
		delete(s.conns, share)
	}
}

// closeAll closes every connection (the app closes).
func (s *FileService) closeAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for name, c := range s.conns {
		c.fs.Close()
		delete(s.conns, name)
	}
}

// broken says whether an error is the connection's rather than the path's:
// the next try connects again.
func broken(err error) bool {
	var nr errNoRetry
	var ve *model.ValidationError
	return err != nil && !errors.As(err, &nr) && !errors.As(err, &ve) && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrExist) &&
		!errors.Is(err, shares.ErrInvalid) && !errors.Is(err, context.Canceled)
}

// with runs fn on the share, connecting again once if the kept connection
// has gone (the server closed it, the network changed).
func (s *FileService) with(ctx context.Context, share string, fn func(shares.FS) error) error {
	for try := 0; ; try++ {
		f, err := s.open(ctx, share)
		if err != nil {
			return err
		}
		err = fn(f)
		if !broken(err) {
			return unwrapLocal(err)
		}
		s.forget(share)
		if try == 1 {
			return err
		}
	}
}

// sharePath checks a path from the frontend.
func sharePath(p string) (string, error) {
	c, err := shares.Clean(p)
	if err != nil {
		return "", &model.ValidationError{Field: "path", Msg: "no .. in a path"}
	}
	return c, nil
}

// validFileName checks a name for a new file or folder.
func validFileName(name string) error {
	if strings.TrimSpace(name) == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return &model.ValidationError{Field: "name", Msg: "a name without / or \\"}
	}
	return nil
}

func ctxFiles() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), fetchTimeout)
}

// List returns a folder of a share ("" = its root).
func (s *FileService) List(share, dir string) (*FileListing, error) {
	dir, err := sharePath(dir)
	if err != nil {
		return nil, err
	}
	ctx, cancel := ctxFiles()
	defer cancel()
	var ents []shares.Entry
	err = s.with(ctx, share, func(f shares.FS) (err error) {
		ents, err = f.List(ctx, dir)
		return err
	})
	if err != nil {
		return nil, err
	}
	// By name as people read it: "docs" before "Scans".
	sort.SliceStable(ents, func(i, j int) bool { return strings.ToLower(ents[i].Name) < strings.ToLower(ents[j].Name) })
	out := &FileListing{Share: share, Path: dir, Entries: make([]FileEntry, 0, len(ents))}
	for _, e := range ents {
		if e.Dir {
			out.Entries = append(out.Entries, s.entry(share, dir, e))
		}
	}
	for _, e := range ents {
		if !e.Dir {
			out.Entries = append(out.Entries, s.entry(share, dir, e))
		}
	}
	s.tagsOf(ctx, out)
	return out, nil
}

// Stat returns one file or folder of a share.
func (s *FileService) Stat(share, p string) (*FileEntry, error) {
	p, err := sharePath(p)
	if err != nil {
		return nil, err
	}
	ctx, cancel := ctxFiles()
	defer cancel()
	var e shares.Entry
	err = s.with(ctx, share, func(f shares.FS) (err error) {
		e, err = f.Stat(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	fe := s.entry(share, path.Dir("/" + p)[1:], e)
	fe.Name, fe.Path = path.Base("/"+p), p
	return &fe, nil
}

// Mkdir makes a folder named name in dir.
func (s *FileService) Mkdir(share, dir, name string) (*FileEntry, error) {
	dir, err := sharePath(dir)
	if err != nil {
		return nil, err
	}
	if err := validFileName(name); err != nil {
		return nil, err
	}
	p := path.Join(dir, name)
	ctx, cancel := ctxFiles()
	defer cancel()
	err = s.with(ctx, share, func(f shares.FS) error {
		if ok, err := shares.Exists(ctx, f, p); err != nil || ok {
			if ok {
				return errNoRetry{s.a.fail(nil, "files.err.exists", "name", name)}
			}
			return err
		}
		return f.Mkdir(ctx, p)
	})
	if err != nil {
		return nil, err
	}
	s.a.log.Info("share folder made", "share", share, "path", p)
	return s.Stat(share, p)
}

// Rename gives a file or folder a new name in its folder.
func (s *FileService) Rename(share, p, name string) (*FileEntry, error) {
	p, err := sharePath(p)
	if err != nil {
		return nil, err
	}
	if p == "" {
		return nil, &model.ValidationError{Field: "path", Msg: "the share's root has no name"}
	}
	if err := validFileName(name); err != nil {
		return nil, err
	}
	to := path.Join(path.Dir("/" + p)[1:], name)
	if to == p {
		return s.Stat(share, p)
	}
	ctx, cancel := ctxFiles()
	defer cancel()
	err = s.with(ctx, share, func(f shares.FS) error {
		// Only a change of case may name an existing file: the same file on
		// a share that ignores case.
		if !strings.EqualFold(to, p) {
			if ok, err := shares.Exists(ctx, f, to); err != nil || ok {
				if ok {
					return errNoRetry{s.a.fail(nil, "files.err.exists", "name", name)}
				}
				return err
			}
		}
		return f.Rename(ctx, p, to)
	})
	if err != nil {
		return nil, err
	}
	s.a.log.Info("share file renamed", "share", share, "from", p, "to", to)
	s.keepMeta(share, p, to)
	return s.Stat(share, to)
}

// MoveResult is what a Move did (decision 0086).
type MoveResult struct {
	Moved   int           `json:"moved"`
	There   int           `json:"there"`   // already in the folder: left alone
	Exists  []string      `json:"exists"`  // the folder holds a file or folder of that name: not moved
	Failed  []MoveFailure `json:"failed"`  // could not be moved
	Entries []FileEntry   `json:"entries"` // the moved files and folders, where they are now
}

// MoveFailure is a file or folder Move could not move, and why.
type MoveFailure struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// Move moves files and folders of a share into one of its folders (decision
// 0086): a rename on the share, so instant, folders with all they hold.
// One already in the folder is left alone, one whose name the folder holds
// is not moved (nothing is replaced), and a folder cannot go into itself.
// Each is moved on its own: one that fails leaves the others moved.
func (s *FileService) Move(share string, paths []string, toDir string) (*MoveResult, error) {
	toDir, err := sharePath(toDir)
	if err != nil {
		return nil, err
	}
	var from []string
	seen := map[string]bool{}
	for _, p := range paths {
		p, err := sharePath(p)
		if err != nil {
			return nil, err
		}
		if p == "" {
			return nil, &model.ValidationError{Field: "path", Msg: "the share's root cannot be moved"}
		}
		if toDir == p || strings.HasPrefix(toDir+"/", p+"/") {
			return nil, &model.ValidationError{Field: "to", Msg: fmt.Sprintf("%s cannot go into itself", path.Base(p))}
		}
		if !seen[p] {
			seen[p] = true
			from = append(from, p)
		}
	}
	ctx, cancel := ctxFiles()
	defer cancel()
	err = s.with(ctx, share, func(f shares.FS) error {
		e, err := f.Stat(ctx, toDir)
		if err != nil {
			return err
		}
		if !e.Dir {
			return errNoRetry{&model.ValidationError{Field: "to", Msg: toDir + " is not a folder"}}
		}
		return nil
	})
	if err != nil {
		return nil, unwrapLocal(err)
	}
	res := &MoveResult{Exists: []string{}, Failed: []MoveFailure{}, Entries: []FileEntry{}}
	for _, p := range from {
		if path.Dir("/" + p)[1:] == toDir {
			res.There++
			continue
		}
		to := path.Join(toDir, path.Base(p))
		exists := false
		err := s.with(ctx, share, func(f shares.FS) error {
			ok, err := shares.Exists(ctx, f, to)
			if err != nil || ok {
				exists = ok
				return err
			}
			return f.Rename(ctx, p, to)
		})
		switch {
		case err != nil:
			res.Failed = append(res.Failed, MoveFailure{Path: p, Error: unwrapLocal(err).Error()})
		case exists:
			res.Exists = append(res.Exists, path.Base(p))
		default:
			res.Moved++
			s.a.log.Info("share file moved", "share", share, "from", p, "to", to)
			s.keepMeta(share, p, to)
			if e, err := s.Stat(share, to); err == nil {
				res.Entries = append(res.Entries, *e)
			}
		}
	}
	return res, nil
}

// Remove deletes a file, or a folder and all it holds.
func (s *FileService) Remove(share, p string) error {
	p, err := sharePath(p)
	if err != nil {
		return err
	}
	if p == "" {
		return &model.ValidationError{Field: "path", Msg: "the share's root cannot be deleted"}
	}
	ctx, cancel := ctxFiles()
	defer cancel()
	err = s.with(ctx, share, func(f shares.FS) error {
		if _, err := f.Stat(ctx, p); err != nil {
			return err
		}
		return shares.RemoveAll(ctx, f, p)
	})
	if err == nil {
		s.a.log.Info("share file deleted", "share", share, "path", p)
		s.keepMeta(share, p, "")
	}
	return err
}

// freeName is name, or "name (2).ext" and up when dir holds one already:
// an upload never replaces a file.
func freeName(ctx context.Context, f shares.FS, dir, name string) (string, error) {
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if stem == "" {
		stem, ext = name, ""
	}
	for n := 1; n < 1000; n++ {
		try := name
		if n > 1 {
			try = stem + " (" + strconv.Itoa(n) + ")" + ext
		}
		ok, err := shares.Exists(ctx, f, path.Join(dir, try))
		if err != nil {
			return "", err
		}
		if !ok {
			return try, nil
		}
	}
	return "", fmt.Errorf("%s: too many files of that name", name)
}

// put writes r (size bytes) as name in dir, under a free name.
func (s *FileService) put(ctx context.Context, share, dir, name string, open func() (io.ReadCloser, int64, error)) (*FileEntry, error) {
	var written string
	err := s.with(ctx, share, func(f shares.FS) error {
		n, err := freeName(ctx, f, dir, name)
		if err != nil {
			return err
		}
		r, size, err := open()
		if err != nil {
			return errNoRetry{err}
		}
		defer r.Close()
		written = path.Join(dir, n)
		if err := f.Write(ctx, written, r, size); err != nil {
			// Written in part: not again on a new connection, which would
			// leave this part beside a second copy.
			if broken(err) {
				s.forget(share)
			} else {
				f.Remove(context.Background(), written)
			}
			return errNoRetry{err}
		}
		return nil
	})
	if err != nil {
		return nil, unwrapLocal(err)
	}
	s.a.log.Info("file uploaded", "share", share, "path", written)
	return s.Stat(share, written)
}

// errNoRetry marks an error with does not connect again for: one of this
// device's side of a copy, or one after the copy began.
type errNoRetry struct{ err error }

func (e errNoRetry) Error() string { return e.err.Error() }

// Upload copies files of this device (paths from a file dialog) into a
// folder of the share. A name the folder holds already gets a number.
func (s *FileService) Upload(share, dir string, paths []string) ([]FileEntry, error) {
	dir, err := sharePath(dir)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	out := make([]FileEntry, 0, len(paths))
	for _, src := range paths {
		e, err := s.put(ctx, share, dir, filepath.Base(src), func() (io.ReadCloser, int64, error) {
			f, err := os.Open(src)
			if err != nil {
				return nil, 0, err
			}
			st, err := f.Stat()
			if err != nil || st.IsDir() {
				f.Close()
				if err == nil {
					err = s.a.fail(nil, "files.err.folder", "name", src)
				}
				return nil, 0, err
			}
			return f, st.Size(), nil
		})
		if err != nil {
			return out, err
		}
		out = append(out, *e)
	}
	return out, nil
}

// UploadData writes bytes given in base64 (picked or dropped in the app)
// as name in a folder of the share.
func (s *FileService) UploadData(share, dir, name, data string) (*FileEntry, error) {
	dir, err := sharePath(dir)
	if err != nil {
		return nil, err
	}
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if err := validFileName(name); err != nil {
		return nil, err
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, &model.ValidationError{Field: "data", Msg: "not base64"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	return s.put(ctx, share, dir, name, func() (io.ReadCloser, int64, error) {
		return io.NopCloser(strings.NewReader(string(b))), int64(len(b)), nil
	})
}

// read opens a file of the share for fn; a folder is refused.
func (s *FileService) read(ctx context.Context, share, p string, fn func(shares.Entry, io.Reader) error) error {
	p, err := sharePath(p)
	if err != nil {
		return err
	}
	return s.with(ctx, share, func(f shares.FS) error {
		e, err := f.Stat(ctx, p)
		if err != nil {
			return err
		}
		if e.Dir {
			return &model.ValidationError{Field: "path", Msg: "a folder, not a file"}
		}
		r, err := f.Open(ctx, p)
		if err != nil {
			return err
		}
		defer r.Close()
		if err := fn(e, r); err != nil {
			return errNoRetry{err}
		}
		return nil
	})
}

// unwrapLocal returns the error of this device's side of a copy.
func unwrapLocal(err error) error {
	var nr errNoRetry
	if errors.As(err, &nr) {
		return nr.err
	}
	return err
}

// Save copies a file of the share to dest on this device (a save dialog).
func (s *FileService) Save(share, p, dest string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	return unwrapLocal(s.read(ctx, share, p, func(_ shares.Entry, r io.Reader) error {
		return writeFile(dest, r, 0o644)
	}))
}

// SaveInto copies files of the share into a folder of this device (a
// folder dialog: Download on several selected files). A name the folder
// has gets a number, as an upload's: nothing there is replaced. Folders
// are skipped. It returns how many were saved.
func (s *FileService) SaveInto(share string, paths []string, dir string) (int, error) {
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return 0, &model.ValidationError{Field: "dir", Msg: dir + " is not a folder"}
	}
	n := 0
	for _, p := range paths {
		e, err := s.Stat(share, p)
		if err != nil {
			return n, err
		}
		if e.Dir {
			continue
		}
		dest := localFreeName(dir, e.Name)
		if err := s.Save(share, e.Path, dest); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// localFreeName is dir/name, or "name (2).ext" and up when dir holds it.
func localFreeName(dir, name string) string {
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if stem == "" {
		stem, ext = name, ""
	}
	for n := 1; ; n++ {
		try := name
		if n > 1 {
			try = stem + " (" + strconv.Itoa(n) + ")" + ext
		}
		p := filepath.Join(dir, try)
		if _, err := os.Lstat(p); errors.Is(err, fs.ErrNotExist) || n >= 1000 {
			return p
		}
	}
}

// Open copies a file of the share to this device and opens it in its
// default program. The copy is made again each time: the file may have
// changed on the share.
func (s *FileService) Open(share, p string) error {
	if !s.a.opts.Platform.OpenFiles {
		return ErrNotOnPlatform
	}
	p, err := sharePath(p)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(share + "\x00" + p))
	named := filepath.Join(s.a.c.Cfg.Paths.StateDir, "open", "share", hex.EncodeToString(sum[:8]), path.Base("/"+p))
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	err = s.read(ctx, share, p, func(_ shares.Entry, r io.Reader) error {
		return writeFile(named, r, 0o600)
	})
	if err != nil {
		return unwrapLocal(err)
	}
	return s.a.openFile(named)
}

// AttachTo attaches a file of the share to an item; a reference to it is
// added at the end of the item's text.
func (s *FileService) AttachTo(itemID, share, p string) (*Attachment, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	var m *model.Attachment
	err := s.read(ctx, share, p, func(e shares.Entry, r io.Reader) (err error) {
		m, err = s.a.c.Items.Attach(ctx, itemID, e.Name, r, true)
		return err
	})
	if err != nil {
		return nil, unwrapLocal(err)
	}
	s.a.changed()
	s.a.log.Info("share file attached", "share", share, "path", p, "item", itemID)
	at := s.a.attachment(m)
	return &at, nil
}

// writeFile writes r to dst through a temporary file beside it, so a
// failed copy leaves no half file.
func writeFile(dst string, r io.Reader, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".*")
	if err != nil {
		return err
	}
	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), dst)
}

// ShareFileHandler serves GET /sharefile/<share>/<path> for the Files
// screen's viewers. As /attachment/: the types the app shows itself are
// served inline, anything else as a download, and nothing may run script.
func (a *App) ShareFileHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; style-src 'unsafe-inline'")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		rest := strings.TrimPrefix(r.URL.EscapedPath(), "/sharefile/")
		esc, escPath, _ := strings.Cut(rest, "/")
		share, err1 := url.PathUnescape(esc)
		p, err2 := url.PathUnescape(escPath)
		if err1 != nil || err2 != nil || !shares.ValidName(share) || p == "" {
			http.Error(w, "no such file", http.StatusNotFound)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), time.Hour)
		defer cancel()
		started := false
		err := a.Files.read(ctx, share, p, func(e shares.Entry, body io.Reader) error {
			mt := inlineType(fileMIME(e.Name))
			if mt == "" {
				mt = "application/octet-stream"
				w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": e.Name}))
			}
			w.Header().Set("Content-Type", mt)
			w.Header().Set("Cache-Control", "no-store")
			if e.Size >= 0 {
				w.Header().Set("Content-Length", strconv.FormatInt(e.Size, 10))
			}
			started = true
			if r.Method == http.MethodHead {
				return nil
			}
			_, err := io.Copy(w, body)
			return err
		})
		switch {
		case err == nil || started:
		case errors.Is(err, fs.ErrNotExist):
			http.Error(w, "no such file", http.StatusNotFound)
		case errors.Is(err, shares.ErrInvalid), errors.Is(err, client.ErrNoShare):
			http.Error(w, err.Error(), http.StatusNotFound)
		default:
			var ve *model.ValidationError
			if errors.As(err, &ve) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		}
	})
}

// readBytes reads a whole file of the share, at most max bytes.
func (s *FileService) readBytes(share, p string, max int64) (shares.Entry, []byte, error) {
	ctx, cancel := ctxFiles()
	defer cancel()
	var e shares.Entry
	var data []byte
	err := s.read(ctx, share, p, func(en shares.Entry, r io.Reader) (err error) {
		e = en
		if en.Size > max {
			return s.a.fail(nil, "files.err.too_large", "name", en.Name, "mb", max>>20)
		}
		data, err = io.ReadAll(io.LimitReader(r, max+1))
		if err == nil && int64(len(data)) > max {
			err = s.a.fail(nil, "files.err.too_large", "name", en.Name, "mb", max>>20)
		}
		return err
	})
	return e, data, err
}

// Sheet reads one sheet (name "" = the first) of a CSV, XLSX, ODS or XLS
// file of the share, as ItemService.Sheet an attachment.
func (s *FileService) Sheet(share, p, name string) (*sheet.Book, error) {
	e, data, err := s.readBytes(share, p, model.MaxBlobSize)
	if err != nil {
		return nil, err
	}
	return readSheet(data, fileMIME(e.Name), e.Name, name)
}

// Document reads a DOCX or ODT file of the share as sanitised HTML.
func (s *FileService) Document(share, p string) (*office.Document, error) {
	e, data, err := s.readBytes(share, p, model.MaxBlobSize)
	if err != nil {
		return nil, err
	}
	return s.a.readDocument(data, fileMIME(e.Name), e.Name)
}

// RenderFile renders a Markdown, HTML or SVG file of the share to
// sanitised HTML: Markdown as an item's text, HTML sanitised, SVG as an
// image (decision 0058).
func (s *FileService) RenderFile(share, p string) (*Rendered, error) {
	kind := render.RenderFileKind("", path.Base("/"+p))
	if kind == "" {
		return nil, render.ErrNotRendered
	}
	_, data, err := s.readBytes(share, p, render.MaxRendered)
	if err != nil {
		return nil, err
	}
	return s.a.renderedFile(kind, data)
}
