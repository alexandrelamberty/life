// Package exportfmt writes and reads the export archive (section 10,
// decision 0009): one readable folder with every item as Life Markdown, every
// DAV object byte for byte, and a manifest. Export is one-way; import is
// explicit and never overwrites.
package exportfmt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"life/core/blobs"
	"life/core/doc"
	"life/core/model"
	"life/core/store"
)

// Format is the archive format version written by this build. Importers
// support every earlier format. Format 2 added attachments/ (decision 0032).
const Format = 2

// Manifest is manifest.json.
type Manifest struct {
	Format      int            `json:"format"`
	ExportedAt  string         `json:"exported_at"`  // the only field that differs between two exports of the same data
	ServerEpoch string         `json:"server_epoch"` // "" before the first sync
	Cursor      int64          `json:"cursor"`
	Counts      map[string]int `json:"counts"`
	// MissingFiles lists attachment files the export could not include:
	// not on this device and not downloadable. Their rows are exported.
	MissingFiles []string `json:"missing_files,omitempty"`
}

// Files gives the export access to attachment bytes. The zero value
// exports attachment rows without their files.
type Files struct {
	Blobs *blobs.Store
	// Fetch downloads a missing file into Blobs (a client with a server);
	// nil = only files already here are exported.
	Fetch func(ctx context.Context, sum string) error
}

// attachmentsDir holds attachments.json and the files, named by SHA-256.
const (
	attachmentsDir  = "attachments"
	attachmentsJSON = "attachments.json"
)

const manifestName = "manifest.json"

// ErrNotExportDir means the target directory holds other files.
var ErrNotExportDir = errors.New("directory is not empty and holds no previous export (no manifest.json)")

// Export writes a full export of db to dir (`life export`). dir must be
// missing, empty, or a previous export, whose content (except .git) is
// replaced.
func Export(ctx context.Context, db *store.DB, dir string, now time.Time, files Files) (*Manifest, error) {
	if err := prepareDir(dir); err != nil {
		return nil, err
	}
	m := &Manifest{Format: Format, ExportedAt: model.FormatTime(now), Counts: map[string]int{}}
	m.ServerEpoch, m.Cursor = syncState(ctx, db)

	cols, err := db.Collections(ctx, "")
	if err != nil {
		return nil, err
	}
	slugs := map[string]string{}
	for _, c := range cols {
		slugs[c.ID] = c.Slug
		if err := writeJSON(filepath.Join(dir, kindDir(c.Kind), c.Slug, "collection.json"), c); err != nil {
			return nil, err
		}
		m.Counts[kindDir(c.Kind)]++
	}

	items, err := db.Items(ctx, store.ItemFilter{Archived: store.ArchivedInclude, Sort: "created"})
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		b, err := doc.Render(it, slugs[it.CollectionID], doc.Options{Location: time.UTC})
		if err != nil {
			return nil, err
		}
		if err := writeFile(filepath.Join(dir, filepath.FromSlash(ItemPath(it))), b); err != nil {
			return nil, err
		}
		m.Counts["items"]++
	}

	n, err := exportDav(ctx, db, dir, cols)
	if err != nil {
		return nil, err
	}
	m.Counts["dav_objects"] = n
	if err := exportAttachments(ctx, db, dir, files, m); err != nil {
		return nil, err
	}
	return m, writeJSON(filepath.Join(dir, manifestName), m)
}

// exportAttachments writes attachments/attachments.json (the live rows) and
// each file once, as attachments/<sha256>.
func exportAttachments(ctx context.Context, db *store.DB, dir string, files Files, m *Manifest) error {
	as, err := db.Attachments(ctx)
	if err != nil || len(as) == 0 {
		return err
	}
	slices.SortFunc(as, func(a, b *model.Attachment) int { return strings.Compare(a.ID, b.ID) })
	if err := writeJSON(filepath.Join(dir, attachmentsDir, attachmentsJSON), as); err != nil {
		return err
	}
	m.Counts["attachments"] = len(as)
	done := map[string]bool{}
	for _, a := range as {
		if done[a.SHA256] {
			continue
		}
		done[a.SHA256] = true
		if err := copyFile(ctx, files, a.SHA256, filepath.Join(dir, attachmentsDir, a.SHA256)); err != nil {
			if !errors.Is(err, blobs.ErrNotFound) {
				return fmt.Errorf("attachment %s (%s): %w", a.ID, a.Filename, err)
			}
			m.MissingFiles = append(m.MissingFiles, a.SHA256)
		}
	}
	return nil
}

// Copy copies the stored file sum to dst, downloading it first when it is
// missing and f can. blobs.ErrNotFound: not available.
func (f Files) Copy(ctx context.Context, sum, dst string) error { return copyFile(ctx, f, sum, dst) }

// copyFile copies a stored file to dst, fetching it first when it is
// missing and files can. blobs.ErrNotFound: not available.
func copyFile(ctx context.Context, files Files, sum, dst string) error {
	if files.Blobs == nil {
		return blobs.ErrNotFound
	}
	f, err := files.Blobs.Open(sum)
	if errors.Is(err, blobs.ErrNotFound) && files.Fetch != nil {
		if ferr := files.Fetch(ctx, sum); ferr != nil {
			return fmt.Errorf("%w (download: %v)", blobs.ErrNotFound, ferr)
		}
		f, err = files.Blobs.Open(sum)
	}
	if err != nil {
		return err
	}
	defer f.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, f); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// ItemPath is the archive path of an item: items/<type>/<yyyy>/<id>--<slug>.md.
func ItemPath(it *model.Item) string {
	return path.Join("items", string(it.Type), it.Created.UTC().Format("2006"), it.ID+"--"+doc.Slug(it.DisplayTitle())+".md")
}

func kindDir(k model.CollectionKind) string { return string(k) + "s" }

// exportDav writes DAV objects byte for byte (D2) as <kind>s/<slug>/<href>.
func exportDav(ctx context.Context, db *store.DB, dir string, cols []*model.Collection) (int, error) {
	byID := map[string]*model.Collection{}
	for _, c := range cols {
		byID[c.ID] = c
	}
	rows, err := db.QueryContext(ctx, `SELECT collection_id, href, raw FROM dav_objects WHERE deleted = 0 ORDER BY collection_id, href`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var cid, href, raw string
		if err := rows.Scan(&cid, &href, &raw); err != nil {
			return 0, err
		}
		c, ok := byID[cid]
		if !ok {
			continue // object in a deleted collection
		}
		if href == "" || href != filepath.Base(href) || href == "." || href == ".." || href == manifestName || href == "collection.json" {
			return 0, fmt.Errorf("export: unsafe DAV href %q in %s", href, c.Slug)
		}
		if err := writeFile(filepath.Join(dir, kindDir(c.Kind), c.Slug, href), []byte(raw)); err != nil {
			return 0, err
		}
		n++
	}
	return n, rows.Err()
}

// syncState is the epoch and cursor of a client, or of a server its epoch
// and latest rev (`lifed export`).
func syncState(ctx context.Context, db *store.DB) (epoch string, cursor int64) {
	if db.Role() == store.RoleServer {
		epoch, _ = db.Epoch(ctx)
		db.QueryRowContext(ctx, `SELECT coalesce(max(rev), 0) FROM changes`).Scan(&cursor)
		return epoch, cursor
	}
	var v string
	if err := db.QueryRowContext(ctx, `SELECT value FROM sync_state WHERE key = 'server_epoch'`).Scan(&v); err == nil {
		epoch = v
	}
	if err := db.QueryRowContext(ctx, `SELECT value FROM sync_state WHERE key = 'cursor'`).Scan(&v); err == nil {
		fmt.Sscan(v, &cursor)
	}
	return epoch, cursor
}

// prepareDir makes dir ready for a fresh export.
func prepareDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return os.MkdirAll(dir, 0o700)
	}
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	if _, err := os.Stat(filepath.Join(dir, manifestName)); err != nil {
		hasOnlyGit := len(entries) == 1 && entries[0].Name() == ".git"
		if !hasOnlyGit {
			return fmt.Errorf("%s: %w", dir, ErrNotExportDir)
		}
	}
	for _, e := range entries {
		if e.Name() == ".git" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func writeJSON(p string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(p, append(b, '\n'))
}

func writeFile(p string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

// relPath returns p relative to dir with forward slashes, for reports.
func relPath(dir, p string) string {
	r, err := filepath.Rel(dir, p)
	if err != nil {
		return p
	}
	return strings.ReplaceAll(r, string(filepath.Separator), "/")
}
