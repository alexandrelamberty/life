package main

// Maintenance commands (section 14, decision 0027): collections, export,
// check, backup and restore.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"life/core/blobs"
	"life/core/exportfmt"
	"life/core/model"
	"life/core/store"
	lsync "life/core/sync"
	"life/server/config"
)

// lockServer takes the lock `lifed serve` holds on its data directory, so
// a restore never swaps the database under a running server.
func lockServer(cfg *config.Config) (*lsync.Lock, error) {
	l, err := lsync.TryLock(filepath.Join(cfg.DataDir, "lifed.lock"))
	if errors.Is(err, lsync.ErrLocked) {
		return nil, fmt.Errorf("lifed is running on %s; stop it first", cfg.DataDir)
	}
	return l, err
}

func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func withDB(loadConfig func() (*config.Config, error), fn func(cmd *cobra.Command, args []string, db *store.DB) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		db, err := openDB(cmd.Context(), cfg)
		if err != nil {
			return err
		}
		defer db.Close()
		return fn(cmd, args, db)
	}
}

func kindFlag(s string) (model.CollectionKind, error) {
	switch strings.ToLower(s) {
	case "":
		return "", nil
	case "notebook":
		return model.KindNotebook, nil
	case "calendar":
		return model.KindCalendar, nil
	case "addressbook":
		return model.KindAddressbook, nil
	}
	return "", fmt.Errorf("--kind %q: want notebook, calendar or addressbook", s)
}

// findCollection finds a live collection by slug (and kind, when several
// share the slug).
func findCollection(ctx context.Context, db *store.DB, slug string, kind model.CollectionKind) (*model.Collection, error) {
	cs, err := db.Collections(ctx, kind)
	if err != nil {
		return nil, err
	}
	var found []*model.Collection
	for _, c := range cs {
		if c.Slug == slug {
			found = append(found, c)
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("no collection %q", slug)
	case 1:
		return found[0], nil
	}
	return nil, fmt.Errorf("several collections are called %q; choose one with --kind", slug)
}

func collectionsCmd(loadConfig func() (*config.Config, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "collections",
		Short: "List, create, rename or delete notebooks, calendars and address books",
	}
	var asJSON bool
	list := &cobra.Command{
		Use:   "list",
		Short: "List collections with their number of objects",
		Args:  cobra.NoArgs,
		RunE: withDB(loadConfig, func(cmd *cobra.Command, _ []string, db *store.DB) error {
			ctx := cmd.Context()
			cs, err := db.Collections(ctx, "")
			if err != nil {
				return err
			}
			type row struct {
				*model.Collection
				Objects int   `json:"objects"`
				SyncRev int64 `json:"sync_rev"`
			}
			rows := []row{}
			for _, c := range cs {
				r := row{Collection: c}
				if c.Kind == model.KindNotebook {
					its, err := db.Items(ctx, store.ItemFilter{CollectionID: c.ID, Archived: store.ArchivedInclude})
					if err != nil {
						return err
					}
					r.Objects = len(its)
				} else {
					objs, err := db.DavObjects(ctx, c.ID)
					if err != nil {
						return err
					}
					r.Objects = len(objs)
				}
				if r.SyncRev, err = db.CollectionSyncRev(ctx, c.ID); err != nil {
					return err
				}
				rows = append(rows, r)
			}
			if asJSON {
				return printJSON(cmd.OutOrStdout(), rows)
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(w, "KIND\tSLUG\tNAME\tOBJECTS\tCOMPONENTS\tSYNC REV\tID")
			for _, r := range rows {
				var comps []string
				for _, c := range r.Components {
					comps = append(comps, string(c))
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%s\t%d\t%s\n", r.Kind, r.Slug, r.DisplayName, r.Objects,
					strings.Join(comps, ","), r.SyncRev, r.ID)
			}
			return w.Flush()
		}),
	}
	list.Flags().BoolVar(&asJSON, "json", false, "print JSON")

	var kind, name, color, desc string
	var comps []string
	newCmd := &cobra.Command{
		Use:   "new <slug> --kind calendar|addressbook|notebook",
		Short: "Create a collection (it reaches clients with their next sync)",
		Args:  cobra.ExactArgs(1),
		RunE: withDB(loadConfig, func(cmd *cobra.Command, args []string, db *store.DB) error {
			k, err := kindFlag(kind)
			if err != nil {
				return err
			}
			if k == "" {
				return errors.New("--kind is required: notebook, calendar or addressbook")
			}
			c := &model.Collection{ID: model.NewID(), Kind: k, Slug: args[0], DisplayName: name, Color: color,
				Description: desc, Created: model.Now(), Updated: model.Now()}
			if c.DisplayName == "" {
				c.DisplayName = args[0]
			}
			if len(comps) > 0 && k != model.KindCalendar {
				return errors.New("--components is for calendars")
			}
			for _, part := range comps {
				comp := model.Component(strings.ToUpper(strings.TrimSpace(part)))
				if !comp.Calendar() {
					return fmt.Errorf("--components %q: want VEVENT, VTODO or VJOURNAL", part)
				}
				if !slices.Contains(c.Components, comp) {
					c.Components = append(c.Components, comp)
				}
			}
			if k == model.KindCalendar && len(c.Components) == 0 {
				c.Components = []model.Component{model.CompEvent, model.CompTodo, model.CompJournal}
			}
			if err := db.ServerUpdate(cmd.Context(), func(tx *store.Tx) error { return tx.PutCollection(c) }); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Created %s %q (%s).\n", c.Kind, c.Slug, c.ID)
			return nil
		}),
	}
	newCmd.Flags().StringVar(&kind, "kind", "", "notebook, calendar or addressbook")
	newCmd.Flags().StringVar(&name, "name", "", "display name (default: the slug)")
	newCmd.Flags().StringVar(&color, "color", "", "colour as #RRGGBB")
	newCmd.Flags().StringVar(&desc, "description", "", "description")
	newCmd.Flags().StringSliceVar(&comps, "components", nil, "VEVENT,VTODO,VJOURNAL (calendars; default all three)")

	var renameKind, newName string
	rename := &cobra.Command{
		Use:   "rename <slug> <new-slug>",
		Short: "Rename a collection; its URL under /dav/ changes, so DAV clients must add it again",
		Args:  cobra.ExactArgs(2),
		RunE: withDB(loadConfig, func(cmd *cobra.Command, args []string, db *store.DB) error {
			k, err := kindFlag(renameKind)
			if err != nil {
				return err
			}
			c, err := findCollection(cmd.Context(), db, args[0], k)
			if err != nil {
				return err
			}
			if c.DisplayName == c.Slug {
				c.DisplayName = args[1]
			}
			if newName != "" {
				c.DisplayName = newName
			}
			c.Slug, c.Updated = args[1], model.Now()
			if err := db.ServerUpdate(cmd.Context(), func(tx *store.Tx) error { return tx.PutCollection(c) }); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Renamed %s %q to %q.\n", c.Kind, args[0], args[1])
			return nil
		}),
	}
	rename.Flags().StringVar(&renameKind, "kind", "", "notebook, calendar or addressbook, when several have the slug")
	rename.Flags().StringVar(&newName, "name", "", "new display name")

	var rmKind string
	var yes bool
	rm := &cobra.Command{
		Use:   "rm <slug>",
		Short: "Delete a collection; a calendar or address book takes its objects with it (--yes)",
		Args:  cobra.ExactArgs(1),
		RunE: withDB(loadConfig, func(cmd *cobra.Command, args []string, db *store.DB) error {
			ctx := cmd.Context()
			k, err := kindFlag(rmKind)
			if err != nil {
				return err
			}
			c, err := findCollection(ctx, db, args[0], k)
			if err != nil {
				return err
			}
			if c.Kind != model.KindNotebook {
				objs, err := db.DavObjects(ctx, c.ID)
				if err != nil {
					return err
				}
				if len(objs) > 0 && !yes {
					return fmt.Errorf("%s %q holds %d objects, which would be deleted with it; add --yes", c.Kind, c.Slug, len(objs))
				}
			}
			if err := db.ServerUpdate(ctx, func(tx *store.Tx) error { return tx.DeleteCollection(c.ID, model.Now()) }); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Deleted %s %q.\n", c.Kind, c.Slug)
			return nil
		}),
	}
	rm.Flags().StringVar(&rmKind, "kind", "", "notebook, calendar or addressbook, when several have the slug")
	rm.Flags().BoolVar(&yes, "yes", false, "also delete the objects of a calendar or address book")
	cmd.AddCommand(list, newCmd, rename, rm)
	return cmd
}

func exportCmd(loadConfig func() (*config.Config, error)) *cobra.Command {
	var git bool
	cmd := &cobra.Command{
		Use:   "export <dir>",
		Short: "Write every item, event, task, journal entry and contact as readable files (--git: and commit them)",
		Long: "Write the server's data in the export format of `life export` (spec section 10):\n" +
			"items as Markdown, calendar and contact objects byte for byte, and a manifest.\n" +
			"The directory must be missing, empty or an earlier export. Safe while the server runs.",
		Args: cobra.ExactArgs(1),
		RunE: withDB(loadConfig, func(cmd *cobra.Command, args []string, db *store.DB) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			files := exportfmt.Files{Blobs: blobs.New(cfg.BlobDir(), cfg.Limits.BlobBytes)}
			m, err := exportfmt.Export(cmd.Context(), db, args[0], time.Now(), files)
			if err != nil {
				return err
			}
			var parts []string
			for _, k := range []string{"notebooks", "calendars", "addressbooks", "items", "dav_objects", "attachments"} {
				parts = append(parts, fmt.Sprintf("%d %s", m.Counts[k], strings.ReplaceAll(k, "_", " ")))
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Exported %s to %s (rev %d).\n", strings.Join(parts, ", "), args[0], m.Cursor)
			if n := len(m.MissingFiles); n > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "Warning: %d attachment files are missing from %s; manifest.json lists them. Run lifed check --blobs.\n", n, cfg.BlobDir())
			}
			if git {
				committed, err := exportfmt.Commit(cmd.Context(), args[0], m)
				if err != nil {
					return err
				}
				if committed {
					fmt.Fprintln(cmd.OutOrStdout(), "Committed.")
				} else {
					fmt.Fprintln(cmd.OutOrStdout(), "No changes since the last commit.")
				}
			}
			return nil
		}),
	}
	cmd.Flags().BoolVar(&git, "git", false, "commit the export in that directory (git init on first use)")
	return cmd
}

func checkCmd(loadConfig func() (*config.Config, error)) *cobra.Command {
	var asJSON, hashes, noFiles bool
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Check the database: SQLite, change log, DAV objects and etags, collections, search index, attachment files",
		Long: "Check the database. Read-only and safe while the server runs. Exits 1 when a check fails.\n" +
			"Every live attachment's file must be in the blob folder; --blobs also reads each file and checks its SHA-256.\n" +
			"--no-files checks the database alone, e.g. a backup copy away from its blob folder.",
		Args: cobra.NoArgs,
		RunE: withDB(loadConfig, func(cmd *cobra.Command, _ []string, db *store.DB) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			rs, err := db.Check(cmd.Context())
			if err != nil {
				return err
			}
			if hashes && noFiles {
				return errors.New("--blobs and --no-files exclude each other")
			}
			if !noFiles {
				fr, err := checkFiles(cmd.Context(), db, blobs.New(cfg.BlobDir(), cfg.Limits.BlobBytes), hashes)
				if err != nil {
					return err
				}
				rs = append(rs, fr)
			}
			failed := 0
			for _, r := range rs {
				if !r.OK {
					failed++
				}
			}
			if asJSON {
				if err := printJSON(cmd.OutOrStdout(), rs); err != nil {
					return err
				}
			} else {
				w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
				for _, r := range rs {
					status := "ok"
					if !r.OK {
						status = "FAIL"
					}
					fmt.Fprintf(w, "%s\t%s\t%s\n", r.Name, status, r.Detail)
				}
				w.Flush()
			}
			if failed > 0 {
				return fmt.Errorf("%d of %d checks failed", failed, len(rs))
			}
			return nil
		}),
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	cmd.Flags().BoolVar(&hashes, "blobs", false, "also read every attachment file and check its SHA-256 (slow)")
	cmd.Flags().BoolVar(&noFiles, "no-files", false, "skip the attachment files: check the database alone")
	return cmd
}

// checkFiles checks that the file of every live attachment is in the blob
// folder, with the size the row says (and, with hashes, the right digest).
func checkFiles(ctx context.Context, db *store.DB, bs *blobs.Store, hashes bool) (store.CheckResult, error) {
	as, err := db.Attachments(ctx)
	if err != nil {
		return store.CheckResult{}, err
	}
	var problems []string
	seen := map[string]bool{}
	for _, a := range as {
		if seen[a.SHA256] {
			continue
		}
		seen[a.SHA256] = true
		fi, err := os.Stat(bs.Path(a.SHA256))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			problems = append(problems, fmt.Sprintf("attachment %s (%s): file %s missing", a.ID, a.Filename, a.SHA256))
			continue
		case err != nil:
			return store.CheckResult{}, err
		case fi.Size() != a.Size:
			problems = append(problems, fmt.Sprintf("attachment %s (%s): file has %d bytes, the row says %d", a.ID, a.Filename, fi.Size(), a.Size))
			continue
		}
		if hashes {
			var mm *blobs.MismatchError
			if err := bs.Verify(a.SHA256); errors.As(err, &mm) {
				problems = append(problems, fmt.Sprintf("attachment %s (%s): file is damaged (SHA-256 %s)", a.ID, a.Filename, mm.Got))
			} else if err != nil {
				return store.CheckResult{}, err
			}
		}
	}
	r := store.CheckResult{Name: "attachment files", OK: len(problems) == 0}
	if r.OK {
		r.Detail = fmt.Sprintf("%d files present", len(seen))
		if hashes {
			r.Detail = fmt.Sprintf("%d files present, SHA-256 checked", len(seen))
		}
		return r, nil
	}
	if len(problems) > 10 {
		problems = append(problems[:10], fmt.Sprintf("… and %d more", len(problems)-10))
	}
	r.Detail = strings.Join(problems, "; ")
	return r, nil
}

func backupCmd(loadConfig func() (*config.Config, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "backup <file>",
		Short: "Write a consistent copy of the database to a new file (safe while the server runs)",
		Args:  cobra.ExactArgs(1),
		RunE: withDB(loadConfig, func(cmd *cobra.Command, args []string, db *store.DB) error {
			if err := db.BackupTo(cmd.Context(), args[0]); err != nil {
				return err
			}
			fi, err := os.Stat(args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Backed up to %s (%s bytes).\n", args[0], strconv.FormatInt(fi.Size(), 10))
			return nil
		}),
	}
}

func restoreCmd(loadConfig func() (*config.Config, error)) *cobra.Command {
	var yes, force bool
	cmd := &cobra.Command{
		Use:   "restore <backup-file> --yes",
		Short: "Replace the database with a backup and start a new epoch (the server must be stopped)",
		Long: `Replace the database with a backup made by ` + "`lifed backup`" + ` (or a Litestream restore).

The backup is copied next to the database, migrated and checked; the current
database is kept as lifed.db.before-restore-<time>. The server gets a new
epoch, so every client reloads the server state on its next sync and sends
its unsynced changes again (spec section 14). Devices paired after the backup
was made must pair again.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			if !yes {
				return errors.New("restore replaces the server database; run it again with --yes")
			}
			lock, err := lockServer(cfg)
			if err != nil {
				return err
			}
			defer lock.Unlock()
			return restore(cmd.Context(), cmd.OutOrStdout(), cfg, args[0], force)
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm: replace the database")
	cmd.Flags().BoolVar(&force, "force", false, "restore even when the backup fails `lifed check`")
	return cmd
}

func restore(ctx context.Context, w io.Writer, cfg *config.Config, backup string, force bool) error {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return err
	}
	dbPath := cfg.DBPath()
	staged := dbPath + ".restoring"
	removeDB(staged)
	if err := copyFile(backup, staged); err != nil {
		return err
	}
	db, err := store.Open(ctx, staged, store.RoleServer) // migrates an older backup
	if err != nil {
		removeDB(staged)
		return fmt.Errorf("%s: %w", backup, err)
	}
	rs, err := db.Check(ctx)
	if err == nil {
		for _, r := range rs {
			if !r.OK && !force {
				err = fmt.Errorf("the backup fails the %s check (%s); nothing was changed; --force restores it anyway", r.Name, r.Detail)
				break
			}
		}
	}
	if err == nil {
		// Checkpoint, so the staged database is one file again.
		_, err = db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	}
	db.Close()
	if err != nil {
		removeDB(staged)
		return err
	}

	keep := ""
	if _, err := os.Stat(dbPath); err == nil {
		keep = dbPath + ".before-restore-" + time.Now().UTC().Format("20060102T150405Z")
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if err := os.Rename(dbPath+suffix, keep+suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		os.Remove(staged + suffix)
	}
	if err := os.Rename(staged, dbPath); err != nil {
		return err
	}
	db, err = store.Open(ctx, dbPath, store.RoleServer)
	if err != nil {
		return err
	}
	defer db.Close()
	epoch, err := db.NewEpoch(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "Restored %s into %s, new epoch %s.\n", backup, dbPath, epoch)
	if keep != "" {
		fmt.Fprintf(w, "The previous database is kept as %s.\n", keep)
	}
	fmt.Fprintln(w, "Clients reload the server state on their next sync and send their unsynced changes again.")
	return nil
}

func removeDB(path string) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		os.Remove(path + suffix)
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
