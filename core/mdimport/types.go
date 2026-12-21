package mdimport

import (
	"fmt"
	"sort"
	"strings"

	"life/core/model"
)

// Importing as another item type than notes (decision 0084).

// shaped is a source file as an item of the type imported.
type shaped struct {
	typ   model.ItemType
	title string
	tags  []string
	meta  model.Meta
	extra map[string]any
}

// shape makes the item a file becomes as type t, and the problems found.
// Frontmatter keys named as a field of t fill it (a project's status, an
// article's url); a value the field refuses stays an extra key. The
// category (folders, else frontmatter) goes to the category of notes,
// projects and articles, and to one tag on memos and ideas: "Software /
// Go Tools" becomes the tag "software/go-tools". The note's source URL is
// a field of notes and an extra key of the others.
func shape(t model.ItemType, n *source) (shaped, []string) {
	m, _ := model.NewMeta(t)
	sh := shaped{typ: t, title: n.title, tags: append([]string{}, n.tags...), meta: m, extra: map[string]any{}}
	var problems []string
	for k, v := range n.extra {
		if model.LegacyKey(t, k) {
			// A name the type's documents drop (an article's rating, decision
			// 0127): kept under another name, so an edit does not lose it.
			k = ExtraImportedPrefix + k
		}
		sh.extra[k] = v
	}
	if n.source != "" {
		if f, ok := model.MetaFieldByName(m, "source"); ok {
			_ = f.Set(n.source)
		} else {
			sh.extra["source"] = n.source
		}
	}
	if n.category != "" {
		if model.Categorized(t) {
			model.SetCategory(m, n.category)
		} else if tag := categoryTag(n.category); tag != "" {
			sh.tags = model.NormalizeTags(append(sh.tags, tag))
		}
	}
	keys := make([]string, 0, len(sh.extra))
	for k := range sh.extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		f, ok := model.MetaFieldByName(m, k)
		if !ok || k == "category" || k == "source" {
			continue
		}
		before := f.Value()
		err := f.SetValue(sh.extra[k])
		if err == nil {
			err = m.Validate()
		}
		if err != nil {
			_ = f.SetValue(before)
			problems = append(problems, fmt.Sprintf("%v; kept as an extra key", err))
			continue
		}
		delete(sh.extra, k)
	}
	return sh, problems
}

// categoryTag turns a category into a tag: levels lower-cased, inner
// spaces as "-", joined with "/".
func categoryTag(c string) string {
	var levels []string
	for _, l := range model.CategoryLevels(model.NormalizeCategory(c)) {
		if l = strings.Join(strings.Fields(strings.ToLower(l)), "-"); l != "" {
			levels = append(levels, l)
		}
	}
	tag := strings.Join(levels, "/")
	if model.ValidateTag(tag) != nil {
		return ""
	}
	return tag
}
