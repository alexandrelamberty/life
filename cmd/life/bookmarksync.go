package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"life/core/browsersync"
	"life/core/model"
	"life/extension"
	"life/internal/buildinfo"
)

// hostArgs are the arguments `life` runs with when a browser starts it as
// the extension's native messaging host (decision 0115).
var hostArgs = []string{"bookmark", "sync", "host"}

// bookmarkSyncCmd is `life bookmark sync …`: browser sync through the
// Life extension (decision 0115).
func (e *env) bookmarkSyncCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Sync bookmarks with browsers through the Life extension: install, status, pause, resume, allow, forget",
		Long: `Sync bookmarks both ways with Firefox and the Chromium family (Chrome, Chromium, Brave,
Edge, Vivaldi) on Linux and Windows (decision 0115).

The Life bookmarks extension in the browser starts ` + "`life`" + ` (its native messaging host) when the
browser starts, a few seconds after its bookmarks change and every five minutes. Each browser
profile is paired with this database the first time it syncs: bookmarks pair with the bookmark
items that have their URL, the others are added on each side. After that a change on either
side goes to the other; when both changed the same thing, Life's change wins. A bookmark
removed in the browser is archived in Life; one archived or deleted in Life is removed from
the browser. A sync that would remove more than 20 bookmarks (or a tenth of them) is held
back until ` + "`life bookmark sync allow`" + `.

  life bookmark sync install        register the host with the browsers here, write the extension
  life bookmark sync status         the browsers and how their last sync went`,
	}
	cmd.AddCommand(e.syncInstallCmd(), e.syncUninstallCmd(), e.syncStatusCmd(), e.syncExtensionCmd(), e.syncHostCmd())
	for _, c := range []struct {
		change browsersync.Change
		short  string
	}{
		{browsersync.Pause, "Refuse a browser's syncs until resume"},
		{browsersync.Resume, "Sync with a paused browser again"},
		{browsersync.Allow, "Let a held sync remove what it would (once)"},
		{browsersync.Forget, "Forget a browser and its pairs; its next sync pairs by URL again"},
	} {
		cmd.AddCommand(e.syncTargetCmd(c.change, c.short))
	}
	return cmd
}

// extensionDir is where `install` writes the unpacked extension.
func (e *env) extensionDir(ctx context.Context) (string, error) {
	a, err := e.open(ctx)
	if err != nil {
		return "", err
	}
	return filepath.Join(a.cfg.Paths.DataDir, "browser-extension"), nil
}

func (e *env) syncInstallCmd() *cobra.Command {
	var program string
	cmd := &cobra.Command{
		Use:   "install [browser]...",
		Short: "Register life with the browsers (those found when none is named) and write the extension",
		Long: `Register this life program as the extension's native messaging host with the browsers
named, or every browser found (Firefox, Chrome, Chromium, Brave, Edge, Vivaldi), and write the
extension to life's data folder:

  browser-extension/chromium    load it in chrome://extensions (Developer mode, Load unpacked)
  browser-extension/firefox.zip install it in Firefox (see docs/setup.md)

Installing again after moving or updating life is safe. Flatpak and Snap browsers cannot
start programs outside their sandbox.`,
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return browserIDs(), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			exe := program
			if exe == "" {
				var err error
				if exe, err = os.Executable(); err != nil {
					return err
				}
			}
			done, err := browsersync.Install(e.bookmarkEnv(), exe, args)
			if err != nil {
				if len(done) == 0 {
					return usagef("%v", err)
				}
				return err
			}
			dir, err := e.extensionDir(cmd.Context())
			if err != nil {
				return err
			}
			if err := extension.Write(filepath.Join(dir, "chromium"), "chromium"); err != nil {
				return err
			}
			f, err := os.Create(filepath.Join(dir, "firefox.zip"))
			if err != nil {
				return err
			}
			if err := extension.Zip(f, "firefox"); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
			if e.format == "json" {
				return writeJSON(e.stdout, map[string]any{"hosts": done, "extension": dir})
			}
			var names []string
			chromium, firefox := false, false
			for _, h := range done {
				names = append(names, h.Name)
				if h.Browser == "firefox" {
					firefox = true
				} else {
					chromium = true
				}
			}
			fmt.Fprintf(e.stdout, "Registered %s with %s.\n", exe, strings.Join(names, ", "))
			if chromium {
				fmt.Fprintf(e.stdout, "Chromium family: open the extensions page (chrome://extensions, brave://extensions…),\n"+
					"turn on Developer mode, Load unpacked: %s\n", filepath.Join(dir, "chromium"))
			}
			if firefox {
				fmt.Fprintf(e.stdout, "Firefox: install %s (see docs/setup.md, Bookmarks in the browser)\n", filepath.Join(dir, "firefox.zip"))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&program, "program", "", "the life program the browsers start (default: this one)")
	return cmd
}

func (e *env) syncUninstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall [browser]...",
		Short: "Unregister life from the browsers named (every one when none is)",
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return browserIDs(), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := browsersync.Uninstall(e.bookmarkEnv(), args); err != nil {
				return usagef("%v", err)
			}
			if e.format != "json" {
				fmt.Fprintln(e.stdout, "Unregistered. Remove the extension in the browser too.")
			}
			return nil
		},
	}
}

func (e *env) syncStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show which browsers have life registered and how each profile's last sync went",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			hosts := browsersync.HostStates(e.bookmarkEnv())
			targets, err := browsersync.Targets(ctx, a.db)
			if err != nil {
				return err
			}
			if e.format == "json" {
				return writeJSON(e.stdout, map[string]any{"hosts": hosts, "browsers": targets})
			}
			tb := e.newTable("BROWSER", "FOUND", "REGISTERED", "PROGRAM")
			for _, h := range hosts {
				tb.row(h.Browser, yesNo(h.Present), yesNo(h.Installed), h.Program)
			}
			tb.flush()
			fmt.Fprintln(e.stdout)
			if len(targets) == 0 {
				fmt.Fprintln(e.stdout, "No browser has synced yet.")
				return nil
			}
			tb = e.newTable("ID", "BROWSER", "LAST SYNC", "PAIRED", "STATE")
			for _, t := range targets {
				tb.row(shortID(t.ID), t.Label, e.syncTime(t.LastSync), strconv.Itoa(t.Pairs), targetState(t))
			}
			tb.flush()
			return nil
		},
	}
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func (e *env) syncTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return "never"
	}
	return e.formatDate(model.Timestamp{Time: t}) + " " + t.In(time.Local).Format("15:04")
}

func targetState(t browsersync.Target) string {
	switch {
	case t.Paused:
		return "paused"
	case t.Held != "" && t.AllowOnce:
		return "allowed: " + t.Held
	case t.Held != "":
		return "held: " + t.Held
	case t.LastError != "":
		return "error: " + t.LastError
	}
	return "ok"
}

func (e *env) syncTargetCmd(c browsersync.Change, short string) *cobra.Command {
	return &cobra.Command{
		Use:   string(c) + " <browser>",
		Short: short,
		Long:  short + ". <browser> is a profile's ID (or the start of it, from status) or its browser's name when only one profile has it.",
		Args:  exactArgs(1, "<browser>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			t, err := browsersync.FindTarget(ctx, a.db, args[0])
			if err != nil {
				return err
			}
			if err := browsersync.SetTarget(ctx, a.db, t.ID, c); err != nil {
				return err
			}
			if e.format != "json" {
				fmt.Fprintf(e.stdout, "%s: %s\n", t.Label, map[browsersync.Change]string{browsersync.Pause: "paused",
					browsersync.Resume: "resumed", browsersync.Allow: "its next sync may remove what it holds back",
					browsersync.Forget: "forgotten"}[c])
			}
			return nil
		},
	}
}

func (e *env) syncExtensionCmd() *cobra.Command {
	var browser string
	return &cobra.Command{
		Use:   "extension <dir|file.zip>",
		Short: "Write the Life bookmarks extension: unpacked into a folder, or as a zip",
		Args:  exactArgs(1, "<dir|file.zip>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if browser == "" {
				browser = "chromium"
				if strings.HasSuffix(args[0], ".zip") {
					browser = "firefox"
				}
			}
			if !strings.HasSuffix(args[0], ".zip") {
				return extension.Write(args[0], browser)
			}
			f, err := os.Create(args[0])
			if err != nil {
				return err
			}
			if err := extension.Zip(f, browser); err != nil {
				f.Close()
				return err
			}
			return f.Close()
		},
	}
}

// syncHostCmd is the native messaging host: the browser starts `life` with
// its own arguments, which run() turns into this command.
func (e *env) syncHostCmd() *cobra.Command {
	return &cobra.Command{
		Use:    "host",
		Short:  "Run as the extension's native messaging host (the browser starts it)",
		Hidden: true,
		Args:   cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			e.synced = true // no server sync afterwards: the port is closed, the app syncs
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			s := &browsersync.Session{Items: a.items, Version: buildinfo.String()}
			return s.Serve(ctx, e.stdin, e.stdout)
		},
	}
}
