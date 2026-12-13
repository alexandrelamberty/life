package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"life/core/client"
	lsync "life/core/sync"
	"life/core/syncapi"
)

// life server backups: the server's backups, for an admin device (decision 0073).

func (e *env) serverCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "server",
		Short: "Look after the server from this device (admin devices only)",
		Args:  noArgs,
	}
	cmd.AddCommand(e.serverBackupsCommand())
	return cmd
}

func (e *env) serverBackupsCommand() *cobra.Command {
	list := func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		s, err := e.adminSession(ctx)
		if err != nil {
			return err
		}
		b, err := s.Transport.Backups(ctx)
		if err != nil {
			return adminError(err)
		}
		if e.format == "json" {
			return writeJSON(e.stdout, b)
		}
		if len(b.Backups) == 0 {
			fmt.Fprintf(e.stdout, "No backups in %s on the server. Make one with `life server backups now`.\n", b.Settings.Dir)
		} else {
			tb := e.newTable("NAME", "CREATED", "DATABASE", "FILES", "VERSION")
			for _, i := range b.Backups {
				files := strconv.Itoa(i.Blobs) + " (" + humanSize(i.BlobBytes) + ")"
				if i.MissingBlob > 0 {
					files += fmt.Sprintf(", %d missing", i.MissingBlob)
				}
				tb.row(i.Name, i.Created.Local().Format("2006-01-02 15:04"), humanSize(i.DBBytes), files, i.Version)
			}
			tb.flush()
			fmt.Fprintf(e.stdout, "In %s on the server.\n", b.Settings.Dir)
		}
		if r := b.Restore; r != nil {
			fmt.Fprintln(e.stdout, restoreLine(r))
		}
		return nil
	}
	cmd := &cobra.Command{
		Use:   "backups",
		Short: "List, make, schedule, download and restore the server's backups",
		Long: "The server's own backups (lifed backups on the server), from an admin device.\n" +
			"A restore runs while the server does; clients reload its data on their next sync.",
		Args: noArgs,
		RunE: list,
	}
	cmd.AddCommand(&cobra.Command{Use: "list", Short: "List the backups, newest first", Args: noArgs, RunE: list})

	cmd.AddCommand(&cobra.Command{
		Use:   "now",
		Short: "Make a backup on the server now",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			s, err := e.adminSession(ctx)
			if err != nil {
				return err
			}
			info, err := s.Transport.BackupNow(ctx)
			if err != nil {
				return adminError(err)
			}
			if e.format == "json" {
				return writeJSON(e.stdout, info)
			}
			fmt.Fprintf(e.stdout, "Backed up as %s: database %s, %d attachment files.\n", info.Name, humanSize(info.DBBytes), info.Blobs)
			if info.MissingBlob > 0 {
				fmt.Fprintf(e.stdout, "%d attachment files are not on the server yet (their devices have not uploaded them).\n", info.MissingBlob)
			}
			return nil
		},
	})

	var at, dir string
	var off bool
	var keep int
	schedule := &cobra.Command{
		Use:   "schedule",
		Short: "Show or change where and when the server backs itself up",
		Long: "Without flags, show the backup settings. --at sets the daily time (HH:MM, the\n" +
			"server's time zone), --off turns the daily backup off, --keep is how many days\n" +
			"of backups are kept and --dir is the backup folder on the server (an absolute path).",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			s, err := e.adminSession(ctx)
			if err != nil {
				return err
			}
			f := cmd.Flags()
			if f.Changed("at") && off {
				return usagef("give --at or --off, not both")
			}
			b, err := s.Transport.Backups(ctx)
			if err != nil {
				return adminError(err)
			}
			set := &b.Settings
			if f.Changed("at") || off || f.Changed("keep") || f.Changed("dir") {
				if f.Changed("at") {
					set.At = at
				}
				if off {
					set.At = ""
				}
				if f.Changed("keep") {
					set.KeepDays = keep
				}
				if f.Changed("dir") {
					set.Dir = dir
				}
				if set, err = s.Transport.SetBackupSettings(ctx, *set); err != nil {
					return adminError(err)
				}
			}
			if e.format == "json" {
				return writeJSON(e.stdout, set)
			}
			when := "off (life server backups schedule --at 03:00)"
			if set.At != "" {
				when = "every day at " + set.At + " (server time)"
			}
			fmt.Fprintf(e.stdout, "Directory:  %s\nSchedule:   %s\nKeep:       %d days\n", set.Dir, when, set.KeepDays)
			if set.Last != "" {
				fmt.Fprintf(e.stdout, "Last:       %s\n", set.Last)
			}
			if set.LastError != "" {
				fmt.Fprintf(e.stdout, "Last error: %s\n", set.LastError)
			}
			return nil
		},
	}
	schedule.Flags().StringVar(&at, "at", "", "daily time, HH:MM")
	schedule.Flags().BoolVar(&off, "off", false, "no daily backup")
	schedule.Flags().IntVar(&keep, "keep", 14, "days of backups to keep")
	schedule.Flags().StringVar(&dir, "dir", "", "backup folder on the server (absolute path)")
	cmd.AddCommand(schedule)

	var out string
	download := &cobra.Command{
		Use:   "download <name>",
		Short: "Download a backup as a tar file",
		Long: "Download a backup with its attachment files as a tar file (default\n" +
			"lifed-backup-<name>.tar here; - writes to standard output). Unpacked, its\n" +
			"<name> folder can be restored on a server with lifed restore <folder>.",
		Args: exactArgs(1, "<name>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			s, err := e.adminSession(ctx)
			if err != nil {
				return err
			}
			body, err := s.Transport.DownloadBackup(ctx, args[0])
			if err != nil {
				return adminError(err)
			}
			defer body.Close()
			if out == "-" {
				_, err := io.Copy(e.stdout, body)
				return err
			}
			if out == "" {
				out = "lifed-backup-" + args[0] + ".tar"
			}
			f, err := os.OpenFile(out+".partial", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
			if err != nil {
				return err
			}
			n, err := io.Copy(f, body)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err == nil {
				err = os.Rename(out+".partial", out)
			}
			if err != nil {
				os.Remove(out + ".partial")
				return syncError{err}
			}
			fmt.Fprintf(e.stderr, "Saved %s (%s).\n", out, humanSize(n))
			return nil
		},
	}
	download.Flags().StringVarP(&out, "output", "o", "", "file to write (- = standard output)")
	cmd.AddCommand(download)

	var yes bool
	restore := &cobra.Command{
		Use:   "restore <name>",
		Short: "Replace the server's data with a backup, while the server runs",
		Long: "Replace the server's data with a backup. The server checks the backup first,\n" +
			"keeps its current database as lifed.db.before-restore-<time> and its devices as\n" +
			"they are now, and gets a new epoch: every client reloads the server's data on its\n" +
			"next sync and sends its unsynced changes again. Asks to type the backup's name,\n" +
			"unless --yes is given.",
		Args: exactArgs(1, "<name>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			name := args[0]
			s, err := e.adminSession(ctx)
			if err != nil {
				return err
			}
			if !yes {
				if !e.stdinTTY {
					return usagef("restore needs --yes when not run from a terminal")
				}
				fmt.Fprintf(e.stderr, "This replaces everything on the server with backup %s.\nType its name to go on: ", name)
				if strings.TrimSpace(e.readLine()) != name {
					fmt.Fprintln(e.stderr, "not restored")
					return nil
				}
			}
			if _, err := s.Transport.RestoreBackup(ctx, name); err != nil {
				return adminError(err)
			}
			fmt.Fprintf(e.stderr, "Restoring %s…\n", name)
			r, err := waitRestore(ctx, s, name)
			if err != nil {
				return err
			}
			if e.format == "json" {
				return writeJSON(e.stdout, r)
			}
			fmt.Fprintln(e.stdout, restoreLine(r))
			if r.State == syncapi.RestoreFailed {
				return errors.New("restore failed")
			}
			fmt.Fprintln(e.stdout, "Clients reload the server's data on their next sync (life sync here).")
			return nil
		},
	}
	restore.Flags().BoolVar(&yes, "yes", false, "do not ask to type the backup's name")
	cmd.AddCommand(restore)
	return cmd
}

// waitRestore polls the server until the restore of name ends. The server
// answers 503 while it swaps the database in.
func waitRestore(ctx context.Context, s *client.Session, name string) (*syncapi.RestoreStatus, error) {
	for {
		b, err := s.Transport.Backups(ctx)
		var he *lsync.HTTPError
		switch {
		case errors.As(err, &he) && he.Status == 503:
		case err != nil:
			return nil, adminError(err)
		case b.Restore == nil || b.Restore.Name != name:
			return nil, syncError{errors.New("the server lost track of the restore (did it restart?); see: life server backups")}
		case b.Restore.State != syncapi.RestoreRunning:
			return b.Restore, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func restoreLine(r *syncapi.RestoreStatus) string {
	switch r.State {
	case syncapi.RestoreRunning:
		return fmt.Sprintf("Restoring %s since %s.", r.Name, r.Started.Local().Format("15:04"))
	case syncapi.RestoreFailed:
		return fmt.Sprintf("Restoring %s failed: %s. Nothing was changed.", r.Name, r.Error)
	}
	line := fmt.Sprintf("Restored %s, new epoch %s", r.Name, r.Epoch)
	if r.Files > 0 {
		line += fmt.Sprintf(", %d attachment files copied back", r.Files)
	}
	if r.Error != "" {
		line += "; " + r.Error
	}
	return line + "."
}
