package config

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"life/core/model"
)

// Player is the local video player that plays feed entries (decision 0120):
// a YouTube video through mpv and yt-dlp, or a video or audio attachment.
// config.toml is not synced, so each computer has its own.
type Player struct {
	// Enabled: videos play in the player; off, they open in the browser
	// (the app) and `life feed play` refuses. Default on: the app plays only
	// when the program is found.
	Enabled bool `toml:"enabled"`
	// Command is the program and its arguments; the address goes last.
	// Empty = DefaultPlayer. Arguments here win over those Quality,
	// YtdlFormat, YtdlPath and ConfigDir add, which mpv reads first.
	Command []string `toml:"command"`
	// Quality is the highest video height yt-dlp picks (PlayerQualities);
	// "" or "best" = mpv's own choice. mpv only.
	Quality string `toml:"quality"`
	// YtdlFormat is a yt-dlp format string of your own; it wins over
	// Quality. mpv only.
	YtdlFormat string `toml:"ytdl_format"`
	// YtdlPath is yt-dlp's program, when it is not on PATH. mpv only.
	YtdlPath string `toml:"ytdl_path"`
	// ConfigDir is an mpv configuration folder of your own (mpv.conf,
	// input.conf, scripts/) in place of ~/.config/mpv. mpv only.
	ConfigDir string `toml:"config_dir"`
}

// DefaultPlayer is the player without a command setting.
var DefaultPlayer = []string{"mpv"}

// PlayerQualities are the values of player.quality.
var PlayerQualities = []string{"best", "2160", "1440", "1080", "720", "480", "360", "audio"}

// Program is the player's program and its own arguments.
func (p Player) Program() []string {
	if len(p.Command) == 0 {
		return slices.Clone(DefaultPlayer)
	}
	return slices.Clone(p.Command)
}

// IsMPV reports whether the program is mpv, which gets the options of
// Quality, YtdlFormat, YtdlPath and ConfigDir.
func (p Player) IsMPV() bool {
	name := strings.ToLower(filepath.Base(strings.ReplaceAll(p.Program()[0], `\`, "/")))
	name = strings.TrimSuffix(strings.TrimSuffix(name, ".exe"), ".com")
	return name == "mpv"
}

// Format is the yt-dlp format string mpv gets: YtdlFormat, else the one of
// Quality; "" = none.
func (p Player) Format() string {
	if p.YtdlFormat != "" {
		return p.YtdlFormat
	}
	switch p.Quality {
	case "", "best":
		return ""
	case "audio":
		return "bestaudio/best"
	}
	h := p.Quality
	return fmt.Sprintf("bestvideo[height<=?%s]+bestaudio/best[height<=?%s]/best", h, h)
}

// Args is the command line that plays url: the program, the options of
// the settings (mpv only), the command's own arguments, then url. home
// expands a leading ~/ in YtdlPath and ConfigDir.
func (p Player) Args(url, home string) []string {
	prog := p.Program()
	out := []string{prog[0]}
	if p.IsMPV() {
		// A window at once: yt-dlp takes a few seconds, and audio gets a
		// window to close.
		out = append(out, "--force-window=immediate")
		if f := p.Format(); f != "" {
			out = append(out, "--ytdl-format="+f)
		}
		if p.YtdlPath != "" {
			out = append(out, "--script-opts=ytdl_hook-ytdl_path="+expandHome(p.YtdlPath, home))
		}
		if p.ConfigDir != "" {
			out = append(out, "--config-dir="+expandHome(p.ConfigDir, home))
		}
	}
	out = append(out, prog[1:]...)
	return append(out, url)
}

// expandHome replaces a leading ~/ with home.
func expandHome(path, home string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok && home != "" {
		return filepath.Join(home, rest)
	}
	return path
}

// Validate checks [player].
func (p Player) Validate() error {
	if len(p.Command) > 0 && strings.TrimSpace(p.Command[0]) == "" {
		return &model.ValidationError{Field: "player.command", Msg: "the program is empty; leave the key out for mpv"}
	}
	if p.Quality != "" && !slices.Contains(PlayerQualities, p.Quality) {
		return &model.ValidationError{Field: "player.quality", Msg: fmt.Sprintf("%q: want %s", p.Quality, strings.Join(PlayerQualities, ", "))}
	}
	if strings.ContainsAny(p.YtdlFormat, "\n\r\t") {
		return &model.ValidationError{Field: "player.ytdl_format", Msg: "one line, no tabs"}
	}
	for field, path := range map[string]string{"player.ytdl_path": p.YtdlPath, "player.config_dir": p.ConfigDir} {
		if path != "" && !strings.HasPrefix(path, "~/") && !filepath.IsAbs(path) {
			return &model.ValidationError{Field: field, Msg: fmt.Sprintf("%q: want an absolute path or one starting with ~/", path)}
		}
		if strings.ContainsAny(path, ",\n") {
			// mpv's --script-opts takes a list split on commas.
			return &model.ValidationError{Field: field, Msg: fmt.Sprintf("%q: a comma or a line break is not allowed", path)}
		}
	}
	return nil
}
