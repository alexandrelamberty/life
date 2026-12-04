package main

import (
	"encoding/json"
	"fmt"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"life/server/auth"
	"life/server/config"
)

func pairCmd(loadConfig func() (*config.Config, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "pair",
		Short: "Print a one-time code for pairing a device with `life login`",
		Long: "Print a one-time pairing code, valid for 10 minutes. The server may be running:\n" +
			"the code is stored in its database.",
		Args: cobra.NoArgs,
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
			code, hash := auth.NewPairingCode()
			if err := db.AddPairingCode(cmd.Context(), hash, auth.PairingTTL); err != nil {
				return err
			}
			until := time.Now().Add(auth.PairingTTL).Local().Format("15:04")
			fmt.Fprintf(cmd.OutOrStdout(), "Pairing code: %s\nValid once, until %s. On the device, run:\n  life login <server-url>\n", code, until)
			return nil
		},
	}
}

func devicesCmd(loadConfig func() (*config.Config, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "devices",
		Short: "List or revoke paired devices",
	}
	var asJSON bool
	list := &cobra.Command{
		Use:   "list",
		Short: "List paired devices",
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
			ds, err := db.Devices(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(ds)
			}
			if len(ds) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No devices. Pair one with `lifed pair` and `life login`.")
				return nil
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tNAME\tPAIRED\tLAST SEEN\tCURSOR\tSTATUS")
			for _, d := range ds {
				seen, status := "never", "active"
				if d.LastSeen != nil {
					seen = d.LastSeen.Local().Format("2006-01-02 15:04")
				}
				if d.Revoked {
					status = "revoked"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\t%s\n", d.ID, d.Name, d.Created.Local().Format("2006-01-02"), seen, d.LastCursor, status)
			}
			return w.Flush()
		},
	}
	list.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	revoke := &cobra.Command{
		Use:   "revoke <device-id>",
		Short: "Revoke a device: its token stops working at once",
		Args:  cobra.ExactArgs(1),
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
			d, err := db.RevokeDevice(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Revoked %s (%s).\n", d.ID, d.Name)
			return nil
		},
	}
	cmd.AddCommand(list, revoke)
	return cmd
}
