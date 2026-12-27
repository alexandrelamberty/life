package model

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// FieldKind is the value kind of a type-specific (meta) field.
type FieldKind int

const (
	FieldString FieldKind = iota // free text, URL, enum, ID or slug
	FieldDate                    // Date (YYYY-MM-DD)
	FieldInt                     // integer; 0 means unset
	FieldList                    // a list of strings ([]string); empty means unset (decision 0065)
)

// MetaField gives access to one field of a Meta by its frontmatter name. The
// fields of each type are listed in schema order (section 5), which is the
// order of the struct fields.
type MetaField struct {
	Name string
	Kind FieldKind
	v    reflect.Value
}

var (
	dateType = reflect.TypeOf(Date(""))
	listType = reflect.TypeOf([]string(nil))
)

// MetaFields returns the fields of m in schema order. m must be a pointer to
// one of the meta structs; the returned fields write through to it. A struct
// field tagged meta:"-" is kept in the JSON only, for old data (decision 0077).
//
// The fields of an embedded struct (WebFields) come in its place, as JSON
// flattens them.
func MetaFields(m Meta) []MetaField {
	return structFields(reflect.ValueOf(m).Elem(), nil)
}

func structFields(rv reflect.Value, out []MetaField) []MetaField {
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		f := rt.Field(i)
		if f.Tag.Get("meta") == "-" {
			continue
		}
		if f.Anonymous && f.Type.Kind() == reflect.Struct {
			out = structFields(rv.Field(i), out)
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		kind := FieldString
		switch {
		case f.Type == dateType:
			kind = FieldDate
		case f.Type.Kind() == reflect.Int:
			kind = FieldInt
		case f.Type == listType:
			kind = FieldList
		}
		out = append(out, MetaField{Name: name, Kind: kind, v: rv.Field(i)})
	}
	return out
}

// MetaFieldByName returns the field called name, if the type has one.
func MetaFieldByName(m Meta, name string) (MetaField, bool) {
	for _, f := range MetaFields(m) {
		if f.Name == name {
			return f, true
		}
	}
	return MetaField{}, false
}

// MetaFieldNames returns the field names of item type t in schema order.
func MetaFieldNames(t ItemType) []string {
	m, err := NewMeta(t)
	if err != nil {
		return nil
	}
	var names []string
	for _, f := range MetaFields(m) {
		names = append(names, f.Name)
	}
	return names
}

// IsZero reports whether the field is unset.
func (f MetaField) IsZero() bool {
	if f.Kind == FieldList {
		return f.v.Len() == 0
	}
	return f.v.IsZero()
}

// Value returns the field's value: a string for string and date fields, an
// int for int fields, a []any of strings for list fields (as JSON and YAML
// decode a list), or nil when the field is unset.
func (f MetaField) Value() any {
	if f.IsZero() {
		return nil
	}
	switch f.Kind {
	case FieldInt:
		return int(f.v.Int())
	case FieldList:
		out := make([]any, f.v.Len())
		for i := range out {
			out[i] = f.v.Index(i).String()
		}
		return out
	}
	return f.v.String()
}

// List returns a list field's values; nil when unset or not a list.
func (f MetaField) List() []string {
	if f.Kind != FieldList || f.v.Len() == 0 {
		return nil
	}
	return append([]string(nil), f.v.Interface().([]string)...)
}

// SetList assigns a list field's values, trimmed, without empty ones or
// duplicates; none clears it.
func (f MetaField) SetList(vals []string) error {
	if f.Kind != FieldList {
		return invalid(f.Name, "is not a list")
	}
	var out []string
	for _, v := range vals {
		if v = strings.TrimSpace(v); v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	f.v.Set(reflect.ValueOf(out))
	return nil
}

// String returns the value as text; "" when unset. A list is its values
// separated by spaces, as Set reads them.
func (f MetaField) String() string {
	if f.Kind == FieldList {
		return strings.Join(f.List(), " ")
	}
	switch v := f.Value().(type) {
	case nil:
		return ""
	case int:
		return strconv.Itoa(v)
	default:
		return v.(string)
	}
}

// SplitList reads the values of a list field typed as text: separated by
// spaces or new lines, a comma at the end of a value dropped ("a, b"). The
// fields hold URLs, which have no spaces.
func SplitList(s string) []string {
	var out []string
	for _, w := range strings.Fields(s) {
		if w = strings.TrimRight(w, ","); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// Set assigns a value parsed from text. "" clears the field. It checks only
// the kind (an int field needs an integer); Meta.Validate checks the rest.
func (f MetaField) Set(s string) error {
	if f.Kind == FieldList {
		return f.SetList(SplitList(s))
	}
	if f.Kind == FieldInt {
		if s == "" {
			f.v.SetInt(0)
			return nil
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return invalid(f.Name, "%q is not an integer", s)
		}
		f.v.SetInt(int64(n))
		return nil
	}
	if f.Name == "category" { // one spelling of the levels, wherever it is typed
		s = NormalizeCategory(s)
	}
	f.v.SetString(s)
	return nil
}

// SetValue assigns a value of the kind Value returns (nil clears). It is used
// to move values between types and from extra, so it also accepts a numeric
// string for an int field and a number for a string field.
func (f MetaField) SetValue(v any) error {
	if f.Kind == FieldList {
		switch x := v.(type) {
		case nil:
			return f.SetList(nil)
		case string:
			return f.Set(x)
		case []string:
			return f.SetList(x)
		case []any:
			vals := make([]string, 0, len(x))
			for _, e := range x {
				s, ok := e.(string)
				if !ok {
					return invalid(f.Name, "want a list of text, got %v", e)
				}
				vals = append(vals, s)
			}
			return f.SetList(vals)
		}
		return invalid(f.Name, "want a list, got %v", v)
	}
	switch x := v.(type) {
	case nil:
		return f.Set("")
	case string:
		return f.Set(x)
	case []string, []any:
		return invalid(f.Name, "want a single value, got a list")
	case int:
		return f.Set(strconv.Itoa(x))
	case int64:
		return f.Set(strconv.FormatInt(x, 10))
	case fmt.Stringer: // json.Number
		return f.Set(x.String())
	case float64:
		return f.Set(strconv.FormatFloat(x, 'f', -1, 64))
	case bool:
		return invalid(f.Name, "%v is not a valid value", x)
	}
	return invalid(f.Name, "unsupported value %v", v)
}
