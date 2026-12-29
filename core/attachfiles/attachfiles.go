// Package attachfiles removes attachment files nothing needs any more
// (decision 0144): deleting an attachment deletes its bytes, on the device
// that deleted it, on the others when the delete reaches them, and on the
// server. Every removal is decided and done inside a write transaction, so
// no other program can add a row for the same content in between.
package attachfiles

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"life/core/blobs"
	"life/core/model"
	"life/core/store"
)

// OpenDirName is the folder in the state directory that holds the copies
// made to open attachments in other programs: <id>/<file name>.
const OpenDirName = "open"

// Files are the attachment files of one database.
type Files struct {
	DB      *store.DB
	Blobs   *blobs.Store
	OpenDir string // copies opened in other programs, one folder per attachment ID; "" = none
}

// Drop removes the bytes of a deleted attachment, and the copy made to open
// it. It keeps them while a live attachment has the same content or (on a
// client) an unsent change needs them.
func (f Files) Drop(ctx context.Context, a *model.Attachment) error {
	live, err := f.live(ctx, a.ID)
	if err != nil || live {
		return err
	}
	err = f.dropCopy(a.ID)
	if f.Blobs == nil {
		return err
	}
	_, uerr := f.DB.WhileBlobUnused(ctx, a.SHA256, func() error { return f.Blobs.Remove(a.SHA256) })
	return errors.Join(err, uerr)
}

// Sweep removes every file no attachment needs that is older than grace,
// and the opened copies of attachments that are gone: what a crash, a file
// in use or an earlier version left. The grace covers a file whose row is
// about to be written. It returns how many stored files it removed.
func (f Files) Sweep(ctx context.Context, grace time.Duration, now time.Time) (int, error) {
	n := 0
	if f.Blobs != nil {
		refs, err := f.DB.BlobRefs(ctx)
		if err != nil {
			return 0, err
		}
		stale, err := f.Blobs.Unused(refs, grace, now)
		if err != nil {
			return 0, err
		}
		for _, sum := range stale {
			gone, err := f.DB.WhileBlobUnused(ctx, sum, func() error {
				// Written again since the listing: its row is on the way.
				fi, err := os.Stat(f.Blobs.Path(sum))
				if errors.Is(err, fs.ErrNotExist) || (err == nil && now.Sub(fi.ModTime()) <= grace) {
					return errKeep
				}
				if err != nil {
					return err
				}
				return f.Blobs.Remove(sum)
			})
			if errors.Is(err, errKeep) {
				continue
			}
			if err != nil {
				return n, err
			}
			if gone {
				n++
			}
		}
		if err := f.Blobs.CleanTemp(grace, now); err != nil {
			return n, err
		}
	}
	if f.OpenDir == "" {
		return n, nil
	}
	dirs, err := os.ReadDir(f.OpenDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return n, err
	}
	for _, d := range dirs {
		if !d.IsDir() || !model.IsID(d.Name()) {
			continue
		}
		if live, err := f.live(ctx, d.Name()); err != nil {
			return n, err
		} else if live {
			continue
		}
		if err := f.dropCopy(d.Name()); err != nil {
			return n, err
		}
	}
	return n, nil
}

var errKeep = errors.New("keep the file")

func (f Files) live(ctx context.Context, id string) (bool, error) {
	_, err := f.DB.Attachment(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (f Files) dropCopy(id string) error {
	if f.OpenDir == "" || !model.IsID(id) {
		return nil
	}
	return os.RemoveAll(filepath.Join(f.OpenDir, id))
}
