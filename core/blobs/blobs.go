// Package blobs stores attachment bytes on disk, content-addressed by
// SHA-256 (section 13): the file for digest abcd… is <dir>/ab/cd/abcd….
// The server and every client use the same layout. A file appears under its
// name only once it is complete and its digest checked: Put writes to a
// temporary file and renames it into place.
package blobs

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"life/core/model"
)

var (
	// ErrNotFound: no file with that digest.
	ErrNotFound = errors.New("blob not found")
	// ErrTooLarge: the bytes exceed the store's limit.
	ErrTooLarge = errors.New("blob too large")
)

// MismatchError: the bytes do not hash to the digest they were sent as.
type MismatchError struct{ Want, Got string }

func (e *MismatchError) Error() string {
	return fmt.Sprintf("blob digest mismatch: want %s, got %s", e.Want, e.Got)
}

// tmpDir holds files being written; Walk skips it.
const tmpDir = "tmp"

// Store is a folder of content-addressed files.
type Store struct {
	dir   string
	limit int64
}

// New returns the store in dir, created on the first Put. limit is the
// largest file accepted; 0 means model.MaxBlobSize.
func New(dir string, limit int64) *Store {
	if limit <= 0 {
		limit = model.MaxBlobSize
	}
	return &Store{dir: dir, limit: limit}
}

// Dir is the store's folder.
func (s *Store) Dir() string { return s.dir }

// Limit is the largest file the store accepts.
func (s *Store) Limit() int64 { return s.limit }

// Path is where the file with digest sum lives (whether or not it exists).
func (s *Store) Path(sum string) string {
	return filepath.Join(s.dir, sum[:2], sum[2:4], sum)
}

func checkSum(sum string) error {
	if !model.IsSHA256(sum) {
		return fmt.Errorf("blobs: %q is not a lower-case hex SHA-256", sum)
	}
	return nil
}

// Has reports whether the file with digest sum is stored.
func (s *Store) Has(sum string) (bool, error) {
	if err := checkSum(sum); err != nil {
		return false, err
	}
	_, err := os.Stat(s.Path(sum))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Open opens the file with digest sum for reading, or returns ErrNotFound.
func (s *Store) Open(sum string) (*os.File, error) {
	if err := checkSum(sum); err != nil {
		return nil, err
	}
	f, err := os.Open(s.Path(sum))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return f, err
}

// Put stores the bytes read from r and returns their digest and size. When
// want is not empty, the bytes must hash to it (*MismatchError otherwise).
// More than the limit is ErrTooLarge. Nothing is left behind on failure, and
// storing a file that is already there is not an error.
func (s *Store) Put(r io.Reader, want string) (sum string, size int64, err error) {
	if want != "" {
		if err := checkSum(want); err != nil {
			return "", 0, err
		}
	}
	tmp := filepath.Join(s.dir, tmpDir)
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return "", 0, err
	}
	f, err := os.CreateTemp(tmp, "put-*")
	if err != nil {
		return "", 0, err
	}
	done := false
	defer func() {
		if !done {
			f.Close()
			os.Remove(f.Name())
		}
	}()
	h := sha256.New()
	size, err = io.Copy(io.MultiWriter(f, h), io.LimitReader(r, s.limit+1))
	if err != nil {
		return "", 0, err
	}
	if size > s.limit {
		return "", 0, fmt.Errorf("%w: more than %d bytes", ErrTooLarge, s.limit)
	}
	sum = hex.EncodeToString(h.Sum(nil))
	if want != "" && sum != want {
		return "", 0, &MismatchError{Want: want, Got: sum}
	}
	if err := f.Sync(); err != nil {
		return "", 0, err
	}
	if err := f.Close(); err != nil {
		return "", 0, err
	}
	dst := s.Path(sum)
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return "", 0, err
	}
	if err := os.Rename(f.Name(), dst); err != nil {
		// Windows will not rename over an existing file; another writer of
		// the same bytes got there first, which is just as good.
		if ok, _ := s.Has(sum); !ok {
			return "", 0, err
		}
		os.Remove(f.Name())
	}
	done = true
	return sum, size, nil
}

// Remove deletes the file with digest sum; a missing file is not an error.
func (s *Store) Remove(sum string) error {
	if err := checkSum(sum); err != nil {
		return err
	}
	err := os.Remove(s.Path(sum))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Verify hashes the stored file again: ErrNotFound when it is missing,
// *MismatchError when its bytes changed on disk.
func (s *Store) Verify(sum string) error {
	f, err := s.Open(sum)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sum {
		return &MismatchError{Want: sum, Got: got}
	}
	return nil
}

// Info describes a stored file.
type Info struct {
	SHA256  string
	Size    int64
	ModTime time.Time
}

// Walk calls fn for every stored file, in no particular order. Files that
// are not named by a digest in the right folder are skipped. A missing
// store folder is empty.
func (s *Store) Walk(fn func(Info) error) error {
	err := filepath.WalkDir(s.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && path == s.dir {
				return fs.SkipAll
			}
			return err
		}
		if d.IsDir() {
			if path != s.dir && d.Name() == tmpDir && filepath.Dir(path) == s.dir {
				return fs.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !model.IsSHA256(name) || path != s.Path(name) {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		return fn(Info{SHA256: name, Size: fi.Size(), ModTime: fi.ModTime()})
	})
	return err
}

// CleanTemp removes temporary files older than age, left by writers that
// crashed.
func (s *Store) CleanTemp(age time.Duration, now time.Time) error {
	entries, err := os.ReadDir(filepath.Join(s.dir, tmpDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		fi, err := e.Info()
		if err != nil {
			continue
		}
		if now.Sub(fi.ModTime()) > age {
			if err := os.Remove(filepath.Join(s.dir, tmpDir, e.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}

// Sum returns the SHA-256 digest of b in lower-case hex.
func Sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Touch marks a stored file as just written, so the cleanup of unused files gives it a
// full grace period again: a client that uploads bytes the store already
// has is about to push a row that names them.
func (s *Store) Touch(sum string, now time.Time) error {
	if err := checkSum(sum); err != nil {
		return err
	}
	err := os.Chtimes(s.Path(sum), now, now)
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	return err
}

// Unused lists the stored files that no row names (inUse) and that were
// written more than grace ago; the grace covers a file whose row has not
// been written yet.
func (s *Store) Unused(inUse map[string]bool, grace time.Duration, now time.Time) ([]string, error) {
	var stale []string
	err := s.Walk(func(i Info) error {
		if !inUse[i.SHA256] && now.Sub(i.ModTime) > grace {
			stale = append(stale, i.SHA256)
		}
		return nil
	})
	return stale, err
}

// RemoveUnused deletes the files Unused lists, and temporary files older
// than grace, and returns how many it removed. It is for a store whose rows
// nobody writes meanwhile (backups); a live database's files go through
// core/attachfiles.
func (s *Store) RemoveUnused(inUse map[string]bool, grace time.Duration, now time.Time) (int, error) {
	stale, err := s.Unused(inUse, grace, now)
	if err != nil {
		return 0, err
	}
	for _, sum := range stale {
		if err := s.Remove(sum); err != nil {
			return 0, err
		}
	}
	return len(stale), s.CleanTemp(grace, now)
}
