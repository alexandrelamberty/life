package merge

import (
	"encoding/json"
	"slices"

	"life/core/model"
)

// CollectionResult is the outcome of merging a collection.
type CollectionResult struct {
	Collection *model.Collection // merged, with the remote rev
	Conflicts  []FieldConflict   // properties where remote won
}

// Collection merges collection properties one by one; remote wins a property
// both sides changed (section 9). base may be nil.
func Collection(base, local, remote *model.Collection) CollectionResult {
	hasBase := base != nil
	if base == nil {
		base = &model.Collection{}
	}
	out := *remote
	out.Deleted = false
	var res CollectionResult
	str := func(field string, b, l, r string) string {
		v, c := scalar(b, l, r, hasBase, eqComparable[string])
		if c {
			res.Conflicts = append(res.Conflicts, FieldConflict{Field: field, Local: l, Remote: r})
		}
		return v
	}
	out.Slug = str("slug", base.Slug, local.Slug, remote.Slug)
	out.DisplayName = str("display_name", base.DisplayName, local.DisplayName, remote.DisplayName)
	out.Description = str("description", base.Description, local.Description, remote.Description)
	out.Color = str("color", base.Color, local.Color, remote.Color)
	comps, c := scalar(base.Components, local.Components, remote.Components, hasBase, slices.Equal[[]model.Component])
	if c {
		res.Conflicts = append(res.Conflicts, FieldConflict{Field: "components", Local: local.Components, Remote: remote.Components})
	}
	out.Components = comps
	props, cs := objectMap("props.", toRawMap(base.Props), toRawMap(local.Props), toRawMap(remote.Props), hasBase)
	res.Conflicts = append(res.Conflicts, cs...)
	out.Props = nil
	for k, v := range props {
		var s string
		if json.Unmarshal(v, &s) == nil {
			if out.Props == nil {
				out.Props = map[string]string{}
			}
			out.Props[k] = s
		}
	}
	if !SameCollection(&out, remote) && local.Updated.After(remote.Updated.Time) {
		out.Updated = local.Updated
	}
	res.Collection = &out
	return res
}

// SameCollection reports whether two collections have the same properties
// (everything except rev, updated and the deleted flag).
func SameCollection(a, b *model.Collection) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, y := *a, *b
	x.Rev, y.Rev = 0, 0
	x.Updated, y.Updated = model.Timestamp{}, model.Timestamp{}
	x.Deleted, y.Deleted = false, false
	if len(x.Props) == 0 {
		x.Props = nil
	}
	if len(y.Props) == 0 {
		y.Props = nil
	}
	return jsonEqual(x, y)
}
