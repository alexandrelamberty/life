package player

import (
	"errors"
	"os/exec"
	"reflect"
	"testing"

	"life/core/config"
	"life/core/model"
)

func TestEntryURL(t *testing.T) {
	media := func(u, typ string) *model.EntryMedia { return &model.EntryMedia{URL: u, Type: typ} }
	for _, tc := range []struct {
		name string
		e    model.Entry
		want string
	}{
		{"youtube watch", model.Entry{URL: "https://www.youtube.com/watch?v=abc123"}, "https://www.youtube.com/watch?v=abc123"},
		{"youtube shorts", model.Entry{URL: "https://youtube.com/shorts/xyz"}, "https://youtube.com/shorts/xyz"},
		{"youtu.be", model.Entry{URL: "https://youtu.be/abc"}, "https://youtu.be/abc"},
		{"youtube live", model.Entry{URL: "https://m.youtube.com/live/abc"}, "https://m.youtube.com/live/abc"},
		{"youtube channel page", model.Entry{URL: "https://www.youtube.com/@someone"}, ""},
		{"youtube watch without v", model.Entry{URL: "https://www.youtube.com/watch"}, ""},
		{"blog post", model.Entry{URL: "https://example.org/post"}, ""},
		{"podcast audio", model.Entry{URL: "https://example.org/ep1", Enclosure: media("https://cdn.example.org/ep1.mp3", "audio/mpeg")},
			"https://cdn.example.org/ep1.mp3"},
		{"video attachment wins over the link", model.Entry{URL: "https://youtu.be/abc", Enclosure: media("https://cdn.example.org/v.mp4", "video/mp4")},
			"https://cdn.example.org/v.mp4"},
		{"attachment without a type, by extension", model.Entry{Enclosure: media("https://cdn.example.org/ep.opus?x=1", "")}, "https://cdn.example.org/ep.opus?x=1"},
		{"image attachment", model.Entry{URL: "https://example.org/p", Enclosure: media("https://cdn.example.org/a.jpg", "image/jpeg")}, ""},
		{"pdf attachment, youtube link", model.Entry{URL: "https://youtu.be/abc", Enclosure: media("https://x.org/a.pdf", "application/pdf")}, "https://youtu.be/abc"},
		{"file attachment", model.Entry{Enclosure: media("file:///etc/passwd", "audio/mpeg")}, ""},
		{"option-like link", model.Entry{URL: "--script=/tmp/x.lua"}, ""},
		{"youtube over a plain scheme", model.Entry{URL: "ytdl://youtube.com/watch?v=abc"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := EntryURL(&tc.e); got != tc.want {
				t.Errorf("EntryURL = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLauncher(t *testing.T) {
	const u = "https://youtu.be/abc"
	found := func(name string) (string, error) { return "/usr/bin/" + name, nil }
	missing := func(string) (string, error) { return "", exec.ErrNotFound }
	for _, tc := range []struct {
		name     string
		p        config.Player
		url      string
		look     func(string) (string, error)
		wantArgs []string
		wantErr  error
	}{
		{"plays", config.Player{Enabled: true, Quality: "audio"}, u, found,
			[]string{"mpv", "--force-window=immediate", "--ytdl-format=bestaudio/best", u}, nil},
		{"off", config.Player{}, u, found, nil, ErrOff},
		{"not a web address", config.Player{Enabled: true}, "-v", found, nil, ErrNotPlayable},
		{"not installed", config.Player{Enabled: true}, u, missing, nil, &NotFoundError{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var started *exec.Cmd
			l := Launcher{LookPath: tc.look, Home: "/home/u", Start: func(c *exec.Cmd) error { started = c; return nil }}
			err := l.Play(tc.p, tc.url)
			switch want := tc.wantErr.(type) {
			case nil:
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(started.Args, tc.wantArgs) || started.Path != "/usr/bin/mpv" || started.Dir != "/home/u" {
					t.Errorf("started %s %q in %s, want /usr/bin/mpv %q", started.Path, started.Args, started.Dir, tc.wantArgs)
				}
			case *NotFoundError:
				var nf *NotFoundError
				if !errors.As(err, &nf) || nf.Program != "mpv" || started != nil {
					t.Errorf("Play = %v, want not found", err)
				}
			default:
				if !errors.Is(err, want) || started != nil {
					t.Errorf("Play = %v, want %v", err, want)
				}
			}
			if got := l.Available(tc.p); got != (tc.p.Enabled && tc.name != "not installed") {
				t.Errorf("Available = %v", got)
			}
		})
	}
}
