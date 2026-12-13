package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"life/core/client"
	"life/core/store"
	lsync "life/core/sync"
	"life/core/syncapi"
)

// life devices: the server's devices, for an admin device (decision 0070).

// adminSession returns the session of a paired device, or an error.
func (e *env) adminSession(ctx context.Context) (*client.Session, error) {
	a, err := e.open(ctx)
	if err != nil {
		return nil, err
	}
	s, err := e.session(ctx, a)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, errors.New("not logged in: run `life login <server-url>` first")
	}
	return s, nil
}

// adminError marks network and server errors as sync errors (exit 6).
func adminError(err error) error {
	if err == nil || errors.Is(err, lsync.ErrNotAdmin) {
		return err
	}
	var he *lsync.HTTPError
	if errors.As(err, &he) && he.Status < 500 {
		return err
	}
	return syncError{err}
}

func (e *env) devicesCommand() *cobra.Command {
	list := func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		s, err := e.adminSession(ctx)
		if err != nil {
			return err
		}
		ds, err := s.Transport.Devices(ctx)
		if err != nil {
			return adminError(err)
		}
		if e.format == "json" {
			return writeJSON(e.stdout, ds)
		}
		tb := e.newTable("ID", "NAME", "SCOPE", "LAST SEEN", "STATUS", "ADMIN")
		for _, d := range ds {
			seen, status, admin := "never", "active", ""
			if d.LastSeen != nil {
				seen = e.localTime(d.LastSeen.String())
			}
			if d.Revoked {
				status = "revoked"
			}
			if d.Admin {
				admin = "yes"
			}
			name := d.Name
			if d.Self {
				name += " (this device)"
			}
			tb.row(d.ID, name, d.Scope, seen, status, admin)
		}
		tb.flush()
		return nil
	}
	cmd := &cobra.Command{
		Use:   "devices",
		Short: "List the server's devices; revoke one or make it an admin (admin devices only)",
		Long: "The devices paired with the server and its DAV app passwords. Only an admin device\n" +
			"may use these commands (lifed pair --admin, or lifed devices admin <id> on the server).",
		Args: noArgs,
		RunE: list,
	}
	cmd.AddCommand(&cobra.Command{Use: "list", Short: "List the server's devices", Args: noArgs, RunE: list})

	change := func(use, short string, do func(ctx context.Context, h *lsync.HTTP, id string) (*syncapi.Device, error),
		done func(d *syncapi.Device) string) *cobra.Command {
		return &cobra.Command{
			Use:   use + " <device-id>",
			Short: short,
			Args:  exactArgs(1, "<device-id>"),
			RunE: func(cmd *cobra.Command, args []string) error {
				ctx := cmd.Context()
				s, err := e.adminSession(ctx)
				if err != nil {
					return err
				}
				id, err := e.findDevice(ctx, s, args[0])
				if err != nil {
					return err
				}
				d, err := do(ctx, s.Transport, id)
				if err != nil {
					return adminError(err)
				}
				fmt.Fprintln(e.stdout, done(d))
				return nil
			},
		}
	}
	cmd.AddCommand(
		change("revoke", "Revoke a device: its token stops working at once",
			func(ctx context.Context, h *lsync.HTTP, id string) (*syncapi.Device, error) {
				return h.RevokeDevice(ctx, id)
			},
			func(d *syncapi.Device) string { return fmt.Sprintf("Revoked %s (%s).", d.ID, d.Name) }),
		change("admin", "Make a device an admin",
			func(ctx context.Context, h *lsync.HTTP, id string) (*syncapi.Device, error) {
				return h.SetDeviceAdmin(ctx, id, true)
			},
			func(d *syncapi.Device) string { return fmt.Sprintf("%s (%s) is an admin.", d.ID, d.Name) }),
		change("unadmin", "Take a device's admin right away",
			func(ctx context.Context, h *lsync.HTTP, id string) (*syncapi.Device, error) {
				return h.SetDeviceAdmin(ctx, id, false)
			},
			func(d *syncapi.Device) string { return fmt.Sprintf("%s (%s) is no longer an admin.", d.ID, d.Name) }),
	)
	return cmd
}

// findDevice turns an ID or a unique ID prefix into a full device ID.
func (e *env) findDevice(ctx context.Context, s *client.Session, ref string) (string, error) {
	ds, err := s.Transport.Devices(ctx)
	if err != nil {
		return "", adminError(err)
	}
	var found []string
	for _, d := range ds {
		if strings.EqualFold(d.ID, ref) {
			return d.ID, nil
		}
		if strings.HasPrefix(d.ID, strings.ToUpper(ref)) {
			found = append(found, d.ID)
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("device %q: %w; see: life devices", ref, store.ErrNotFound)
	case 1:
		return found[0], nil
	}
	return "", ambiguousError{fmt.Errorf("device %q matches %d devices; give more of the ID", ref, len(found))}
}
