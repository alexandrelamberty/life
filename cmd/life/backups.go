package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"life/core/client"
)

// life backups and life restore: this device's own backups (decision 0074).

func (e *env) backupsCommand() *cobra.Command {
	var onShare bool
	list := func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		a, err := e.open(ctx)
		if err != nil {
			return err
		}
		s, err := a.c.BackupSettings(ctx)
		if err != nil {
			return err
		}
		if onShare && s.Share == "" {
			return usagef("the backups are not copied to a share: life backups schedule --share <name>")
		}
		var ls []client.BackupInfo
		where := s.Dir
		if onShare {
			ls, err = a.c.ShareBackups(ctx)
			where = "share " + s.Share
			if s.SharePath != "" {
				where += ", folder " + s.SharePath
			}
		} else {
			ls, err = a.c.Backups(ctx)
		}
		if err != nil {
			return err
		}
		if e.format == "json" {
			return writeJSON(e.stdout, ls)
		}
		if len(ls) == 0 {
			fmt.Fprintf(e.stdout, "No backups in %s. Make one with `life backups now`.\n", where)
			return nil
		}
		tb := e.newTable("NAME", "CREATED", "DATABASE", "FILES", "DEVICE", "VERSION")
		for _, b := range ls {
			files := strconv.Itoa(b.Blobs) + " (" + humanSize(b.BlobBytes) + ")"
			if b.MissingBlob > 0 {
				files += fmt.Sprintf(", %d not on this device", b.MissingBlob)
			}
			tb.row(b.Name, b.Created.In(a.c.Location()).Format("2006-01-02 15:04"), humanSize(b.DBBytes), files, b.Device, b.Version)
		}
		tb.flush()
		fmt.Fprintf(e.stdout, "In %s.\n", where)
		if onShare {
			fmt.Fprintf(e.stdout, "Restore one with life restore %s:<name>.\n", s.Share)
		}
		return nil
	}
	cmd := &cobra.Command{
		Use:   "backups",
		Short: "List, make and schedule this device's own backups",
		Long: "This device's own backups: the database (checked), config.toml and the attachment\n" +
			"files, in a folder per backup; the files are shared by every backup. For a device\n" +
			"used without a server, or as a copy of its own. A paired device's data is also on\n" +
			"the server, which has its own backups (life server backups).",
		Args: noArgs,
		RunE: list,
	}
	lc := &cobra.Command{Use: "list", Short: "List the backups, newest first", Args: noArgs, RunE: list}
	for _, c := range []*cobra.Command{cmd, lc} {
		c.Flags().BoolVar(&onShare, "share", false, "list the copies on the share instead")
	}
	cmd.AddCommand(lc)

	var due bool
	now := &cobra.Command{
		Use:   "now",
		Short: "Make a backup now, then remove those older than the days kept",
		Long: "Make a backup now. With --due, only when the daily time (life backups schedule --at)\n" +
			"has passed and today's backup was not made yet: for a timer that runs it often.",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			t := e.clock().In(a.c.Location())
			var info *client.BackupInfo
			if due {
				info, err = a.c.BackupIfDue(ctx, t)
			} else {
				info, err = a.c.Backup(ctx, t)
			}
			if err != nil && info == nil {
				return err
			}
			if info == nil {
				if e.format == "json" {
					return writeJSON(e.stdout, nil)
				}
				fmt.Fprintln(e.stderr, "No backup due.")
				return nil
			}
			if e.format == "json" {
				if werr := writeJSON(e.stdout, info); werr != nil {
					return werr
				}
				return err
			}
			s, _ := a.c.BackupSettings(ctx)
			fmt.Fprintf(e.stdout, "Backed up as %s in %s: database %s, %d attachment files.\n", info.Name, s.Dir,
				humanSize(info.DBBytes), info.Blobs)
			if info.MissingBlob > 0 {
				fmt.Fprintf(e.stdout, "%d attachment files are not on this device (they are on the server).\n", info.MissingBlob)
			}
			if s.Share != "" && err == nil {
				fmt.Fprintf(e.stdout, "Copied to share %s.\n", s.Share)
			}
			return err
		},
	}
	now.Flags().BoolVar(&due, "due", false, "only when the daily backup is due")
	cmd.AddCommand(now)

	var at, dir, share string
	var off, noShare bool
	var keep int
	schedule := &cobra.Command{
		Use:   "schedule",
		Short: "Show or change where and when this device backs itself up",
		Long: "Without flags, show the backup settings. --at sets the daily time (HH:MM), --off\n" +
			"turns it off, --keep is how many days of backups are kept (the newest is always\n" +
			"kept) and --dir is the backup folder (an absolute path: another disk, a NAS share).\n" +
			"--share name[:folder] copies each backup to a network share (life shares) as well,\n" +
			"which keeps the same days; --no-share stops it.\n" +
			"The desktop and Android apps make the daily backup; with the CLI alone, run\n" +
			"`life backups now --due` from a timer.",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			f := cmd.Flags()
			if f.Changed("at") && off {
				return usagef("give --at or --off, not both")
			}
			if f.Changed("share") && noShare {
				return usagef("give --share or --no-share, not both")
			}
			s, err := a.c.BackupSettings(ctx)
			if err != nil {
				return err
			}
			if f.Changed("at") || off || f.Changed("keep") || f.Changed("dir") || f.Changed("share") || noShare {
				if f.Changed("share") {
					s.Share, s.SharePath, _ = strings.Cut(share, ":")
				}
				if noShare {
					s.Share, s.SharePath = "", ""
				}
				if f.Changed("at") {
					s.At = at
				}
				if off {
					s.At = ""
				}
				if f.Changed("keep") {
					s.KeepDays = keep
				}
				if f.Changed("dir") {
					s.Dir = dir
				}
				if s, err = a.c.SetBackupSettings(ctx, s); err != nil {
					return err
				}
			}
			if e.format == "json" {
				return writeJSON(e.stdout, s)
			}
			when := "off (life backups schedule --at 03:00)"
			if s.At != "" {
				when = "every day at " + s.At + " (while the app runs, or life backups now --due)"
			}
			fmt.Fprintf(e.stdout, "Directory:  %s\nSchedule:   %s\nKeep:       %d days\n", s.Dir, when, s.KeepDays)
			if s.Share != "" {
				fmt.Fprintf(e.stdout, "Copy to:    share %s", s.Share)
				if s.SharePath != "" {
					fmt.Fprintf(e.stdout, ", folder %s", s.SharePath)
				}
				fmt.Fprintln(e.stdout)
			}
			if s.Last != "" {
				fmt.Fprintf(e.stdout, "Last:       %s\n", s.Last)
			}
			if s.LastError != "" {
				fmt.Fprintf(e.stdout, "Last error: %s\n", s.LastError)
			}
			return nil
		},
	}
	schedule.Flags().StringVar(&at, "at", "", "daily time, HH:MM")
	schedule.Flags().BoolVar(&off, "off", false, "no daily backup")
	schedule.Flags().IntVar(&keep, "keep", 14, "days of backups to keep")
	schedule.Flags().StringVar(&dir, "dir", "", "backup folder (absolute path)")
	schedule.Flags().StringVar(&share, "share", "", "also copy each backup to this share: name[:folder]")
	schedule.Flags().BoolVar(&noShare, "no-share", false, "stop copying backups to a share")
	cmd.AddCommand(schedule)
	return cmd
}

func (e *env) restoreCommand() *cobra.Command {
	var yes, force bool
	cmd := &cobra.Command{
		Use:   "restore <backup>",
		Short: "Replace this device's data with one of its backups",
		Long: "Replace this device's data with a backup: the name of one of its backups (life\n" +
			"backups), <share>:<name> for one on the share the backups are copied to (life\n" +
			"backups --share), a backup folder, or a life.db file. The backup is checked first; the\n" +
			"current database is kept as life.db.before-restore-<time> (restore that file to undo).\n" +
			"A running app shows the restored data at once. The device's pairing and backup\n" +
			"settings stay. A paired device refuses: its data is on the server; restore the\n" +
			"server's backup instead (life server backups restore), or log out first.",
		Args: exactArgs(1, "<backup>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			if !yes {
				if !e.stdinTTY {
					return usagef("restore needs --yes when not run from a terminal")
				}
				if !e.confirm(fmt.Sprintf("Replace this device's data with backup %s?", args[0])) {
					fmt.Fprintln(e.stderr, "not restored")
					return nil
				}
			}
			res, err := a.c.Restore(ctx, args[0], force, e.clock())
			if res == nil {
				if err != nil && !force && !errors.Is(err, client.ErrPairedRestore) && isCheckFailure(err) {
					return fmt.Errorf("%w; --force restores it anyway", err)
				}
				return err
			}
			if e.format == "json" {
				if werr := writeJSON(e.stdout, res); werr != nil {
					return werr
				}
				return err
			}
			fmt.Fprintf(e.stdout, "Restored %s.\n", args[0])
			if res.Files > 0 {
				fmt.Fprintf(e.stdout, "%d attachment files copied back from the backup.\n", res.Files)
			}
			fmt.Fprintf(e.stdout, "The previous database is kept as %s.\n", res.Kept)
			return err
		},
	}
	cmd.Flags().BoolVar(&yes, "yes", false, "do not ask")
	cmd.Flags().BoolVar(&force, "force", false, "restore even when the backup fails its check")
	return cmd
}

func isCheckFailure(err error) bool { return err != nil && strings.Contains(err.Error(), "fails the") }

// clock is the time now (the test clock when one is set).
func (e *env) clock() time.Time {
	if e.now != nil {
		return e.now().Time
	}
	return time.Now()
}
