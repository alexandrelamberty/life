package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"life/core/feeds"
	"life/core/player"
)

// `life feed play` (decision 0120): an entry's video or audio in the local
// player of [player], mpv by default.

func (e *env) feedPlayCmd() *cobra.Command {
	var keep, print bool
	cmd := &cobra.Command{
		Use:   "play <entry>",
		Short: "Play an entry's video or audio in mpv (or the player of [player]) and mark it read",
		Long: `Play an entry in the local video player and mark it read unless --keep-unread (decision 0120):
its video or audio attachment (a podcast episode), else its YouTube video, which mpv reads
through yt-dlp. The player is mpv unless [player] command in config.toml names another;
quality, ytdl_format, ytdl_path and config_dir set mpv's options. The player runs on its
own: the command returns at once. --print shows the command line and starts nothing.
<entry> is a ref from life feed entries.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			en, err := a.db.EntryByRef(ctx, args[0])
			if err != nil {
				return entryError(args[0], err)
			}
			u := player.EntryURL(en)
			if u == "" {
				return fmt.Errorf("entry %s: %w", entryRef(en.ID), player.ErrNotPlayable)
			}
			l := player.Launcher{Home: e.getenv("HOME")}
			if e.player != nil {
				l = *e.player
			}
			p := a.cfg.Config.Player
			c, err := l.Command(p, u)
			if err != nil {
				return err
			}
			if print {
				if e.format == "json" {
					return writeJSON(e.stdout, struct {
						ID      string   `json:"id"`
						URL     string   `json:"url"`
						Command []string `json:"command"`
					}{en.ID, u, c.Args})
				}
				fmt.Fprintln(e.stdout, shellJoin(c.Args))
				return nil
			}
			if err := l.Play(p, u); err != nil {
				return err
			}
			if !keep && !en.Read {
				yes := true
				if _, err := feeds.MarkEntries(ctx, a.db, []string{en.ID}, feeds.Mark{Read: &yes}); err != nil {
					return err
				}
			}
			fmt.Fprintf(e.stderr, "Playing %q in %s\n", en.Title, c.Args[0])
			return nil
		},
	}
	cmd.Flags().BoolVar(&keep, "keep-unread", false, "do not mark it read")
	cmd.Flags().BoolVar(&print, "print", false, "print the player's command line, start nothing")
	return cmd
}

// shellJoin quotes args for a POSIX shell where they need it.
func shellJoin(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		if a != "" && !strings.ContainsFunc(a, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:=@%+,", r))
		}) {
			out[i] = a
			continue
		}
		out[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return strings.Join(out, " ")
}
