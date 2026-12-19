package services

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"life/core/feeds"
	"life/core/model"
	"life/core/player"
	"life/core/store"
)

// The Feeds screen plays videos and podcasts in the local player of
// [player] (decision 0120); [player] is set from the form.
func TestFeedPlay(t *testing.T) {
	e := newEnv(t)
	e.writeConfig(t, "timezone = \"Europe/Brussels\"\n[player]\nquality = \"720\"\n")
	a, _ := newApp(t, e, nil)
	ctx := context.Background()
	var started [][]string
	installed := true
	a.Feeds.player = player.Launcher{Home: "/home/u",
		LookPath: func(name string) (string, error) {
			if !installed {
				return "", exec.ErrNotFound
			}
			return "/usr/bin/" + name, nil
		},
		Start: func(c *exec.Cmd) error { started = append(started, c.Args); return nil }}

	it, err := a.c.Items.NewItem(model.TypeFeed)
	if err != nil {
		t.Fatal(err)
	}
	it.Title, it.Meta.(*model.FeedMeta).URL = "Talks", "https://www.youtube.com/feeds/videos.xml?channel_id=UCabcdefghijklmnopqrstuv"
	if err := feeds.Save(ctx, a.c.Items, it, ""); err != nil {
		t.Fatal(err)
	}
	at := model.Timestamp{Time: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)}
	video := &model.Entry{ID: model.NewID(), FeedID: it.ID, Key: "v", Title: "A talk", URL: "https://www.youtube.com/watch?v=abc",
		Published: at, Updated: at, Created: at, Rev: 1}
	post := &model.Entry{ID: model.NewID(), FeedID: it.ID, Key: "p", Title: "A post", URL: "https://blog.example/p",
		Published: at, Updated: at, Created: at, Rev: 2}
	for _, en := range []*model.Entry{video, post} {
		if err := a.c.DB.Update(ctx, func(tx *store.Tx) error { return tx.ApplyEntry(en) }); err != nil {
			t.Fatal(err)
		}
	}

	if v, err := a.Feeds.Feeds(); err != nil || !v.Player {
		t.Fatalf("player on: %+v, %v", v, err)
	}
	p, err := a.Feeds.Entries(EntryQuery{})
	if err != nil {
		t.Fatal(err)
	}
	plays := map[string]string{}
	for _, r := range p.Entries {
		plays[r.ID] = r.Play
	}
	if plays[video.ID] != video.URL || plays[post.ID] != "" {
		t.Errorf("play addresses %q", plays)
	}

	if err := a.Feeds.Play(video.ID); err != nil {
		t.Fatal(err)
	}
	want := []string{"mpv", "--force-window=immediate", "--ytdl-format=bestvideo[height<=?720]+bestaudio/best[height<=?720]/best", video.URL}
	if len(started) != 1 || !reflect.DeepEqual(started[0], want) {
		t.Errorf("started %q, want %q", started, want)
	}
	if en, _ := a.c.DB.Entry(ctx, video.ID); !en.Read {
		t.Error("a played entry stays unread")
	}
	if err := a.Feeds.Play(post.ID); err == nil || !strings.Contains(err.Error(), "video") {
		t.Errorf("a post plays: %v", err)
	}

	// The form changes [player].
	s, err := a.Settings.SetConfig([]ConfigChange{{Key: "player.command", Value: []any{"mpv", "--fs"}},
		{Key: "player.config_dir", Value: "~/.config/mpv-feeds"}, {Key: "player.quality", Value: "audio"}})
	if err != nil {
		t.Fatal(err)
	}
	if pc := s.Config.Player; !pc.Enabled || !reflect.DeepEqual(pc.Command, []string{"mpv", "--fs"}) || pc.Quality != "audio" ||
		pc.ConfigDir != "~/.config/mpv-feeds" || !reflect.DeepEqual(pc.DefaultCommand, []string{"mpv"}) {
		t.Errorf("form %+v", pc)
	}
	if err := a.Feeds.Play(video.ID); err != nil {
		t.Fatal(err)
	}
	want = []string{"mpv", "--force-window=immediate", "--ytdl-format=bestaudio/best",
		"--config-dir=" + filepath.Join("/home/u", ".config/mpv-feeds"), "--fs", video.URL}
	if got := started[len(started)-1]; !reflect.DeepEqual(got, want) {
		t.Errorf("started %q, want %q", got, want)
	}
	if _, err := a.Settings.SetConfig([]ConfigChange{{Key: "player.quality", Value: "8k"}}); err == nil {
		t.Error("a bad quality is saved")
	}

	installed = false
	if v, _ := a.Feeds.Feeds(); v.Player {
		t.Error("the player is on without its program")
	}
	if err := a.Feeds.Play(video.ID); err == nil || !strings.Contains(err.Error(), "mpv") {
		t.Errorf("no mpv: %v", err)
	}
	installed = true
	if _, err := a.Settings.SetConfig([]ConfigChange{{Key: "player.enabled", Value: false}}); err != nil {
		t.Fatal(err)
	}
	if v, _ := a.Feeds.Feeds(); v.Player {
		t.Error("the player is on with enabled = false")
	}
	n := len(started)
	if err := a.Feeds.Play(video.ID); err == nil || len(started) != n {
		t.Errorf("player off: %v, started %d", err, len(started)-n)
	}
}

// Android has no local player.
func TestFeedPlayAndroid(t *testing.T) {
	a, _ := newApp(t, newEnv(t), func(o *Options) { o.Platform = AndroidPlatform })
	if err := a.Feeds.Play("01JXXXXXXXXXXXXXXXXXXXXXXX"); !errors.Is(err, ErrNotOnPlatform) {
		t.Errorf("Play = %v", err)
	}
	if v, err := a.Feeds.Feeds(); err != nil || v.Player {
		t.Errorf("Feeds = %+v, %v", v, err)
	}
}
