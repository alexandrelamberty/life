package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/spf13/cobra"

	"life/core/items"
	"life/core/model"
	lsync "life/core/sync"
)

// Attachments (section 11, decision 0032): files attached to items. The
// bytes live in blobs/ next to the database; on other devices they are
// downloaded when first needed.

// attachmentJSON is an attachment in --json output.
type attachmentJSON struct {
	*model.Attachment
	Reference string `json:"reference"` // the Markdown that shows it in a body
	Local     bool   `json:"local"`     // its file is on this device
}

func (e *env) attachCmd(t model.ItemType) *cobra.Command {
	var insert bool
	cmd := &cobra.Command{
		Use:   "attach <ref> <file>…",
		Short: fmt.Sprintf("Attach files to a %s", t),
		Long: fmt.Sprintf(`Attach files to a %s and print the Markdown that shows each one in a body:
![name](attachment:<id>) for images, [name](attachment:<id>) for other files.
--insert adds those lines at the end of the body instead. Each file may be up to
50 MB.`, t),
		Args:              minArgs(2, "<ref> <file>…"),
		ValidArgsFunction: e.completeRefs(t),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			it, err := e.resolve(ctx, a, t, args[0])
			if err != nil {
				return err
			}
			var done []attachmentJSON
			for _, p := range args[1:] {
				att, err := a.items.AttachFile(ctx, it.ID, p, insert)
				if err != nil {
					if errors.Is(err, fs.ErrNotExist) {
						return usagef("%s: no such file", p)
					}
					return err
				}
				done = append(done, attachmentJSON{Attachment: att, Reference: items.Reference(att), Local: true})
			}
			if e.format == "json" {
				return writeJSON(e.stdout, done)
			}
			// A photo attached to a gallery is in its list already (decision 0132).
			gallery, pending := it.Type == model.TypeGallery, 0
			for _, d := range done {
				if !insert && !(gallery && items.IsPhoto(d.Attachment)) {
					fmt.Fprintln(e.stdout, d.Reference)
					pending++
				}
			}
			what := "added to the body"
			switch {
			case pending > 0:
				what = "paste the lines above into the body to show them"
			case gallery && !insert:
				what = "added to the gallery's photos"
			}
			files := "files"
			if len(done) == 1 {
				files = "file"
			}
			fmt.Fprintf(e.stderr, "attached %d %s to %s %q; %s\n", len(done), files, it.Type, it.DisplayTitle(), what)
			return nil
		},
	}
	cmd.Flags().BoolVar(&insert, "insert", false, "add a reference to each file at the end of the body")
	return cmd
}

func (e *env) attachmentsCmd(t model.ItemType) *cobra.Command {
	return &cobra.Command{
		Use:               "attachments <ref>",
		Short:             fmt.Sprintf("List the files attached to a %s", t),
		Args:              exactArgs(1, "<ref>"),
		ValidArgsFunction: e.completeRefs(t),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			it, err := e.resolve(ctx, a, t, args[0])
			if err != nil {
				return err
			}
			list, err := a.items.Attachments(ctx, it.ID)
			if err != nil {
				return err
			}
			return e.printAttachments(a, list)
		},
	}
}

func (e *env) printAttachments(a *app, list []*model.Attachment) error {
	rows := make([]attachmentJSON, 0, len(list))
	for _, att := range list {
		ok, err := a.c.Blobs.Has(att.SHA256)
		if err != nil {
			return err
		}
		rows = append(rows, attachmentJSON{Attachment: att, Reference: items.Reference(att), Local: ok})
	}
	if e.format == "json" {
		return writeJSON(e.stdout, rows)
	}
	tb := e.newTable("ID", "NAME", "SIZE", "TYPE", "HERE")
	for _, r := range rows {
		here := "no"
		if r.Local {
			here = "yes"
		}
		tb.row(shortID(r.ID), r.Filename, humanSize(r.Size), r.MIME, here)
	}
	tb.flush()
	return nil
}

func (e *env) attachmentCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "attachment",
		Short: "Save, open or delete an attached file (see life <type> attach)",
		Args:  noArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	var out string
	var force bool
	get := &cobra.Command{
		Use:   "get <id>",
		Short: "Save an attached file (-o - writes it to stdout)",
		Long: `Save an attached file, by default under its own name in the current directory.
A file that is not on this device yet is downloaded from the server first.`,
		Args: exactArgs(1, "<id>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			_, att, path, err := e.attachmentFile(ctx, args[0])
			if err != nil {
				return err
			}
			src, err := os.Open(path)
			if err != nil {
				return err
			}
			defer src.Close()
			if out == "-" {
				_, err := io.Copy(e.stdout, src)
				return err
			}
			dst := out
			if dst == "" {
				dst = att.Filename
			}
			if fi, err := os.Stat(dst); err == nil && fi.IsDir() {
				dst = filepath.Join(dst, att.Filename)
			}
			flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
			if force {
				flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
			}
			f, err := os.OpenFile(dst, flags, 0o644)
			if errors.Is(err, fs.ErrExist) {
				return usagef("%s exists; use --force to replace it", dst)
			}
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, src); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
			fmt.Fprintf(e.stderr, "saved %s (%s)\n", dst, humanSize(att.Size))
			return nil
		},
	}
	get.Flags().StringVarP(&out, "output", "o", "", "file or directory to write to; - for stdout")
	get.Flags().BoolVar(&force, "force", false, "replace an existing file")

	open := &cobra.Command{
		Use:   "open <id>",
		Short: "Open an attached file in its default program",
		Args:  exactArgs(1, "<id>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, att, path, err := e.attachmentFile(ctx, args[0])
			if err != nil {
				return err
			}
			// A copy under its own name, so the program knows the file type.
			named := filepath.Join(a.cfg.Paths.StateDir, "open", att.ID, att.Filename)
			if _, err := os.Stat(named); errors.Is(err, fs.ErrNotExist) {
				if err := copyFileTo(path, named); err != nil {
					return err
				}
			}
			return e.openFile(named)
		},
	}

	var yes bool
	rm := &cobra.Command{
		Use:   "rm <id>",
		Short: "Delete an attachment (references in bodies then show it as missing)",
		Args:  exactArgs(1, "<id>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			att, err := a.items.ResolveAttachment(ctx, args[0])
			if err != nil {
				return err
			}
			if !yes {
				if !e.stdinTTY {
					return usagef("rm needs --yes when not run from a terminal")
				}
				if !e.confirm(fmt.Sprintf("Delete attachment %q?", att.Filename)) {
					fmt.Fprintln(e.stderr, "not deleted")
					return nil
				}
			}
			if err := a.items.RemoveAttachment(ctx, att.ID, false); err != nil {
				return err
			}
			fmt.Fprintf(e.stderr, "deleted attachment %q\n", att.Filename)
			return nil
		},
	}
	rm.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	cmd.AddCommand(get, open, rm)
	return cmd
}

// attachmentFile resolves an attachment and returns the path of its file on
// this device, downloading it first when needed.
func (e *env) attachmentFile(ctx context.Context, ref string) (*app, *model.Attachment, string, error) {
	a, err := e.open(ctx)
	if err != nil {
		return nil, nil, "", err
	}
	att, err := a.items.ResolveAttachment(ctx, ref)
	if err != nil {
		return nil, nil, "", err
	}
	path := a.c.Blobs.Path(att.SHA256)
	if ok, err := a.c.Blobs.Has(att.SHA256); err != nil || ok {
		return a, att, path, err
	}
	s, err := e.session(ctx, a)
	if err != nil {
		return nil, nil, "", err
	}
	if s == nil {
		return nil, nil, "", fmt.Errorf("the file of %q is not on this device, and this device is not paired with a server", att.Filename)
	}
	err = a.c.Fetch(ctx, s, att.SHA256)
	switch {
	case errors.Is(err, lsync.ErrNoBlob):
		return nil, nil, "", fmt.Errorf("the server does not have the file of %q yet: sync the device that attached it", att.Filename)
	case err != nil:
		return nil, nil, "", syncError{fmt.Errorf("download %q: %w", att.Filename, err)}
	}
	return a, att, path, nil
}

func copyFileTo(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// openFile opens a file in the desktop's default program for its type.
func (e *env) openFile(path string) error {
	if e.opener != nil {
		return e.opener(path)
	}
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", path)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	default:
		c = exec.Command("xdg-open", path)
	}
	if err := c.Start(); err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	return c.Process.Release()
}

// humanSize formats a byte count for tables.
func humanSize(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}
