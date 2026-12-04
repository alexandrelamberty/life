package sync

import (
	"errors"
	"os"
	"path/filepath"
)

// ErrLocked: another process (a second `life`, or the desktop app) is
// syncing this database right now (section 12, "Desktop specifics").
var ErrLocked = errors.New("another process is syncing this database")

// Lock is an exclusive lock on a file next to the database. The operating
// system releases it when the process exits, so a crash never leaves it held.
type Lock struct{ f *os.File }

// TryLock takes the lock at path without waiting, or returns ErrLocked.
func TryLock(path string) (*Lock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		f.Close()
		return nil, err
	}
	return &Lock{f: f}, nil
}

// Unlock releases the lock.
func (l *Lock) Unlock() error {
	if l == nil || l.f == nil {
		return nil
	}
	unlockFile(l.f)
	err := l.f.Close()
	l.f = nil
	return err
}
