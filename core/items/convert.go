package items

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"life/core/model"
	"life/core/store"
)

// Convert changes the type of it in memory (section 11, `convert`). Nothing
// is lost:
//
//   - A field of the new type takes, in order, the first value it accepts
//     from extra `<newtype>_<field>`, extra `<field>`, or the old field of the
//     same name. Otherwise it keeps its default.
//   - An old field whose value was not taken, and is not its type's default,
//     goes to extra: as `<field>`, or
//     as `<oldtype>_<field>` when the new type has a field of that name (an
//     idea status on a project becomes `idea_status`) or had one in an older
//     schema, which a document would drop (a bookmark's read_status on an
//     article becomes `bookmark_read_status`, decision 0127).
//
// So converting back restores the original fields. A memo without a title
// takes its display title (or "Untitled"), since other types require one.
func Convert(it *model.Item, to model.ItemType) error {
	if !to.Valid() {
		return &model.ValidationError{Field: "type", Msg: fmt.Sprintf("unknown item type %q", to)}
	}
	if it.Type == to {
		return nil
	}
	meta, err := model.NewMeta(to)
	if err != nil {
		return err
	}
	if it.Extra == nil {
		it.Extra = map[string]any{}
	}
	// Old values still at their type's default (idea status seed) carry no
	// information and are not kept, unless the new type has the field with
	// another default: then the value is taken if valid there, and an empty
	// one goes to extra, so converting back restores either.
	defaults, _ := model.NewMeta(it.Type)
	old := map[string]any{}
	onlyTaken := map[string]bool{} // defaults kept only for the new field
	for _, f := range model.MetaFields(it.Meta) {
		d, _ := model.MetaFieldByName(defaults, f.Name)
		v := f.Value()
		if v == d.Value() {
			if !takesOther(to, f.Name, v) {
				continue
			}
			onlyTaken[f.Name] = v != nil
		}
		if v == nil {
			v = ""
		}
		old[f.Name] = v
	}
	taken := map[string]bool{}
	for _, f := range model.MetaFields(meta) {
		def := f.Value()
		prefixed := string(to) + "_" + f.Name
		for _, src := range []string{prefixed, f.Name, ""} {
			v, ok := it.Extra[src]
			if src == "" {
				v, ok = old[f.Name]
			}
			if !ok {
				continue
			}
			if f.SetValue(v) != nil || fieldInvalid(meta, f.Name) {
				f.SetValue(def)
				continue
			}
			if src == "" {
				taken[f.Name] = true
			} else {
				delete(it.Extra, src)
			}
			break
		}
	}
	for k, v := range old {
		if taken[k] || onlyTaken[k] {
			continue
		}
		if _, clash := model.MetaFieldByName(meta, k); clash || model.LegacyKey(to, k) {
			k = string(it.Type) + "_" + k
		}
		it.Extra[k] = v
	}
	if to != model.TypeMemo && strings.TrimSpace(it.Title) == "" {
		it.Title = it.DisplayTitle()
		if it.Title == "" {
			it.Title = "Untitled"
		}
	}
	it.Type, it.Meta = to, meta
	return nil
}

// takesOther reports whether type to has field name with a default other
// than v, and accepts v there or v is empty.
func takesOther(to model.ItemType, name string, v any) bool {
	m, _ := model.NewMeta(to)
	f, ok := model.MetaFieldByName(m, name)
	if !ok || f.Value() == v {
		return false
	}
	return v == nil && f.Kind == model.FieldString || v != nil && f.SetValue(v) == nil && !fieldInvalid(m, name)
}

// fieldInvalid reports whether m's validation fails on field name.
func fieldInvalid(m model.Meta, name string) bool {
	var ve *model.ValidationError
	return errors.As(m.Validate(), &ve) && ve.Field == name
}

// Promote creates a project from an idea and links both ways (section 11):
// the project gets the idea's title, tags and notebook and links to the
// idea; the idea gets promoted_to and a link to the project. Both are saved
// in one transaction.
func (s *Service) Promote(ctx context.Context, idea *model.Item) (*model.Item, error) {
	im, ok := idea.Meta.(*model.IdeaMeta)
	if !ok {
		return nil, &model.ValidationError{Field: "type", Msg: fmt.Sprintf("%s is a %s, not an idea", idea.ID, idea.Type)}
	}
	if im.PromotedTo != "" {
		if _, err := s.DB.Item(ctx, im.PromotedTo); err == nil {
			return nil, &model.ValidationError{Field: "promoted_to", Msg: fmt.Sprintf("already promoted to %s", im.PromotedTo)}
		}
	}
	project, err := s.NewItem(model.TypeProject)
	if err != nil {
		return nil, err
	}
	project.Title = idea.DisplayTitle()
	project.Tags = append([]string{}, idea.Tags...)
	project.Links = []model.Ref{{ItemID: idea.ID}}
	project.CollectionID = idea.CollectionID
	im.PromotedTo = project.ID
	idea.Links = appendRef(idea.Links, model.Ref{ItemID: project.ID})
	err = s.DB.Update(ctx, func(tx *store.Tx) error {
		if err := s.save(tx, project, ""); err != nil {
			return err
		}
		return s.save(tx, idea, "")
	})
	if err != nil {
		return nil, err
	}
	return project, nil
}

func appendRef(refs []model.Ref, r model.Ref) []model.Ref {
	for _, x := range refs {
		if x == r {
			return refs
		}
	}
	return append(refs, r)
}
