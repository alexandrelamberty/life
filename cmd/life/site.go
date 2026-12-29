package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"life/core/doc"
	"life/core/items"
	"life/core/model"
	"life/core/site"
)

// siteCommand is `life site`: a Hugo website from published items
// (decision 0042).
func (e *env) siteCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "site",
		Short: "Build a Hugo website from the items you mark published",
		Long: `Build a Hugo website from items marked published (life <type> publish <ref>).

A site is a folder: site.toml says which items feed which section,
hugo.toml and themes/ are Hugo's. life site build writes a page per
published item into content/ and runs hugo; the result is in public/.

With init --domains every section is a Hugo site of its own in
sections/<name>/ (its own config.yaml, merged over the shared config.yaml),
built into public/<name>/ to publish at a (sub)domain.`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(e.siteInitCmd(), e.siteThemeCmd(), e.siteBuildCmd(), e.siteServeCmd(), e.siteLayoutCmd(), e.siteImportPagesCmd(), e.siteGitHubCmd(), e.sitePushCmd())
	return cmd
}

func (e *env) siteInitCmd() *cobra.Command {
	var title, slogan, license, baseURL, theme string
	var notebooks, pages []string
	var domains bool
	cmd := &cobra.Command{
		Use:   "init <dir>",
		Short: "Create a site folder (site.toml, hugo.toml) and install a theme",
		Long: `Create a site in <dir>, which must be missing, empty or already a Hugo site.

The site gets one section per item type (/notes/, /projects/, /articles/, …),
whatever notebook the published items are in; a section without published
items is left out. Each --notebook instead adds a section /<notebook>/ for
the published items of that notebook. Each --page adds a page section: no
items, its content is what you write in its _index.md (and the menu links to
it). --theme installs a theme from a git URL, a .zip/.tar.gz archive (path or
URL) or a folder.

--domains makes every section a Hugo site of its own (sections/<name>/, with
its own config.yaml) and adds a page section "home" first; without it the
whole folder is one Hugo site.`,
		Args: exactArgs(1, "<dir>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			dir := args[0]
			var secs []site.Section
			if len(notebooks) > 0 {
				a, err := e.open(ctx)
				if err != nil {
					return err
				}
				for _, nb := range notebooks {
					col, err := a.db.CollectionBySlug(ctx, model.KindNotebook, nb)
					if err != nil {
						return fmt.Errorf("notebook %q: %w", nb, err)
					}
					secs = append(secs, site.Section{Name: doc.Slug(nb), Title: col.DisplayName, Notebooks: []string{nb}})
				}
			}
			if len(secs) == 0 {
				secs = site.TypeSections()
			}
			if domains && !slices.Contains(pages, "home") {
				pages = append([]string{"home"}, pages...)
			}
			var front []site.Section
			for _, p := range pages {
				sec := site.Section{Name: p, Kind: site.KindPage}
				if p == "home" {
					sec.Title = "Home"
				}
				front = append(front, sec)
			}
			secs = append(front, secs...)
			layout := site.LayoutSingle
			if domains {
				layout = site.LayoutDomains
			}
			if domains && baseURL != "" {
				return usagef("--base-url is for one site: with --domains set baseURL in each sections/<name>/config.yaml")
			}
			if err := site.Init(dir, site.InitOptions{Title: title, Description: slogan, License: license, BaseURL: baseURL, Sections: secs, Layout: layout}); err != nil {
				return err
			}
			fmt.Fprintf(e.stderr, "created site in %s with %d sections\n", dir, len(secs))
			if theme != "" {
				return e.installTheme(ctx, dir, theme)
			}
			fmt.Fprintln(e.stderr, "next: life site theme", dir, "<git URL, archive or folder>")
			return nil
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "site title, your name, written to the Hugo config (default \"My site\")")
	cmd.Flags().StringVar(&slogan, "description", "", "slogan shown under the title (the Hugo config's params.description)")
	cmd.Flags().StringVar(&license, "license", "", "license of the content, such as MIT (the Hugo config's params.license)")
	cmd.Flags().StringVar(&baseURL, "base-url", "", "the URL the site is served at (default http://localhost:1313/)")
	cmd.Flags().StringVar(&theme, "theme", "", "theme to install: git URL, .zip/.tar.gz archive or folder")
	cmd.Flags().StringArrayVar(&notebooks, "notebook", nil, "a section for this notebook instead of one per type (repeatable)")
	cmd.Flags().StringArrayVar(&pages, "page", nil, "a page section with this name: no items, you write its content (repeatable)")
	cmd.Flags().BoolVar(&domains, "domains", false, "every section a Hugo site of its own, for a (sub)domain each")
	e.completeNotebooks(cmd, "notebook")
	return cmd
}

func (e *env) siteThemeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "theme <dir> [<source>]",
		Short: "Install or replace the site's theme (git URL, archive or folder); no source = install the last one again",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			src := ""
			if len(args) == 2 {
				src = args[1]
			} else {
				c, err := site.LoadConfig(args[0])
				if err != nil {
					return err
				}
				if src = c.ThemeSource; src == "" {
					return usagef("no theme installed yet: give a source")
				}
			}
			return e.installTheme(cmd.Context(), args[0], src)
		},
	}
}

func (e *env) installTheme(ctx context.Context, dir, src string) error {
	c, err := site.LoadConfig(dir)
	if err != nil {
		return err
	}
	// A local path is kept absolute, so a later reinstall finds it.
	if _, err := os.Stat(src); err == nil {
		if abs, err := filepath.Abs(src); err == nil {
			src = abs
		}
	}
	name, err := site.InstallTheme(ctx, dir, src)
	if err != nil {
		return err
	}
	if err := site.SetTheme(dir, name); err != nil {
		return err
	}
	c.ThemeSource = src
	if err := site.SaveConfig(dir, c); err != nil {
		return err
	}
	fmt.Fprintf(e.stderr, "installed theme %q in %s\n", name, filepath.Join(dir, "themes", name))
	if w := site.CheckTheme(ctx, c, dir, name); w != "" {
		fmt.Fprintln(e.stderr, "life: warning:", w)
	}
	return nil
}

func (e *env) siteBuildCmd() *cobra.Command {
	var dryRun, noHugo bool
	var dest string
	cmd := &cobra.Command{
		Use:   "build <dir>",
		Short: "Write the published items into the site's content/ and run hugo (output in public/)",
		Long: `Write a page per published item into the site's content/ and run hugo.
The result is in public/, or public/<section>/ per section with layout
domains. The menu (params.navigation and menus.main) lists the sections
built; a section's own config overrides it.`,
		Args: exactArgs(1, "<dir>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			dir := args[0]
			c, res, err := e.generate(ctx, dir, dryRun)
			if err != nil {
				return err
			}
			if e.format == "json" && (dryRun || noHugo) {
				return writeJSON(e.stdout, buildJSON(res))
			}
			if dryRun {
				for _, p := range res.Pages {
					fmt.Fprintf(e.stdout, "%-40s  %-7s  %s\n", p.URL(), p.Item.Type, p.Item.DisplayTitle())
				}
				e.reportBuild(res, true)
				return nil
			}
			e.reportBuild(res, false)
			if noHugo {
				return nil
			}
			out := dest
			if out == "" {
				out = filepath.Join(dir, "public")
			}
			abs, err := filepath.Abs(out)
			if err != nil {
				return err
			}
			ts, err := site.Targets(dir, c, res, abs, false)
			if err != nil {
				return err
			}
			e.reportNotes(res)
			if err := site.BuildTargets(ctx, c, ts, e.stderr); err != nil {
				return site.ExplainFailure(ctx, c, dir, err)
			}
			if e.format == "json" {
				return writeJSON(e.stdout, buildJSON(res))
			}
			fmt.Fprintf(e.stderr, "site built in %s\n", out)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "list the pages and write nothing")
	cmd.Flags().BoolVar(&noHugo, "no-hugo", false, "write content/ only; do not run hugo")
	cmd.Flags().StringVar(&dest, "dest", "", "where hugo writes the site (default <dir>/public)")
	return cmd
}

func (e *env) siteServeCmd() *cobra.Command {
	var port int
	var bind string
	cmd := &cobra.Command{
		Use:   "serve <dir>",
		Short: "Write the content and run hugo server to preview the site (Ctrl-C stops)",
		Long: `Write the content, then run hugo server, which serves the site and reloads
the browser when files change. Run life site build <dir> --no-hugo in another
terminal to show item changes.

With layout domains every section gets its own server, on the port its
site.toml section sets or 1313, 1314, … in section order (--port is then
ignored); the menu links to them.`,
		Args: exactArgs(1, "<dir>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			c, res, err := e.generate(ctx, args[0], false)
			if err != nil {
				return err
			}
			e.reportBuild(res, false)
			// The server keeps running: no sync after it.
			e.synced = true
			ts, err := site.Targets(args[0], c, res, "", true)
			if err != nil {
				return err
			}
			e.reportNotes(res)
			if len(ts) == 0 {
				return usagef("nothing to serve: no section has published items or is a page section")
			}
			if !c.Domains() {
				return site.ExplainFailure(ctx, c, args[0], site.ServeTarget(ctx, c, ts[0], bind, port, e.stderr))
			}
			sctx, cancel := context.WithCancel(ctx)
			defer cancel()
			errc := make(chan error, len(ts))
			for _, t := range ts {
				fmt.Fprintf(e.stderr, "%-12s http://%s/\n", t.Section, net.JoinHostPort(bind, strconv.Itoa(t.Port)))
				go func() {
					err := site.ServeTarget(sctx, c, t, bind, 0, e.stderr)
					if err != nil {
						err = fmt.Errorf("section %q: %w", t.Section, err)
					}
					cancel() // one server stopped: stop them all
					errc <- err
				}()
			}
			var first error
			for range ts {
				if err := <-errc; err != nil && first == nil {
					first = err
				}
			}
			return site.ExplainFailure(cmd.Context(), c, args[0], first)
		},
	}
	cmd.Flags().IntVar(&port, "port", 1313, "port to serve on (layout single)")
	cmd.Flags().StringVar(&bind, "bind", "127.0.0.1", "address to listen on")
	return cmd
}

func (e *env) generate(ctx context.Context, dir string, dry bool) (*site.Config, *site.Result, error) {
	c, err := site.LoadConfig(dir)
	if err != nil {
		return nil, nil, err
	}
	if len(c.Sections) == 0 {
		return nil, nil, usagef("%s has no [[section]]: add one with the types or notebooks to publish", filepath.Join(dir, site.ConfigName))
	}
	a, err := e.open(ctx)
	if err != nil {
		return nil, nil, err
	}
	c.Today = model.DateOf(a.dav.Now().In(a.dav.Location())) // scheduled items wait for their day
	res, err := site.Generate(ctx, a.db, dir, c, e.files(a), dry)
	if err == nil {
		if w := site.CheckTheme(ctx, c, dir, site.CurrentTheme(dir)); w != "" {
			fmt.Fprintln(e.stderr, "life: warning:", w)
		}
	}
	return c, res, err
}

func (e *env) reportBuild(res *site.Result, dry bool) {
	if dry {
		fmt.Fprintf(e.stderr, "%d pages; %d files of earlier builds would be removed\n", len(res.Pages), res.Removed)
	} else {
		fmt.Fprintf(e.stderr, "%d pages: %d files written, %d removed\n", len(res.Pages), res.Written, res.Removed)
	}
	if n := len(res.Elsewhere); n > 0 {
		fmt.Fprintf(e.stderr, "note: %d published items match no section, so they are not on the site:\n", n)
		for _, it := range res.Elsewhere {
			fmt.Fprintf(e.stderr, "  %s  %-7s  %s\n", it.ID, it.Type, it.DisplayTitle())
		}
	}
	if n := len(res.Scheduled); n > 0 {
		fmt.Fprintf(e.stderr, "note: %d scheduled, on the site from the first build on or after their day:\n", n)
		for _, it := range res.Scheduled {
			fmt.Fprintf(e.stderr, "  %s  %s  %s\n", it.ID, it.Meta.(model.WebMeta).Web().Published, it.DisplayTitle())
		}
	}
	if n := len(res.MissingFiles); n > 0 {
		fmt.Fprintf(e.stderr, "warning: %d attachment files are not on this device and could not be downloaded\n", n)
	}
}

type sitePageJSON struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Title   string `json:"title"`
	Section string `json:"section"`
	URL     string `json:"url"`
}

func buildJSON(res *site.Result) any {
	pages := []sitePageJSON{}
	for _, p := range res.Pages {
		pages = append(pages, sitePageJSON{p.Item.ID, string(p.Item.Type), p.Item.DisplayTitle(), p.Section, p.URL()})
	}
	elsewhere := []string{}
	for _, it := range res.Elsewhere {
		elsewhere = append(elsewhere, it.ID)
	}
	scheduled := []map[string]string{}
	for _, it := range res.Scheduled {
		scheduled = append(scheduled, map[string]string{"id": it.ID, "title": it.DisplayTitle(), "published": string(it.Meta.(model.WebMeta).Web().Published)})
	}
	missing := res.MissingFiles
	if missing == nil {
		missing = []string{}
	}
	return map[string]any{"pages": pages, "elsewhere": elsewhere, "scheduled": scheduled, "written": res.Written, "removed": res.Removed, "missing_files": missing}
}

// aType is the type with its article: "a note", "an idea".
func aType(t model.ItemType) string {
	if strings.ContainsRune("aeiou", rune(t[0])) {
		return "an " + string(t)
	}
	return "a " + string(t)
}

// publishCmd is `life <type> publish|unpublish <ref>`. A website type
// (decision 0127) is published by its status: publish sets it, on --on's
// day, else the date it has, else today; a later day schedules it.
// unpublish makes it a draft again. The user's own types are put on the
// website with the globe, the extra key publish.
func (e *env) publishCmd(t model.ItemType, on bool) *cobra.Command {
	use, short := "publish <ref>", fmt.Sprintf("Mark %s for the website (life site build)", aType(t))
	if !on {
		use, short = "unpublish <ref>", fmt.Sprintf("Take %s off the website", aType(t))
	}
	web := model.WebType(t)
	if web {
		short = fmt.Sprintf("Publish %s on the website: today, or on a day (--on)", aType(t))
		if !on {
			short = fmt.Sprintf("Make %s a draft again, off the website", aType(t))
		}
	}
	var day string
	cmd := &cobra.Command{
		Use:               use,
		Short:             short,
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
			var changed bool
			if web {
				var at model.Date
				if day != "" {
					w, err := e.parseWhen(a, "on", day)
					if err != nil {
						return err
					}
					at = model.Date(fmt.Sprintf("%04d-%02d-%02d", w.Year, w.Month, w.Day))
				}
				st := model.WebDraft
				if on {
					st = model.WebPublished
				}
				if changed, err = items.SetWebStatus(it, st, at, model.DateOf(a.dav.Now().In(a.dav.Location()))); err != nil {
					return err
				}
			} else {
				changed = site.SetPublished(it, on)
			}
			if !changed {
				state := map[bool]string{true: "published", false: "not published"}[on]
				if web && !on {
					state = "a draft"
				}
				fmt.Fprintf(e.stderr, "%s %q is already %s\n", it.Type, it.DisplayTitle(), state)
				return nil
			}
			if err := a.items.Save(ctx, it, ""); err != nil {
				return err
			}
			verb := use[:len(use)-len(" <ref>")] + "ed"
			if w, ok := it.Meta.(model.WebMeta); ok && w.Web().IsScheduled(model.DateOf(a.dav.Now().In(a.dav.Location()))) {
				verb = "scheduled for " + string(w.Web().Published) + ":"
			}
			return e.reportItem(ctx, a, verb, it)
		},
	}
	if web {
		cmd.Flags().StringVar(&day, "on", "", "the publish date: YYYY-MM-DD or words (fri, +3d); a later day schedules it")
	}
	return cmd
}

// reportNotes prints what a build changed in the user's files.
func (e *env) reportNotes(res *site.Result) {
	for _, n := range res.Notes {
		fmt.Fprintln(e.stderr, n)
	}
}

// siteImportPagesCmd is `life site import-pages <dir>`: the pages you
// wrote in the site folder become page items (decision 0129).
func (e *env) siteImportPagesCmd() *cobra.Command {
	var dryRun bool
	var notebook string
	cmd := &cobra.Command{
		Use:   "import-pages <dir>",
		Short: "Move the pages you wrote in the site folder into Life, as page items",
		Long: `Make a page item of every page you wrote in the site folder: a page
section's pages, an items section's introduction and, with one site, the
pages in content/ outside the sections. A page keeps its place (its section
and path), its title, description (the summary), date, draft state, weight,
menu and tags; other frontmatter keys become extra keys. The files of its
bundle become attachments, and its links to them point at them. The file is
removed once its item is saved: the next build writes that place from the
item. A page a build wrote and nobody changed stays. --dry-run lists what
would move.`,
		Args: exactArgs(1, "<dir>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			dir := args[0]
			c, err := site.LoadConfig(dir)
			if err != nil {
				return err
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			res, err := site.ImportPages(ctx, a.items, dir, c, notebook, dryRun)
			if err != nil {
				return err
			}
			if e.format == "json" {
				return writeJSON(e.stdout, res)
			}
			for _, p := range res.Pages {
				place := "/" + strings.TrimPrefix(p.Section+"/"+p.Path, "/")
				fmt.Fprintf(e.stdout, "%-40s  %-24s  %s\n", p.File, place, p.Title)
				if len(p.Files) > 0 {
					fmt.Fprintf(e.stdout, "  %d files attached\n", len(p.Files))
				}
				if len(p.Extra) > 0 {
					fmt.Fprintf(e.stdout, "  kept as extra keys: %s\n", strings.Join(p.Extra, ", "))
				}
			}
			for _, s := range res.Skipped {
				fmt.Fprintf(e.stderr, "skipped %s: %s\n", s.File, s.Reason)
			}
			switch {
			case dryRun:
				fmt.Fprintf(e.stderr, "%d pages would move into Life\n", len(res.Pages))
			case len(res.Pages) > 0:
				fmt.Fprintf(e.stderr, "%d pages moved into Life; build the site to write them\n", len(res.Pages))
			default:
				fmt.Fprintln(e.stderr, "no page to move")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "list the pages and change nothing")
	cmd.Flags().StringVar(&notebook, "notebook", "", "notebook for the page items (default: the default notebook)")
	e.completeNotebooks(cmd, "notebook")
	return cmd
}

func (e *env) siteLayoutCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "layout <dir> single|domains",
		Short: "Switch the site between one Hugo site and a Hugo site per section",
		Long: `Switch an existing site's layout: single makes the whole folder one Hugo
site (a section at /<name>/), domains a Hugo site per section, each for a
(sub)domain of its own, with the page section "home" as the main domain's.

The Hugo config stays where it is: it is the one site's, or the config every
section shares. Pages and files move between content/ and sections/<name>/;
the site's static/, layouts/, data/ … are copied into every section (and
merged back). Nothing is overwritten: when a file is in the way, nothing
moves. --dry-run lists what would move. Build the site afterwards.`,
		Args: exactArgs(2, "<dir> single|domains"),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, to := args[0], args[1]
			if to != site.LayoutSingle && to != site.LayoutDomains {
				return usagef("layout %q: want single or domains", to)
			}
			c, err := site.LoadConfig(dir)
			if err != nil {
				return err
			}
			var p *site.LayoutPlan
			if dryRun {
				p, err = site.PlanLayout(dir, c, to)
			} else {
				p, err = site.SwitchLayout(dir, c, to)
			}
			if p == nil && err != nil {
				return err
			}
			if e.format == "json" {
				if werr := writeJSON(e.stdout, p); werr != nil {
					return werr
				}
				return err
			}
			for _, mv := range p.Moves {
				verb := "move"
				switch {
				case mv.Same && mv.Copy:
					continue
				case mv.Same:
					verb = "same"
				case mv.Copy:
					verb = "copy"
				}
				fmt.Fprintf(e.stdout, "%s  %s -> %s\n", verb, mv.From, mv.To)
			}
			for _, n := range p.Notes {
				fmt.Fprintln(e.stderr, "note:", n)
			}
			for _, cf := range p.Conflicts {
				fmt.Fprintln(e.stderr, "in the way:", cf)
			}
			if err != nil {
				return err
			}
			if dryRun {
				if len(p.Conflicts) > 0 {
					return fmt.Errorf("%w: move or remove them first", site.ErrLayoutConflict)
				}
				fmt.Fprintf(e.stderr, "%d files would move or be copied; nothing changed\n", len(p.Moves))
				return nil
			}
			fmt.Fprintf(e.stderr, "site switched to layout %s; build it to see the result\n", to)
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "list what would move and change nothing")
	return cmd
}

func (e *env) siteGitHubCmd() *cobra.Command {
	var image string
	cmd := &cobra.Command{
		Use:   "github <dir> [<owner>/<repo>]",
		Short: "Set the site up to be published from a GitHub repository, as Docker images",
		Long: `Make the site folder a Git repository pushed to the GitHub repository
<owner>/<repo> (or its URL; without it, the one the remote origin names), and
write what publishes it:

  .github/workflows/site.yml    builds the site and its image on every push
  deploy/Dockerfile, nginx.conf the image: the content of public/, on port 80
  deploy/compose.yaml           for the server: a container per site
  deploy/<repo>-update.*        for the server: a systemd timer that pulls new images

A site in one piece gives the image ghcr.io/<owner>/<repo>; a site per section
gives one per public/<section>, ghcr.io/<owner>/<repo>/<section>, the main
domain's being …/main. --image names them otherwise, in your own registry too:
then add the secrets REGISTRY_USER and REGISTRY_TOKEN to the GitHub repository.

Nothing is created on GitHub: make the repository there first, empty and
private. Files you changed are left alone; run it again to restore one you
removed. life site push publishes.`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 && len(args) != 2 {
				return usagef("want <dir> [<owner>/<repo>]")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, repo := args[0], ""
			if len(args) == 2 {
				repo = args[1]
				if _, _, err := site.ParseRepo(repo); err != nil {
					return usagef("%v", err)
				}
			}
			if image != "" {
				if err := site.CheckImage(image); err != nil {
					return usagef("%v", err)
				}
			}
			c, err := site.LoadConfig(dir)
			if err != nil {
				return err
			}
			written, kept, err := site.SetupGitHub(cmd.Context(), dir, c, repo, image)
			if err != nil {
				return err
			}
			for _, p := range written {
				fmt.Fprintln(e.stdout, p)
			}
			e.reportKept(kept)
			fmt.Fprintf(e.stderr, "%s publishes to github.com/%s; publish with: life site push %s\n", dir, site.GitHubRepo(dir), dir)
			return nil
		},
	}
	cmd.Flags().StringVar(&image, "image", "", "the images' name with its registry, such as git.example.org/me/site (default ghcr.io/<owner>/<repo>)")
	return cmd
}

func (e *env) reportKept(kept []string) {
	for _, p := range kept {
		fmt.Fprintf(e.stderr, "note: %s is yours (changed since Life wrote it): left as it is\n", p)
	}
}

func (e *env) sitePushCmd() *cobra.Command {
	var version string
	cmd := &cobra.Command{
		Use:   "push <dir>",
		Short: "Build the site, commit it and push it to GitHub, which builds its images",
		Long: `Build the site (life site build), commit the site folder and push it to the
repository set with life site github. GitHub then builds the image, or one per
section with layout domains; public/ itself is not pushed.

Everything in the site folder that .gitignore does not name is committed. When
only the build's number changed there is no commit. Each commit gets the next
version as its Git tag (v0.0.1, v0.0.2, …; --version chooses it), and so do
its images, besides latest.`,
		Args: exactArgs(1, "<dir>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, dir := cmd.Context(), args[0]
			if version != "" {
				if err := site.CheckVersion(version); err != nil {
					return usagef("%v", err)
				}
			}
			if site.GitHubRepo(dir) == "" {
				if _, err := site.LoadConfig(dir); err != nil {
					return err
				}
				return site.ErrNoGitHub
			}
			c, res, err := e.generate(ctx, dir, false)
			if err != nil {
				return err
			}
			e.reportBuild(res, false)
			ts, err := site.Targets(dir, c, res, "", false)
			if err != nil {
				return err
			}
			e.reportNotes(res)
			if err := site.CheckPush(dir, c, ts); err != nil {
				return err
			}
			if err := site.BuildTargets(ctx, c, ts, e.stderr); err != nil {
				return site.ExplainFailure(ctx, c, dir, err)
			}
			r, err := site.Push(ctx, dir, c, ts, version)
			if err != nil {
				return err
			}
			e.reportKept(r.Kept)
			if e.format == "json" {
				return writeJSON(e.stdout, map[string]any{"repo": r.Repo, "commit": r.Commit, "version": r.Version, "files": r.Files, "images": r.Images})
			}
			if r.Commit == "" {
				fmt.Fprintln(e.stderr, "nothing changed since the last push")
				return nil
			}
			fmt.Fprintf(e.stderr, "pushed %s (%s, %d files); GitHub builds the images: %s\n", r.Version, r.Commit, r.Files, r.ActionsURL())
			for _, i := range r.Images {
				fmt.Fprintln(e.stdout, i+":"+r.Version)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&version, "version", "", "the version of this publish, such as v0.1.0 (default: the one after the last)")
	return cmd
}
