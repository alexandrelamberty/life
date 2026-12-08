package mdimport

import (
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"life/core/model"
)

// source is one Markdown file read from the folder.
type source struct {
	rel      string // slash-separated, relative to the folder
	abs      string
	title    string
	category string // before spellings are merged
	source   string // the note's source URL
	tags     []string
	created  time.Time
	updated  time.Time
	extra    map[string]any
	body     string
	lenient  bool     // the frontmatter was not valid YAML
	files    []string // rel paths of files it owns (attachments)
	problems []string
}

// Keys of the frontmatter the import reads; any other key is kept as an
// extra key of the note.
var readKeys = map[string]bool{"title": true, "category": true, "categories": true, "tags": true,
	"created": true, "updated": true, "date": true, "lastmod": true, "source": true}

// Keys Life writes itself: one in a file is not kept, so it cannot clash.
var lifeKeys = map[string]bool{"id": true, "type": true, "collection": true, "links": true, "pinned": true,
	"archived": true, "rev": true, "promoted_to": true, ExtraImportedFrom: true, ExtraFrontmatterCategory: true}

// skipDir: folders that are never read.
func skipDir(name string) bool {
	return name == ".git" || name == ".github" || name == "node_modules" || name == ".obsidian"
}

// skipFile: files that are not attached unless linked: rendered copies of
// notes (never attached) and dot files.
func skipFile(name string) bool { return isHTML(name) || strings.HasPrefix(name, ".") }

func isHTML(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".html" || ext == ".htm"
}

func isNote(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".md" || ext == ".markdown"
}

// scan reads every note under dir. Times missing from the frontmatter come
// from dates (git history), else the file's modified time.
func scan(dir string, loc *time.Location, dates map[string][2]time.Time) ([]*source, error) {
	var notes []*source
	var files []string // other files, rel
	noteDirs := map[string][]*source{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if p != dir && skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if isNote(d.Name()) {
			s, err := readNote(p, rel, loc, dates)
			if err != nil {
				return err
			}
			notes = append(notes, s)
			noteDirs[path.Dir(rel)] = append(noteDirs[path.Dir(rel)], s)
			return nil
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(notes, func(i, j int) bool { return notes[i].rel < notes[j].rel })
	byRel := map[string]*source{}
	for _, n := range notes {
		byRel[n.rel] = n
	}
	categoryFromFolders(notes)

	// A file belongs to the note that links to it, else to the note of its
	// folder or the nearest folder above with one (README.md first).
	owned := map[string]bool{}
	for _, n := range notes {
		for _, ref := range fileRefs(n.body) {
			// Linked files in dot folders count; rendered copies (.html) never do.
			if f := resolve(n.rel, ref); f != "" && !isNote(f) && !isHTML(f) && exists(dir, f) && !owned[f] {
				owned[f] = true
				n.files = append(n.files, f)
			}
		}
	}
	for _, f := range files {
		if owned[f] || hidden(f) {
			continue
		}
		for d := path.Dir(f); ; d = path.Dir(d) {
			if ns := noteDirs[d]; len(ns) > 0 {
				owner := ns[0]
				for _, n := range ns {
					if strings.EqualFold(path.Base(n.rel), "README.md") {
						owner = n
					}
				}
				owner.files = append(owner.files, f)
				break
			}
			if d == "." || d == "/" {
				break
			}
		}
	}
	return notes, nil
}

// hidden: in a dot folder or a dot file, which only count when linked.
func hidden(rel string) bool {
	for _, seg := range strings.Split(rel, "/") {
		if strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return skipFile(path.Base(rel))
}

func exists(dir, rel string) bool {
	st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil && st.Mode().IsRegular()
}

func readNote(abs, rel string, loc *time.Location, dates map[string][2]time.Time) (*source, error) {
	b, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	content := strings.ReplaceAll(string(b), "\r\n", "\n")
	s := &source{rel: rel, abs: abs, extra: map[string]any{}}
	fmText, body, hasFM := splitFrontmatter(content)
	fm := map[string]any{}
	if hasFM {
		m, lax, err := parseFrontmatter(fmText)
		if err != nil {
			s.problems = append(s.problems, "frontmatter not read: "+err.Error())
			body = content
		} else {
			fm, s.lenient = m, lax
		}
	}
	s.title = text(fm["title"])
	s.category = model.NormalizeCategory(firstNonEmpty(text(fm["category"]), text(fm["categories"])))
	for _, t := range list(fm["tags"]) {
		t = strings.Join(strings.Fields(strings.ToLower(t)), "-")
		if model.ValidateTag(t) == nil {
			s.tags = append(s.tags, t)
		} else if t != "" {
			s.problems = append(s.problems, "tag "+t+" left out")
		}
	}
	s.tags = model.NormalizeTags(s.tags)
	// source: the note's field when it is a URL, else an extra key.
	if src := text(fm["source"]); src != "" {
		if (&model.NoteMeta{Source: src}).Validate() == nil {
			s.source = src
		} else {
			s.extra["source_text"] = src
			s.problems = append(s.problems, "source is not a URL: kept as source_text")
		}
	}
	s.created = firstTime(when(fm["created"], loc), when(fm["date"], loc))
	s.updated = firstTime(when(fm["updated"], loc), when(fm["lastmod"], loc))
	for k, v := range fm {
		if readKeys[k] {
			continue
		}
		if lifeKeys[k] {
			if text(v) != "" {
				s.problems = append(s.problems, "key "+k+" left out (Life sets it)")
			}
			continue
		}
		if v = keep(v); v != nil {
			s.extra[k] = v
		}
	}

	// The title: the frontmatter's, else the first "# heading", else the
	// file or folder name. A first heading that repeats it goes.
	h, rest := firstHeading(body)
	switch {
	case s.title == "" && h != "":
		s.title, body = h, rest
	case h != "" && strings.EqualFold(strings.Join(strings.Fields(h), " "), strings.Join(strings.Fields(s.title), " ")):
		body = rest
	}
	if s.title == "" {
		s.title = nameTitle(rel)
	}
	s.body = strings.Trim(body, "\n")
	if s.body != "" {
		s.body += "\n"
	}

	if d, ok := gitDate(dates, rel); ok {
		s.created, s.updated = firstTime(s.created, d[0]), firstTime(s.updated, d[1])
	}
	if s.created.IsZero() || s.updated.IsZero() {
		if st, err := os.Stat(abs); err == nil {
			s.created, s.updated = firstTime(s.created, st.ModTime()), firstTime(s.updated, st.ModTime())
		}
	}
	if s.updated.Before(s.created) {
		s.updated = s.created
	}
	return s, nil
}

// keep turns a frontmatter value into one an extra key can hold: text
// trimmed, lists of text, numbers and booleans; nil for empty values.
func keep(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		if x = strings.TrimSpace(x); x != "" {
			return x
		}
		return nil
	case bool, int, int64, float64:
		return x
	case time.Time:
		return x.Format(time.RFC3339)
	case []string, []any:
		if l := list(x); len(l) > 0 {
			return l
		}
		return nil
	}
	if s := text(v); s != "" {
		return s
	}
	return nil
}

var heading = regexp.MustCompile(`^#\s+(.+?)\s*#*\s*$`)

// firstHeading returns the text of a "# heading" on the first non-empty
// line, and the body without that line.
func firstHeading(body string) (string, string) {
	lines := strings.Split(body, "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if m := heading.FindStringSubmatch(l); m != nil {
			return strings.TrimSpace(m[1]), strings.Join(lines[i+1:], "\n")
		}
		return "", body
	}
	return "", body
}

// nameTitle is a title from the file name, or the folder's for a README.
func nameTitle(rel string) string {
	name := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	if strings.EqualFold(name, "readme") || strings.EqualFold(name, "index") {
		if d := path.Base(path.Dir(rel)); d != "." && d != "/" {
			name = d
		}
	}
	return humanize(name)
}

// humanize turns a file or folder name into words: "software-engineering"
// is "Software Engineering".
// smallWords stay lower case inside a name made from a folder.
var smallWords = map[string]bool{"a": true, "an": true, "and": true, "as": true, "at": true, "by": true,
	"for": true, "from": true, "in": true, "of": true, "on": true, "or": true, "the": true, "to": true, "with": true}

func humanize(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' || r == ' ' })
	for i, w := range words {
		if i > 0 && smallWords[strings.ToLower(w)] {
			words[i] = strings.ToLower(w)
			continue
		}
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// ExtraFrontmatterCategory keeps a note's frontmatter category when its
// folders gave it another one.
const ExtraFrontmatterCategory = "frontmatter_category"

// categoryFromFolders gives notes their category from their folders, which
// win over the frontmatter (decision 0041):
// inbox/software-engineering/tools/git/README.md is "Software Engineering /
// Tools". A top folder every note shares (inbox) is left out, and so is a
// README's own folder. A frontmatter category that differs is kept as the
// extra key frontmatter_category; a note with no folder of its own keeps
// its frontmatter category.
func categoryFromFolders(notes []*source) {
	dirsOf := func(n *source) []string {
		d := path.Dir(n.rel)
		if strings.EqualFold(path.Base(n.rel), "README.md") || strings.EqualFold(path.Base(n.rel), "index.md") {
			d = path.Dir(d)
		}
		if d == "." {
			return nil
		}
		return strings.Split(d, "/")
	}
	var common []string
	for i, n := range notes {
		parts := strings.Split(path.Dir(n.rel), "/")
		if path.Dir(n.rel) == "." {
			parts = nil
		}
		if i == 0 {
			common = parts
			continue
		}
		k := 0
		for k < len(common) && k < len(parts) && common[k] == parts[k] {
			k++
		}
		common = common[:k]
	}
	for _, n := range notes {
		dirs := dirsOf(n)
		if len(dirs) >= len(common) && len(common) > 0 {
			dirs = dirs[len(common):]
		}
		var levels []string
		for _, d := range dirs {
			if !strings.HasPrefix(d, ".") {
				levels = append(levels, humanize(d))
			}
		}
		folders := model.NormalizeCategory(strings.Join(levels, "/"))
		if folders == "" {
			continue
		}
		if n.category != "" && !strings.EqualFold(n.category, folders) {
			n.extra[ExtraFrontmatterCategory] = n.category
		}
		n.category = folders
	}
}

// mdLink matches a Markdown link or image: [text](target "title").
var mdLink = regexp.MustCompile(`(!?)\[([^\]\n]*)\]\(\s*<?([^)\s>]+)>?(\s+"[^"]*")?\s*\)`)

// fileRefs lists the link targets of body outside code blocks.
func fileRefs(body string) []string {
	var out []string
	eachLine(body, func(l string) string {
		for _, m := range mdLink.FindAllStringSubmatch(l, -1) {
			out = append(out, m[3])
		}
		return l
	})
	return out
}

// eachLine calls f on every line outside fenced code blocks and returns
// the body with the lines f returns.
func eachLine(body string, f func(string) string) string {
	lines := strings.Split(body, "\n")
	fence := ""
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if fence != "" {
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:3]
			continue
		}
		lines[i] = f(l)
	}
	return strings.Join(lines, "\n")
}

// resolve turns a link target in the note at rel into a path relative to
// the folder; "" for a URL, an anchor or a path outside the folder.
func resolve(rel, target string) string {
	if target == "" || strings.HasPrefix(target, "#") || strings.Contains(target, "://") ||
		strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "attachment:") || strings.HasPrefix(target, "/") {
		return ""
	}
	if i := strings.IndexAny(target, "#?"); i >= 0 {
		target = target[:i]
	}
	if t, err := url.PathUnescape(target); err == nil {
		target = t
	}
	p := path.Clean(path.Join(path.Dir(rel), target))
	if p == "." || strings.HasPrefix(p, "../") || p == ".." {
		return ""
	}
	return p
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

func firstTime(ts ...time.Time) time.Time {
	for _, t := range ts {
		if !t.IsZero() {
			return t
		}
	}
	return time.Time{}
}

// gitDate finds rel in the git dates, or the same path without its first
// folders: notes moved into a folder (inbox/) and not committed since
// still find their history.
func gitDate(dates map[string][2]time.Time, rel string) ([2]time.Time, bool) {
	for p := rel; ; {
		if d, ok := dates[p]; ok {
			return d, true
		}
		i := strings.IndexByte(p, '/')
		if i < 0 {
			return [2]time.Time{}, false
		}
		p = p[i+1:]
	}
}
