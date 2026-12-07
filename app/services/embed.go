package services

import (
	"context"
	"os"

	"life/core/sheet"
)

// Viewers of attachment shortcodes (decision 0037) that need Go: the app
// shows images, audio, video, text and PDF from /attachment/<id> itself.

// Sheet reads one sheet (name "" = the first) of a CSV or XLSX attachment,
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
	return sheet.Read(data, m.MIME, name, sheet.Limits{})
}
