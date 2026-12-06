package main

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"life/server/config"
	"life/server/importers/radicale"
)

func importCmd(loadConfig func() (*config.Config, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "import",
		Short: "Import data from another server",
	}
	var dryRun, asJSON bool
	rad := &cobra.Command{
		Use:   "radicale <collection-root>/<user>",
		Short: "Import a Radicale user's calendars and address books",
		Long: "Import the calendars and address books of one Radicale user from its file storage\n" +
			"(the folder collection-root/<user>). Objects are stored byte for byte; invalid ones are\n" +
			"reported and copied to <data_dir>/import-rejects/<time>/. Running it again only adds\n" +
			"or replaces what changed in Radicale; objects missing from Radicale are reported, not\n" +
			"deleted. The server may be running: the import is one transaction.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			db, err := openDB(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			defer db.Close()
			rejects := filepath.Join(cfg.DataDir, "import-rejects", time.Now().Format("20060102T150405"))
			rep, err := radicale.Import(cmd.Context(), db, args[0], radicale.Options{
				DryRun: dryRun, RejectsDir: rejects, MaxObjectBytes: cfg.Limits.DavObjectBytes})
			if err != nil {
				return err
			}
			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(rep)
			}
			printImport(cmd.OutOrStdout(), rep)
			return nil
		},
	}
	rad.Flags().BoolVar(&dryRun, "dry-run", false, "report what would be imported; write nothing")
	rad.Flags().BoolVar(&asJSON, "json", false, "print the report as JSON")
	cmd.AddCommand(rad)
	return cmd
}

func printImport(w io.Writer, rep *radicale.Report) {
	if rep.DryRun {
		fmt.Fprintln(w, "Dry run: nothing was written.")
	}
	for _, s := range rep.Skipped {
		fmt.Fprintf(w, "skipped %s\n", s)
	}
	added, updated, unchanged := 0, 0, 0
	for _, c := range rep.Collections {
		if c.Action == "skipped" {
			fmt.Fprintf(w, "%s/: skipped: %s\n", c.Slug, c.Reason)
			continue
		}
		fmt.Fprintf(w, "%s %s: %s; %d added, %d updated, %d unchanged, %d rejected\n",
			c.Kind, c.Slug, c.Action, c.Added, c.Updated, c.Unchanged, len(c.Rejected))
		added, updated, unchanged = added+c.Added, updated+c.Updated, unchanged+c.Unchanged
		for _, h := range c.UpdatedHrefs {
			fmt.Fprintf(w, "  updated %s (differed from lifed)\n", h)
		}
		for _, h := range c.OnlyInLifed {
			fmt.Fprintf(w, "  only in lifed: %s (kept)\n", h)
		}
		for _, r := range c.Rejected {
			fmt.Fprintf(w, "  REJECTED %s: %s\n", r.File, r.Reason)
		}
		for _, s := range c.Skipped {
			fmt.Fprintf(w, "  skipped %s\n", s)
		}
	}
	fmt.Fprintf(w, "Total: %d added, %d updated, %d unchanged, %d rejected.\n", added, updated, unchanged, rep.Rejects())
	if rep.RejectsDir != "" {
		fmt.Fprintf(w, "Rejected files and their reasons are in %s\n", rep.RejectsDir)
	}
}
