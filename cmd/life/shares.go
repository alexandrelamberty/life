package main

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"life/core/shares"
)

// life shares: this device's network shares (decision 0075).

func (e *env) sharesCommand() *cobra.Command {
	list := func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		a, err := e.open(ctx)
		if err != nil {
			return err
		}
		ls, err := a.c.Shares(ctx)
		if err != nil {
			return err
		}
		if e.format == "json" {
			return writeJSON(e.stdout, ls)
		}
		if len(ls) == 0 {
			fmt.Fprintln(e.stdout, "No shares. Add one with `life shares add <name> <url>`.")
			return nil
		}
		tb := e.newTable("NAME", "KIND", "URL", "USER", "FILES")
		for _, s := range ls {
			files := "shown"
			if s.Hidden {
				files = "hidden"
			}
			tb.row(s.Name, string(s.Kind()), s.URL, s.User, files)
		}
		tb.flush()
		return nil
	}
	cmd := &cobra.Command{
		Use:   "shares",
		Short: "Network shares: SMB, WebDAV, SFTP and local folders",
		Long: "Folders on a NAS or another machine that this device reaches by itself: SMB\n" +
			"(smb://host/share/folder), WebDAV (https://host/folder), SFTP (sftp://host/folder)\n" +
			"or a local folder. Backups can be copied to one (life backups schedule --share).\n" +
			"Passwords are kept in the OS keyring; the shares are this device's, they do not sync.",
		Args: noArgs,
		RunE: list,
	}
	cmd.AddCommand(&cobra.Command{Use: "list", Short: "List the shares", Args: noArgs, RunE: list})

	var user, trust string
	var pwStdin, replace bool
	add := &cobra.Command{
		Use:   "add <name> <url>",
		Short: "Add a share, or change one with --replace, once it answers",
		Long: "Add a share once it answers. The URL is smb://[domain;]host/share[/folder],\n" +
			"https://host/folder (WebDAV), sftp://host/folder or a local folder. With --user,\n" +
			"the password is asked for, or read from standard input with --password-stdin.\n" +
			"An SFTP server's host key is shown to trust the first time (or give it with\n" +
			"--trust-host-key SHA256:…); another key later is refused.",
		Args: exactArgs(2, "<name> <url>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			s := shares.Share{Name: args[0], URL: args[1], User: user}
			if replace {
				if old, err := a.c.Share(ctx, s.Name); err == nil {
					s.HostKey = old.HostKey
					if s.User == "" && !cmd.Flags().Changed("user") {
						s.User = old.User
					}
				}
			}
			if err := s.Check(); err != nil {
				return err
			}
			pw := ""
			if s.NeedsPassword() {
				switch {
				case pwStdin:
					pw = strings.TrimRight(e.readLine(), "\r\n")
				case e.stdinTTY:
					if pw, err = e.readPassword(fmt.Sprintf("Password for %s on %s: ", s.User, s.Name)); err != nil {
						return err
					}
				case !replace:
					return usagef("a password is needed: run on a terminal, or give it with --password-stdin")
				}
			}
			for {
				ents, err := a.c.SaveShare(ctx, s, pw, replace)
				var ke *shares.HostKeyError
				if errors.As(err, &ke) && !ke.Changed && s.HostKey == "" {
					fmt.Fprintf(e.stderr, "The SFTP server %s has the host key %s.\n", ke.Host, ke.Fingerprint)
					ok := trust == ke.Fingerprint
					if !ok && trust == "" && e.stdinTTY {
						ok = e.confirm("Trust it?")
					}
					if !ok {
						return fmt.Errorf("host key not trusted; compare it with the server's (ssh-keygen -lf on it) and give --trust-host-key %s", ke.Fingerprint)
					}
					s.HostKey = ke.Key
					continue
				}
				if err != nil {
					return err
				}
				verb := "Added"
				if replace {
					verb = "Saved"
				}
				fmt.Fprintf(e.stdout, "%s share %s (%s): it answers, %s in its folder.\n", verb, s.Name, s.Kind(), entries(len(ents)))
				return nil
			}
		},
	}
	add.Flags().StringVar(&user, "user", "", "user name (also in the URL: smb://me@host/share)")
	add.Flags().BoolVar(&pwStdin, "password-stdin", false, "read the password from standard input")
	add.Flags().BoolVar(&replace, "replace", false, "change an existing share (an empty password keeps the kept one)")
	add.Flags().StringVar(&trust, "trust-host-key", "", "SFTP: trust the server's host key with this fingerprint")
	cmd.AddCommand(add)

	cmd.AddCommand(&cobra.Command{
		Use:   "test <name>",
		Short: "Connect to a share and list its folder",
		Args:  exactArgs(1, "<name>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			f, err := a.c.OpenShare(ctx, args[0])
			if err != nil {
				return err
			}
			defer f.Close()
			ents, err := f.List(ctx, "")
			if err != nil {
				return err
			}
			fmt.Fprintf(e.stdout, "Share %s answers: %s in its folder.\n", args[0], entries(len(ents)))
			return nil
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "ls <name>[:folder]",
		Short: "List a folder of a share",
		Args:  exactArgs(1, "<name>[:folder]"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			name, dir, _ := strings.Cut(args[0], ":")
			f, err := a.c.OpenShare(ctx, name)
			if err != nil {
				return err
			}
			defer f.Close()
			ents, err := f.List(ctx, dir)
			if err != nil {
				return err
			}
			if e.format == "json" {
				return writeJSON(e.stdout, ents)
			}
			tb := e.newTable("NAME", "SIZE", "MODIFIED")
			for _, en := range ents {
				size := humanSize(en.Size)
				n := en.Name
				if en.Dir {
					size, n = "", n+"/"
				}
				tb.row(n, size, en.Modified.In(a.c.Location()).Format("2006-01-02 15:04"))
			}
			tb.flush()
			if len(ents) == 0 {
				fmt.Fprintf(e.stdout, "%s is empty.\n", path.Join(name+":", dir))
			}
			return nil
		},
	})

	for _, hide := range []bool{true, false} {
		use, short, done := "show <name>", "Show a share in the app's Files again", "Share %s is shown in Files.\n"
		if hide {
			use, short, done = "hide <name>", "Keep a share out of the app's Files (backups and the CLI still use it)", "Share %s is hidden in Files.\n"
		}
		cmd.AddCommand(&cobra.Command{
			Use:   use,
			Short: short,
			Args:  exactArgs(1, "<name>"),
			RunE: func(cmd *cobra.Command, args []string) error {
				ctx := cmd.Context()
				a, err := e.open(ctx)
				if err != nil {
					return err
				}
				if err := a.c.SetShareHidden(ctx, args[0], hide); err != nil {
					return err
				}
				fmt.Fprintf(e.stdout, done, args[0])
				return nil
			},
		})
	}

	cmd.AddCommand(&cobra.Command{
		Use:   "rm <name>",
		Short: "Forget a share and its password (its files stay)",
		Args:  exactArgs(1, "<name>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			if err := a.c.RemoveShare(ctx, args[0]); err != nil {
				return err
			}
			fmt.Fprintf(e.stdout, "Removed share %s.\n", args[0])
			return nil
		},
	})
	return cmd
}

// readPassword asks for a password on the terminal, without echo.
func (e *env) readPassword(prompt string) (string, error) {
	fmt.Fprint(e.stderr, prompt)
	f, ok := e.stdin.(*os.File)
	if !ok {
		return strings.TrimRight(e.readLine(), "\r\n"), nil
	}
	b, err := term.ReadPassword(int(f.Fd()))
	fmt.Fprintln(e.stderr)
	return string(b), err
}

// entries is "1 entry", "3 entries".
func entries(n int) string {
	if n == 1 {
		return "1 entry"
	}
	return fmt.Sprintf("%d entries", n)
}
