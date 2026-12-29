package site

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Deploying a site through GitHub (decision 0143): the site folder is a Git
// repository of its own. Each push starts a GitHub Actions workflow that runs
// Hugo, without Life or its database, on what the last build wrote, and pushes
// an image per Hugo site to a registry (GitHub's, or yours); the server pulls them.

//go:embed githubfiles
var githubFiles embed.FS

const (
	sitesName  = "sites.json"  // what the workflow builds
	githubName = "github.json" // the repository, and the files Life wrote for it

	workflowPath = ".github/workflows/site.yml"
	composePath  = "deploy/compose.yaml"
	firstPort    = 8081

	// maxGitFile is GitHub's limit for a file.
	maxGitFile = 100 << 20
)

// sitesFile is .life-site/sites.json: the Hugo sites of the last build, for
// a machine that has only the site folder. Paths are slash paths from it.
type sitesFile struct {
	Hugo  string      `json:"hugo"`           // the version that built them
	Sass  string      `json:"sass,omitempty"` // Dart Sass's, when this computer has it
	Sites []siteEntry `json:"sites"`
}

type siteEntry struct {
	Name    string   `json:"name"` // the section, "" = the whole site
	Source  string   `json:"source"`
	Configs []string `json:"configs"` // lowest precedence first
	Public  string   `json:"public"`
}

// writeSites records the Hugo sites ts of the site folder abs.
func writeSites(abs string, c *Config, ts []Target) error {
	f := sitesFile{Sites: []siteEntry{}}
	if v, _, err := HugoVersion(context.Background(), c); err == nil {
		f.Hugo = v
		if strings.Count(v, ".") == 1 {
			f.Hugo += ".0"
		}
	}
	f.Sass = sassVersion(c)
	rel := func(p string) (string, error) {
		r, err := filepath.Rel(abs, p)
		return filepath.ToSlash(r), err
	}
	for _, t := range ts {
		src, err := rel(t.Source)
		if err != nil {
			return err
		}
		e := siteEntry{Name: t.Section, Source: src, Public: path.Join("public", t.Section)}
		for _, p := range t.Configs {
			r, err := rel(p)
			if err != nil {
				return err
			}
			e.Configs = append(e.Configs, r)
		}
		f.Sites = append(f.Sites, e)
	}
	return writeJSONFile(filepath.Join(abs, stateDir, sitesName), f)
}

var sassVersionRE = regexp.MustCompile(`^\d+\.\d+\.\d+`)

// sassVersion is the version of the sass hugo would run, "" without one.
func sassVersion(c *Config) string {
	bin, err := HugoBinary(c)
	if err != nil {
		return ""
	}
	sass := filepath.Join(filepath.Dir(bin), "sass") // first on hugo's PATH (hugoEnv)
	if _, err := os.Stat(sass); err != nil {
		if sass, err = exec.LookPath("sass"); err != nil {
			return ""
		}
	}
	out, err := exec.Command(sass, "--version").Output()
	if err != nil {
		return ""
	}
	return sassVersionRE.FindString(strings.TrimSpace(string(out)))
}

func writeJSONFile(p string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, append(b, '\n'), 0o644)
}

// githubState is .life-site/github.json.
type githubState struct {
	Repo string `json:"repo"` // owner/name
	// Image is the images' name: the whole site's, or the part before
	// /<section>. Its first part is the registry.
	Image string `json:"image"`
	// Ports are the sites' ports in compose.yaml. A site keeps its port when
	// sections come and go: the server's proxy points at it.
	Ports map[string]int    `json:"ports"`
	Files map[string]string `json:"files"` // SHA-256 of each file as Life wrote it
}

// ErrNoGitHub means the site is not set up for GitHub.
var ErrNoGitHub = errors.New("the site is not set up for GitHub: run life site github first")

func readGitHub(dir string) (*githubState, error) {
	b, err := os.ReadFile(filepath.Join(dir, stateDir, githubName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoGitHub
	}
	if err != nil {
		return nil, err
	}
	var st githubState
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, fmt.Errorf("%s: %w", path.Join(stateDir, githubName), err)
	}
	st.Image = cmp.Or(st.Image, "ghcr.io/"+strings.ToLower(st.Repo))
	return &st, nil
}

// GitHubRepo is the repository (owner/name) the site is pushed to, "" when
// it is not set up for GitHub.
func GitHubRepo(dir string) string {
	st, err := readGitHub(dir)
	if err != nil {
		return ""
	}
	return st.Repo
}

var repoRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+$`)

// ParseRepo reads a GitHub repository, owner/name or its URL (https or ssh),
// and returns owner/name and the URL to push to: the one given, or the ssh one.
func ParseRepo(s string) (repo, remote string, err error) {
	s = strings.TrimSpace(s)
	repo, remote = s, s
	switch {
	case strings.HasPrefix(s, "git@github.com:"):
		repo = strings.TrimPrefix(s, "git@github.com:")
	case strings.Contains(s, "://"):
		u, uerr := url.Parse(s)
		if uerr != nil || u.Hostname() != "github.com" {
			return "", "", fmt.Errorf("%q is not a GitHub repository", s)
		}
		repo = strings.Trim(u.Path, "/")
	default:
		remote = "git@github.com:" + s + ".git"
	}
	repo = strings.TrimSuffix(repo, ".git")
	if !repoRE.MatchString(repo) {
		return "", "", fmt.Errorf("%q is not a GitHub repository: want owner/name or its URL", s)
	}
	return repo, remote, nil
}

var imageRE = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*\.[a-z0-9.-]+(:[0-9]+)?(/[a-z0-9]+([._-]+[a-z0-9]+)*)+$`)

// CheckImage refuses what is not an image name with its registry.
func CheckImage(name string) error {
	if !imageRE.MatchString(name) {
		return fmt.Errorf("%q is not an image name: want registry/owner/name, in lower case and without a tag", name)
	}
	return nil
}

// SetupGitHub makes the site folder a Git repository pushed to the GitHub
// repository repo (owner/name or URL; "" = the one its remote origin names)
// and writes the workflow and the server's files. It creates nothing on
// GitHub. It returns the files written and the ones left alone because you
// changed them. image is the images' name (githubState.Image), "" = the one it
// has, or ghcr.io/owner/name.
func SetupGitHub(ctx context.Context, dir string, c *Config, repo, image string) (written, kept []string, err error) {
	if _, err := os.Stat(filepath.Join(dir, ".git")); errors.Is(err, fs.ErrNotExist) {
		if _, err := git(ctx, dir, "init", "--quiet", "--initial-branch", "main"); err != nil {
			return nil, nil, err
		}
	}
	origin, _ := git(ctx, dir, "config", "--get", "remote.origin.url")
	remote := repo
	if repo == "" {
		if origin == "" {
			return nil, nil, errors.New("name the GitHub repository (owner/name): the site folder has no remote origin")
		}
		remote = origin
	}
	name, remote, err := ParseRepo(remote)
	if err != nil {
		return nil, nil, err
	}
	if origin == "" {
		if _, err := git(ctx, dir, "remote", "add", "origin", remote); err != nil {
			return nil, nil, err
		}
	} else if o, _, err := ParseRepo(origin); err != nil || !strings.EqualFold(o, name) {
		return nil, nil, fmt.Errorf("the site folder's remote origin is %s, not %s: change it with git remote set-url", origin, name)
	}
	st, err := readGitHub(dir)
	if errors.Is(err, ErrNoGitHub) {
		st, err = &githubState{}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	st.Repo = name
	st.Image = cmp.Or(image, st.Image)
	st.Image = cmp.Or(st.Image, "ghcr.io/"+strings.ToLower(name))
	if err := CheckImage(st.Image); err != nil {
		return nil, nil, err
	}
	if err := ignoreBuilds(dir); err != nil {
		return nil, nil, err
	}
	return writeGitHubFiles(ctx, dir, c, st)
}

// ignoreBuilds adds what a new site's .gitignore holds to the one in dir:
// public/ is built on GitHub, and never pushed.
func ignoreBuilds(dir string) error {
	p := filepath.Join(dir, ".gitignore")
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	have := strings.Fields(string(b))
	add := ""
	for _, l := range strings.Fields(gitignore) {
		if !slices.Contains(have, l) {
			add += l + "\n"
		}
	}
	if add == "" {
		return nil
	}
	return os.WriteFile(p, []byte(withNewline(string(b))+add), 0o644)
}

// writeGitHubFiles writes the workflow and the server's files as the site is
// now, but for the ones you changed or wrote.
func writeGitHubFiles(ctx context.Context, dir string, c *Config, st *githubState) (written, kept []string, err error) {
	branch, err := git(ctx, dir, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return nil, nil, err
	}
	_, short, _ := strings.Cut(strings.ToLower(st.Repo), "/")
	fill := strings.NewReplacer("@@BRANCH@@", branch, "@@REPO@@", st.Repo, "@@NAME@@", short)
	files := map[string]string{composePath: compose(dir, c, st)}
	for p, src := range map[string]string{
		workflowPath:                          "site.yml",
		"deploy/Dockerfile":                   "Dockerfile",
		"deploy/nginx.conf":                   "nginx.conf",
		"deploy/" + short + "-update.service": "update.service",
		"deploy/" + short + "-update.timer":   "update.timer",
	} {
		b, err := githubFiles.ReadFile("githubfiles/" + src)
		if err != nil {
			return nil, nil, err
		}
		files[p] = fill.Replace(string(b))
	}
	if st.Files == nil {
		st.Files = map[string]string{}
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		dst, b := filepath.Join(dir, filepath.FromSlash(p)), []byte(files[p])
		old, err := os.ReadFile(dst)
		switch {
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return written, kept, err
		case err == nil && bytes.Equal(old, b):
			st.Files[p] = sum(b)
			continue
		case err == nil && sum(old) != st.Files[p]:
			kept = append(kept, p)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return written, kept, err
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return written, kept, err
		}
		st.Files[p] = sum(b)
		written = append(written, p)
	}
	return written, kept, writeJSONFile(filepath.Join(dir, stateDir, githubName), st)
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Image is one image GitHub builds of a site.
type Image struct {
	Section string // "" = the whole site
	Name    string // ghcr.io/…
	Address string // the site's baseURL
	Local   bool   // Address is not a public one: Push refuses it
	Port    int    // on the server, in compose.yaml
}

// Images lists the images of the last build's sites; nil when the site is
// not set up for GitHub.
func Images(dir string, c *Config) []Image {
	st, err := readGitHub(dir)
	if err != nil {
		return nil
	}
	return images(dir, c, st)
}

// images gives new sites a port in st.
func images(dir string, c *Config, st *githubState) []Image {
	var f sitesFile
	if b, err := os.ReadFile(filepath.Join(dir, stateDir, sitesName)); err == nil {
		_ = json.Unmarshal(b, &f) // a broken one is written again by the next build
	}
	if len(f.Sites) == 0 && !c.Domains() {
		f.Sites = []siteEntry{{}} // not built yet: one site all the same
	}
	if st.Ports == nil {
		st.Ports = map[string]int{}
	}
	next := firstPort
	for _, p := range st.Ports {
		next = max(next, p+1)
	}
	var out []Image
	for _, s := range f.Sites {
		if st.Ports[s.Name] == 0 {
			st.Ports[s.Name] = next
			next++
		}
		addr := siteBaseURL(dir, c, s.Name)
		out = append(out, Image{Section: s.Name, Name: imageName(st, s.Name), Address: addr, Local: !publicAddress(addr), Port: st.Ports[s.Name]})
	}
	return out
}

// imageName is the image of a section's site, or of the whole site (""). The
// main domain's is called main.
func imageName(st *githubState, section string) string {
	switch section {
	case "":
		return st.Image
	case HomeSection:
		section = "main"
	}
	return st.Image + "/" + section
}

// publicAddress reports whether a baseURL is more than this computer's.
func publicAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Host != "" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1"
}

// compose is the server's compose.yaml: a service per image.
func compose(dir string, c *Config, st *githubState) string {
	imgs := images(dir, c, st)
	var b strings.Builder
	b.WriteString("# Written by life site github, for the server: one container per site. Your\n" +
		"# reverse proxy sends each domain to its port.\n")
	if len(imgs) == 0 {
		b.WriteString("services: {} # filled in by the first life site push\n")
		return b.String()
	}
	b.WriteString("services:\n")
	for _, i := range imgs {
		service := "site"
		if i.Section != "" {
			service = path.Base(i.Name)
		}
		fmt.Fprintf(&b, "  %s: # %s\n    image: %s:latest\n    restart: unless-stopped\n    ports:\n      - \"127.0.0.1:%d:80\"\n",
			service, i.Address, i.Name, i.Port)
	}
	return b.String()
}

// siteBaseURL is the address a built site is for: its section's config, else
// the folder's Hugo config.
func siteBaseURL(dir string, c *Config, section string) string {
	if section != "" {
		if u := SectionBaseURL(dir, section); u != "" {
			return u
		}
	}
	u, _ := lookup(readConfigMap(HugoConfigPath(dir, c)), "baseURL").(string)
	return strings.Join(strings.Fields(u), "")
}

// everyBuild are the files each build or preview changes: alone, they are no
// reason to publish.
var everyBuild = []string{
	path.Join(stateDir, buildNumberName),
	path.Join(stateDir, generatedName),
	path.Join(stateDir, generatedPreview),
}

// ErrLocalAddress means a site to publish still has a preview address.
var ErrLocalAddress = errors.New("set its baseURL to the address it is published at")

// PushResult is what Push did.
type PushResult struct {
	Repo    string
	Version string   // the images' tag, v0.0.2; "" = nothing to publish
	Commit  string   // "" = nothing changed since the last push
	Files   int      // files in the commit
	Kept    []string // deployment files you changed, left as they are
	Images  []string
}

// ActionsURL is where GitHub shows the image builds.
func (r *PushResult) ActionsURL() string { return "https://github.com/" + r.Repo + "/actions" }

// CheckPush says why the site in dir cannot be pushed yet: it is not set up
// for GitHub, or one of the sites ts has no public address.
func CheckPush(dir string, c *Config, ts []Target) error {
	if _, err := readGitHub(dir); err != nil {
		return err
	}
	for _, t := range ts {
		if t.Section == "main" {
			return errors.New(`rename the section "main": the main domain's image has that name`)
		}
		if publicAddress(siteBaseURL(dir, c, t.Section)) {
			continue
		}
		p := HugoConfigPath(dir, c)
		if t.Section != "" {
			p = filepath.Join(SectionDir(dir, t.Section), SectionConfigName)
		}
		return fmt.Errorf("%s: %w", p, ErrLocalAddress)
	}
	return nil
}

// Push commits the site folder, as Targets and BuildTargets left it for the
// sites ts, and pushes it to its remote origin. A build that changed only its
// own number makes no commit. Commits of an earlier push that failed go too.
// The commit gets the Git tag version, "" = the one after the last, and the
// images that tag.
func Push(ctx context.Context, dir string, c *Config, ts []Target, version string) (*PushResult, error) {
	if err := CheckPush(dir, c, ts); err != nil {
		return nil, err
	}
	st, err := readGitHub(dir)
	if err != nil {
		return nil, err
	}
	if version, err = nextVersion(ctx, dir, version); err != nil {
		return nil, err
	}
	res := &PushResult{Repo: st.Repo}
	for _, t := range ts {
		res.Images = append(res.Images, imageName(st, t.Section))
	}
	if _, res.Kept, err = writeGitHubFiles(ctx, dir, c, st); err != nil {
		return nil, err
	}
	if _, err := git(ctx, dir, "add", "--all"); err != nil {
		return nil, err
	}
	out, err := git(ctx, dir, "diff", "--cached", "--name-only", "--no-renames", "-z")
	if err != nil {
		return nil, err
	}
	changed := false
	for _, p := range strings.Split(strings.Trim(out, "\x00"), "\x00") {
		if p == "" {
			continue
		}
		res.Files++
		if !slices.Contains(everyBuild, p) {
			changed = true
		}
		if fi, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(p))); err == nil && fi.Size() > maxGitFile {
			_, _ = git(ctx, dir, "reset", "--quiet")
			return nil, fmt.Errorf("%s is %d MB: GitHub takes files of at most 100 MB", p, fi.Size()>>20)
		}
	}
	if changed {
		if _, err := git(ctx, dir, "commit", "--quiet", "--message", "Publish the website"); err != nil {
			return nil, err
		}
		if res.Commit, err = git(ctx, dir, "rev-parse", "--short", "HEAD"); err != nil {
			return nil, err
		}
		if _, err := git(ctx, dir, "tag", version); err != nil {
			return nil, err
		}
	} else {
		res.Files = 0
		if _, err := git(ctx, dir, "reset", "--quiet"); err != nil {
			return nil, err
		}
	}
	push := []string{"push", "--quiet", "--atomic", "--set-upstream", "origin", "HEAD"}
	if tags, err := versionTags(ctx, dir, "--points-at", "HEAD"); err != nil {
		return nil, err
	} else if len(tags) > 0 {
		res.Version = tags[len(tags)-1]
		push = append(push, "refs/tags/"+res.Version)
	}
	if _, err := git(ctx, dir, push...); err != nil {
		return nil, err
	}
	return res, nil
}

var versionRE = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

// CheckVersion refuses what is not a version such as v0.0.2.
func CheckVersion(v string) error {
	if !versionRE.MatchString(v) {
		return fmt.Errorf("version %q: want one such as v0.0.2", v)
	}
	return nil
}

// versionTags lists the site's version tags, lowest first.
func versionTags(ctx context.Context, dir string, args ...string) ([]string, error) {
	out, err := git(ctx, dir, append([]string{"tag", "--list", "--sort=version:refname"}, args...)...)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(strings.Fields(out), func(t string) bool { return !versionRE.MatchString(t) }), nil
}

// nextVersion is the version asked for, when it is free, or the one after
// the last: v0.0.1 for a first.
func nextVersion(ctx context.Context, dir, asked string) (string, error) {
	tags, err := versionTags(ctx, dir)
	if err != nil {
		return "", err
	}
	if asked != "" {
		if slices.Contains(tags, asked) {
			return "", fmt.Errorf("version %s is published already", asked)
		}
		return asked, CheckVersion(asked)
	}
	if len(tags) == 0 {
		return "v0.0.1", nil
	}
	var a, b, c int
	if _, err := fmt.Sscanf(tags[len(tags)-1], "v%d.%d.%d", &a, &b, &c); err != nil {
		return "", err
	}
	return fmt.Sprintf("v%d.%d.%d", a, b, c+1), nil
}

// git runs git in the site folder and returns its output. It never asks for a
// password: without a stored one or a key, a push fails and says so.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if os.Getenv("GIT_SSH_COMMAND") == "" {
		cmd.Env = append(cmd.Env, "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("git not found: install Git")
	}
	if err != nil {
		return "", fmt.Errorf("git %s: %w\n%s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}
