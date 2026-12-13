package main

import (
	"errors"
	"fmt"
	"strconv"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"life/core/blobs"
	"life/core/store"
	"life/server/backup"
	"life/server/config"
)

// lifed backups: the server's own backups (decision 0072).

func backupManager(cfg *config.Config, db *store.DB) *backup.Manager {
	return &backup.Manager{DB: db, Blobs: blobs.New(cfg.BlobDir(), cfg.Limits.BlobBytes), Cfg: cfg}
}

func backupsCmd(loadConfig func() (*config.Config, error)) *cobra.Command {
	var asJSON bool
	list := withDB(loadConfig, func(cmd *cobra.Command, _ []string, db *store.DB) error {
		cfg, err := loadConfig()
		if err != nil {
			return err
		}
		m := backupManager(cfg, db)
		ls, err := m.List(cmd.Context())
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(cmd.OutOrStdout(), ls)
		}
		s, err := m.Settings(cmd.Context())
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if len(ls) == 0 {
			fmt.Fprintf(out, "No backups in %s. Make one with `lifed backups now`.\n", s.Dir)
			return nil
		}
		w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "NAME\tCREATED\tDATABASE\tFILES\tCONFIG\tVERSION")
		for _, b := range ls {
			cf := "no"
			if b.Config {
				cf = "yes"
			}
			files := strconv.Itoa(b.Blobs) + " (" + humanBytes(b.BlobBytes) + ")"
			if b.MissingBlob > 0 {
				files += fmt.Sprintf(", %d missing", b.MissingBlob)
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", b.Name, b.Created.Local().Format("2006-01-02 15:04"),
				humanBytes(b.DBBytes), files, cf, b.Version)
		}
		w.Flush()
		fmt.Fprintf(out, "In %s.\n", s.Dir)
		return nil
	})
	cmd := &cobra.Command{
		Use:   "backups",
		Short: "List, make and schedule the server's backups (database, config and attachment files)",
		Long: `The server's own backups (decision 0072): each one a folder in the backup
directory with the database (checked), lifed.toml and the list of attachment
files, which are shared by every backup in its blobs/ folder. lifed serve makes
one every day at the scheduled time and removes those older than the days
kept. Safe while the server runs.`,
		Args: cobra.NoArgs,
		RunE: list,
	}
	cmd.PersistentFlags().BoolVar(&asJSON, "json", false, "print JSON")
	cmd.AddCommand(&cobra.Command{Use: "list", Short: "List the backups, newest first", Args: cobra.NoArgs, RunE: list})

	cmd.AddCommand(&cobra.Command{
		Use:   "now",
		Short: "Make a backup now, then remove those older than the days kept",
		Args:  cobra.NoArgs,
		RunE: withDB(loadConfig, func(cmd *cobra.Command, _ []string, db *store.DB) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			m := backupManager(cfg, db)
			info, err := m.Run(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return printJSON(cmd.OutOrStdout(), info)
			}
			dir, _, _ := m.Find(cmd.Context(), info.Name)
			fmt.Fprintf(cmd.OutOrStdout(), "Backed up to %s: database %s, %d attachment files.\n", dir, humanBytes(info.DBBytes), info.Blobs)
			if info.MissingBlob > 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "%d attachment files are not on the server yet (their devices have not uploaded them).\n", info.MissingBlob)
			}
			return nil
		}),
	})

	var at, dir string
	var off bool
	var keep int
	schedule := &cobra.Command{
		Use:   "schedule",
		Short: "Show or change where and when the server backs itself up",
		Long: `Without flags, show the backup settings. --at sets the daily time (HH:MM, the
server's time zone) and --off turns the daily backup off; --keep is how many
days of backups are kept (the newest is always kept); --dir moves the backup
directory (an absolute path, for example a NAS share mounted on the server).`,
		Args: cobra.NoArgs,
		RunE: withDB(loadConfig, func(cmd *cobra.Command, _ []string, db *store.DB) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			m := backupManager(cfg, db)
			s, err := m.Settings(cmd.Context())
			if err != nil {
				return err
			}
			f := cmd.Flags()
			if f.Changed("at") && off {
				return errors.New("give --at or --off, not both")
			}
			if f.Changed("at") || off || f.Changed("keep") || f.Changed("dir") {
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
				if s, err = m.SetSettings(cmd.Context(), s); err != nil {
					return err
				}
			}
			if asJSON {
				return printJSON(cmd.OutOrStdout(), s)
			}
			when := "off (lifed backups schedule --at 03:00)"
			if s.At != "" {
				when = "every day at " + s.At + " (while lifed serve runs)"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Directory:  %s\nSchedule:   %s\nKeep:       %d days\n", s.Dir, when, s.KeepDays)
			if s.Last != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "Last:       %s\n", s.Last)
			}
			if s.LastError != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "Last error: %s\n", s.LastError)
			}
			return nil
		}),
	}
	schedule.Flags().StringVar(&at, "at", "", "daily time, HH:MM")
	schedule.Flags().BoolVar(&off, "off", false, "no daily backup")
	schedule.Flags().IntVar(&keep, "keep", backup.DefaultKeepDays, "days of backups to keep")
	schedule.Flags().StringVar(&dir, "dir", "", "backup directory (absolute path)")
	cmd.AddCommand(schedule)
	return cmd
}

func humanBytes(n int64) string {
	const k = 1024
	switch {
	case n < k:
		return strconv.FormatInt(n, 10) + " B"
	case n < k*k:
		return strconv.FormatFloat(float64(n)/k, 'f', 1, 64) + " KB"
	case n < k*k*k:
		return strconv.FormatFloat(float64(n)/(k*k), 'f', 1, 64) + " MB"
	}
	return strconv.FormatFloat(float64(n)/(k*k*k), 'f', 1, 64) + " GB"
}
