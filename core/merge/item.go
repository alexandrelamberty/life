package merge

import (
	"bytes"
	"encoding/json"

	"life/core/model"
)

// ItemResult is the outcome of merging an item.
type ItemResult struct {
	// Item is the merged item. It has the remote rev: the local change is now
	// on top of the remote version.
	Item *model.Item
	// Conflicts lists the scalar fields both sides changed differently. The
	// remote value is in Item; the local one must be recorded (section 9).
	Conflicts []FieldConflict
	// BodyConflict is set when diff3 could not merge the bodies. Item keeps
	// the remote body; LocalBody must be saved as a conflict copy.
	BodyConflict bool
	LocalBody    string
}

// Changed reports whether the merged item differs from remote in content,
// which means the local side still has something to push.
func (r ItemResult) Changed(remote *model.Item) bool { return !SameContent(r.Item, remote) }

// Item merges a local and a remote version of an item that both started
// from base (section 9). base may be nil when the client has no base
// snapshot; then every difference is a conflict and remote wins it.
//
// Field rules: title, collection, pinned, archived, schema_ver and each key of
// meta and extra merge as scalars; tags and links as sets; the body with
// diff3. When local and remote have different types, type and meta merge as
// one unit, since meta depends on the type.
//
// Item is pure and deterministic: no clocks, no randomness. Updated is the
// remote value when the result equals the remote content, otherwise the later
// of the two (it is metadata, not used to pick a winner).
func Item(base, local, remote *model.Item) ItemResult {
	hasBase := base != nil
	if base == nil {
		base = &model.Item{}
	}
	out := *remote
	out.Deleted = false
	var res ItemResult
	conflict := func(field string, l, r any) {
		res.Conflicts = append(res.Conflicts, FieldConflict{Field: field, Local: l, Remote: r})
	}
	str := func(field string, b, l, r string) string {
		v, c := scalar(b, l, r, hasBase, eqComparable[string])
		if c {
			conflict(field, l, r)
		}
		return v
	}
	boolean := func(field string, b, l, r bool) bool {
		v, c := scalar(b, l, r, hasBase, eqComparable[bool])
		if c {
			conflict(field, l, r)
		}
		return v
	}

	out.Title = str("title", base.Title, local.Title, remote.Title)
	out.CollectionID = str("collection", base.CollectionID, local.CollectionID, remote.CollectionID)
	out.Pinned = boolean("pinned", base.Pinned, local.Pinned, remote.Pinned)
	out.Archived = boolean("archived", base.Archived, local.Archived, remote.Archived)
	out.SchemaVer = max(local.SchemaVer, remote.SchemaVer)

	// Type and meta.
	if local.Type == remote.Type {
		bm := toRawMap(base.Meta)
		if base.Type != local.Type {
			bm = nil // both sides converted the same way; old meta keys mean nothing here
		}
		merged, cs := objectMap("meta.", bm, toRawMap(local.Meta), toRawMap(remote.Meta), hasBase)
		res.Conflicts = append(res.Conflicts, cs...)
		out.Meta = decodeMeta(remote.Type, merged, nil)
		if out.Meta == nil || out.Meta.Validate() != nil {
			// Fields merged one by one can break a rule that spans fields:
			// then the remote meta wins as a whole.
			out.Meta = remote.Meta
			if !jsonEqual(local.Meta, remote.Meta) {
				conflict("meta", local.Meta, remote.Meta)
			}
		}
	} else {
		type unit struct {
			Type model.ItemType
			Meta json.RawMessage
		}
		mk := func(it *model.Item) unit {
			b, _ := json.Marshal(it.Meta)
			return unit{it.Type, norm(b)}
		}
		eq := func(a, b unit) bool { return a.Type == b.Type && bytes.Equal(a.Meta, b.Meta) }
		v, c := scalar(mk(base), mk(local), mk(remote), hasBase, eq)
		if c {
			conflict("type", local.Type, remote.Type)
			conflict("meta", local.Meta, remote.Meta)
		}
		if v.Type == local.Type {
			out.Type, out.Meta = local.Type, local.Meta
		} else {
			out.Type, out.Meta = remote.Type, remote.Meta
		}
	}

	// Extra: unknown keys, merged one by one.
	ex, cs := objectMap("extra.", toRawMap(base.Extra), toRawMap(local.Extra), toRawMap(remote.Extra), hasBase)
	res.Conflicts = append(res.Conflicts, cs...)
	out.Extra = map[string]any{}
	for k, v := range ex {
		out.Extra[k] = decodeAny(v)
	}

	out.Tags = set(base.Tags, local.Tags, remote.Tags)
	if out.Tags == nil {
		out.Tags = []string{}
	}
	out.Links = refs(set(refStrings(base.Links), refStrings(local.Links), refStrings(remote.Links)))

	if body, ok := Text(base.Body, local.Body, remote.Body); ok {
		out.Body = body
	} else {
		out.Body = remote.Body
		res.BodyConflict, res.LocalBody = true, local.Body
	}

	out.Updated = remote.Updated
	if !SameContent(&out, remote) && local.Updated.After(remote.Updated.Time) {
		out.Updated = local.Updated
	}
	res.Item = &out
	return res
}

// SameContent reports whether two items have the same user-visible content:
// everything except rev, updated and the deleted flag.
func SameContent(a, b *model.Item) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, y := *a, *b
	x.Rev, y.Rev = 0, 0
	x.Updated, y.Updated = model.Timestamp{}, model.Timestamp{}
	x.Deleted, y.Deleted = false, false
	if len(x.Extra) == 0 {
		x.Extra = nil
	}
	if len(y.Extra) == 0 {
		y.Extra = nil
	}
	return jsonEqual(x, y)
}

func decodeMeta(t model.ItemType, m map[string]json.RawMessage, fallback model.Meta) model.Meta {
	b, err := json.Marshal(m)
	if err != nil {
		return fallback
	}
	meta, err := model.DecodeMeta(t, b)
	if err != nil {
		return fallback
	}
	return meta
}

// decodeAny decodes a JSON value as the store does (numbers kept exact).
func decodeAny(v json.RawMessage) any {
	dec := json.NewDecoder(bytes.NewReader(v))
	dec.UseNumber()
	var out any
	if dec.Decode(&out) != nil {
		return nil
	}
	return out
}

func refStrings(rs []model.Ref) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.String()
	}
	return out
}

func refs(ss []string) []model.Ref {
	out := make([]model.Ref, 0, len(ss))
	for _, s := range ss {
		if r, err := model.ParseRef(s); err == nil {
			out = append(out, r)
		}
	}
	return out
}
