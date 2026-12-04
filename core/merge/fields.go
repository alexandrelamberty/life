package merge

import (
	"bytes"
	"encoding/json"
	"slices"
	"sort"
)

// scalar merges one field. Unchanged on one side: the other side's value.
// Changed on both sides to the same value: that value. Changed on both sides
// differently: the remote value, and conflict = true (section 9). hasBase is
// false when no base is known: then any difference is a conflict.
func scalar[T any](base, local, remote T, hasBase bool, eq func(T, T) bool) (T, bool) {
	switch {
	case eq(local, remote):
		return local, false
	case hasBase && eq(base, local):
		return remote, false
	case hasBase && eq(base, remote):
		return local, false
	}
	return remote, true
}

func eqComparable[T comparable](a, b T) bool { return a == b }

// jsonEqual compares two values by their JSON encoding (map keys sorted by
// encoding/json), which is how they are stored.
func jsonEqual(a, b any) bool {
	ja, err1 := json.Marshal(a)
	jb, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && bytes.Equal(ja, jb)
}

// set merges two edited versions of an ordered set: base plus the additions
// minus the removals of both sides. It never conflicts. The result keeps the
// remote order, then appends local additions in local order, so every device
// computes the same list. When only one side changed, its list is returned
// as it is, order included.
func set(base, local, remote []string) []string {
	switch {
	case slices.Equal(local, remote), slices.Equal(base, remote):
		return slices.Clone(local)
	case slices.Equal(base, local):
		return slices.Clone(remote)
	}
	in := func(s []string) map[string]bool {
		m := make(map[string]bool, len(s))
		for _, v := range s {
			m[v] = true
		}
		return m
	}
	b, l := in(base), in(local)
	out := []string{}
	seen := map[string]bool{}
	for _, v := range remote {
		if (b[v] && !l[v]) || seen[v] { // removed locally
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	for _, v := range local {
		if !b[v] && !seen[v] { // added locally
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// FieldConflict is one field both sides changed differently. The remote
// value won; Local is what was lost.
type FieldConflict struct {
	Field  string `json:"field"`
	Local  any    `json:"local"`
	Remote any    `json:"remote"`
}

// objectMap merges two edited versions of a JSON object key by key. Keys are
// handled in sorted order so the conflict list is deterministic. A missing
// key means "unset"; a key with a null value is kept (an unknown frontmatter
// key with an empty value must survive, D3).
func objectMap(prefix string, base, local, remote map[string]json.RawMessage, hasBase bool) (map[string]json.RawMessage, []FieldConflict) {
	keys := map[string]bool{}
	for _, m := range []map[string]json.RawMessage{base, local, remote} {
		for k := range m {
			keys[k] = true
		}
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	out := map[string]json.RawMessage{}
	var conflicts []FieldConflict
	for _, k := range sorted {
		v, c := scalar(norm(base[k]), norm(local[k]), norm(remote[k]), hasBase, bytesEqual)
		if c {
			conflicts = append(conflicts, FieldConflict{Field: prefix + k, Local: raw(local[k]), Remote: raw(remote[k])})
		}
		if v != nil {
			out[k] = v
		}
	}
	return out, conflicts
}

func bytesEqual(a, b json.RawMessage) bool { return bytes.Equal(a, b) }

// norm compacts the encoding; nil stays nil (absent).
func norm(v json.RawMessage) json.RawMessage {
	if len(v) == 0 {
		return nil
	}
	var buf bytes.Buffer
	if json.Compact(&buf, v) != nil {
		return v
	}
	return buf.Bytes()
}

// raw returns v for a FieldConflict: nil when unset.
func raw(v json.RawMessage) any {
	if n := norm(v); n != nil {
		return json.RawMessage(n)
	}
	return nil
}

func toRawMap(v any) map[string]json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	return m
}
