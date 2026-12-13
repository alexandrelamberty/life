package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"life/core/client"
	"life/core/model"
	"life/core/pairing"
	lsync "life/core/sync"
)

// syncError marks a failed sync or network call (exit code 6). The local
// change that came before it is already saved.
type syncError struct{ error }

func (e syncError) Unwrap() error { return e.error }

// auth is where the CLI finds its token: $LIFE_TOKEN, else the OS keyring.
func (e *env) auth() client.Auth {
	return client.Auth{Tokens: e.tokens, Token: e.getenv("LIFE_TOKEN"), HTTP: e.httpClient}
}

// session returns the paired server, or nil when this device has not logged in.
func (e *env) session(ctx context.Context, a *app) (*client.Session, error) {
	s, err := a.c.Session(ctx, e.auth())
	if errors.Is(err, client.ErrNotLoggedIn) {
		return nil, nil
	}
	return s, err
}

// runSync runs one sync cycle under the sync lock.
func (e *env) runSync(ctx context.Context, a *app, s *client.Session, full bool) (*lsync.Report, error) {
	e.synced = true
	return a.c.Sync(ctx, s, full)
}

// autoSync runs after a command that changed local data (section 8, "When
// clients sync"): briefly, and silently on failure; `life sync status` shows
// the error. Notices (conflicts, restored items) are printed.
func (e *env) autoSync() {
	a := e.app
	if a == nil || e.noSync || !a.cfg.Config.Sync.Auto {
		return
	}
	ctx := context.Background()
	if seq, err := a.c.OutboxSeq(ctx); err != nil || seq <= a.outboxSeq {
		return // nothing was written
	}
	s, err := e.session(ctx, a)
	if err != nil || s == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, lsync.SyncTimeout)
	defer cancel()
	r, err := e.runSync(ctx, a, s, false)
	if err == nil {
		e.printNotices(r)
	}
}

func (e *env) printNotices(r *lsync.Report) {
	for _, n := range r.Notices {
		fmt.Fprintln(e.stderr, "life: sync:", n)
	}
}

func (e *env) loginCommand() *cobra.Command {
	var code, name string
	var printToken bool
	cmd := &cobra.Command{
		Use:   "login [<server-url> | <pairing-link>]",
		Short: "Pair this device with a lifed server",
		Long: `Pair this device with a lifed server and sync.

On the server, run "lifed pair" to get a one-time code, then enter it here
(or pass --code). The device token is stored in the OS keyring, never in the
config file. Without a keyring (a headless machine), use --print-token and set
LIFE_TOKEN to the printed token instead.

The URL defaults to server_url from config.toml. It must use https.

A pairing link (life://pair?server=…&code=…, the text of the QR code that
lifed pair --qr or an admin device shows) gives both the URL and the code.`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 {
				return usagef("usage: life login [<server-url> | <pairing-link>]")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			raw := a.cfg.Config.ServerURL
			if len(args) == 1 {
				raw = args[0]
			}
			if pairing.IsLink(raw) {
				l, err := pairing.Parse(raw)
				if err != nil {
					return usagef("%v", err)
				}
				if code != "" && !strings.EqualFold(code, l.Code) {
					return usagef("--code differs from the code in the pairing link")
				}
				raw, code = l.Server, l.Code
			}
			if raw == "" {
				return usagef("no server URL: give one (life login https://…) or set server_url in %s", a.cfg.File)
			}
			serverURL, err := client.ServerURL(raw)
			if err != nil {
				return err
			}
			var pe *client.PairedElsewhereError
			if err := a.c.CheckLogin(ctx, serverURL); errors.As(err, &pe) {
				return fmt.Errorf("this device is paired with %s; run `life logout` first", pe.URL)
			}
			if code == "" {
				if !e.stdinTTY {
					return usagef("no pairing code: pass --code, or run life login in a terminal")
				}
				fmt.Fprint(e.stderr, "Pairing code (run `lifed pair` on the server): ")
				code = strings.TrimSpace(e.readLine())
			}
			resp, err := a.c.Login(ctx, client.Login{ServerURL: serverURL, Code: code, Name: name, KeepToken: !printToken}, e.auth())
			var pairErr *client.PairError
			var storeErr *client.TokenStoreError
			switch {
			case errors.As(err, &pairErr):
				return syncError{err}
			case errors.As(err, &storeErr):
				return fmt.Errorf("%w\nThe device is paired, but its token could not be stored. Run `life login --print-token` "+
					"with a new code and set LIFE_TOKEN, or revoke this device with `lifed devices revoke %s`", storeErr.Err, storeErr.DeviceID)
			case err != nil:
				return err
			}
			if printToken {
				fmt.Fprintln(e.stdout, resp.Token)
			}
			name = a.c.Flow.Device
			admin := ""
			if resp.Admin {
				admin = ", an admin"
			}
			fmt.Fprintf(e.stderr, "Paired with %s as %q (device %s%s).\n", serverURL, name, resp.DeviceID, admin)
			if e.noSync {
				return nil
			}
			if printToken {
				e.tokens = staticToken(resp.Token)
			}
			s, err := e.session(ctx, a)
			if err != nil {
				return err
			}
			r, err := e.runSync(ctx, a, s, false)
			if err != nil {
				return syncError{fmt.Errorf("first sync: %w", err)}
			}
			if printToken {
				e.printReport(e.stderr, r) // stdout holds only the token
			} else {
				e.printReport(e.stdout, r)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&code, "code", "", "pairing code from `lifed pair`")
	cmd.Flags().StringVar(&name, "name", "", "device name shown on the server (default: host name)")
	cmd.Flags().BoolVar(&printToken, "print-token", false, "print the device token instead of storing it in the keyring")
	return cmd
}

// staticToken serves one token, for the first sync after --print-token.
type staticToken string

func (t staticToken) Get(string) (string, error) { return string(t), nil }
func (staticToken) Set(string, string) error     { return nil }
func (staticToken) Delete(string) error          { return nil }

func (e *env) logoutCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Forget the server and the device token (local data stays)",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			u, pending, err := a.c.Logout(ctx, e.auth())
			if err != nil {
				return err
			}
			if u == "" {
				fmt.Fprintln(e.stderr, "Not logged in.")
				return nil
			}
			fmt.Fprintf(e.stderr, "Logged out of %s. Local data is kept; %d changes wait for the next login.\n", u, pending)
			fmt.Fprintln(e.stderr, "The device stays paired on the server until you run: lifed devices revoke <id>")
			return nil
		},
	}
}

func (e *env) syncCommand() *cobra.Command {
	var full bool
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Sync with the server now",
		Long: `Pull changes from the server, merge them with local changes, and push.

Conflicts never overwrite silently: see "life conflicts". --full replaces the
incremental pull with a snapshot of the whole server state (local changes are
kept). Exit code 6 means the sync failed; local data is unaffected.`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			s, err := e.session(ctx, a)
			if err != nil {
				return syncError{err}
			}
			if s == nil {
				return syncError{errors.New("not logged in: run `life login <server-url>`")}
			}
			r, err := e.runSync(ctx, a, s, full)
			if err != nil {
				return syncError{err}
			}
			if e.format == "json" {
				return writeJSON(e.stdout, r)
			}
			e.printReport(e.stdout, r)
			return nil
		},
	}
	cmd.Flags().BoolVar(&full, "full", false, "resync from a full snapshot of the server")
	cmd.AddCommand(e.syncStatusCommand(), e.syncRetryCommand())
	return cmd
}

func (e *env) syncRetryCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "retry",
		Short: "Send the changes the server rejected again",
		Long: `Clear the rejected mark of the changes the server refused, so the next
sync sends them again: for example once the server is updated to
a version that accepts them. A change the server still refuses is marked
rejected again.`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			n, err := a.db.RetryRejected(ctx)
			if err != nil {
				return err
			}
			if n == 0 {
				fmt.Fprintln(e.stderr, "no rejected changes")
				return nil
			}
			fmt.Fprintf(e.stderr, "%d rejected change(s) will be sent again: run `life sync` (the desktop app sends them at its next sync)\n", n)
			return nil
		},
	}
}

func (e *env) printReport(w io.Writer, r *lsync.Report) {
	var parts []string
	add := func(n int, what string) {
		if n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, what))
		}
	}
	add(r.Pulled, "received")
	add(r.Pushed, "sent")
	add(r.Merged, "merged")
	add(r.Conflicts, "with conflicts")
	add(r.ConflictCopies, "conflict copies")
	add(r.Rejected, "rejected")
	add(r.Uploaded, "attachment files uploaded")
	add(r.Downloaded, "attachment files downloaded")
	msg := "Up to date."
	if len(parts) > 0 {
		msg = "Synced: " + strings.Join(parts, ", ") + "."
	}
	if r.Resync != "" {
		msg += " (full resync: " + r.Resync + ")"
	}
	fmt.Fprintln(w, msg)
	for _, n := range r.Notices {
		fmt.Fprintln(w, "  "+n)
	}
	if r.Pending > 0 {
		fmt.Fprintf(w, "%d changes still waiting; see: life sync status\n", r.Pending)
	}
}

func (e *env) syncStatusCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the server, cursor, last sync, waiting and rejected changes",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			st, err := a.c.Status(ctx)
			if err != nil {
				return err
			}
			if e.format == "json" {
				return writeJSON(e.stdout, st)
			}
			w := e.stdout
			if st.Server == "" {
				fmt.Fprintln(w, "Server:     not logged in (life login <server-url>)")
			} else {
				fmt.Fprintf(w, "Server:     %s\nDevice:     %s (%s)\n", st.Server, st.DeviceName, st.DeviceID)
			}
			if st.LastSync != "" {
				fmt.Fprintf(w, "Last sync:  %s (cursor %s)\n", e.localTime(st.LastSync), st.Cursor)
			} else {
				fmt.Fprintln(w, "Last sync:  never")
			}
			if st.LastError != "" {
				fmt.Fprintf(w, "Last error: %s at %s\n", st.LastError, e.localTime(st.LastErrorAt))
			}
			fmt.Fprintf(w, "Waiting:    %d changes\n", st.Pending)
			for _, r := range st.Rejected {
				fmt.Fprintf(w, "Rejected:   %s %s: %s\n", r.Entity, r.ID, r.Error)
			}
			if len(st.Rejected) > 0 {
				fmt.Fprintln(w, "            A rejected change is sent again once you edit the object.")
			}
			if st.OpenConflicts > 0 {
				fmt.Fprintf(w, "Conflicts:  %d open; see: life conflicts\n", st.OpenConflicts)
			}
			return nil
		},
	}
}

// localTime shows a stored timestamp in local time.
func (e *env) localTime(s string) string {
	t, err := model.ParseTime(s)
	if err != nil {
		return s
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func (e *env) conflictsCommand() *cobra.Command {
	var all bool
	list := func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		a, err := e.open(ctx)
		if err != nil {
			return err
		}
		out, err := a.c.Conflicts(ctx, all)
		if err != nil {
			return err
		}
		if e.format == "json" {
			return writeJSON(e.stdout, out)
		}
		if len(out) == 0 {
			fmt.Fprintln(e.stdout, "No open conflicts.")
			return nil
		}
		tb := e.newTable("ID", "KIND", "OBJECT", "TITLE", "FIELDS", "WHEN")
		for _, c := range out {
			var fs []string
			for _, f := range c.Fields {
				fs = append(fs, f.Field)
			}
			fs = append(fs, c.Properties...)
			id, obj := shortID(c.ID), shortID(c.ObjectID)
			if tb.plain {
				id, obj = c.ID, c.ObjectID
			}
			tb.row(id, c.Kind, obj, truncate(c.Title, 40), strings.Join(fs, ","), e.localTime(c.Created))
		}
		tb.flush()
		fmt.Fprintln(e.stderr, "Field conflicts: `life conflicts show <id>`, then `life conflicts resolve <id>`.")
		fmt.Fprintln(e.stderr, "Conflict copies: keep the text you want in one version and delete the other (life <type> rm).")
		return nil
	}
	cmd := &cobra.Command{
		Use:   "conflicts",
		Short: "List conflicts from merging (field conflicts and conflict copies)",
		Args:  noArgs,
		RunE:  list,
	}
	cmd.Flags().BoolVar(&all, "all", false, "include resolved field conflicts")
	ls := &cobra.Command{Use: "list", Short: "List open conflicts", Args: noArgs, RunE: list}
	ls.Flags().BoolVar(&all, "all", false, "include resolved field conflicts")
	show := &cobra.Command{
		Use:   "show <id>",
		Short: "Show the values a field conflict replaced",
		Args:  exactArgs(1, "<id>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			c, err := e.findConflict(ctx, a, args[0])
			if err != nil {
				return err
			}
			if e.format == "json" {
				return writeJSON(e.stdout, c)
			}
			fmt.Fprintf(e.stdout, "Conflict %s on %s %s (%s), %s\n", c.ID, c.Entity, c.ObjectID, c.Title, e.localTime(c.Created))
			for _, f := range c.Fields {
				fmt.Fprintf(e.stdout, "  %s\n    kept:     %s\n    replaced: %s\n", f.Field, jsonValue(f.Remote), jsonValue(f.Local))
			}
			if c.Kind == "dav" {
				if len(c.Properties) > 0 {
					fmt.Fprintf(e.stdout, "  Changed on both devices, the other device's version kept: %s\n", strings.Join(c.Properties, ", "))
				} else {
					fmt.Fprintln(e.stdout, "  The merged version was not valid; the other device's version was kept.")
				}
				fmt.Fprintln(e.stdout, "  This device's version was:")
				for _, l := range strings.Split(strings.TrimRight(strings.ReplaceAll(c.Local, "\r\n", "\n"), "\n"), "\n") {
					fmt.Fprintf(e.stdout, "    %s\n", l)
				}
			} else if len(c.Fields) == 0 {
				fmt.Fprintln(e.stdout, "  The merged version was not valid; the other device's version was kept.")
			}
			fmt.Fprintf(e.stdout, "Edit the object if you want a replaced value back, then: life conflicts resolve %s\n", shortID(c.ID))
			return nil
		},
	}
	resolve := &cobra.Command{
		Use:   "resolve <id>",
		Short: "Mark a field conflict resolved",
		Args:  exactArgs(1, "<id>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			c, err := e.findConflict(ctx, a, args[0])
			if err != nil {
				return err
			}
			if err := a.db.ResolveConflict(ctx, c.ID); err != nil {
				return err
			}
			fmt.Fprintf(e.stderr, "Resolved %s.\n", c.ID)
			return nil
		},
	}
	cmd.AddCommand(ls, show, resolve)
	return cmd
}

func jsonValue(v any) string {
	if v == nil {
		return "(unset)"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

// findConflict resolves a field conflict by ID or unique ID prefix.
func (e *env) findConflict(ctx context.Context, a *app, ref string) (*client.Conflict, error) {
	c, err := a.c.FindConflict(ctx, ref)
	var amb *client.AmbiguousConflictError
	if errors.As(err, &amb) {
		return nil, usagef("%s", amb.Error())
	}
	return c, err
}
