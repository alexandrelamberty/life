// Command lifed is the Life Suite server: the sync API (section 8), pairing
// and device management (section 14), and database migration.
package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"life/core/store"
	"life/internal/buildinfo"
	"life/server/config"
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, os.Getenv))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	root := newRoot(getenv)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(stderr, "lifed:", err)
		return 1
	}
	return 0
}

func newRoot(getenv func(string) string) *cobra.Command {
	var configFile string
	root := &cobra.Command{
		Use:           "lifed",
		Short:         "Life Suite server",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&configFile, "config", "", "config file (default $LIFED_CONFIG or "+config.DefaultFile()+")")

	loadConfig := func() (*config.Config, error) {
		opts := config.Options{File: configFile, Required: true, Getenv: getenv}
		if opts.File == "" {
			opts.File = getenv("LIFED_CONFIG")
		}
		if opts.File == "" {
			opts.File, opts.Required = config.DefaultFile(), false
		}
		return config.Load(opts)
	}

	root.AddCommand(serveCmd(loadConfig), pairCmd(loadConfig), devicesCmd(loadConfig), backupsCmd(loadConfig), importCmd(loadConfig),
		collectionsCmd(loadConfig), exportCmd(loadConfig), checkCmd(loadConfig), backupCmd(loadConfig), restoreCmd(loadConfig))

	root.AddCommand(&cobra.Command{
		Use:   "migrate",
		Short: "Create or migrate the server database",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			db, err := openDB(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			defer db.Close()
			v, err := db.SchemaVersion(cmd.Context())
			if err != nil {
				return err
			}
			epoch, err := db.Epoch(cmd.Context())
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "database %s: schema version %d, epoch %s\n", cfg.DBPath(), v, epoch)
			return nil
		},
	})

	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, _ []string) {
			fmt.Fprintln(cmd.OutOrStdout(), "lifed", buildinfo.String())
		},
	})
	return root
}

// openDB creates the data directory if needed, then opens and migrates the
// server database.
func openDB(ctx context.Context, cfg *config.Config) (*store.DB, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, err
	}
	return store.Open(ctx, cfg.DBPath(), store.RoleServer)
}
