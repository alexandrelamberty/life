package items

import (
	"fmt"
	"slices"
	"strings"

	"life/core/doc"
	"life/core/model"
)

// SetResult is what Apply changed besides the item itself.
type SetResult struct {
	Collection string // notebook slug to move to; "" = unchanged
}

// Apply changes fields of it from `life <type> set` expressions (section 11):
//
//	key=value    set a field; an empty value clears it
//	key+=value   add to tags, links or a list field such as a project's
//	             sources (tags and links: comma-separated values; a list
//	             field: separated by spaces)
//	key-=value   remove from them
//
// Keys are frontmatter names: common fields, the type's fields, or any other
// name, which goes to extra (its value read as YAML: 3, true, [a, b]). The
// read-only fields and `type` (use convert) cannot be set. Apply does not
// validate the result: Save does.
func Apply(it *model.Item, exprs []string) (SetResult, error) {
	var res SetResult
	for _, e := range exprs {
		key, op, val, err := splitExpr(e)
		if err != nil {
			return res, err
		}
		if err := apply(it, key, op, val, &res); err != nil {
			return res, err
		}
	}
	return res, nil
}

func splitExpr(e string) (key, op, val string, err error) {
	i := strings.IndexByte(e, '=')
	if i <= 0 {
		return "", "", "", usage(e, "want key=value, key+=value or key-=value")
	}
	key, val, op = e[:i], e[i+1:], "="
	if strings.HasSuffix(key, "+") || strings.HasSuffix(key, "-") {
		op = key[len(key)-1:] + "="
		key = key[:len(key)-1]
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return "", "", "", usage(e, "missing key")
	}
	return key, op, val, nil
}

func usage(expr, msg string) error {
	return &model.ValidationError{Field: "set", Msg: fmt.Sprintf("%q: %s", expr, msg)}
}

func apply(it *model.Item, key, op, val string, res *SetResult) error {
	expr := key + op + val
	if slices.Contains(doc.ReadOnlyKeys, key) {
		if key == doc.KeyType {
			return usage(expr, "the type cannot be set; use: life "+string(it.Type)+" convert <ref> <type>")
		}
		return usage(expr, key+" is read-only")
	}
	listField := false
	if f, ok := model.MetaFieldByName(it.Meta, key); ok && f.Kind == model.FieldList {
		listField = true
	}
	if op != "=" && key != doc.KeyTags && key != doc.KeyLinks && !listField {
		return usage(expr, op+" only works on tags, links and list fields")
	}
	switch key {
	case doc.KeyTitle:
		it.Title = val
	case doc.KeyCollection:
		if val == "" {
			return usage(expr, "a notebook is required")
		}
		res.Collection = val
	case doc.KeyPinned, doc.KeyArchived:
		b, ok := parseBool(val)
		if !ok {
			return usage(expr, "want true or false")
		}
		if key == doc.KeyPinned {
			it.Pinned = b
		} else {
			it.Archived = b
		}
	case doc.KeyTags:
		tags := model.NormalizeTags(splitList(val))
		it.Tags = editList(it.Tags, tags, op)
	case doc.KeyLinks:
		var refs []string
		for _, s := range splitList(val) {
			r, err := model.ParseRef(s)
			if err != nil {
				return usage(expr, err.Error())
			}
			refs = append(refs, r.String())
		}
		cur := make([]string, len(it.Links))
		for i, l := range it.Links {
			cur[i] = l.String()
		}
		it.Links = []model.Ref{}
		for _, s := range editList(cur, refs, op) {
			r, _ := model.ParseRef(s)
			it.Links = append(it.Links, r)
		}
	default:
		if f, ok := model.MetaFieldByName(it.Meta, key); ok {
			if f.Kind == model.FieldList {
				return f.SetList(editList(f.List(), model.SplitList(val), op))
			}
			if err := f.Set(val); err != nil {
				return usage(expr, err.Error())
			}
			return nil
		}
		if val == "" {
			delete(it.Extra, key)
			return nil
		}
		if model.LegacyKey(it.Type, key) {
			// A field the type had in an older schema: a document drops it,
			// so it cannot be an extra key either (decision 0127).
			return usage(expr, fmt.Sprintf("%s is no longer a field of %ss", key, it.Type))
		}
		v, err := doc.ParseValue(val)
		if err != nil {
			return usage(expr, err.Error())
		}
		if it.Extra == nil {
			it.Extra = map[string]any{}
		}
		it.Extra[key] = v
	}
	return nil
}

// editList sets (=), adds (+=) or removes (-=) values, keeping order and
// dropping duplicates.
func editList(cur, vals []string, op string) []string {
	out := []string{}
	switch op {
	case "=":
		cur = nil
		fallthrough
	case "+=":
		for _, v := range append(slices.Clone(cur), vals...) {
			if !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
	case "-=":
		for _, v := range cur {
			if !slices.Contains(vals, v) {
				out = append(out, v)
			}
		}
	}
	return out
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseBool(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes", "on", "1":
		return true, true
	case "false", "no", "off", "0", "":
		return false, true
	}
	return false, false
}
