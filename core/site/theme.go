package site

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// maxThemeBytes caps what a theme archive may unpack to.
const maxThemeBytes = 512 << 20

// ThemeName derives a theme folder name from its source: the last path
// element without .git, .zip, .tar.gz or .tgz, made safe.
func ThemeName(src string) string {
	s := strings.TrimRight(strings.ReplaceAll(src, "\\", "/"), "/")
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	// GitHub, GitLab, Codeberg: <repo>/archive/<ref>.tar.gz names the repo.
	if i := strings.Index(s, "/archive/"); i >= 0 {
		s = s[:i]
	}
	s = path.Base(s)
	if i := strings.LastIndexByte(s, ':'); i >= 0 { // git@host:user/repo
		s = s[i+1:]
	}
	for _, ext := range []string{".git", ".zip", ".tar.gz", ".tgz", ".tar"} {
		s = strings.TrimSuffix(s, ext)
	}
	s = regexp.MustCompile(`[^A-Za-z0-9._-]+`).ReplaceAllString(s, "-")
	s = strings.Trim(s, ".-")
	if s == "" {
		return "theme"
	}
	return s
}

func isArchive(s string) bool {
	l := strings.ToLower(s)
	return strings.HasSuffix(l, ".zip") || strings.HasSuffix(l, ".tar.gz") || strings.HasSuffix(l, ".tgz") || strings.HasSuffix(l, ".tar")
}

func isRemote(s string) bool {
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") ||
		strings.HasPrefix(s, "ssh://") || strings.HasPrefix(s, "git@") || strings.HasPrefix(s, "git://")
}

// InstallTheme puts a theme into dir/themes/<name> and returns the name.
// src is a git URL (cloned, depth 1), a URL or path of a .zip/.tar.gz/.tgz
// archive (a single top folder is removed), or a local folder (copied). A
// theme already there under that name is replaced only once the new one is
// in place.
func InstallTheme(ctx context.Context, dir, src string) (string, error) {
	name := ThemeName(src)
	themes := filepath.Join(dir, "themes")
	if err := os.MkdirAll(themes, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(themes, ".install-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	stage := filepath.Join(tmp, "theme")

	switch {
	case isRemote(src) && isArchive(src):
		f, err := download(ctx, src, tmp)
		if err != nil {
			return "", err
		}
		err = unpack(f, src, stage)
		if err != nil {
			return "", err
		}
	case isRemote(src):
		cmd := exec.CommandContext(ctx, "git", "clone", "--depth", "1", "--quiet", "--", src, stage)
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("git clone %s: %v\n%s", src, err, strings.TrimSpace(string(out)))
		}
		os.RemoveAll(filepath.Join(stage, ".git"))
	default:
		st, err := os.Stat(src)
		if err != nil {
			return "", fmt.Errorf("theme %s: %w", src, err)
		}
		if st.IsDir() {
			if err := copyTree(src, stage); err != nil {
				return "", err
			}
		} else if isArchive(src) {
			if err := unpack(src, src, stage); err != nil {
				return "", err
			}
		} else {
			return "", fmt.Errorf("theme %s: want a git URL, a .zip/.tar.gz archive or a folder", src)
		}
	}
	if !looksLikeTheme(stage) {
		return "", fmt.Errorf("theme %s: no layouts/ folder or theme.toml: not a Hugo theme", src)
	}
	dst := filepath.Join(themes, name)
	old := filepath.Join(tmp, "old")
	if _, err := os.Stat(dst); err == nil {
		if err := os.Rename(dst, old); err != nil {
			return "", err
		}
	}
	if err := os.Rename(stage, dst); err != nil {
		os.Rename(old, dst)
		return "", err
	}
	return name, nil
}

func looksLikeTheme(d string) bool {
	for _, n := range []string{"layouts", "theme.toml", "theme.yaml", "hugo.toml", "config.toml"} {
		if _, err := os.Stat(filepath.Join(d, n)); err == nil {
			return true
		}
	}
	return false
}

func download(ctx context.Context, url, dir string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: %s", url, resp.Status)
	}
	f, err := os.Create(filepath.Join(dir, "download"))
	if err != nil {
		return "", err
	}
	defer f.Close()
	if n, err := io.Copy(f, io.LimitReader(resp.Body, maxThemeBytes+1)); err != nil {
		return "", err
	} else if n > maxThemeBytes {
		return "", fmt.Errorf("download %s: larger than %d MB", url, maxThemeBytes>>20)
	}
	return f.Name(), nil
}

// entry is one file of an archive.
type entry struct {
	name string // slash path as stored
	dir  bool
	mode fs.FileMode
	open func() (io.ReadCloser, error)
}

// unpack extracts the archive file (its type from name) into dst. Entries
// that escape dst, links and devices are refused or skipped; a single top
// folder holding everything is removed.
func unpack(file, name, dst string) error {
	var entries []entry
	l := strings.ToLower(name)
	switch {
	case strings.HasSuffix(l, ".zip"):
		zr, err := zip.OpenReader(file)
		if err != nil {
			return err
		}
		defer zr.Close()
		for _, f := range zr.File {
			entries = append(entries, entry{name: f.Name, dir: f.FileInfo().IsDir(), mode: f.Mode(), open: f.Open})
		}
		return extract(entries, dst)
	default:
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		var r io.Reader = f
		if !strings.HasSuffix(l, ".tar") {
			gz, err := gzip.NewReader(f)
			if err != nil {
				return err
			}
			defer gz.Close()
			r = gz
		}
		// A tar reads in one pass: stage files in a folder first, then
		// extract from there with the same rules.
		stage := dst + ".tar"
		defer os.RemoveAll(stage)
		tr := tar.NewReader(r)
		var total int64
		for i := 0; ; i++ {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return err
			}
			switch h.Typeflag {
			case tar.TypeDir:
				entries = append(entries, entry{name: h.Name, dir: true})
			case tar.TypeReg:
				total += h.Size
				if total > maxThemeBytes {
					return fmt.Errorf("archive unpacks to more than %d MB", maxThemeBytes>>20)
				}
				p := filepath.Join(stage, fmt.Sprint(i))
				if err := os.MkdirAll(stage, 0o700); err != nil {
					return err
				}
				out, err := os.Create(p)
				if err != nil {
					return err
				}
				_, err = io.Copy(out, tr)
				out.Close()
				if err != nil {
					return err
				}
				entries = append(entries, entry{name: h.Name, mode: fs.FileMode(h.Mode), open: func() (io.ReadCloser, error) { return os.Open(p) }})
			}
		}
		return extract(entries, dst)
	}
}

func extract(entries []entry, dst string) error {
	// Clean names, refuse escapes, find a common top folder.
	top := ""
	for i := range entries {
		n := path.Clean(strings.ReplaceAll(entries[i].name, "\\", "/"))
		if path.IsAbs(n) || n == ".." || strings.HasPrefix(n, "../") || strings.Contains(n, ":") {
			return fmt.Errorf("archive entry %q is outside the theme folder", entries[i].name)
		}
		entries[i].name = n
		first, _, _ := strings.Cut(n, "/")
		switch {
		case i == 0:
			top = first
		case first != top:
			top = ""
		}
	}
	if top != "" {
		single := true
		for _, e := range entries {
			if e.name == top && !e.dir {
				single = false // the archive is one file, not a folder
			}
		}
		if !single {
			top = ""
		}
	}
	var total int64
	for _, e := range entries {
		n := e.name
		if top != "" {
			n = strings.TrimPrefix(strings.TrimPrefix(n, top), "/")
		}
		if n == "" || n == "." {
			continue
		}
		p := filepath.Join(dst, filepath.FromSlash(n))
		if e.dir {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		if e.open == nil || e.mode.Type() != 0 {
			continue // links, devices
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		r, err := e.open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
		if err != nil {
			r.Close()
			return err
		}
		n2, err := io.Copy(out, io.LimitReader(r, maxThemeBytes-total+1))
		r.Close()
		out.Close()
		if err != nil {
			return err
		}
		if total += n2; total > maxThemeBytes {
			return fmt.Errorf("archive unpacks to more than %d MB", maxThemeBytes>>20)
		}
	}
	return nil
}

// copyTree copies a theme folder, without .git and without links.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		t := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(t, 0o755)
		case !d.Type().IsRegular():
			return nil
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(t, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}
