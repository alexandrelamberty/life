// Package player plays feed entries in a local video player such as mpv
// (decision 0120): a YouTube video, which mpv reads through yt-dlp, or an
// entry's video or audio attachment.
package player

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"strings"

	"life/core/config"
	"life/core/model"
)

// ErrOff: player.enabled is false.
var ErrOff = errors.New("the video player is off (player.enabled = false in config.toml)")

// ErrNotPlayable: the entry is neither a video nor has a video or audio
// attachment.
var ErrNotPlayable = errors.New("not a video: the entry has no YouTube link and no video or audio attachment")

// NotFoundError: the player's program is not installed.
type NotFoundError struct{ Program string }

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("the video player %q is not installed or not on PATH (player.command in config.toml)", e.Program)
}

// mediaExt are the file extensions of attachments that play when the feed
// gives no type.
var mediaExt = map[string]bool{".mp3": true, ".m4a": true, ".aac": true, ".ogg": true, ".oga": true, ".opus": true,
	".flac": true, ".wav": true, ".mp4": true, ".m4v": true, ".webm": true, ".mkv": true, ".mov": true}

// EntryURL is the address that plays an entry: its video or audio
// attachment, else its link when that is a YouTube video; "" when the
// entry does not play. Only http and https addresses play.
func EntryURL(e *model.Entry) string {
	if m := e.Enclosure; m != nil && web(m.URL) {
		t := strings.ToLower(m.Type)
		if strings.HasPrefix(t, "video/") || strings.HasPrefix(t, "audio/") {
			return m.URL
		}
		if u, err := url.Parse(m.URL); err == nil && (t == "" || t == "application/octet-stream") &&
			mediaExt[strings.ToLower(path.Ext(u.Path))] {
			return m.URL
		}
	}
	if web(e.URL) && IsYouTubeVideo(e.URL) {
		return e.URL
	}
	return ""
}

// IsYouTubeVideo reports whether raw is a YouTube video's page: /watch?v=,
// /shorts/, /live/, /embed/ or youtu.be (the Feeds screen's youTubeID reads
// the same).
func IsYouTubeVideo(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."), "m.")
	switch h {
	case "youtube.com", "music.youtube.com":
		if u.Path == "/watch" {
			return u.Query().Get("v") != ""
		}
		for _, p := range []string{"/shorts/", "/live/", "/embed/"} {
			if rest, ok := strings.CutPrefix(u.Path, p); ok && rest != "" {
				return true
			}
		}
	case "youtu.be":
		return len(u.Path) > 1
	}
	return false
}

// web reports whether raw is an http or https address: a feed's text
// never reaches the player as an option or a local file.
func web(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// Launcher starts the player. The zero value uses exec.LookPath, the home
// folder and a start detached from this process.
type Launcher struct {
	LookPath func(string) (string, error) // nil = exec.LookPath
	Start    func(*exec.Cmd) error        // nil = StartDetached
	Home     string                       // "" = os.UserHomeDir
}

// Command is the command that plays raw with p, its program looked up;
// it starts nothing.
func (l Launcher) Command(p config.Player, raw string) (*exec.Cmd, error) {
	if !p.Enabled {
		return nil, ErrOff
	}
	if !web(raw) {
		return nil, ErrNotPlayable
	}
	home := l.Home
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	args := p.Args(raw, home)
	look := l.LookPath
	if look == nil {
		look = exec.LookPath
	}
	prog, err := look(args[0])
	if err != nil {
		return nil, &NotFoundError{Program: args[0]}
	}
	cmd := exec.Command(prog, args[1:]...)
	cmd.Args[0] = args[0]
	if home != "" {
		cmd.Dir = home
	}
	return cmd, nil
}

// Play starts the player on raw and returns without waiting for it.
func (l Launcher) Play(p config.Player, raw string) error {
	cmd, err := l.Command(p, raw)
	if err != nil {
		return err
	}
	start := l.Start
	if start == nil {
		start = StartDetached
	}
	if err := start(cmd); err != nil {
		return fmt.Errorf("video player: %w", err)
	}
	return nil
}

// Available reports whether p plays here: it is on and its program is
// found.
func (l Launcher) Available(p config.Player) bool {
	if !p.Enabled {
		return false
	}
	look := l.LookPath
	if look == nil {
		look = exec.LookPath
	}
	_, err := look(p.Program()[0])
	return err == nil
}

// StartDetached starts cmd in a session of its own, so it outlives the app
// or the terminal, with no input and its output dropped, and reaps it when
// it ends.
func StartDetached(cmd *exec.Cmd) error {
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
