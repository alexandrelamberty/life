package services

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"life/core/items"
	"life/core/model"
	"life/core/render"
	"life/core/store"
	lsync "life/core/sync"
)

// Attachments in the app (section 13, decision 0032): listed in the item
// view, added from a file dialog or by pasting or dropping into the editor,
// shown in rendered bodies through /attachment/<id>, opened in their
// default program or saved elsewhere. A file that is not on this device is
// downloaded when first shown or opened.

// Attachment is an attached file for the frontend.
type Attachment struct {
	ID        string `json:"id"`
	OwnerID   string `json:"owner_id"`
	Filename  string `json:"filename"`
	MIME      string `json:"mime"`
	Size      int64  `json:"size"`
	Created   string `json:"created"`
	Local     bool   `json:"local"`     // the file is on this device
	Inline    bool   `json:"inline"`    // the app shows it itself (images, PDF)
	URL       string `json:"url"`       // /attachment/<id>
	Reference string `json:"reference"` // Markdown that shows it in a body
}

func (a *App) attachment(m *model.Attachment) Attachment {
	ok, _ := a.c.Blobs.Has(m.SHA256)
	return Attachment{ID: m.ID, OwnerID: m.OwnerID, Filename: m.Filename, MIME: m.MIME, Size: m.Size,
		Created: a.ts(m.Created.Time), Local: ok, Inline: inlineType(m.MIME) != "",
		URL: "/attachment/" + m.ID, Reference: items.Reference(m)}
}

// Attachments lists an item's attachments, oldest first.
func (s *ItemService) Attachments(id string) ([]Attachment, error) {
	list, err := s.a.c.Items.Attachments(s.ctx(), id)
	if err != nil {
		return nil, err
	}
	out := make([]Attachment, 0, len(list))
	for _, m := range list {
		out = append(out, s.a.attachment(m))
	}
	return out, nil
}

// Attach attaches the file at path (from a file dialog). With insert, a
// reference is added at the end of the body.
func (s *ItemService) Attach(id, path string, insert bool) (*Attachment, error) {
	m, err := s.a.c.Items.AttachFile(s.ctx(), id, path, insert)
	if err != nil {
		return nil, err
	}
	s.a.changed()
	at := s.a.attachment(m)
	return &at, nil
}

// AttachData attaches bytes given in base64: pasted or dropped into the
// editor, which inserts the returned reference where the cursor is
// (insert false), or picked on the phone, where there is no path to give
// Attach (insert true adds the reference at the end of the body, as Attach).
func (s *ItemService) AttachData(id, name, data string, insert bool) (*Attachment, error) {
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, &model.ValidationError{Field: "data", Msg: "not base64"}
	}
	if strings.TrimSpace(name) == "" {
		name = "pasted" + extFor(http.DetectContentType(b))
	}
	m, err := s.a.c.Items.Attach(s.ctx(), id, name, bytes.NewReader(b), insert)
	if err != nil {
		return nil, err
	}
	s.a.changed()
	at := s.a.attachment(m)
	return &at, nil
}

// ReplaceAttachment puts a new file, data in base64, named name, in place of
// attachment attID: in its item's body and its attachments (an edited
// sketch, decision 0059). It returns the new attachment; a page editing the
// item replaces the old ID in its text too.
func (s *ItemService) ReplaceAttachment(attID, name, data string) (*Attachment, error) {
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, &model.ValidationError{Field: "data", Msg: "not base64"}
	}
	m, err := s.a.c.Items.ReplaceAttachment(s.ctx(), attID, name, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	s.a.changed()
	at := s.a.attachment(m)
	return &at, nil
}

// extFor is a file extension for a sniffed media type.
func extFor(mt string) string {
	switch strings.SplitN(mt, ";", 2)[0] {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "application/pdf":
		return ".pdf"
	case "text/plain":
		return ".txt"
	}
	return ".bin"
}

// RemoveAttachment deletes an attachment and takes its references out of its
// item's text (decision 0127). A page editing the item takes them out of the
// text being edited too, with WithoutAttachment.
func (s *ItemService) RemoveAttachment(attID string) error {
	if err := s.a.c.Items.RemoveAttachment(s.ctx(), attID, true); err != nil {
		return err
	}
	s.a.changed()
	return nil
}

// WithoutAttachment is an editor's text without its references to
// attachment attID, as RemoveAttachment changes the saved one.
func (s *ItemService) WithoutAttachment(text, attID string) string {
	return s.a.render.RemoveAttachmentRefs(text, attID)
}

// FileView is one attachment shown on its own, in the window an attachment
// pops out into (decision 0063).
type FileView struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	MIME     string `json:"mime"`
	// Viewer is the kind of viewer that shows it (core/render's Kinds), or
	// "file" when the app has none: then only its default program shows it.
	Viewer string `json:"viewer"`
	// HTML is the file's shortcode rendered as in a body: the viewer's
	// placeholder, which the page mounts the viewer into.
	HTML string `json:"html"`
}

// FileView renders an attachment as the shortcode {{< attachment <id> >}}
// would in a body, so the viewer is the one the text shows; height=100% lets
// the viewer fill the window rather than keep its height in the text.
func (s *ItemService) FileView(attID string) (*FileView, error) {
	m, err := s.a.c.DB.Attachment(s.ctx(), attID)
	if err != nil {
		return nil, err
	}
	html, err := s.a.renderBody("{{< attachment " + m.ID + " height=100% >}}\n")
	if err != nil {
		return nil, err
	}
	return &FileView{ID: m.ID, Filename: m.Filename, MIME: m.MIME, Viewer: render.KindOfFile(m.MIME, m.Filename), HTML: html}, nil
}

// OpenAttachment opens the file in its default program, downloading it
// first when needed.
func (s *ItemService) OpenAttachment(attID string) error {
	if !s.a.opts.Platform.OpenFiles {
		return ErrNotOnPlatform
	}
	ctx, cancel := context.WithTimeout(s.ctx(), fetchTimeout)
	defer cancel()
	m, path, err := s.a.attachmentFile(ctx, attID)
	if err != nil {
		return err
	}
	// A copy under its own name, so the program knows the file type.
	named := filepath.Join(s.a.c.Cfg.Paths.StateDir, "open", m.ID, m.Filename)
	if _, err := os.Stat(named); errors.Is(err, fs.ErrNotExist) {
		if err := copyFile(path, named, 0o600); err != nil {
			return err
		}
	}
	return s.a.openFile(named)
}

// SaveAttachment copies the file to dest (from a save dialog).
func (s *ItemService) SaveAttachment(attID, dest string) error {
	ctx, cancel := context.WithTimeout(s.ctx(), fetchTimeout)
	defer cancel()
	_, path, err := s.a.attachmentFile(ctx, attID)
	if err != nil {
		return err
	}
	return copyFile(path, dest, 0o644)
}

// fetchTimeout bounds a download of one attachment file.
const fetchTimeout = 2 * time.Minute

// Errors of attachmentFile, worded for the user.
var (
	errFileNotPaired   = errors.New("this file is not on this device, and the device is not paired with a server")
	errFileNotOnServer = errors.New("the server does not have this file yet: sync the device that attached it")
)

// attachmentFile returns a live attachment and the path of its file on
// this device, downloading it when needed.
func (a *App) attachmentFile(ctx context.Context, attID string) (*model.Attachment, string, error) {
	m, err := a.c.DB.Attachment(ctx, attID)
	if err != nil {
		return nil, "", err
	}
	path := a.c.Blobs.Path(m.SHA256)
	if ok, err := a.c.Blobs.Has(m.SHA256); err != nil || ok {
		return m, path, err
	}
	sess, err := a.c.Session(ctx, a.auth)
	if notPaired(err) {
		return nil, "", a.fail(errFileNotPaired, "attachments.err.not_paired")
	}
	if err != nil {
		return nil, "", err
	}
	err = a.c.Fetch(ctx, sess, m.SHA256)
	if errors.Is(err, lsync.ErrNoBlob) {
		return nil, "", a.fail(errFileNotOnServer, "attachments.err.not_on_server")
	}
	if err != nil {
		return nil, "", fmt.Errorf("download %s: %w", m.Filename, err)
	}
	return m, path, nil
}

func (a *App) openFile(path string) error {
	if !a.opts.Platform.OpenFiles {
		return ErrNotOnPlatform
	}
	if a.opts.OpenFile != nil {
		return a.opts.OpenFile(path)
	}
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", path)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	default:
		c = exec.Command("xdg-open", path)
	}
	if err := c.Start(); err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	return c.Process.Release()
}

func copyFile(src, dst string, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// inlineTypes are the only files the app shows itself. A file served from
// the app's origin could otherwise run scripts with the app's rights (an
// SVG or HTML file can hold one), so everything else is a download. Audio
// and video play in the shortcode viewers (decision 0037); media cannot run
// script.
var inlineTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true,
	"application/pdf": true,
	"audio/mpeg":      true, "audio/mp4": true, "audio/aac": true, "audio/ogg": true, "audio/opus": true, "audio/wav": true,
	"audio/x-wav": true, "audio/flac": true, "audio/webm": true,
	"video/mp4": true, "video/webm": true, "video/ogg": true, "video/quicktime": true}

// inlineType is the media type to serve a file inline with, or "".
func inlineType(m string) string {
	mt, _, err := mime.ParseMediaType(m)
	if err != nil || !inlineTypes[mt] {
		return ""
	}
	return mt
}

// AttachmentHandler serves GET /attachment/<id> for rendered bodies and the
// item view. Safe types are shown inline; any other file is sent as a
// download. No response may run script: a sandbox CSP and nosniff on all.
func (a *App) AttachmentHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; style-src 'unsafe-inline'")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/attachment/")
		if !model.IsID(id) {
			http.Error(w, "no such attachment", http.StatusNotFound)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), fetchTimeout)
		defer cancel()
		m, path, err := a.attachmentFile(ctx, id)
		switch {
		case errors.Is(err, store.ErrNotFound):
			http.Error(w, "no such attachment", http.StatusNotFound)
			return
		case errors.Is(err, errFileNotPaired), errors.Is(err, errFileNotOnServer):
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		case err != nil:
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		f, err := os.Open(path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer f.Close()
		if mt := inlineType(m.MIME); mt != "" {
			w.Header().Set("Content-Type", mt)
			w.Header().Set("Content-Disposition", "inline; filename*=UTF-8''"+url.PathEscape(m.Filename))
		} else {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(m.Filename))
		}
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		http.ServeContent(w, r, "", m.Created.Time, f)
	})
}

// NewBoard creates a whiteboard (a note marked board: true, decision 0089)
// titled title in notebook ("" = the default one).
func (s *ItemService) NewBoard(title, notebook string) (*Item, error) {
	ctx := s.ctx()
	it, err := s.a.c.Items.NewBoard(ctx, title, notebook)
	if err != nil {
		return nil, err
	}
	s.a.changed()
	return s.item(ctx, it), nil
}

// BoardPicture returns a whiteboard's picture (board.svg), or nil before
// its first save.
func (s *ItemService) BoardPicture(id string) (*Attachment, error) {
	m, err := s.a.c.Items.BoardPicture(s.ctx(), id)
	if err != nil || m == nil {
		return nil, err
	}
	at := s.a.attachment(m)
	return &at, nil
}

// SaveBoard stores data, the board's SVG in base64, as the picture of
// whiteboard id: in place of the one before, or at the top of its body the
// first time. text is the words written on the board, one per line, which
// search and the list's filter find it by (decision 0108).
func (s *ItemService) SaveBoard(id, data, text string) (*Attachment, error) {
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, &model.ValidationError{Field: "data", Msg: "not base64"}
	}
	m, err := s.a.c.Items.SaveBoard(s.ctx(), id, b, text)
	if err != nil {
		return nil, err
	}
	s.a.changed()
	at := s.a.attachment(m)
	return &at, nil
}
