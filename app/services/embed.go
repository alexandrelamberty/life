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
	return sheet.Read(data, sheet.MediaType(m.MIME, m.Filename), name, sheet.Limits{})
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
	d, err := office.Read(data, m.MIME, m.Filename)
	if err != nil {
		return nil, err
	}
	d.HTML = s.a.render.SanitizeDocument(d.HTML)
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
	html, err := s.a.render.Rendered(kind, string(data), s.a.renderOptions())
	return &Rendered{HTML: html}, err
}
