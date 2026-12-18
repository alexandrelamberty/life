package bookmarks

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ReadFile reads a bookmarks file of any kind Life knows: a Firefox
// places.sqlite, a Chromium Bookmarks file or a Netscape HTML file, told
// apart by their first bytes.
func ReadFile(ctx context.Context, path string) ([]Bookmark, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, 16)
	n, _ := f.Read(head)
	head = head[:n]
	switch {
	case bytes.HasPrefix(head, []byte("SQLite format 3\x00")):
		f.Close()
		return ReadFirefox(ctx, path)
	case bytes.HasPrefix(bytes.TrimLeft(head, " \t\r\n\ufeff"), []byte("{")):
		if _, err := f.Seek(0, 0); err != nil {
			return nil, err
		}
		return ReadChromium(f)
	default:
		if _, err := f.Seek(0, 0); err != nil {
			return nil, err
		}
		if ext := strings.ToLower(filepath.Ext(path)); ext != ".html" && ext != ".htm" && !bytes.Contains(bytes.ToUpper(head), []byte("<!DOCTYPE")) {
			return nil, fmt.Errorf("bookmarks: %s is not a bookmarks file (places.sqlite, Bookmarks or .html)", path)
		}
		return ReadHTML(f)
	}
}

// ReadProfile reads the bookmarks of a browser profile.
func ReadProfile(ctx context.Context, p Profile) ([]Bookmark, error) {
	if p.Browser.Family == FamilyFirefox {
		return ReadFirefox(ctx, p.File)
	}
	f, err := os.Open(p.File)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ReadChromium(f)
}
