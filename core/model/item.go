package model

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"unicode"
)

// ItemType is the type of a Markdown item.
type ItemType string

const (
	TypeMemo    ItemType = "memo"
	TypeNote    ItemType = "note"
	TypeProject ItemType = "project"
	TypeIdea    ItemType = "idea"
	TypeArticle ItemType = "article"
	// TypeBookmark and TypeFeed are web links and the feeds the server reads
	// (decision 0112).
	TypeBookmark ItemType = "bookmark"
	TypeFeed     ItemType = "feed"
	// TypePage is a page of the website you write in Life: the home page,
	// about, a CV (decision 0129).
	TypePage ItemType = "page"
	// TypeNews is a short announcement on the website (decision 0130).
	TypeNews ItemType = "news"
	// TypeWork is a piece of the website's portfolio (decision 0131).
	TypeWork ItemType = "work"
	// TypeGallery is photos on the website: its body is the photo list
	// (decision 0132).
	TypeGallery ItemType = "gallery"
)

// ItemTypes lists all item types in display order.
var ItemTypes = []ItemType{TypeMemo, TypeNote, TypeProject, TypeIdea, TypeArticle, TypePage, TypeNews, TypeWork, TypeGallery, TypeBookmark, TypeFeed}

// SeparateTypes have screens of their own and are left out of the list of
// all items (decision 0114); search and notebooks still show them. The
// website types are in the app's Website area (decision 0128).
var SeparateTypes = []ItemType{TypeArticle, TypePage, TypeNews, TypeWork, TypeGallery, TypeBookmark, TypeFeed}

// WebTypes are the website family (decision 0127): written for the site
// and published by their status, not by the globe.
var WebTypes = []ItemType{TypeArticle, TypePage, TypeNews, TypeWork, TypeGallery}

// WebType reports whether t is a website type.
func WebType(t ItemType) bool { return slices.Contains(WebTypes, t) }

// Publishable reports whether items of type t can go on the website:
// documents, not bookmarks and feeds (decision 0112).
func Publishable(t ItemType) bool {
	return t.Valid() && t != TypeBookmark && t != TypeFeed
}

// GlobeType reports whether items of type t are put on the website with
// the globe (the extra key publish): the user's own items, not the website
// types, which have a status (decision 0127).
func GlobeType(t ItemType) bool { return Publishable(t) && !WebType(t) }

func (t ItemType) Valid() bool {
	for _, v := range ItemTypes {
		if t == v {
			return true
		}
	}
	return false
}

// ParseItemType parses an item type name.
func ParseItemType(s string) (ItemType, error) {
	t := ItemType(s)
	if !t.Valid() {
		return "", invalid("type", "unknown item type %q", s)
	}
	return t, nil
}

// MaxBodySize is the limit on an item's Markdown body (section 14).
const MaxBodySize = 5 << 20

// Item is a Markdown document owned by Life Suite. Field order follows the
// frontmatter order in section 5. The frontmatter `collection` name maps to
// CollectionID through the notebook's slug.
type Item struct {
	ID           string         `json:"id"`
	Type         ItemType       `json:"type"`
	Title        string         `json:"title"`
	CollectionID string         `json:"collection_id"`
	Tags         []string       `json:"tags"`
	Links        []Ref          `json:"links"`
	Pinned       bool           `json:"pinned"`
	Archived     bool           `json:"archived"`
	Meta         Meta           `json:"meta"`
	Extra        map[string]any `json:"extra"` // unknown frontmatter keys, kept verbatim
	Body         string         `json:"body"`
	SchemaVer    int            `json:"schema_ver"`
	Created      Timestamp      `json:"created"`
	Updated      Timestamp      `json:"updated"`
	Rev          int64          `json:"rev"`
	Deleted      bool           `json:"deleted,omitempty"`
}

// UnmarshalJSON decodes Meta into the concrete type selected by Type.
func (it *Item) UnmarshalJSON(b []byte) error {
	type plain Item
	var aux struct {
		plain
		Meta json.RawMessage `json:"meta"`
	}
	// UseNumber keeps numbers in Extra exact (no float64 rounding of large
	// integers, 3.0 stays 3.0).
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&aux); err != nil {
		return err
	}
	*it = Item(aux.plain)
	if !it.Type.Valid() {
		return invalid("type", "unknown item type %q", it.Type)
	}
	raw := aux.Meta
	if len(raw) == 0 || string(raw) == "null" {
		raw = []byte("{}")
	}
	m, err := DecodeMeta(it.Type, raw)
	if err != nil {
		return err
	}
	it.Meta = m
	return nil
}

// NormalizeTag lower-cases and trims a tag.
func NormalizeTag(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// ValidateTag checks a normalized tag: lower-case, '/'-separated non-empty
// segments, no whitespace.
func ValidateTag(s string) error {
	if s == "" {
		return invalid("tags", "empty tag")
	}
	if s != strings.ToLower(s) {
		return invalid("tags", "%q is not lower-case", s)
	}
	if strings.ContainsFunc(s, unicode.IsSpace) {
		return invalid("tags", "%q contains whitespace", s)
	}
	for _, seg := range strings.Split(s, "/") {
		if seg == "" {
			return invalid("tags", "%q has an empty segment", s)
		}
	}
	return nil
}

// NormalizeTags normalizes each tag and removes duplicates, keeping the first
// occurrence's position. It does not validate.
func NormalizeTags(tags []string) []string {
	out := make([]string, 0, len(tags))
	seen := make(map[string]bool, len(tags))
	for _, t := range tags {
		t = NormalizeTag(t)
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// Validate checks the item's fields and its meta.
func (it *Item) Validate() error {
	if !IsID(it.ID) {
		return invalid("id", "%q is not a ULID", it.ID)
	}
	if !it.Type.Valid() {
		return invalid("type", "unknown item type %q", it.Type)
	}
	if !IsID(it.CollectionID) {
		return invalid("collection_id", "%q is not a ULID", it.CollectionID)
	}
	if it.Type != TypeMemo && strings.TrimSpace(it.Title) == "" {
		return invalid("title", "required for %s items", it.Type)
	}
	seen := map[string]bool{}
	for _, t := range it.Tags {
		if err := ValidateTag(t); err != nil {
			return err
		}
		if seen[t] {
			return invalid("tags", "duplicate tag %q", t)
		}
		seen[t] = true
	}
	for _, l := range it.Links {
		if _, err := ParseRef(l.String()); err != nil {
			return invalid("links", "%v", err)
		}
	}
	if it.Meta == nil {
		return invalid("meta", "missing")
	}
	if it.Meta.ItemType() != it.Type {
		return invalid("meta", "%s meta on a %s item", it.Meta.ItemType(), it.Type)
	}
	if err := it.Meta.Validate(); err != nil {
		return err
	}
	if it.SchemaVer < 1 || it.SchemaVer > SchemaVersion {
		return invalid("schema_ver", "%d: this build supports 1–%d", it.SchemaVer, SchemaVersion)
	}
	if len(it.Body) > MaxBodySize {
		return invalid("body", "larger than %d bytes", MaxBodySize)
	}
	return nil
}

// DisplayTitle returns the title, or for an untitled item the first non-empty
// line of the body (without leading '#' marks), cut to 80 characters.
func (it *Item) DisplayTitle() string {
	if t := strings.TrimSpace(it.Title); t != "" {
		return t
	}
	for _, line := range strings.Split(it.Body, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#"))
		if line == "" {
			continue
		}
		if r := []rune(line); len(r) > 80 {
			line = string(r[:79]) + "…"
		}
		return line
	}
	return ""
}
