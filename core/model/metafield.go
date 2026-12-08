package model

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// FieldKind is the value kind of a type-specific (meta) field.
type FieldKind int

const (
	FieldString FieldKind = iota // free text, URL, enum, ID or slug
	FieldDate                    // Date (YYYY-MM-DD)
	FieldInt                     // integer; 0 means unset
)

// MetaField gives access to one field of a Meta by its frontmatter name. The
// fields of each type are listed in schema order (section 5), which is the
// order of the struct fields.
type MetaField struct {
	Name string
	Kind FieldKind
	v    reflect.Value
}

var dateType = reflect.TypeOf(Date(""))

// MetaFields returns the fields of m in schema order. m must be a pointer to
// one of the meta structs; the returned fields write through to it.
func MetaFields(m Meta) []MetaField {
	rv := reflect.ValueOf(m).Elem()
	rt := rv.Type()
	out := make([]MetaField, 0, rt.NumField())
	for i := 0; i < rt.NumField(); i++ {
		f := rt.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		kind := FieldString
		switch {
		case f.Type == dateType:
			kind = FieldDate
		case f.Type.Kind() == reflect.Int:
			kind = FieldInt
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
func (f MetaField) IsZero() bool { return f.v.IsZero() }

// Value returns the field's value: a string for string and date fields, an
// int for int fields, or nil when the field is unset.
func (f MetaField) Value() any {
	if f.v.IsZero() {
		return nil
	}
	if f.Kind == FieldInt {
		return int(f.v.Int())
	}
	return f.v.String()
}

// String returns the value as text; "" when unset.
func (f MetaField) String() string {
	switch v := f.Value().(type) {
	case nil:
		return ""
	case int:
		return strconv.Itoa(v)
	default:
		return v.(string)
	}
}

// Set assigns a value parsed from text. "" clears the field. It checks only
// the kind (an int field needs an integer); Meta.Validate checks the rest.
func (f MetaField) Set(s string) error {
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
	switch x := v.(type) {
	case nil:
		return f.Set("")
	case string:
		return f.Set(x)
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
