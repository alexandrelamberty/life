package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"life/core/bookmarks"
	"life/core/model"
	"life/core/store"
)

// bookmarkCommands are `life bookmark browsers|import|export` (decision 0113)
// and `life bookmark sync` (decision 0115).
func (e *env) bookmarkCommands() []*cobra.Command {
	return []*cobra.Command{e.bookmarkBrowsersCmd(), e.bookmarkImportCmd(), e.bookmarkExportCmd(), e.bookmarkSyncCmd(),
		e.bookmarkCheckCmd(), e.bookmarkMergeCmd()}
}

// bookmarkEnv is where browsers keep their profiles, from this command's
// environment (tests give it a home of their own).
func (e *env) bookmarkEnv() bookmarks.Env {
	env := bookmarks.SystemEnv()
	if h := e.getenv("HOME"); h != "" && runtime.GOOS != "windows" {
		env.Home = h
	}
	env.AppData, env.LocalAppData, env.ConfigHome = e.getenv("APPDATA"), e.getenv("LOCALAPPDATA"), e.getenv("XDG_CONFIG_HOME")
	return env
}

func browserIDs() []string {
	var out []string
	for _, b := range bookmarks.Browsers {
		out = append(out, b.ID)
	}
	return out
}

func (e *env) bookmarkBrowsersCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "browsers",
		Short: "List the browser profiles with bookmarks found on this computer, the default browser marked",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			env := e.bookmarkEnv()
			def := bookmarks.DefaultBrowser(ctx, env)
			type row struct {
				bookmarks.Profile
				SystemDefault bool `json:"system_default"`
				Bookmarks     *int `json:"bookmarks"` // nil when the file could not be read
			}
			var rows []row
			for _, p := range bookmarks.Profiles(env) {
				r := row{Profile: p, SystemDefault: p.Browser.ID == def}
				if bms, err := bookmarks.ReadProfile(ctx, p); err == nil {
					n := len(bms)
					r.Bookmarks = &n
				}
				rows = append(rows, r)
			}
			if e.format == "json" {
				if rows == nil {
					rows = []row{}
				}
				return writeJSON(e.stdout, rows)
			}
			if len(rows) == 0 {
				fmt.Fprintln(e.stderr, "no browser profile with bookmarks found; import an exported .html file with `life bookmark import <file>`")
				return nil
			}
			tb := e.newTable("BROWSER", "PROFILE", "DEFAULT", "INSTALL", "BOOKMARKS", "FILE")
			for _, r := range rows {
				var def []string
				if r.SystemDefault {
					def = append(def, "browser")
				}
				if r.Default {
					def = append(def, "profile")
				}
				n := "?"
				if r.Bookmarks != nil {
					n = strconv.Itoa(*r.Bookmarks)
				}
				tb.row(r.Browser.ID, r.Name, strings.Join(def, ", "), r.Install, n, r.File)
			}
			tb.flush()
			return nil
		},
	}
}

// bookmarkSource reads what `life bookmark import` is given: a browser ID
// (its default profile, or --profile), a file, or nothing for the default
// browser. It returns the bookmarks, where they came from as said to the
// user, and as the bookmarks' added_via (decision 0119).
func bookmarkSource(ctx context.Context, env bookmarks.Env, arg, profile string) (bms []bookmarks.Bookmark, from, via string, err error) {
	b, isBrowser := bookmarks.BrowserByID(strings.ToLower(arg))
	if arg == "" {
		id := bookmarks.DefaultBrowser(ctx, env)
		if b, isBrowser = bookmarks.BrowserByID(id); !isBrowser {
			ps := bookmarks.Profiles(env)
			if len(ps) == 0 {
				return nil, "", "", usagef("no default browser Life knows and no browser profile found: name a browser (%s) or a file",
					strings.Join(browserIDs(), ", "))
			}
			b, isBrowser = ps[0].Browser, true
		}
	}
	if !isBrowser {
		if profile != "" {
			return nil, "", "", usagef("--profile goes with a browser, not a file")
		}
		if _, err := os.Stat(arg); err != nil {
			return nil, "", "", usagef("%s is neither a browser (%s) nor a file", arg, strings.Join(browserIDs(), ", "))
		}
		bms, err = bookmarks.ReadFile(ctx, arg)
		if err != nil {
			return nil, "", "", &model.ValidationError{Field: "file", Msg: err.Error()}
		}
		return bms, arg, bookmarks.SourceVia(arg, nil), nil
	}
	ps := bookmarks.BrowserProfiles(env, b)
	if len(ps) == 0 {
		return nil, "", "", fmt.Errorf("%w: no %s profile with bookmarks on this computer", store.ErrNotFound, b.Name)
	}
	p := ps[0]
	if profile != "" {
		found := false
		for _, c := range ps {
			if strings.EqualFold(c.Name, profile) || strings.EqualFold(c.Dir, profile) || strings.EqualFold(baseName(c.Dir), profile) {
				p, found = c, true
				break
			}
		}
		if !found {
			var names []string
			for _, c := range ps {
				names = append(names, c.Name)
			}
			return nil, "", "", fmt.Errorf("%w: no %s profile %q (%s)", store.ErrNotFound, b.Name, profile, strings.Join(names, ", "))
		}
	}
	bms, err = bookmarks.ReadProfile(ctx, p)
	if err != nil {
		return nil, "", "", err
	}
	return bms, fmt.Sprintf("%s (%s)", b.Name, p.Name), model.ViaImport + b.ID, nil
}

func baseName(p string) string {
	p = strings.TrimRight(strings.ReplaceAll(p, `\`, "/"), "/")
	return p[strings.LastIndex(p, "/")+1:]
}

func (e *env) bookmarkImportCmd() *cobra.Command {
	var profile, notebook string
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "import [browser|file]",
		Short: "Import bookmarks from a browser (the default one when none is named) or a file",
		Long: `Import bookmarks from a browser profile or a file as bookmark items (decision 0113).

The source is a browser (` + strings.Join(browserIDs(), ", ") + `), its default profile unless
--profile names another (life bookmark browsers lists them), or a file: an exported .html,
a Firefox places.sqlite or a Chromium Bookmarks file. With no source, the system's default
browser is read. The browser may stay open: its files are only read, from a copy.

Folders become categories, below a root named the same in every browser: Toolbar, Menu,
Other or Mobile ("Toolbar / Dev"). Firefox tags become tags. A URL a bookmark already has
(archived ones too) is not added again; http and https, "www.", a trailing slash and
tracking parameters do not count. New bookmarks go to the notebook "bookmarks" (made when
missing) unless --notebook names another.`,
		Args: cobra.MaximumNArgs(1),
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return browserIDs(), cobra.ShellCompDirectiveDefault
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			arg := ""
			if len(args) == 1 {
				arg = args[0]
			}
			bms, from, via, err := bookmarkSource(ctx, e.bookmarkEnv(), arg, profile)
			if err != nil {
				return err
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			rep, err := bookmarks.Import(ctx, a.items, bms, bookmarks.ImportOptions{Notebook: notebook, DryRun: dryRun, Via: via})
			if err != nil {
				return err
			}
			if e.format == "json" {
				return writeJSON(e.stdout, rep)
			}
			var shown []bookmarks.Entry
			for _, en := range rep.Entries {
				if dryRun || en.Action == bookmarks.ActionFailed {
					shown = append(shown, en)
				}
			}
			if len(shown) > 0 {
				tb := e.newTable("ACTION", "TITLE", "CATEGORY", "URL", "DETAIL")
				for _, en := range shown {
					tb.row(string(en.Action), en.Title, en.Category, en.URL, en.Detail)
				}
				tb.flush()
			}
			verb := "imported"
			if dryRun {
				verb = "would import"
			}
			fmt.Fprintf(e.stderr, "%s %d bookmark(s) from %s into %s; %d saved already, %d duplicate(s), %d failed\n",
				verb, rep.Added, from, rep.Notebook, rep.Existing, rep.Duplicates, rep.Failed)
			return nil
		},
	}
	cmd.Flags().StringVar(&profile, "profile", "", "the browser profile, by name or folder (default: the browser's default profile)")
	cmd.Flags().StringVar(&notebook, "notebook", bookmarks.DefaultNotebook, "the notebook new bookmarks go to (made when missing)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "list what would be imported, write nothing")
	e.completeNotebooks(cmd, "notebook")
	return cmd
}

func (e *env) bookmarkExportCmd() *cobra.Command {
	var archived bool
	cmd := &cobra.Command{
		Use:   "export [file]",
		Short: "Write the bookmarks as an HTML bookmark file that browsers import (stdout without a file)",
		Long: `Write the bookmarks as a Netscape bookmark file (.html), which every browser imports.

Categories become folders: Toolbar is the browser's toolbar, Other its other bookmarks,
Menu the top level; tags go in TAGS (Firefox reads them) and a bookmark's text in its
description. Archived bookmarks are left out unless --archived.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			f := store.ItemFilter{Type: model.TypeBookmark, Sort: "created-asc"}
			if archived {
				f.Archived = store.ArchivedInclude
			}
			its, err := a.db.Items(ctx, f)
			if err != nil {
				return err
			}
			var w io.Writer = e.stdout
			var file *os.File
			if len(args) == 1 && args[0] != "-" {
				if file, err = os.Create(args[0]); err != nil {
					return err
				}
				w = file
			}
			bms := bookmarks.FromItems(its)
			if err := bookmarks.WriteHTML(w, bms); err != nil {
				if file != nil {
					file.Close()
				}
				return err
			}
			if file != nil {
				if err := file.Close(); err != nil {
					return err
				}
				fmt.Fprintf(e.stderr, "wrote %d bookmark(s) to %s\n", len(bms), args[0])
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&archived, "archived", false, "include archived bookmarks")
	return cmd
}
