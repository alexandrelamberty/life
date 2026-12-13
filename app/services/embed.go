package services

import (
	"context"
	"os"

	"life/core/office"
	"life/core/render"
	"life/core/sheet"
)

// Viewers of attachment shortcodes (decision 0037) that need Go: the app
// shows images, audio, video, text and PDF from /attachment/<id> itself.

// Sheet reads one sheet (name "" = the first) of a CSV, XLSX or ODS attachment,
// at most 500 rows of 50 columns, downloading the file first when needed.
func (s *ItemService) Sheet(attID, name string) (*sheet.Book, error) {
	ctx, cancel := context.WithTimeout(s.ctx(), fetchTimeout)
	defer cancel()
	m, path, err := s.a.attachmentFile(ctx, attID)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return readSheet(data, m.MIME, m.Filename, name)
}

// readSheet reads one sheet of a file's bytes: an attachment's or a share's.
func readSheet(data []byte, mt, filename, name string) (*sheet.Book, error) {
	return sheet.Read(data, sheet.MediaType(mt, filename), name, sheet.Limits{})
}

// Document reads a DOCX or ODT attachment as sanitised HTML (decision
// 0057), downloading the file first when needed.
func (s *ItemService) Document(attID string) (*office.Document, error) {
	ctx, cancel := context.WithTimeout(s.ctx(), fetchTimeout)
	defer cancel()
	m, path, err := s.a.attachmentFile(ctx, attID)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return s.a.readDocument(data, m.MIME, m.Filename)
}

// readDocument reads a DOCX or ODT file's bytes as sanitised HTML.
func (a *App) readDocument(data []byte, mt, filename string) (*office.Document, error) {
	d, err := office.Read(data, mt, filename)
	if err != nil {
		return nil, err
	}
	d.HTML = a.render.SanitizeDocument(d.HTML)
	return d, nil
}

// RenderFile renders an attached Markdown, HTML or SVG file (decision 0058)
// to sanitised HTML: Markdown as a body of its own, HTML sanitised, SVG as
// an image. The file is downloaded first when needed; at most 1 MB.
func (s *ItemService) RenderFile(attID string) (*Rendered, error) {
	ctx, cancel := context.WithTimeout(s.ctx(), fetchTimeout)
	defer cancel()
	m, path, err := s.a.attachmentFile(ctx, attID)
	if err != nil {
		return nil, err
	}
	kind := render.RenderFileKind(m.MIME, m.Filename)
	if kind == "" {
		return nil, render.ErrNotRendered
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return s.a.renderedFile(kind, data)
}

// renderedFile renders a Markdown, HTML or SVG file's bytes.
func (a *App) renderedFile(kind string, data []byte) (*Rendered, error) {
	html, err := a.render.Rendered(kind, string(data), a.renderOptions())
	return &Rendered{HTML: html}, err
}
