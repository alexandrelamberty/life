package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"life/core/model"
)

func TestPlayerArgs(t *testing.T) {
	const u = "https://www.youtube.com/watch?v=abc"
	for _, tc := range []struct {
		name string
		p    Player
		want []string
	}{
		{"default", Player{}, []string{"mpv", "--force-window=immediate", u}},
		{"best", Player{Quality: "best"}, []string{"mpv", "--force-window=immediate", u}},
		{"1080", Player{Quality: "1080"}, []string{"mpv", "--force-window=immediate",
			"--ytdl-format=bestvideo[height<=?1080]+bestaudio/best[height<=?1080]/best", u}},
		{"720", Player{Quality: "720"}, []string{"mpv", "--force-window=immediate",
			"--ytdl-format=bestvideo[height<=?720]+bestaudio/best[height<=?720]/best", u}},
		{"audio", Player{Quality: "audio"}, []string{"mpv", "--force-window=immediate", "--ytdl-format=bestaudio/best", u}},
		{"format wins", Player{Quality: "720", YtdlFormat: "22/18"}, []string{"mpv", "--force-window=immediate", "--ytdl-format=22/18", u}},
		{"ytdl path and config dir", Player{YtdlPath: "~/.local/bin/yt-dlp", ConfigDir: "/etc/mpv-feeds"},
			[]string{"mpv", "--force-window=immediate", "--script-opts=ytdl_hook-ytdl_path=" + filepath.Join("/home/u", ".local/bin/yt-dlp"),
				"--config-dir=/etc/mpv-feeds", u}},
		{"command's own arguments after ours", Player{Command: []string{"/usr/bin/mpv", "--fs", "--profile=feeds"}, Quality: "480"},
			[]string{"/usr/bin/mpv", "--force-window=immediate", "--ytdl-format=bestvideo[height<=?480]+bestaudio/best[height<=?480]/best",
				"--fs", "--profile=feeds", u}},
		{"mpv.exe", Player{Command: []string{`C:\Tools\mpv.exe`}, Quality: "audio"},
			[]string{`C:\Tools\mpv.exe`, "--force-window=immediate", "--ytdl-format=bestaudio/best", u}},
		{"another player gets no mpv options", Player{Command: []string{"vlc", "--play-and-exit"}, Quality: "720", ConfigDir: "/x"},
			[]string{"vlc", "--play-and-exit", u}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.p.Args(u, "/home/u"); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Args = %q\nwant  %q", got, tc.want)
			}
		})
	}
}

func TestPlayerValidate(t *testing.T) {
	for _, tc := range []struct {
		name  string
		p     Player
		field string // "" = valid
	}{
		{"zero", Player{}, ""},
		{"every quality", Player{Quality: "2160"}, ""},
		{"bad quality", Player{Quality: "4k"}, "player.quality"},
		{"empty program", Player{Command: []string{" "}}, "player.command"},
		{"relative ytdl path", Player{YtdlPath: "bin/yt-dlp"}, "player.ytdl_path"},
		{"home ytdl path", Player{YtdlPath: "~/bin/yt-dlp"}, ""},
		{"comma in ytdl path", Player{YtdlPath: "/opt/a,b/yt-dlp"}, "player.ytdl_path"},
		{"relative config dir", Player{ConfigDir: "mpv"}, "player.config_dir"},
		{"format on two lines", Player{YtdlFormat: "best\nworst"}, "player.ytdl_format"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.p.Validate()
			var ve *model.ValidationError
			switch {
			case tc.field == "" && err != nil:
				t.Fatalf("Validate = %v, want nil", err)
			case tc.field != "" && (!errors.As(err, &ve) || ve.Field != tc.field):
				t.Fatalf("Validate = %v, want an error on %s", err, tc.field)
			}
		})
	}
}

func TestPlayerFromFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(file, []byte("[player]\ncommand = [\"mpv\", \"--fs\"]\nquality = \"720\"\nconfig_dir = \"~/.config/mpv-feeds\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := Load(Options{ConfigFile: file, Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	want := Player{Enabled: true, Command: []string{"mpv", "--fs"}, Quality: "720", ConfigDir: "~/.config/mpv-feeds"}
	if !reflect.DeepEqual(l.Config.Player, want) || len(l.Warnings) > 0 {
		t.Errorf("Player = %+v (warnings %q), want %+v", l.Config.Player, l.Warnings, want)
	}
	if !Default().Player.Enabled {
		t.Error("the player is off by default")
	}
}
