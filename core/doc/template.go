package doc

import (
	"fmt"
	"maps"

	"life/core/model"
)

// ApplyTemplate copies the editable fields that a user template sets onto
// it: title, tags, links, pinned, archived, the type fields present in the
// template, extra keys and the body. Read-only fields (id, type, created,
// updated, rev) in a template are ignored. The template's collection, if
// any, is returned for the caller to resolve.
//
// Templates live in ~/.config/life/templates/<type>.md (section 10). Without
// one, a new item starts from its defaults, and the buffer still shows every
// field because Render writes empty fields as null.
func ApplyTemplate(it *model.Item, tmpl []byte) (collection string, err error) {
	p, err := Parse(tmpl, it.Type)
	if err != nil {
		return "", fmt.Errorf("template: %w", err)
	}
	if p.Item.Type != it.Type {
		return "", fmt.Errorf("template: type %s, want %s", p.Item.Type, it.Type)
	}
	t := &p.Item
	if p.Keys[KeyTitle] {
		it.Title = t.Title
	}
	if p.Keys[KeyTags] {
		it.Tags = t.Tags
	}
	if p.Keys[KeyLinks] {
		it.Links = t.Links
	}
	if p.Keys[KeyPinned] {
		it.Pinned = t.Pinned
	}
	if p.Keys[KeyArchived] {
		it.Archived = t.Archived
	}
	for _, f := range model.MetaFields(t.Meta) {
		if !p.Keys[f.Name] {
			continue
		}
		dst, _ := model.MetaFieldByName(it.Meta, f.Name)
		if err := dst.SetValue(f.Value()); err != nil {
			return "", fmt.Errorf("template: %w", err)
		}
	}
	if it.Extra == nil {
		it.Extra = map[string]any{}
	}
	maps.Copy(it.Extra, t.Extra)
	it.Body = t.Body
	return p.Collection, nil
}
