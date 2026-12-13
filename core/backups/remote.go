package backups

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"life/core/blobs"
	"life/core/shares"
)

// A copy of the backups on a network share (decision 0075): the same
// layout as the local backup directory, in a folder of the share. Backups
// are made locally, then copied (Push); the share keeps its own days
// (PruneRemote), and a backup there comes back with Pull.

// Remote is a backup folder on a share.
type Remote struct {
	FS   shares.FS
	Root string // the folder in the share ("" = the share's folder)
}

func (r Remote) p(parts ...string) string { return path.Join(append([]string{r.Root}, parts...)...) }

func remoteBlob(sum string) []string { return []string{"blobs", sum[:2], sum[2:4], sum} }

// Push copies the backup name from dir to the share, with the attachment
// files the share lacks, unless the share has it. It returns how many
// attachment files it copied. The copy is written as <name>.partial and
// renamed when complete.
func Push(ctx context.Context, r Remote, dir, name string) (int, error) {
	if !ValidName(name) {
		return 0, fmt.Errorf("no backup %q", name)
	}
	local := filepath.Join(dir, name)
	if _, err := os.Stat(filepath.Join(local, "manifest.json")); err != nil {
		return 0, fmt.Errorf("backup %s: %w", name, err)
	}
	if ok, err := shares.Exists(ctx, r.FS, r.p(name)); err != nil || ok {
		return 0, err
	}
	sums := map[string]bool{}
	if err := ReadList(filepath.Join(local, "blobs.txt"), sums); err != nil {
		return 0, err
	}
	files := 0
	src := blobs.New(filepath.Join(dir, "blobs"), 0)
	for _, sum := range sortedKeys(sums) {
		p := r.p(remoteBlob(sum)...)
		lp := src.Path(sum)
		fi, err := os.Stat(lp)
		if err != nil {
			continue // missing when the backup was made: counted there
		}
		if e, err := r.FS.Stat(ctx, p); err == nil && e.Size == fi.Size() {
			continue
		}
		if err := r.FS.Mkdir(ctx, path.Dir(p)); err != nil {
			return files, err
		}
		if err := putFile(ctx, r.FS, p, lp); err != nil {
			return files, fmt.Errorf("copy attachment file %s: %w", sum, err)
		}
		files++
	}
	work := r.p(name + partial)
	if err := shares.RemoveAll(ctx, r.FS, work); err != nil {
		return files, err
	}
	if err := r.FS.Mkdir(ctx, work); err != nil {
		return files, err
	}
	ents, err := os.ReadDir(local)
	if err != nil {
		return files, err
	}
	for _, e := range ents { // the manifest last: it marks a complete backup
		if e.Type().IsRegular() && e.Name() != "manifest.json" {
			if err := putFile(ctx, r.FS, path.Join(work, e.Name()), filepath.Join(local, e.Name())); err != nil {
				return files, err
			}
		}
	}
	if err := putFile(ctx, r.FS, path.Join(work, "manifest.json"), filepath.Join(local, "manifest.json")); err != nil {
		return files, err
	}
	return files, r.FS.Rename(ctx, work, r.p(name))
}

func putFile(ctx context.Context, f shares.FS, p, local string) error {
	in, err := os.Open(local)
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	return f.Write(ctx, p, in, fi.Size())
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ListRemote returns the backups on the share, newest first; none when its
// folder is missing.
func ListRemote(ctx context.Context, r Remote) ([]Info, error) {
	ents, err := r.FS.List(ctx, r.p())
	if errors.Is(err, fs.ErrNotExist) {
		return []Info{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Info{}
	for _, e := range ents {
		if !e.Dir || !ValidName(e.Name) {
			continue
		}
		info, err := readRemoteManifest(ctx, r, e.Name)
		if err != nil {
			continue // not a backup, or not a complete one
		}
		out = append(out, *info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}

func readRemoteManifest(ctx context.Context, r Remote, name string) (*Info, error) {
	rc, err := r.FS.Open(ctx, r.p(name, "manifest.json"))
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	var info Info
	if err := json.NewDecoder(io.LimitReader(rc, 1<<20)).Decode(&info); err != nil {
		return nil, err
	}
	if info.Name != name {
		return nil, fmt.Errorf("backup %s: its manifest names %s", name, info.Name)
	}
	return &info, nil
}

func readRemoteList(ctx context.Context, r Remote, name string, set map[string]bool) error {
	rc, err := r.FS.Open(ctx, r.p(name, "blobs.txt"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer rc.Close()
	sc := bufio.NewScanner(rc)
	for sc.Scan() {
		if s := strings.TrimSpace(sc.Text()); s != "" {
			set[s] = true
		}
	}
	return sc.Err()
}

// PruneRemote removes the backups on the share older than keepDays (never
// the newest), partial ones and attachment files older than an hour that
// no remaining backup names. It returns how many backups it removed.
func PruneRemote(ctx context.Context, r Remote, keepDays int, now time.Time) (int, error) {
	all, err := ListRemote(ctx, r)
	if err != nil {
		return 0, err
	}
	cut := now.UTC().AddDate(0, 0, -keepDays)
	removed := 0
	keep := map[string]bool{}
	for i, b := range all {
		if i > 0 && b.Created.Before(cut) {
			if err := shares.RemoveAll(ctx, r.FS, r.p(b.Name)); err != nil {
				return removed, err
			}
			removed++
			continue
		}
		if err := readRemoteList(ctx, r, b.Name, keep); err != nil {
			return removed, err
		}
	}
	old := func(e shares.Entry) bool { return now.Sub(e.Modified) > time.Hour }
	ents, err := r.FS.List(ctx, r.p())
	if err != nil {
		return removed, err
	}
	for _, e := range ents {
		if strings.HasSuffix(e.Name, partial) && old(e) {
			if err := shares.RemoveAll(ctx, r.FS, r.p(e.Name)); err != nil {
				return removed, err
			}
		}
	}
	// blobs/ab/cd/<sum>
	l1, err := r.FS.List(ctx, r.p("blobs"))
	if errors.Is(err, fs.ErrNotExist) {
		return removed, nil
	}
	if err != nil {
		return removed, err
	}
	for _, a := range l1 {
		if !a.Dir {
			continue
		}
		l2, err := r.FS.List(ctx, r.p("blobs", a.Name))
		if err != nil {
			return removed, err
		}
		for _, b := range l2 {
			if !b.Dir {
				continue
			}
			files, err := r.FS.List(ctx, r.p("blobs", a.Name, b.Name))
			if err != nil {
				return removed, err
			}
			for _, f := range files {
				if !f.Dir && !keep[f.Name] && old(f) {
					if err := r.FS.Remove(ctx, r.p("blobs", a.Name, b.Name, f.Name)); err != nil {
						return removed, err
					}
				}
			}
		}
	}
	return removed, nil
}

// Pull copies the backup name from the share into dir, with the attachment
// files dir's blob folder lacks, unless dir has it. It returns the local
// backup folder.
func Pull(ctx context.Context, r Remote, name, dir string) (string, error) {
	if !ValidName(name) {
		return "", fmt.Errorf("no backup %q", name)
	}
	final := filepath.Join(dir, name)
	if _, err := os.Stat(filepath.Join(final, "manifest.json")); err == nil {
		return final, nil
	}
	if _, err := readRemoteManifest(ctx, r, name); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("no backup %q on the share: %w", name, os.ErrNotExist)
		}
		return "", err
	}
	sums := map[string]bool{}
	if err := readRemoteList(ctx, r, name, sums); err != nil {
		return "", err
	}
	dst := blobs.New(filepath.Join(dir, "blobs"), 0)
	for _, sum := range sortedKeys(sums) {
		if has, err := dst.Has(sum); err != nil || has {
			if err != nil {
				return "", err
			}
			continue
		}
		rc, err := r.FS.Open(ctx, r.p(remoteBlob(sum)...))
		if errors.Is(err, fs.ErrNotExist) {
			continue // missing in the backup too
		}
		if err != nil {
			return "", err
		}
		_, _, err = dst.Put(rc, sum)
		rc.Close()
		if err != nil {
			return "", fmt.Errorf("copy attachment file %s: %w", sum, err)
		}
	}
	work := final + partial
	os.RemoveAll(work)
	if err := os.MkdirAll(work, 0o700); err != nil {
		return "", err
	}
	ents, err := r.FS.List(ctx, r.p(name))
	if err != nil {
		return "", err
	}
	for _, e := range ents {
		if e.Dir {
			continue
		}
		if err := getFile(ctx, r.FS, r.p(name, e.Name), filepath.Join(work, e.Name)); err != nil {
			os.RemoveAll(work)
			return "", err
		}
	}
	if err := os.Rename(work, final); err != nil {
		os.RemoveAll(work)
		return "", err
	}
	return final, nil
}

func getFile(ctx context.Context, f shares.FS, p, local string) error {
	rc, err := f.Open(ctx, p)
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(local, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, rc)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}
