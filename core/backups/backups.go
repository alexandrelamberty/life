// Package backups is the backup folder shared by lifed and the clients
// (decisions 0072, 0074). A backup is a folder in the backup directory,
// named by its UTC time:
//
//	<dir>/20261213T030000Z/<db>           the database (VACUUM INTO), checked
//	<dir>/20261213T030000Z/<config>       the configuration file, when there is one
//	<dir>/20261213T030000Z/blobs.txt      the attachment files it names, one SHA-256 a line
//	<dir>/20261213T030000Z/manifest.json  what it holds (Info)
//	<dir>/blobs/                          the attachment files, shared by every backup
//
// Attachment files are content-addressed, so a backup copies only the files
// that no earlier backup has. A backup is written as <name>.partial and
// renamed when complete. The server's database is lifed.db with lifed.toml,
// a client's life.db with config.toml (Layout).
package backups

import (
	"archive/tar"
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"life/core/blobs"
	"life/core/store"
	"life/core/syncapi"
	"life/internal/buildinfo"
)

// Info describes one backup: its manifest.json.
type Info = syncapi.BackupInfo

// Layout names the files of a backup folder.
type Layout struct {
	DB     string // the database
	Config string // the configuration file
}

// The layouts of the server's and the clients' backups.
var (
	ServerLayout = Layout{DB: "lifed.db", Config: "lifed.toml"}
	ClientLayout = Layout{DB: "life.db", Config: "config.toml"}
)

// DefaultKeepDays is how many days of backups are kept unless set.
const DefaultKeepDays = 14

const (
	nameLayout = "20060102T150405Z"
	partial    = ".partial"
)

// ValidName reports whether name is a backup's name (its UTC time).
func ValidName(name string) bool {
	_, err := time.Parse(nameLayout, name)
	return err == nil && !strings.ContainsAny(name, `/\`)
}

// ErrSettings: a backup setting is not valid.
var ErrSettings = errors.New("backup settings")

// CheckSettings checks a backup directory (absolute, not inside any of
// within), a daily time (HH:MM or "") and the days kept (1 to 3650), and
// returns the cleaned directory and time. Errors wrap ErrSettings.
func CheckSettings(dir, at string, keepDays int, within ...string) (string, string, error) {
	dir = strings.TrimSpace(dir)
	if !filepath.IsAbs(dir) {
		return "", "", fmt.Errorf("%w: the directory must be an absolute path, not %q", ErrSettings, dir)
	}
	dir = filepath.Clean(dir)
	for _, w := range within {
		if w != "" && Within(dir, w) {
			return "", "", fmt.Errorf("%w: back up next to the data, not into it: %s", ErrSettings, dir)
		}
	}
	at = strings.TrimSpace(at)
	if at != "" {
		if _, err := time.Parse("15:04", at); err != nil {
			return "", "", fmt.Errorf("%w: the time must be HH:MM, not %q", ErrSettings, at)
		}
	}
	if keepDays < 1 || keepDays > 3650 {
		return "", "", fmt.Errorf("%w: keep backups 1 to 3650 days, not %d", ErrSettings, keepDays)
	}
	return dir, at, nil
}

// Within reports whether path is dir or inside it.
func Within(path, dir string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Due reports whether a scheduled backup should run at now: a time is set,
// it has passed today, and today's backup has not been tried yet.
func Due(at string, lastTry, now time.Time) bool {
	if at == "" {
		return false
	}
	t, err := time.Parse("15:04", at)
	if err != nil {
		return false
	}
	due := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	return !now.Before(due) && lastTry.Before(due)
}

// Options say what Make backs up.
type Options struct {
	DB         *store.DB    // the live database, of either role
	Blobs      *blobs.Store // its attachment files
	Dir        string       // the backup directory
	Layout     Layout
	ConfigFile string // copied in when not ""
	Device     string // a client's name, for Info.Device
	Now        time.Time
	Scheduled  bool
}

// Make writes a backup into o.Dir and returns it. The copy of the database
// is opened and checked (the server's like `lifed check`, a client's with
// SQLite's checks); a copy that fails is not kept. An attachment file the
// live store lacks (an upload on its way; a client's file not downloaded)
// is counted as missing.
func Make(ctx context.Context, o Options) (*Info, error) {
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return nil, err
	}
	now := o.Now.UTC()
	name := now.Format(nameLayout)
	final := filepath.Join(o.Dir, name)
	if _, err := os.Stat(final); err == nil {
		return nil, fmt.Errorf("backup %s already exists; try again in a second", name)
	}
	work := final + partial
	os.RemoveAll(work)
	if err := os.Mkdir(work, 0o700); err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(work)
		}
	}()

	dbPath := filepath.Join(work, o.Layout.DB)
	if err := o.DB.BackupTo(ctx, dbPath); err != nil {
		return nil, err
	}
	info := &Info{Name: name, Created: now, Version: buildinfo.Version, Schedule: o.Scheduled, Device: o.Device}
	refs, err := checkCopy(ctx, dbPath, o.DB.Role(), info)
	if err != nil {
		return nil, err
	}
	if err := copyBlobs(o.Blobs, refs, filepath.Join(o.Dir, "blobs"), work, info); err != nil {
		return nil, err
	}
	if o.ConfigFile != "" {
		err := CopyFile(o.ConfigFile, filepath.Join(work, o.Layout.Config))
		switch {
		case err == nil:
			info.Config = true
		case errors.Is(err, os.ErrNotExist) && o.DB.Role() == store.RoleClient:
			// A client without a config.toml: nothing to keep.
		default:
			return nil, fmt.Errorf("copy %s: %w", o.ConfigFile, err)
		}
	}
	if err := writeJSON(filepath.Join(work, "manifest.json"), info); err != nil {
		return nil, err
	}
	if err := os.Rename(work, final); err != nil {
		return nil, err
	}
	ok = true
	return info, nil
}

// checkCopy opens the copy, checks it and returns the attachment files it
// names.
func checkCopy(ctx context.Context, path string, role store.Role, info *Info) ([]string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	info.DBBytes = fi.Size()
	db, err := store.Open(ctx, path, role)
	if err != nil {
		return nil, fmt.Errorf("the copy does not open: %w", err)
	}
	defer db.Close()
	var rs []store.CheckResult
	if role == store.RoleServer {
		rs, err = db.Check(ctx)
	} else {
		rs, err = db.CheckSQLite(ctx)
	}
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		if !r.OK {
			return nil, fmt.Errorf("the copy fails the %s check (%s)", r.Name, r.Detail)
		}
	}
	if role == store.RoleServer {
		if info.Epoch, err = db.Epoch(ctx); err != nil {
			return nil, err
		}
	}
	in, err := db.BlobRefs(ctx)
	if err != nil {
		return nil, err
	}
	refs := make([]string, 0, len(in))
	for sum := range in {
		refs = append(refs, sum)
	}
	sort.Strings(refs)
	// Opening the copy may have written a WAL beside it: fold it back.
	_, err = db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	return refs, err
}

// copyBlobs copies the attachment files the backup names into the shared
// blob folder, unless an earlier backup has them, and writes blobs.txt.
func copyBlobs(live *blobs.Store, refs []string, blobDir, work string, info *Info) error {
	dst := blobs.New(blobDir, 0)
	var list strings.Builder
	for _, sum := range refs {
		has, err := dst.Has(sum)
		if err != nil {
			return err
		}
		if !has {
			f, err := live.Open(sum)
			if errors.Is(err, blobs.ErrNotFound) {
				info.MissingBlob++
				continue
			}
			if err != nil {
				return err
			}
			_, _, err = dst.Put(f, sum)
			f.Close()
			if err != nil {
				return fmt.Errorf("copy attachment file %s: %w", sum, err)
			}
		}
		if fi, err := os.Stat(dst.Path(sum)); err == nil {
			info.BlobBytes += fi.Size()
		}
		info.Blobs++
		list.WriteString(sum + "\n")
	}
	return os.WriteFile(filepath.Join(work, "blobs.txt"), []byte(list.String()), 0o600)
}

// List returns the backups in dir, newest first; none when dir is missing.
func List(dir string) ([]Info, error) {
	ents, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Info{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Info{}
	for _, e := range ents {
		if !e.IsDir() || !ValidName(e.Name()) {
			continue
		}
		var info Info
		b, err := os.ReadFile(filepath.Join(dir, e.Name(), "manifest.json"))
		if err != nil || json.Unmarshal(b, &info) != nil || info.Name != e.Name() {
			continue // not a backup, or not a complete one
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}

// Find returns the folder of the backup name in dir, or an error wrapping
// os.ErrNotExist.
func Find(dir, name string) (string, *Info, error) {
	if !ValidName(name) {
		return "", nil, fmt.Errorf("no backup %q: %w", name, os.ErrNotExist)
	}
	all, err := List(dir)
	if err != nil {
		return "", nil, err
	}
	for i := range all {
		if all[i].Name == name {
			return filepath.Join(dir, name), &all[i], nil
		}
	}
	return "", nil, fmt.Errorf("no backup %q: %w", name, os.ErrNotExist)
}

// Prune removes the backups in dir older than keepDays (never the newest),
// partial ones older than an hour, and the attachment files no remaining
// backup names. It returns how many backups it removed.
func Prune(dir string, keepDays int, now time.Time) (int, error) {
	all, err := List(dir)
	if err != nil {
		return 0, err
	}
	cut := now.UTC().AddDate(0, 0, -keepDays)
	removed := 0
	keep := map[string]bool{}
	for i, b := range all {
		if i > 0 && b.Created.Before(cut) {
			if err := os.RemoveAll(filepath.Join(dir, b.Name)); err != nil {
				return removed, err
			}
			removed++
			continue
		}
		if err := ReadList(filepath.Join(dir, b.Name, "blobs.txt"), keep); err != nil {
			return removed, err
		}
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), partial) {
			if fi, err := e.Info(); err == nil && now.Sub(fi.ModTime()) > time.Hour {
				os.RemoveAll(filepath.Join(dir, e.Name()))
			}
		}
	}
	bs := blobs.New(filepath.Join(dir, "blobs"), 0)
	if _, err := bs.RemoveUnused(keep, 0, now); err != nil && !errors.Is(err, os.ErrNotExist) {
		return removed, err
	}
	return removed, nil
}

// ReadList adds the sums of a blobs.txt to set; a missing file adds none.
func ReadList(path string, set map[string]bool) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if s := strings.TrimSpace(sc.Text()); s != "" {
			set[s] = true
		}
	}
	return sc.Err()
}

// Source is what a restore reads.
type Source struct {
	Name    string // the backup's name, "" for a database file
	DB      string // its database
	BlobDir string // the attachment files ("" = none: a database file only)
	List    string // its blobs.txt ("" = none)
}

// FolderSource is the backup folder dir.
func FolderSource(dir string, l Layout) Source {
	return Source{Name: filepath.Base(dir), DB: filepath.Join(dir, l.DB), BlobDir: filepath.Join(filepath.Dir(dir), "blobs"),
		List: filepath.Join(dir, "blobs.txt")}
}

// SourceAt is a backup folder or a database file (its attachment files are
// not restored).
func SourceAt(ref string, l Layout) (Source, error) {
	fi, err := os.Stat(ref)
	if err != nil {
		return Source{}, fmt.Errorf("%s: not a backup folder or database file", ref)
	}
	if fi.IsDir() {
		if _, err := os.Stat(filepath.Join(ref, l.DB)); err != nil {
			return Source{}, fmt.Errorf("%s: no %s in this folder", ref, l.DB)
		}
		abs, _ := filepath.Abs(ref)
		return FolderSource(abs, l), nil
	}
	return Source{DB: ref}, nil
}

// Lookup finds what to restore from ref: the name of a backup in dir, a
// backup folder, or a database file.
func Lookup(dir, ref string, l Layout) (Source, error) {
	if ValidName(ref) {
		if d, _, err := Find(dir, ref); err == nil {
			return FolderSource(d, l), nil
		}
	}
	if _, err := os.Stat(ref); err != nil {
		return Source{}, fmt.Errorf("%s: not a backup name, folder or database file", ref)
	}
	return SourceAt(ref, l)
}

// RestoreBlobs copies the attachment files the backup names that live
// lacks into live. It returns how many it copied.
func RestoreBlobs(src Source, live *blobs.Store) (int, error) {
	if src.BlobDir == "" || live == nil {
		return 0, nil
	}
	want := map[string]bool{}
	if err := ReadList(src.List, want); err != nil {
		return 0, err
	}
	from := blobs.New(src.BlobDir, 0)
	n := 0
	for sum := range want {
		if has, err := live.Has(sum); err != nil || has {
			if err != nil {
				return n, err
			}
			continue
		}
		f, err := from.Open(sum)
		if errors.Is(err, blobs.ErrNotFound) {
			continue // the backup lacked it too
		}
		if err != nil {
			return n, err
		}
		_, _, err = live.Put(f, sum)
		f.Close()
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// WriteTar writes the backup name of dir as a tar: <name>/ with its files,
// and blobs/ with the attachment files it names, laid out as in the backup
// directory, so that the unpacked folder <name> can be restored.
func WriteTar(dir, name string, l Layout, w io.Writer) error {
	folder, _, err := Find(dir, name)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(w)
	for _, f := range []string{"manifest.json", l.DB, l.Config, "blobs.txt"} {
		if err := addFile(tw, filepath.Join(folder, f), name+"/"+f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	want := map[string]bool{}
	if err := ReadList(filepath.Join(folder, "blobs.txt"), want); err != nil {
		return err
	}
	sums := make([]string, 0, len(want))
	for sum := range want {
		sums = append(sums, sum)
	}
	sort.Strings(sums)
	bdir := filepath.Join(dir, "blobs")
	bs := blobs.New(bdir, 0)
	for _, sum := range sums {
		p := bs.Path(sum)
		rel, err := filepath.Rel(bdir, p)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		if err := addFile(tw, p, "blobs/"+filepath.ToSlash(rel)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return tw.Close()
}

func addFile(tw *tar.Writer, path, name string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: fi.Size(), ModTime: fi.ModTime(),
		Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	_, err = io.CopyN(tw, f, fi.Size())
	return err
}

// Stage copies the database of src to path, migrates it (an older backup)
// and checks it with SQLite's checks, or the server's when role is the
// server; force keeps a copy that fails a check. Nothing live changes; on
// failure nothing is left at path.
func Stage(ctx context.Context, src Source, path string, role store.Role, force bool) error {
	RemoveDB(path)
	if err := CopyFileOver(src.DB, path); err != nil {
		return err
	}
	db, err := store.Open(ctx, path, role)
	if err != nil {
		RemoveDB(path)
		return fmt.Errorf("%s: %w", src.DB, err)
	}
	var rs []store.CheckResult
	if role == store.RoleServer {
		rs, err = db.Check(ctx)
	} else {
		rs, err = db.CheckSQLite(ctx)
	}
	if err == nil {
		for _, r := range rs {
			if !r.OK && !force {
				err = fmt.Errorf("the backup fails the %s check (%s); nothing was changed", r.Name, r.Detail)
				break
			}
		}
	}
	if err == nil {
		// Checkpoint, so the staged database is one file again.
		_, err = db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	}
	db.Close()
	if err != nil {
		RemoveDB(path)
		return err
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		os.Remove(path + suffix)
	}
	return nil
}

// RemoveDB removes a database file with its -wal and -shm.
func RemoveDB(path string) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		os.Remove(path + suffix)
	}
}

// CopyFile copies src to a new file dst (mode 0600); dst must not exist.
func CopyFile(src, dst string) error { return copyFile(src, dst, os.O_EXCL) }

// CopyFileOver copies src to dst (mode 0600), replacing it.
func CopyFileOver(src, dst string) error { return copyFile(src, dst, os.O_TRUNC) }

func copyFile(src, dst string, flag int) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|flag, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o600)
}
