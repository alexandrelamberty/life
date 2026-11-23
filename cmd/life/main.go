// Command life is the Life Suite CLI (section 11). It works entirely against
// the local database; sync arrives in M2.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"life/core/config"
	"life/core/editflow"
	"life/core/items"
	"life/core/model"
	"life/core/store"
	"life/internal/buildinfo"
)

// Exit codes (section 11).
const (
	exitOK        = 0
	exitError     = 1
	exitUsage     = 2
	exitNotFound  = 3
	exitAmbiguous = 4
	exitInvalid   = 5
	exitSync      = 6 // M2
)

func main() {
	e := &env{
		stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr, getenv: os.Getenv,
		stdinTTY:   term.IsTerminal(int(os.Stdin.Fd())),
		stdinPiped: isPipeOrFile(os.Stdin),
		stdoutTTY:  term.IsTerminal(int(os.Stdout.Fd())),
	}
	os.Exit(e.run(os.Args[1:]))
}

// run is kept for in-process tests: no terminal, the real environment.
func run(args []string, stdout, stderr io.Writer) int {
	e := &env{stdin: strings.NewReader(""), stdout: stdout, stderr: stderr, getenv: os.Getenv}
	return e.run(args)
}

// env is everything a command touches outside the process: streams,
// environment and terminal detection. Tests replace all of it.
type env struct {
	stdin    io.Reader
	stdout   io.Writer
	stderr   io.Writer
	getenv   func(string) string
	stdinTTY bool // interactive input: editor, prompts and the picker are allowed
	// stdinPiped: stdin is a pipe or a file (`echo text | life note new`), so
	// `new` reads the body from it. Not set for a terminal or /dev/null.
	stdinPiped bool
	stdoutTTY  bool // colour and terminal widths
	now        func() model.Timestamp
	lines      *bufio.Reader // see readLine

	// Set by flags.
	dbFlag string
	format string // table | plain | json
	json   bool

	app *app // opened on first use
}

// app is the opened configuration and database.
type app struct {
	cfg   *config.Loaded
	db    *store.DB
	items *items.Service
	flow  *editflow.Flow
}

func (e *env) run(args []string) int {
	root := e.newRoot()
	root.SetArgs(args)
	root.SetIn(e.stdin)
	root.SetOut(e.stdout)
	root.SetErr(e.stderr)
	err := root.Execute()
	if e.app != nil {
		e.app.db.Close()
	}
	if err == nil {
		return exitOK
	}
	var amb *items.AmbiguousError
	if errors.As(err, &amb) {
		fmt.Fprintf(e.stderr, "life: %v; use a longer ID prefix or the full ID:\n", err)
		for _, it := range amb.Matches {
			fmt.Fprintf(e.stderr, "  %s  %-7s  %s\n", it.ID, it.Type, it.DisplayTitle())
		}
		return exitAmbiguous
	}
	fmt.Fprintln(e.stderr, "life:", err)
	var ve *model.ValidationError
	switch {
	case errors.As(err, new(usageError)):
		return exitUsage
	case errors.As(err, &ve):
		return exitInvalid
	case errors.Is(err, store.ErrNotFound):
		return exitNotFound
	}
	return exitError
}

// usageError marks errors from argument and flag parsing (exit code 2).
type usageError struct{ error }

func usagef(format string, args ...any) error { return usageError{fmt.Errorf(format, args...)} }

func (e *env) newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "life",
		Short:         "Life Suite: notes, ideas, projects, calendar, tasks and contacts",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          noArgs,
		RunE:          func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
		PersistentPreRunE: func(*cobra.Command, []string) error {
			switch e.format {
			case "", "table", "plain", "json":
			default:
				return usagef("--format %q: want table, plain or json", e.format)
			}
			if e.json {
				e.format = "json"
			}
			return nil
		},
	}
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })
	pf := root.PersistentFlags()
	pf.StringVar(&e.dbFlag, "db", "", "database path (default $LIFE_DB or the platform data dir)")
	pf.StringVar(&e.format, "format", "", "output format: table, plain or json (default table)")
	pf.BoolVar(&e.json, "json", false, "JSON output (same as --format json)")
	pf.Bool("no-sync", false, "do not sync around this command (sync arrives in M2)")
	pf.Bool("offline", false, "alias of --no-sync")

	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Args:  noArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintln(cmd.OutOrStdout(), "life", buildinfo.String())
		},
	})
	for _, t := range model.ItemTypes {
		root.AddCommand(e.itemCommand(t))
	}
	root.AddCommand(e.searchCommand(), e.linksCommand(), e.tagsCommand(), e.collectionsCommand(),
		e.recoverCommand(), e.exportCommand(), e.importCommand(), e.doctorCommand(), e.configCommand())
	return root
}

func noArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		if cmd.HasSubCommands() {
			return usagef("unknown command %q for %q", args[0], cmd.CommandPath())
		}
		return usagef("%s takes no arguments", cmd.CommandPath())
	}
	return nil
}

func exactArgs(n int, names string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) != n {
			return usagef("usage: %s %s", cmd.CommandPath(), names)
		}
		return nil
	}
}

func minArgs(n int, names string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) < n {
			return usagef("usage: %s %s", cmd.CommandPath(), names)
		}
		return nil
	}
}

// loadConfig reads config.toml and prints its warnings.
func (e *env) loadConfig() (*config.Loaded, error) {
	cfg, err := config.Load(config.Options{DBFlag: e.dbFlag, Getenv: e.getenv})
	if err != nil {
		return nil, err
	}
	for _, w := range cfg.Warnings {
		fmt.Fprintf(e.stderr, "life: warning: %s: %s\n", cfg.File, w)
	}
	return cfg, nil
}

// open loads the configuration and opens the database once per command.
func (e *env) open(ctx context.Context) (*app, error) {
	if e.app != nil {
		return e.app, nil
	}
	cfg, err := e.loadConfig()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0o700); err != nil {
		return nil, err
	}
	db, err := store.Open(ctx, cfg.DBPath, store.RoleClient)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", cfg.DBPath, err)
	}
	svc := items.New(db, cfg.Config.Defaults.Notebook)
	svc.Now = e.now
	a := &app{cfg: cfg, db: db, items: svc}
	a.flow = &editflow.Flow{
		Items: svc, Buffers: editflow.Buffers{Dir: cfg.Paths.Edits()}, Editor: cfg.Editor,
		Stdin: e.stdin, Stdout: e.stdout, Stderr: e.stderr,
		Warn: func(w string) { fmt.Fprintln(e.stderr, "life: warning:", w) },
	}
	e.app = a
	return a, nil
}

// requireTTY fails when an interactive step is needed without a terminal.
func (e *env) requireTTY(what string) error {
	if !e.stdinTTY {
		return usagef("%s needs a terminal; %s", what, "use --no-edit, pipe the text on stdin, or run it interactively")
	}
	return nil
}

// formatDate shows a timestamp as a local date in the configured format.
func (e *env) formatDate(t model.Timestamp) string {
	layout := model.DateLayout
	if e.app != nil {
		layout = e.app.cfg.Config.DateFormat
	}
	return t.In(time.Local).Format(layout)
}

// isPipeOrFile reports whether f is a pipe or a regular file, i.e. text was
// redirected into the command on purpose.
func isPipeOrFile(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && (fi.Mode()&os.ModeNamedPipe != 0 || fi.Mode().IsRegular())
}
