package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"life/core/merge"
	"life/core/model"
	"life/core/store"
	lsync "life/core/sync"
)

// syncError marks a failed sync or network call (exit code 6). The local
// change that came before it is already saved.
type syncError struct{ error }

func (e syncError) Unwrap() error { return e.error }

// session is what a sync needs: the server, the device and its token.
type session struct {
	url, deviceID, deviceName string
	transport                 *lsync.HTTP
}

func (e *env) tokenStore() lsync.Tokens {
	if e.tokens != nil {
		return e.tokens
	}
	return lsync.Keyring{}
}

func (e *env) client() *http.Client {
	if e.httpClient != nil {
		return e.httpClient
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

// session returns the paired server, or nil when this device has not logged
// in. The token comes from LIFE_TOKEN, else the OS keyring.
func (e *env) session(ctx context.Context, a *app) (*session, error) {
	u, err := a.db.SyncState(ctx, store.StateServerURL)
	if err != nil || u == "" {
		return nil, err
	}
	s := &session{url: u}
	s.deviceID, _ = a.db.SyncState(ctx, store.StateDeviceID)
	s.deviceName, _ = a.db.SyncState(ctx, store.StateDeviceName)
	token := strings.TrimSpace(e.getenv("LIFE_TOKEN"))
	if token == "" {
		if token, err = e.tokenStore().Get(u); err != nil {
			return nil, err
		}
	}
	s.transport = &lsync.HTTP{BaseURL: u, Token: token, Client: e.client()}
	return s, nil
}

func (s *session) engine(a *app) *lsync.Engine {
	return &lsync.Engine{DB: a.db, T: s.transport, DeviceID: s.deviceID, DeviceName: s.deviceName}
}

// lockPath is next to the database, so the CLI and the desktop app sharing
// one database share the lock (section 12).
func lockPath(a *app) string { return a.cfg.DBPath + ".lock" }

// runSync runs one sync cycle under the sync lock.
func (e *env) runSync(ctx context.Context, a *app, s *session, full bool) (*lsync.Report, error) {
	e.synced = true
	l, err := lsync.TryLock(lockPath(a))
	if err != nil {
		return nil, err
	}
	defer l.Unlock()
	return s.engine(a).Sync(ctx, full)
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
	if seq, err := maxOutboxSeq(ctx, a.db); err != nil || seq <= a.outboxSeq {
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

func maxOutboxSeq(ctx context.Context, db *store.DB) (int64, error) {
	var n int64
	err := db.QueryRowContext(ctx, `SELECT coalesce(max(seq), 0) FROM outbox`).Scan(&n)
	return n, err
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
		Use:   "login [<server-url>]",
		Short: "Pair this device with a lifed server",
		Long: `Pair this device with a lifed server and sync.

On the server, run "lifed pair" to get a one-time code, then enter it here
(or pass --code). The device token is stored in the OS keyring, never in the
config file. Without a keyring (a headless machine), use --print-token and set
LIFE_TOKEN to the printed token instead.

The URL defaults to server_url from config.toml. It must use https.`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 1 {
				return usagef("usage: life login [<server-url>]")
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
			if raw == "" {
				return usagef("no server URL: give one (life login https://…) or set server_url in %s", a.cfg.File)
			}
			u, err := url.Parse(strings.TrimRight(raw, "/"))
			if err != nil || u.Scheme != "https" || u.Host == "" {
				return &model.ValidationError{Field: "server-url", Msg: fmt.Sprintf("%q: want an https:// URL (TLS is always on)", raw)}
			}
			serverURL := u.String()
			if cur, _ := a.db.SyncState(ctx, store.StateServerURL); cur != "" && cur != serverURL {
				return fmt.Errorf("this device is paired with %s; run `life logout` first", cur)
			}
			if name == "" {
				name, _ = os.Hostname()
				if name == "" {
					name = "life"
				}
			}
			if code == "" {
				if !e.stdinTTY {
					return usagef("no pairing code: pass --code, or run life login in a terminal")
				}
				fmt.Fprint(e.stderr, "Pairing code (run `lifed pair` on the server): ")
				code = strings.TrimSpace(e.readLine())
			}
			tr := &lsync.HTTP{BaseURL: serverURL, Client: e.client()}
			resp, err := tr.Pair(ctx, code, name)
			if err != nil {
				return syncError{fmt.Errorf("pairing with %s: %w", serverURL, err)}
			}
			if printToken {
				fmt.Fprintln(e.stdout, resp.Token)
			} else if err := e.tokenStore().Set(serverURL, resp.Token); err != nil {
				return fmt.Errorf("%w\nThe device is paired, but its token could not be stored. Run `life login --print-token` "+
					"with a new code and set LIFE_TOKEN, or revoke this device with `lifed devices revoke %s`", err, resp.DeviceID)
			}
			err = a.db.Update(ctx, func(tx *store.Tx) error {
				if epoch, _ := tx.SyncState(store.StateEpoch); epoch != resp.Epoch {
					// Another server, or this one restored: start with a snapshot.
					tx.SetSyncState(store.StateEpoch, "")
					tx.SetSyncState(store.StateCursor, "")
				}
				for k, v := range map[string]string{store.StateServerURL: serverURL, store.StateDeviceID: resp.DeviceID,
					store.StateDeviceName: name} {
					if err := tx.SetSyncState(k, v); err != nil {
						return err
					}
				}
				return nil
			})
			if err != nil {
				return err
			}
			fmt.Fprintf(e.stderr, "Paired with %s as %q (device %s).\n", serverURL, name, resp.DeviceID)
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
			u, err := a.db.SyncState(ctx, store.StateServerURL)
			if err != nil {
				return err
			}
			if u == "" {
				fmt.Fprintln(e.stderr, "Not logged in.")
				return nil
			}
			if err := e.tokenStore().Delete(u); err != nil {
				return err
			}
			for _, k := range []string{store.StateServerURL, store.StateDeviceID} {
				if err := a.db.SetSyncState(ctx, k, ""); err != nil {
					return err
				}
			}
			n, _ := a.db.OutboxStats(ctx)
			fmt.Fprintf(e.stderr, "Logged out of %s. Local data is kept; %d changes wait for the next login.\n", u, n.Pending)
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
	cmd.AddCommand(e.syncStatusCommand())
	return cmd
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

// syncStatus is the stable JSON of `life sync status --json`.
type syncStatus struct {
	Server        string           `json:"server"`
	DeviceID      string           `json:"device_id"`
	DeviceName    string           `json:"device_name"`
	Cursor        string           `json:"cursor"`
	Epoch         string           `json:"epoch"`
	LastSync      string           `json:"last_sync"`
	LastError     string           `json:"last_error"`
	LastErrorAt   string           `json:"last_error_at"`
	Pending       int              `json:"pending"`
	Rejected      []rejectedChange `json:"rejected"`
	OpenConflicts int              `json:"open_conflicts"`
}

type rejectedChange struct {
	Entity string `json:"entity"`
	ID     string `json:"id"`
	Error  string `json:"error"`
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
			st := syncStatus{Rejected: []rejectedChange{}}
			for k, p := range map[string]*string{store.StateServerURL: &st.Server, store.StateDeviceID: &st.DeviceID,
				store.StateDeviceName: &st.DeviceName, store.StateCursor: &st.Cursor, store.StateEpoch: &st.Epoch,
				store.StateLastSync: &st.LastSync, store.StateLastError: &st.LastError, store.StateLastErrorAt: &st.LastErrorAt} {
				if *p, err = a.db.SyncState(ctx, k); err != nil {
					return err
				}
			}
			ob, err := a.db.Outbox(ctx)
			if err != nil {
				return err
			}
			st.Pending = len(ob)
			for _, o := range ob {
				if o.Rejected {
					st.Rejected = append(st.Rejected, rejectedChange{Entity: string(o.Entity), ID: o.EntityID, Error: o.LastError})
				}
			}
			cs, err := a.db.Conflicts(ctx, false)
			if err != nil {
				return err
			}
			st.OpenConflicts = len(cs)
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

// conflictJSON is the stable JSON of `life conflicts --json`.
type conflictJSON struct {
	ID       string                `json:"id"`
	Kind     string                `json:"kind"` // field | copy | dav
	Entity   string                `json:"entity"`
	ObjectID string                `json:"object_id"`
	Title    string                `json:"title"`
	Fields   []merge.FieldConflict `json:"fields,omitempty"`
	// Properties and Local: a calendar or contact conflict keeps the
	// properties both sides changed and this device's whole version.
	Properties []string `json:"properties,omitempty"`
	Local      string   `json:"local,omitempty"`
	Created    string   `json:"created"`
}

func (e *env) conflictsCommand() *cobra.Command {
	var all bool
	list := func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		a, err := e.open(ctx)
		if err != nil {
			return err
		}
		out, err := e.listConflicts(ctx, a, all)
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

// listConflicts returns field conflicts (newest first), then conflict copies.
func (e *env) listConflicts(ctx context.Context, a *app, all bool) ([]conflictJSON, error) {
	cs, err := a.db.Conflicts(ctx, all)
	if err != nil {
		return nil, err
	}
	out := []conflictJSON{}
	for _, c := range cs {
		cj := conflictJSON{ID: c.ID, Kind: "field", Entity: string(c.Entity), ObjectID: c.EntityID, Created: c.Created.String()}
		var lv struct {
			Fields     []merge.FieldConflict `json:"fields"`
			Properties []string              `json:"properties"`
			Local      struct {
				Raw string `json:"raw"`
			} `json:"local"`
		}
		json.Unmarshal(c.LosingVersion, &lv)
		cj.Fields = lv.Fields
		if c.Entity == model.EntityDav {
			cj.Kind, cj.Properties, cj.Local = "dav", lv.Properties, lv.Local.Raw
			if o, err := a.db.DavAny(ctx, c.EntityID); err == nil && o.Summary != nil {
				cj.Title = *o.Summary
			}
		}
		if it, err := a.db.ItemAny(ctx, c.EntityID); err == nil {
			cj.Title = it.DisplayTitle()
		}
		out = append(out, cj)
	}
	copies, err := a.db.Items(ctx, store.ItemFilter{Tags: []string{merge.ConflictTag}, Archived: store.ArchivedInclude})
	if err != nil {
		return nil, err
	}
	for _, it := range copies {
		out = append(out, conflictJSON{ID: it.ID, Kind: "copy", Entity: string(model.EntityItem), ObjectID: it.ID,
			Title: it.DisplayTitle(), Created: it.Created.String()})
	}
	return out, nil
}

// findConflict resolves a field conflict by ID or unique ID prefix.
func (e *env) findConflict(ctx context.Context, a *app, ref string) (*conflictJSON, error) {
	cs, err := e.listConflicts(ctx, a, true)
	if err != nil {
		return nil, err
	}
	var found []conflictJSON
	for _, c := range cs {
		if c.Kind != "copy" && strings.HasPrefix(c.ID, strings.ToUpper(ref)) {
			found = append(found, c)
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("no field conflict %q: %w", ref, store.ErrNotFound)
	case 1:
		return &found[0], nil
	}
	return nil, usagef("%q matches %d conflicts; give more of the ID", ref, len(found))
}
