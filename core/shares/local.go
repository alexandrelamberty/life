package shares

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// localFS is a folder on this machine: another disk, or a share the system
// mounted.
type localFS struct{ root string }

func openLocal(root string) (FS, error) {
	fi, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("folder %s: %w", root, err)
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("%w: %s is not a folder", ErrInvalid, root)
	}
	return &localFS{root: root}, nil
}

func (l *localFS) abs(p string) (string, error) {
	c, err := Clean(p)
	if err != nil {
		return "", err
	}
	return filepath.Join(l.root, filepath.FromSlash(c)), nil
}

func entryOf(fi os.FileInfo) Entry {
	e := Entry{Name: fi.Name(), Dir: fi.IsDir(), Modified: fi.ModTime().UTC()}
	if !e.Dir {
		e.Size = fi.Size()
	}
	return e
}

func (l *localFS) List(_ context.Context, dir string) ([]Entry, error) {
	a, err := l.abs(dir)
	if err != nil {
		return nil, err
	}
	ents, err := os.ReadDir(a)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(ents))
	for _, e := range ents {
		fi, err := e.Info()
		if err != nil {
			continue // removed meanwhile
		}
		out = append(out, entryOf(fi))
	}
	sortEntries(out)
	return out, nil
}

func (l *localFS) Stat(_ context.Context, p string) (Entry, error) {
	a, err := l.abs(p)
	if err != nil {
		return Entry{}, err
	}
	fi, err := os.Stat(a)
	if err != nil {
		return Entry{}, err
	}
	return entryOf(fi), nil
}

func (l *localFS) Open(_ context.Context, p string) (io.ReadCloser, error) {
	a, err := l.abs(p)
	if err != nil {
		return nil, err
	}
	return os.Open(a)
}

func (l *localFS) Write(_ context.Context, p string, r io.Reader, _ int64) error {
	a, err := l.abs(p)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(a), ".write-*")
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), a)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

func (l *localFS) Mkdir(_ context.Context, p string) error {
	a, err := l.abs(p)
	if err != nil {
		return err
	}
	return os.MkdirAll(a, 0o700)
}

func (l *localFS) Remove(_ context.Context, p string) error {
	a, err := l.abs(p)
	if err != nil {
		return err
	}
	return os.Remove(a)
}

func (l *localFS) Rename(_ context.Context, from, to string) error {
	a, err := l.abs(from)
	if err != nil {
		return err
	}
	b, err := l.abs(to)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(b); err == nil {
		return fmt.Errorf("rename %s: %s exists", from, to)
	}
	return os.Rename(a, b)
}

func (l *localFS) Close() error { return nil }
