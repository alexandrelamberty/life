// Package itemgen generates random valid items for property-based tests
// (pgregory.net/rapid). Generated items are in stored form: body without
// trailing newline or CR, timestamps in UTC with millisecond precision,
// normalized tags, extra values as JSON-compatible values.
package itemgen

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"
	"pgregory.net/rapid"

	"life/core/model"
)

// ID generates a canonical ULID.
func ID() *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		var u ulid.ULID
		copy(u[:], rapid.SliceOfN(rapid.Byte(), 16, 16).Draw(t, "id"))
		u[0] &= 0x7f // keep the timestamp in range
		return u.String()
	})
}

// Text generates any valid UTF-8 text without CR, which Parse normalizes.
func Text(maxLen int) *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		s := rapid.StringN(0, maxLen, -1).Draw(t, "text")
		return strings.ReplaceAll(s, "\r", "")
	})
}

// Body generates a Markdown body in stored form.
func Body() *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		parts := rapid.SliceOfN(rapid.OneOf(
			Text(40),
			rapid.SampledFrom([]string{"---", "...", "# Heading", "- item", "```", "[[01JD8K2Q7XG4M9T3V5W8Y0ZB1C]]", "", "  "}),
		), 0, 8).Draw(t, "lines")
		return strings.TrimRight(strings.Join(parts, "\n"), "\n")
	})
}

var segment = rapid.StringMatching(`[a-z0-9][a-z0-9._-]{0,8}`)

// Tag generates a valid tag, possibly hierarchical.
func Tag() *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		return strings.Join(rapid.SliceOfN(segment, 1, 3).Draw(t, "segs"), "/")
	})
}

// Ref generates an item or DAV ref.
func Ref() *rapid.Generator[model.Ref] {
	return rapid.Custom(func(t *rapid.T) model.Ref {
		if rapid.Bool().Draw(t, "dav") {
			kind := rapid.SampledFrom([]model.CollectionKind{model.KindCalendar, model.KindAddressbook}).Draw(t, "kind")
			return model.Ref{Kind: kind, Slug: segment.Draw(t, "slug"), UID: rapid.StringMatching(`[A-Za-z0-9-]{1,36}`).Draw(t, "uid")}
		}
		return model.Ref{ItemID: ID().Draw(t, "ref")}
	})
}

// Timestamp generates a UTC time with millisecond precision.
func Timestamp() *rapid.Generator[model.Timestamp] {
	return rapid.Custom(func(t *rapid.T) model.Timestamp {
		ms := rapid.Int64Range(946684800000, 4102444800000).Draw(t, "ms") // 2000–2100
		return model.Timestamp{Time: time.UnixMilli(ms).UTC()}
	})
}

func date() *rapid.Generator[model.Date] {
	return rapid.Custom(func(t *rapid.T) model.Date {
		if rapid.Bool().Draw(t, "set") {
			return ""
		}
		d := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, rapid.IntRange(0, 40000).Draw(t, "days"))
		return model.Date(d.Format(model.DateLayout))
	})
}

func optURL() *rapid.Generator[string] {
	return rapid.OneOf(rapid.Just(""), rapid.StringMatching(`https://[a-z]{1,10}\.example/[a-z0-9/?=&#-]{0,20}`))
}

// category generates a normalized category of up to three levels, or none.
func category() *rapid.Generator[string] {
	return rapid.OneOf(rapid.Just(""), rapid.Map(
		rapid.SliceOfN(rapid.StringMatching(`[A-Za-z][a-z0-9]{0,8}`), 1, 3),
		func(l []string) string { return model.NormalizeCategory(strings.Join(l, " / ")) }))
}

func optText() *rapid.Generator[string] {
	return rapid.OneOf(rapid.Just(""), Text(20))
}

// plain generates a short line of text without control characters, or "".
func plain() *rapid.Generator[string] {
	return rapid.OneOf(rapid.Just(""), rapid.StringMatching(`[a-zA-Z0-9 .,&'é-]{1,20}`))
}

// summary generates a website item's summary: text with line breaks but
// no other control characters.
func summary() *rapid.Generator[string] {
	return rapid.OneOf(rapid.Just(""), rapid.StringMatching(`[a-zA-Z0-9 .,:'"#é€-]{1,30}(\n[a-zA-Z0-9 .,:é-]{0,20}){0,2}`))
}

// Meta generates valid type-specific fields for t.
func Meta(t model.ItemType) *rapid.Generator[model.Meta] {
	return rapid.Custom(func(rt *rapid.T) model.Meta {
		switch t {
		case model.TypeMemo:
			return &model.MemoMeta{Due: date().Draw(rt, "due")}
		case model.TypeNote:
			return &model.NoteMeta{Source: optURL().Draw(rt, "source")}
		case model.TypeIdea:
			m := &model.IdeaMeta{Status: rapid.SampledFrom([]model.IdeaStatus{model.IdeaSeed, model.IdeaGrowing, model.IdeaReady, model.IdeaDone, model.IdeaDropped}).Draw(rt, "status")}
			if rapid.Bool().Draw(rt, "promoted") {
				m.PromotedTo = ID().Draw(rt, "promoted_to")
			}
			return m
		case model.TypeProject:
			m := &model.ProjectMeta{
				Status: rapid.SampledFrom([]model.ProjectStatus{model.ProjectPlanned, model.ProjectActive, model.ProjectPaused, model.ProjectDone, model.ProjectCancelled}).Draw(rt, "status"),
				Start:  date().Draw(rt, "start"), Due: date().Draw(rt, "due"), Area: optText().Draw(rt, "area"),
			}
			return m
		case model.TypeBookmark:
			return &model.BookmarkMeta{
				URL: optURL().Draw(rt, "url"), Site: optURL().Draw(rt, "site"), Category: category().Draw(rt, "category"),
				ReadStatus: rapid.SampledFrom([]model.ReadStatus{"", model.ReadUnread, model.ReadReading, model.ReadRead}).Draw(rt, "read_status"),
				AddedVia:   rapid.SampledFrom([]string{"", model.ViaApp, model.ViaShare, model.ViaBrowser, model.ViaImport + "firefox"}).Draw(rt, "added_via"),
			}
		case model.TypeFeed:
			refresh := rapid.IntRange(model.MinFeedRefresh, model.MaxFeedRefresh).Draw(rt, "refresh")
			if rapid.Bool().Draw(rt, "default refresh") {
				refresh = 0
			}
			return &model.FeedMeta{
				URL: optURL().Draw(rt, "url"), Site: optURL().Draw(rt, "site"), Category: category().Draw(rt, "category"),
				Kind:    rapid.SampledFrom([]model.FeedKind{"", model.FeedRSS, model.FeedAtom, model.FeedJSON, model.FeedYouTube}).Draw(rt, "kind"),
				Refresh: refresh,
			}
		case model.TypeWork:
			m := &model.WorkMeta{WebFields: webFields(rt), Role: plain().Draw(rt, "role"), Client: plain().Draw(rt, "client"),
				URL: optURL().Draw(rt, "url"), Category: category().Draw(rt, "category")}
			if rapid.Bool().Draw(rt, "has project") {
				m.Project = ID().Draw(rt, "project")
			}
			if rapid.Bool().Draw(rt, "dated") {
				m.Start, m.End = "2025-01-10", rapid.SampledFrom([]model.Date{"", "2025-01-10", "2026-06-30"}).Draw(rt, "end")
			}
			if u := optURL().Draw(rt, "source"); u != "" {
				m.Sources = []string{u}
			}
			return m
		case model.TypeGallery:
			return &model.GalleryMeta{WebFields: webFields(rt)}
		case model.TypeNews:
			return &model.NewsMeta{WebFields: webFields(rt), URL: optURL().Draw(rt, "url")}
		case model.TypePage:
			return &model.PageMeta{
				WebFields: webFields(rt),
				Section:   rapid.SampledFrom([]string{"", "about", "home"}).Draw(rt, "section"),
				Path:      rapid.SampledFrom([]string{"", "cv", "work/cv"}).Draw(rt, "path"),
				Menu:      rapid.SampledFrom([]string{"", "true", "false"}).Draw(rt, "menu"),
				Weight:    rapid.IntRange(-model.MaxPageWeight, model.MaxPageWeight).Draw(rt, "weight"),
			}
		default:
			return &model.ArticleMeta{
				WebFields: webFields(rt),
				URL:       optURL().Draw(rt, "url"), Author: optText().Draw(rt, "author"), Category: category().Draw(rt, "category"),
			}
		}
	})
}

// webFields generates a website item's shared fields (decision 0127).
func webFields(rt *rapid.T) model.WebFields {
	return model.WebFields{
		Status:    rapid.SampledFrom([]model.WebStatus{model.WebDraft, model.WebPublished}).Draw(rt, "status"),
		Published: date().Draw(rt, "published"), Summary: summary().Draw(rt, "summary"),
		Cover: rapid.SampledFrom([]string{"", ID().Draw(rt, "cover")}).Draw(rt, "has cover"),
	}
}

// Value generates a JSON-compatible extra value in normalized form.
func Value(depth int) *rapid.Generator[any] {
	scalars := []*rapid.Generator[any]{
		rapid.Just[any](nil),
		rapid.Map(rapid.Bool(), func(b bool) any { return b }),
		rapid.Map(Text(20), func(s string) any { return s }),
		rapid.Map(rapid.Int64(), func(i int64) any { return json.Number(strconv.FormatInt(i, 10)) }),
		rapid.Map(rapid.SampledFrom([]string{"0.5", "3.0", "-1.25e-07", "1e+21"}), func(s string) any { return json.Number(s) }),
		rapid.Map(date(), func(d model.Date) any { return string(d) }),
	}
	if depth <= 0 {
		return rapid.OneOf(scalars...)
	}
	return rapid.OneOf(append(scalars,
		rapid.Map(rapid.SliceOfN(Value(depth-1), 0, 3), func(v []any) any { return v }),
		rapid.Map(rapid.MapOfN(segment, Value(depth-1), 0, 3), func(m map[string]any) any { return m }),
	)...)
}

// reservedKeys can never be extra keys: common fields and every type field.
var reservedKeys = func() map[string]bool {
	m := map[string]bool{}
	for _, k := range []string{"id", "type", "title", "collection", "tags", "links", "pinned", "archived", "created", "updated", "rev"} {
		m[k] = true
	}
	for _, t := range model.ItemTypes {
		for _, n := range model.MetaFieldNames(t) {
			m[n] = true
		}
	}
	return m
}()

// Item generates a valid item of a random type in collection collectionID.
func Item(collectionID string) *rapid.Generator[*model.Item] {
	return rapid.Custom(func(t *rapid.T) *model.Item {
		typ := rapid.SampledFrom(model.ItemTypes).Draw(t, "type")
		title := Text(30).Draw(t, "title")
		if typ != model.TypeMemo && strings.TrimSpace(title) == "" {
			title = "T" + title
		}
		extra := map[string]any{}
		for _, k := range rapid.SliceOfNDistinct(rapid.StringMatching(`[a-z][a-z_]{0,10}`), 0, 4, rapid.ID).Draw(t, "extra") {
			if !reservedKeys[k] {
				extra[k] = Value(2).Draw(t, "v_"+k)
			}
		}
		created := Timestamp().Draw(t, "created")
		return &model.Item{
			ID: ID().Draw(t, "id"), Type: typ, Title: title, CollectionID: collectionID,
			Tags:   model.NormalizeTags(rapid.SliceOfN(Tag(), 0, 5).Draw(t, "tags")),
			Links:  dedupe(rapid.SliceOfN(Ref(), 0, 3).Draw(t, "links")),
			Pinned: rapid.Bool().Draw(t, "pinned"), Archived: rapid.Bool().Draw(t, "archived"),
			Meta: Meta(typ).Draw(t, "meta"), Extra: extra, Body: Body().Draw(t, "body"),
			SchemaVer: model.SchemaVersion, Created: created,
			Updated: model.Timestamp{Time: created.Add(time.Duration(rapid.Int64Range(0, 1e12).Draw(t, "age")) * time.Millisecond)},
			Rev:     rapid.Int64Range(0, 1<<40).Draw(t, "rev"),
		}
	})
}

func dedupe(refs []model.Ref) []model.Ref {
	out := []model.Ref{}
	seen := map[model.Ref]bool{}
	for _, r := range refs {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}
