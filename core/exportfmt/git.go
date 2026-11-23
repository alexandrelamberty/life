package exportfmt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrNoGit means the git command is not installed.
var ErrNoGit = errors.New("git is not installed")

// Commit records the export in dir as a git commit (`life export --git`),
// creating the repository on first use. It returns false when nothing
// changed since the last commit. The user's git identity is used as is.
func Commit(ctx context.Context, dir string, m *Manifest) (bool, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return false, ErrNoGit
	}
	git := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &out
		err := cmd.Run()
		if err != nil {
			return out.String(), fmt.Errorf("git %s: %v\n%s", strings.Join(args, " "), err, strings.TrimSpace(out.String()))
		}
		return out.String(), nil
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		if _, err := git("init", "-q"); err != nil {
			return false, err
		}
	}
	if _, err := git("add", "-A"); err != nil {
		return false, err
	}
	status, err := git("status", "--porcelain")
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(status) == "" {
		return false, nil
	}
	// Only exported_at changed: keep the previous manifest, commit nothing.
	if names, err := git("diff", "--cached", "--name-only"); err == nil && strings.TrimSpace(names) == manifestName {
		if old, err := git("show", "HEAD:"+manifestName); err == nil && sameExceptTime([]byte(old), m) {
			if _, err := git("reset", "-q", "--", manifestName); err != nil {
				return false, err
			}
			if _, err := git("checkout", "-q", "--", manifestName); err != nil {
				return false, err
			}
			return false, nil
		}
	}
	msg := fmt.Sprintf("life export %s\n\n%d items, %d notebooks", m.ExportedAt, m.Counts["items"], m.Counts["notebooks"])
	if _, err := git("commit", "-q", "-m", msg); err != nil {
		return false, err
	}
	return true, nil
}

func sameExceptTime(old []byte, m *Manifest) bool {
	var prev Manifest
	if json.Unmarshal(old, &prev) != nil {
		return false
	}
	cur := *m
	cur.ExportedAt = prev.ExportedAt
	return sameJSON(&prev, &cur)
}
