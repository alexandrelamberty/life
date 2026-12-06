package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"life/core/client"
	"life/core/config"
	"life/core/editflow"
)

// configKeys returns every config.toml key with its effective value.
func configKeys(c config.Config) map[string]string {
	return map[string]string{
		"server_url":           c.ServerURL,
		"editor":               c.Editor,
		"date_format":          c.DateFormat,
		"week_start":           c.WeekStart,
		"timezone":             c.Timezone,
		"sync.auto":            strconv.FormatBool(c.Sync.Auto),
		"sync.attachments":     c.Sync.Attachments,
		"defaults.notebook":    c.Defaults.Notebook,
		"defaults.calendar":    c.Defaults.Calendar,
		"defaults.task_list":   c.Defaults.TaskList,
		"defaults.journal":     c.Defaults.Journal,
		"defaults.addressbook": c.Defaults.Addressbook,
		"app.editor":           c.App.Editor,
	}
}

func (e *env) configCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show or edit config.toml (config set is a later feature)",
		Args:  noArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "get [key]",
		Short: "Print one setting, or all of them",
		Args:  cobra.MaximumNArgs(1),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			var keys []string
			for k := range configKeys(config.Default()) {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			return keys, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := e.loadConfig()
			if err != nil {
				return err
			}
			kv := configKeys(cfg.Config)
			if len(args) == 1 {
				v, ok := kv[args[0]]
				if !ok {
					return usagef("unknown key %q (see: life config get)", args[0])
				}
				fmt.Fprintln(e.stdout, v)
				return nil
			}
			if e.format == "json" {
				return writeJSON(e.stdout, kv)
			}
			keys := make([]string, 0, len(kv))
			for k := range kv {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				fmt.Fprintf(e.stdout, "%s = %s\n", k, kv[k])
			}
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "path",
		Short: "Print the file locations in use",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := e.loadConfig()
			if err != nil {
				return err
			}
			paths := [][2]string{
				{"config", cfg.File}, {"templates", cfg.Paths.Templates()}, {"database", cfg.DBPath},
				{"blobs", client.BlobDir(cfg.DBPath)}, {"edits", cfg.Paths.Edits()},
			}
			if e.format == "json" {
				m := map[string]string{}
				for _, p := range paths {
					m[p[0]] = p[1]
				}
				return writeJSON(e.stdout, m)
			}
			tb := e.newTable("WHAT", "PATH")
			for _, p := range paths {
				tb.row(p[0], p[1])
			}
			tb.flush()
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "edit",
		Short: "Open config.toml in the editor and check it on save",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := e.loadConfig()
			if err != nil {
				// A broken file must still be editable: fall back to the path.
				paths, perr := config.DefaultPaths()
				if perr != nil {
					return err
				}
				cfg = &config.Loaded{File: paths.ConfigFile(), Editor: firstEnv(e.getenv, "VISUAL", "EDITOR")}
			}
			return e.editConfig(cmd, cfg.File, cfg.Editor)
		},
	})
	return cmd
}

func firstEnv(getenv func(string) string, keys ...string) string {
	for _, k := range keys {
		if v := getenv(k); v != "" {
			return v
		}
	}
	return "vi"
}

const configTemplate = `# Life Suite client configuration. Every key is optional.
# Reference: docs/configuration.md

# server_url  = "https://lifed.example.ts.net"   # https only; the default for life login
# editor      = "nvim"                           # default: $VISUAL, then $EDITOR, then vi
# date_format = "2006-01-02"                     # Go time layout
# week_start  = "monday"
# timezone    = "Europe/Brussels"                # default: the system's zone

[sync]
# auto        = true
# attachments = "lazy"                           # download attachment files when opened; "all": after every sync

[defaults]             # usually set with life collections default (or in the app) instead;
                       # a key set here wins over that
# notebook    = "inbox"
# calendar    = "personal"
# task_list   = "personal"
# journal     = "personal"
# addressbook = "contacts"

[app]                  # the desktop app
# editor = "foot -e nvim"                        # for "Edit in $EDITOR"; default: editor above
`

// editConfig opens path in the editor. If the result does not load, the error
// is shown at the top as "# life:" comments and the editor reopens.
func (e *env) editConfig(cmd *cobra.Command, path, editor string) error {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(configTemplate), 0o600); err != nil {
			return err
		}
	}
	var shown []byte
	for {
		c := editflow.EditorCommand(cmd.Context(), editor, path)
		c.Stdin, c.Stdout, c.Stderr = e.stdin, e.stdout, e.stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("editor: %w", err)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		clean := stripLifeComments(content)
		if !bytes.Equal(clean, content) {
			if err := os.WriteFile(path, clean, 0o600); err != nil {
				return err
			}
		}
		cfg, lerr := config.Load(config.Options{ConfigFile: path, Getenv: e.getenv})
		if lerr == nil {
			for _, w := range cfg.Warnings {
				fmt.Fprintln(e.stderr, "life: warning:", w)
			}
			fmt.Fprintln(e.stderr, "config ok:", path)
			return nil
		}
		if shown != nil && bytes.Equal(content, shown) {
			return lerr
		}
		shown = append([]byte("# life: "+strings.ReplaceAll(lerr.Error(), "\n", " ")+"\n# life: Fix it and save.\n"), clean...)
		if err := os.WriteFile(path, shown, 0o600); err != nil {
			return err
		}
	}
}

func stripLifeComments(b []byte) []byte {
	for bytes.HasPrefix(b, []byte("# life: ")) {
		i := bytes.IndexByte(b, '\n')
		if i < 0 {
			return nil
		}
		b = b[i+1:]
	}
	return b
}
