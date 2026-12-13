package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"life/core/pairing"
	"life/core/store"
	"life/server/auth"
	"life/server/config"
)

func pairCmd(loadConfig func() (*config.Config, error)) *cobra.Command {
	var admin, qr bool
	var serverURL string
	cmd := &cobra.Command{
		Use:   "pair",
		Short: "Print a one-time code for pairing a device with `life login`",
		Long: "Print a one-time pairing code, valid for 10 minutes. The server may be running:\n" +
			"the code is stored in its database. With --admin, the device it pairs is an admin:\n" +
			"it may pair other devices, manage devices and the server's backups from the app.\n" +
			"With --qr, also print the QR code of a pairing link for the app to scan; --url is\n" +
			"the server's address as the devices reach it.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var link pairing.Link
			if qr {
				if serverURL == "" {
					return errors.New("--qr needs --url, the server's address as the devices reach it (https://…)")
				}
				link.Server = strings.TrimRight(strings.TrimSpace(serverURL), "/")
				if _, err := pairing.Parse(pairing.Link{Server: link.Server, Code: "-"}.String()); err != nil {
					return fmt.Errorf("--url %s: %w", serverURL, err)
				}
			}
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
			add, what := db.AddPairingCode, ""
			if admin {
				add, what = db.AddAdminPairingCode, " (an admin device)"
			}
			if err := add(cmd.Context(), hash, auth.PairingTTL); err != nil {
				return err
			}
			until := time.Now().Add(auth.PairingTTL).Local().Format("15:04")
			if qr {
				link.Code = code
				q, err := pairing.Terminal(link.String())
				if err != nil {
					return err
				}
				fmt.Fprint(cmd.OutOrStdout(), q)
				fmt.Fprintf(cmd.OutOrStdout(), "Pairing code%s: %s\nValid once, until %s. Scan the QR code in the app, or run:\n  life login '%s'\n",
					what, code, until, link)
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Pairing code%s: %s\nValid once, until %s. On the device, run:\n  life login <server-url>\n",
				what, code, until)
			return nil
		},
	}
	cmd.Flags().BoolVar(&admin, "admin", false, "the device paired with this code is an admin")
	cmd.Flags().BoolVar(&qr, "qr", false, "also print the QR code of a pairing link (needs --url)")
	cmd.Flags().StringVar(&serverURL, "url", "", "the server's address as the devices reach it, for --qr")
	return cmd
}

func devicesCmd(loadConfig func() (*config.Config, error)) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "devices",
		Short: "List devices, add a DAV app password, revoke either, or make a device an admin",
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
				fmt.Fprintln(cmd.OutOrStdout(), "No devices. Pair one with `lifed pair` and `life login`,\n"+
					"or give a DAV client an app password with `lifed devices add-dav <name>`.")
				return nil
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tNAME\tSCOPE\tCREATED\tLAST SEEN\tCURSOR\tSTATUS\tADMIN")
			for _, d := range ds {
				seen, status := "never", "active"
				if d.LastSeen != nil {
					seen = d.LastSeen.Local().Format("2006-01-02 15:04")
				}
				if d.Revoked {
					status = "revoked"
				}
				cursor := strconv.FormatInt(d.LastCursor, 10)
				if d.Scope == "dav" {
					cursor = "-"
				}
				admin := ""
				if d.Admin {
					admin = "yes"
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", d.ID, d.Name, d.Scope, d.Created.Local().Format("2006-01-02"),
					seen, cursor, status, admin)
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
	addDav := &cobra.Command{
		Use:   "add-dav <name>",
		Short: "Create an app password for a third-party CalDAV/CardDAV client",
		Long: "Create an app password for one CalDAV/CardDAV client (DAVx5, Thunderbird, macOS).\n" +
			"The password is shown once; revoke it with `lifed devices revoke`.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.TrimSpace(args[0])
			if name == "" {
				return fmt.Errorf("name: empty")
			}
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			db, err := openDB(cmd.Context(), cfg)
			if err != nil {
				return err
			}
			defer db.Close()
			pw, hash := auth.NewAppPassword()
			var d *store.Device
			if err := db.ServerUpdate(cmd.Context(), func(tx *store.Tx) error {
				d, err = tx.CreateDevice(name, hash, "dav")
				return err
			}); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "App password for %s (device %s):\n  %s\n"+
				"It is shown only now. In the client, use the server URL https://<host>/ (or .../dav/),\n"+
				"any user name, and this password.\n", d.Name, d.ID, pw)
			return nil
		},
	}
	setAdmin := func(use, short string, on bool) *cobra.Command {
		return &cobra.Command{
			Use:   use + " <device-id>",
			Short: short,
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
				d, err := db.SetDeviceAdmin(cmd.Context(), args[0], on)
				if err != nil {
					return err
				}
				if on {
					fmt.Fprintf(cmd.OutOrStdout(), "%s (%s) is an admin.\n", d.ID, d.Name)
				} else {
					fmt.Fprintf(cmd.OutOrStdout(), "%s (%s) is no longer an admin.\n", d.ID, d.Name)
				}
				return nil
			},
		}
	}
	cmd.AddCommand(list, addDav, revoke,
		setAdmin("admin", "Make a paired device an admin: it may pair devices and manage devices and backups", true),
		setAdmin("unadmin", "Take a device's admin right away", false))
	return cmd
}
