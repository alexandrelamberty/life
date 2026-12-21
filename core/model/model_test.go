package model

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"testing/quick"
	"time"

	"github.com/google/uuid"
	"github.com/oklog/ulid/v2"
)

func isValidation(err error) bool {
	var ve *ValidationError
	return errors.As(err, &ve)
}

func TestTimeFormat(t *testing.T) {
	cases := []struct {
		in   time.Time
		want string
	}{
		{time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC), "2026-11-23T10:00:00.000Z"},
		{time.Date(2026, 1, 2, 3, 4, 5, 120_000_000, time.UTC), "2026-01-02T03:04:05.120Z"},
		{time.Date(2026, 1, 2, 3, 4, 5, 999_999_999, time.UTC), "2026-01-02T03:04:05.999Z"}, // truncates
		{time.Date(2026, 1, 2, 4, 4, 5, 0, time.FixedZone("CET", 3600)), "2026-01-02T03:04:05.000Z"},
	}
	for _, c := range cases {
		if got := FormatTime(c.in); got != c.want {
			t.Errorf("FormatTime(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestParseTime(t *testing.T) {
	cases := []struct {
		in string
		ok bool
	}{
		{"2026-11-23T10:00:00.000Z", true},
		{"2026-11-23T10:00:00Z", false},
		{"2026-11-23T10:00:00.12Z", false},
		{"2026-11-23T10:00:00.000+01:00", false},
		{"2026-11-23 10:00:00.000Z", false},
		{"", false},
	}
	for _, c := range cases {
		_, err := ParseTime(c.in)
		if (err == nil) != c.ok {
			t.Errorf("ParseTime(%q) err = %v, want ok=%v", c.in, err, c.ok)
		}
	}
}

// Fixed width means string order equals time order, and round trips hold.
func TestTimeOrderAndRoundTrip(t *testing.T) {
	gen := func(a, b int64) bool {
		const span = int64(8000) * 365 * 24 * 3600 * 1000 // ms within years 1970..9970
		ta := time.UnixMilli(abs(a) % span).UTC()
		tb := time.UnixMilli(abs(b) % span).UTC()
		sa, sb := FormatTime(ta), FormatTime(tb)
		if len(sa) != len(TimeLayout) || len(sb) != len(TimeLayout) {
			return false
		}
		if (sa < sb) != ta.Before(tb) {
			return false
		}
		pa, err := ParseTime(sa)
		return err == nil && pa.Equal(ta)
	}
	if err := quick.Check(gen, nil); err != nil {
		t.Fatal(err)
	}
}

func abs(v int64) int64 {
	if v < 0 {
		if v == -v { // MinInt64
			return 0
		}
		return -v
	}
	return v
}

func TestTimestampJSONAndScan(t *testing.T) {
	ts := Now()
	b, err := json.Marshal(ts)
	if err != nil {
		t.Fatal(err)
	}
	var back Timestamp
	if err := json.Unmarshal(b, &back); err != nil || !back.Equal(ts.Time) {
		t.Fatalf("json round trip: %v %v != %v", err, back, ts)
	}
	v, _ := ts.Value()
	var scanned Timestamp
	if err := scanned.Scan(v); err != nil || !scanned.Equal(ts.Time) {
		t.Fatalf("scan round trip: %v", err)
	}
	if err := scanned.Scan(42); err == nil {
		t.Fatal("scan int: want error")
	}
}

func TestDate(t *testing.T) {
	cases := map[Date]bool{"": true, "2026-02-28": true, "2026-02-30": false, "2026-2-1": false, "tomorrow": false}
	for d, ok := range cases {
		if err := d.Validate(); (err == nil) != ok {
			t.Errorf("Date(%q).Validate() = %v, want ok=%v", d, err, ok)
		}
	}
}

func TestNewIDAt(t *testing.T) {
	at := time.Date(2021, 4, 6, 11, 34, 30, 0, time.UTC)
	a, b := NewIDAt(at), NewIDAt(at)
	if !IsID(a) || a == b || a[:10] != b[:10] {
		t.Errorf("NewIDAt: %s %s", a, b)
	}
	if id := ulid.MustParseStrict(a); !ulid.Time(id.Time()).Equal(at) {
		t.Errorf("NewIDAt time: %s", ulid.Time(id.Time()))
	}
	if old := NewIDAt(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)); !IsID(old) {
		t.Errorf("NewIDAt(1900) = %s", old)
	}
}

func TestNewIDMonotonicConcurrent(t *testing.T) {
	const workers, per = 8, 2000
	var mu sync.Mutex
	all := make([]string, 0, workers*per)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := make([]string, per)
			for i := range local {
				local[i] = NewID()
			}
			for i := 1; i < per; i++ {
				if local[i] <= local[i-1] {
					t.Errorf("not increasing: %s <= %s", local[i], local[i-1])
					return
				}
			}
			mu.Lock()
			all = append(all, local...)
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.Strings(all)
	for i := 1; i < len(all); i++ {
		if all[i] == all[i-1] {
			t.Fatalf("duplicate ID %s", all[i])
		}
	}
	for _, id := range all[:10] {
		if !IsID(id) {
			t.Fatalf("IsID(%q) = false", id)
		}
	}
}

func TestIsID(t *testing.T) {
	cases := map[string]bool{
		"01JD7Q0000000000000000000A": true,
		"01jd7q0000000000000000000a": false, // not canonical
		"01JD7Q000000000000000000":   false,
		"":                           false,
		"8ZZZZZZZZZZZZZZZZZZZZZZZZZ": false, // overflow
	}
	for s, want := range cases {
		if got := IsID(s); got != want {
			t.Errorf("IsID(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestNewUID(t *testing.T) {
	u := NewUID()
	if _, err := uuid.Parse(u); err != nil || u == NewUID() {
		t.Fatalf("NewUID() = %q: %v", u, err)
	}
}

func TestParseRef(t *testing.T) {
	id := NewID()
	cases := []struct {
		in   string
		want Ref
		ok   bool
	}{
		{id, Ref{ItemID: id}, true},
		{"dav:calendars/work/abc-123", Ref{Kind: KindCalendar, Slug: "work", UID: "abc-123"}, true},
		{"dav:addressbooks/contacts/u@x", Ref{Kind: KindAddressbook, Slug: "contacts", UID: "u@x"}, true},
		{"dav:calendars/work/a/b", Ref{Kind: KindCalendar, Slug: "work", UID: "a/b"}, true}, // UID keeps the rest
		{"dav:work/abc", Ref{}, false},            // old form without kind
		{"dav:notebooks/inbox/abc", Ref{}, false}, // not a DAV kind
		{"dav:calendars//abc", Ref{}, false},      // empty slug
		{"dav:calendars/work/", Ref{}, false},     // empty uid
		{"dav:calendars/work", Ref{}, false},      // missing uid
		{strings.ToLower(id), Ref{}, false},       // non-canonical ID
		{"not-an-id", Ref{}, false},
		{"", Ref{}, false},
	}
	for _, c := range cases {
		got, err := ParseRef(c.in)
		if (err == nil) != c.ok {
			t.Errorf("ParseRef(%q) err = %v, want ok=%v", c.in, err, c.ok)
			continue
		}
		if !c.ok {
			if !isValidation(err) {
				t.Errorf("ParseRef(%q): want ValidationError, got %T", c.in, err)
			}
			continue
		}
		if got != c.want {
			t.Errorf("ParseRef(%q) = %+v, want %+v", c.in, got, c.want)
		}
		if got.String() != c.in {
			t.Errorf("String() = %q, want %q", got.String(), c.in)
		}
	}
}

func TestTags(t *testing.T) {
	if got := NormalizeTags([]string{" Dev/Go ", "dev/go", "Life", "life", "x"}); !reflect.DeepEqual(got, []string{"dev/go", "life", "x"}) {
		t.Errorf("NormalizeTags = %v", got)
	}
	cases := map[string]bool{
		"dev": true, "dev/go": true, "a/b/c": true, "été": true,
		"": false, "Dev": false, "dev go": false, "/dev": false, "dev/": false, "dev//go": false,
	}
	for tag, ok := range cases {
		if err := ValidateTag(tag); (err == nil) != ok {
			t.Errorf("ValidateTag(%q) = %v, want ok=%v", tag, err, ok)
		}
	}
}

func TestMetaValidate(t *testing.T) {
	id := NewID()
	cases := []struct {
		name string
		meta Meta
		ok   bool
	}{
		{"memo empty", &MemoMeta{}, true},
		{"memo due", &MemoMeta{Due: "2026-12-01"}, true},
		{"memo bad due", &MemoMeta{Due: "01/12/2026"}, false},
		{"note source", &NoteMeta{Source: "https://go.dev/doc"}, true},
		{"note relative source", &NoteMeta{Source: "go.dev/doc"}, false},
		{"idea default", &IdeaMeta{Status: IdeaSeed}, true},
		{"idea promoted", &IdeaMeta{Status: IdeaDone, PromotedTo: id}, true},
		{"idea no status", &IdeaMeta{}, false},
		{"idea bad status", &IdeaMeta{Status: "active"}, false},
		{"idea bad promoted", &IdeaMeta{Status: IdeaDone, PromotedTo: "x"}, false},
		{"project full", &ProjectMeta{Status: ProjectActive, Start: "2026-01-01", Due: "2026-06-30", Area: "home", TaskList: "tasks"}, true},
		{"project bad status", &ProjectMeta{Status: "seed"}, false},
		{"project bad start", &ProjectMeta{Status: ProjectActive, Start: "soon"}, false},
		{"project bad task list", &ProjectMeta{Status: ProjectActive, TaskList: "a/b"}, false},
		{"article default", &ArticleMeta{WebFields: WebFields{Status: WebDraft}}, true},
		{"page default", &PageMeta{WebFields: WebFields{Status: WebDraft}}, true},
		{"page placed", &PageMeta{WebFields: WebFields{Status: WebPublished}, Section: "about", Path: "work/cv-2026", Menu: "true", Weight: -3}, true},
		{"page bad section", &PageMeta{WebFields: WebFields{Status: WebDraft}, Section: "About"}, false},
		{"page bad path", &PageMeta{WebFields: WebFields{Status: WebDraft}, Path: "a//b"}, false},
		{"page path slash", &PageMeta{WebFields: WebFields{Status: WebDraft}, Path: "/cv"}, false},
		{"page too deep", &PageMeta{WebFields: WebFields{Status: WebDraft}, Path: "a/b/c/d/e"}, false},
		{"page menu", &PageMeta{WebFields: WebFields{Status: WebDraft}, Menu: "yes"}, false},
		{"page weight", &PageMeta{WebFields: WebFields{Status: WebDraft}, Weight: MaxPageWeight + 1}, false},
		{"page no status", &PageMeta{}, false},
		{"news default", &NewsMeta{WebFields: WebFields{Status: WebDraft}}, true},
		{"news link", &NewsMeta{WebFields: WebFields{Status: WebPublished, Published: "2026-12-20"}, URL: "https://example.org/v1"}, true},
		{"news bad link", &NewsMeta{WebFields: WebFields{Status: WebDraft}, URL: "ftp://x"}, false},
		{"gallery default", &GalleryMeta{WebFields: WebFields{Status: WebDraft}}, true},
		{"gallery no status", &GalleryMeta{}, false},
		{"work default", &WorkMeta{WebFields: WebFields{Status: WebDraft}}, true},
		{"work full", &WorkMeta{WebFields: WebFields{Status: WebPublished, Published: "2026-12-20"}, Project: id, Role: "Design",
			Client: "ACME", Start: "2026-01-01", End: "2026-06-30", URL: "https://sea.example.org",
			Sources: []string{"https://git.example.org/sea"}, Category: "Software / Web"}, true},
		{"work project not an id", &WorkMeta{WebFields: WebFields{Status: WebDraft}, Project: "Sea"}, false},
		{"work ends before it starts", &WorkMeta{WebFields: WebFields{Status: WebDraft}, Start: "2026-06-01", End: "2026-01-01"}, false},
		{"work role control char", &WorkMeta{WebFields: WebFields{Status: WebDraft}, Role: "a\x00b"}, false},
		{"work role too long", &WorkMeta{WebFields: WebFields{Status: WebDraft}, Role: strings.Repeat("r", MaxWorkText+1)}, false},
		{"work bad source", &WorkMeta{WebFields: WebFields{Status: WebDraft}, Sources: []string{"git@x:y"}}, false},
		{"article published", &ArticleMeta{WebFields: WebFields{Status: WebPublished, Published: "2025-03-01",
			Summary: "Two lines\nof summary", Cover: id}, URL: "https://example.org/a", Author: "Ann", Category: "Go"}, true},
		{"article no status", &ArticleMeta{}, false},
		{"article read status", &ArticleMeta{WebFields: WebFields{Status: "unread"}}, false},
		{"article bad date", &ArticleMeta{WebFields: WebFields{Status: WebDraft, Published: "soon"}}, false},
		{"article long summary", &ArticleMeta{WebFields: WebFields{Status: WebDraft, Summary: strings.Repeat("é", MaxSummary+1)}}, false},
		{"article longest summary", &ArticleMeta{WebFields: WebFields{Status: WebDraft, Summary: strings.Repeat("é", MaxSummary)}}, true},
		{"article summary control", &ArticleMeta{WebFields: WebFields{Status: WebDraft, Summary: "a\tb"}}, false},
		{"article bad cover", &ArticleMeta{WebFields: WebFields{Status: WebDraft, Cover: "cover.jpg"}}, false},
		{"article bad url", &ArticleMeta{WebFields: WebFields{Status: WebDraft}, URL: "::"}, false},
		{"article bad category", &ArticleMeta{WebFields: WebFields{Status: WebDraft}, Category: "a/b"}, false},
		{"bookmark default", &BookmarkMeta{}, true},
		{"bookmark full", &BookmarkMeta{URL: "https://go.dev/doc/", Site: "https://go.dev", Category: "Toolbar / Dev", ReadStatus: ReadUnread}, true},
		{"bookmark bookmarklet", &BookmarkMeta{URL: "javascript:alert(document.title)"}, true},
		{"bookmark file", &BookmarkMeta{URL: "file:///home/me/notes.html"}, true},
		{"bookmark relative", &BookmarkMeta{URL: "go.dev/doc"}, false},
		{"bookmark http without host", &BookmarkMeta{URL: "https:///doc"}, false},
		{"bookmark control char", &BookmarkMeta{URL: "https://go.dev/\n"}, false},
		{"bookmark too long", &BookmarkMeta{URL: "https://go.dev/" + strings.Repeat("a", MaxURLLength)}, false},
		{"bookmark site not web", &BookmarkMeta{URL: "https://go.dev", Site: "ftp://go.dev"}, false},
		{"bookmark bad category", &BookmarkMeta{URL: "https://go.dev", Category: "a/b"}, false},
		{"bookmark bad read status", &BookmarkMeta{URL: "https://go.dev", ReadStatus: "later"}, false},
		{"feed default", &FeedMeta{}, true},
		{"feed full", &FeedMeta{URL: "https://go.dev/blog/feed.atom", Kind: FeedAtom, Site: "https://go.dev/blog", Category: "Dev", Refresh: 60}, true},
		{"feed youtube", &FeedMeta{URL: "https://www.youtube.com/feeds/videos.xml?channel_id=UC_x5XG1OV2P6uZZ5FSM9Ttw", Kind: FeedYouTube}, true},
		{"feed not web", &FeedMeta{URL: "file:///tmp/feed.xml"}, false},
		{"feed bad kind", &FeedMeta{URL: "https://go.dev/feed", Kind: "podcast"}, false},
		{"feed refresh too often", &FeedMeta{URL: "https://go.dev/feed", Refresh: 5}, false},
		{"feed refresh too rare", &FeedMeta{URL: "https://go.dev/feed", Refresh: MaxFeedRefresh + 1}, false},
		{"feed refresh max", &FeedMeta{URL: "https://go.dev/feed", Refresh: MaxFeedRefresh}, true},
		{"feed settings", &FeedMeta{URL: "https://go.dev/feed", Open: FeedOpenOriginal, Muted: "true", Hide: []string{"Weekly Bits", "[sponsored]"}}, true},
		{"feed open reader", &FeedMeta{Open: FeedOpenReader, Muted: "false"}, true},
		{"feed bad open", &FeedMeta{Open: "browser"}, false},
		{"feed bad muted", &FeedMeta{Muted: "yes"}, false},
		{"feed too many rules", &FeedMeta{Hide: make([]string, MaxFeedHideRules+1)}, false},
		{"feed rule too long", &FeedMeta{Hide: []string{strings.Repeat("x", MaxFeedHideRule+1)}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.meta.Validate()
			if (err == nil) != c.ok {
				t.Fatalf("Validate() = %v, want ok=%v", err, c.ok)
			}
			if err != nil && !isValidation(err) {
				t.Fatalf("want ValidationError, got %T", err)
			}
		})
	}
}

func TestNewMetaDefaultsAreValid(t *testing.T) {
	for _, typ := range ItemTypes {
		m, err := NewMeta(typ)
		if err != nil {
			t.Fatal(err)
		}
		if m.ItemType() != typ {
			t.Errorf("NewMeta(%s).ItemType() = %s", typ, m.ItemType())
		}
		if err := m.Validate(); err != nil {
			t.Errorf("NewMeta(%s) invalid: %v", typ, err)
		}
	}
	if _, err := NewMeta("task"); err == nil {
		t.Error("NewMeta(task): want error")
	}
}

func TestDecodeMeta(t *testing.T) {
	cases := []struct {
		typ  ItemType
		in   string
		want Meta
		ok   bool
	}{
		{TypeMemo, `{"due":"2026-12-01"}`, &MemoMeta{Due: "2026-12-01"}, true},
		{TypeIdea, `{}`, &IdeaMeta{Status: IdeaSeed}, true}, // defaults kept
		{TypeProject, `{"status":"active","area":"home"}`, &ProjectMeta{Status: ProjectActive, Area: "home"}, true},
		{TypeArticle, `{"status":"published","published":"2026-12-07","author":"Ann"}`,
			&ArticleMeta{WebFields: WebFields{Status: WebPublished, Published: "2026-12-07"}, Author: "Ann"}, true},
		// Schema 1 meta, as an older client pushes it (decision 0127): its
		// read-later keys are dropped and it is a draft.
		{TypeArticle, `{"read_status":"read","rating":4,"site":"Example","author":"Ann","published":"2026-12-07"}`,
			&ArticleMeta{WebFields: WebFields{Status: WebDraft, Published: "2026-12-07"}, Author: "Ann"}, true},
		{TypeArticle, `{"read_status":"unread"}`, &ArticleMeta{WebFields: WebFields{Status: WebDraft}}, true},
		{TypeArticle, `{}`, &ArticleMeta{WebFields: WebFields{Status: WebDraft}}, true},
		{TypeArticle, `{"status":""}`, &ArticleMeta{WebFields: WebFields{Status: WebDraft}}, true},
		{TypeArticle, `{"status":"published","read_status":"read"}`, &ArticleMeta{WebFields: WebFields{Status: WebPublished}}, true},
		{TypeArticle, `{"title_of_site":"x"}`, nil, false}, // other unknown keys still fail
		{TypeArticle, `{"read_status":`, nil, false},
		// The legacy keys belong to articles only: a bookmark keeps read_status.
		{TypeBookmark, `{"url":"https://go.dev","read_status":"unread"}`, &BookmarkMeta{URL: "https://go.dev", ReadStatus: ReadUnread}, true},
		{TypeNote, `{"rating":4}`, nil, false},
		{TypeNote, `{"source":"https://x.org","new_field":1}`, nil, false}, // unknown key
		{TypeNote, `{} {}`, nil, false},
		{TypeNote, `[]`, nil, false},
		{"task", `{}`, nil, false},
	}
	for _, c := range cases {
		got, err := DecodeMeta(c.typ, []byte(c.in))
		if (err == nil) != c.ok {
			t.Errorf("DecodeMeta(%s, %s) err = %v, want ok=%v", c.typ, c.in, err, c.ok)
			continue
		}
		if c.ok && !reflect.DeepEqual(got, c.want) {
			t.Errorf("DecodeMeta(%s, %s) = %+v, want %+v", c.typ, c.in, got, c.want)
		}
	}
}

func TestLegacyKey(t *testing.T) {
	for _, k := range []string{"read_status", "rating", "site"} {
		if !LegacyKey(TypeArticle, k) {
			t.Errorf("LegacyKey(article, %s) = false", k)
		}
		if LegacyKey(TypeBookmark, k) {
			t.Errorf("LegacyKey(bookmark, %s) = true", k)
		}
	}
	if LegacyKey(TypeArticle, "status") {
		t.Error("status is no legacy key")
	}
}

func TestWebFieldsSchedule(t *testing.T) {
	const today = Date("2026-12-21")
	cases := []struct {
		w               WebFields
		scheduled, live bool
	}{
		{WebFields{Status: WebDraft}, false, false},
		{WebFields{Status: WebDraft, Published: "2027-01-01"}, false, false},
		{WebFields{Status: WebPublished}, false, true},
		{WebFields{Status: WebPublished, Published: "2026-12-20"}, false, true},
		{WebFields{Status: WebPublished, Published: today}, false, true},
		{WebFields{Status: WebPublished, Published: "2026-12-22"}, true, false},
	}
	for _, c := range cases {
		if got := c.w.IsScheduled(today); got != c.scheduled {
			t.Errorf("%+v: IsScheduled = %v", c.w, got)
		}
		if got := c.w.IsLive(today); got != c.live {
			t.Errorf("%+v: IsLive = %v", c.w, got)
		}
	}
}

func TestWebTypes(t *testing.T) {
	for _, ty := range ItemTypes {
		web := WebType(ty)
		if _, ok := mustMeta(t, ty).(WebMeta); ok != web {
			t.Errorf("%s: WebMeta %v, WebType %v", ty, ok, web)
		}
		if web && GlobeType(ty) {
			t.Errorf("%s: a website type has no globe", ty)
		}
		if web && !slices.Contains(SeparateTypes, ty) {
			t.Errorf("%s: a website type is a separate type", ty)
		}
	}
	for _, ty := range []ItemType{TypeMemo, TypeNote, TypeIdea, TypeProject} {
		if !GlobeType(ty) {
			t.Errorf("%s: GlobeType = false", ty)
		}
	}
	for _, ty := range []ItemType{TypeBookmark, TypeFeed} {
		if GlobeType(ty) || WebType(ty) {
			t.Errorf("%s is not published", ty)
		}
	}
}

func mustMeta(t *testing.T, ty ItemType) Meta {
	t.Helper()
	m, err := NewMeta(ty)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func validItem(typ ItemType) *Item {
	m, _ := NewMeta(typ)
	now := Now()
	return &Item{
		ID: NewID(), Type: typ, Title: "Title", CollectionID: NewID(),
		Tags: []string{"dev/go"}, Links: []Ref{{Kind: KindCalendar, Slug: "work", UID: "u1"}},
		Meta: m, Extra: map[string]any{"custom": "kept"}, Body: "# Hello\n",
		SchemaVer: SchemaVersion, Created: now, Updated: now,
	}
}

func TestItemValidate(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Item)
		ok     bool
	}{
		{"valid", func(*Item) {}, true},
		{"memo without title", func(it *Item) { it.Type = TypeMemo; it.Meta = &MemoMeta{}; it.Title = "" }, true},
		{"note without title", func(it *Item) { it.Title = " " }, false},
		{"bad id", func(it *Item) { it.ID = "1" }, false},
		{"bad type", func(it *Item) { it.Type = "task" }, false},
		{"bad collection", func(it *Item) { it.CollectionID = "inbox" }, false},
		{"upper-case tag", func(it *Item) { it.Tags = []string{"Go"} }, false},
		{"duplicate tag", func(it *Item) { it.Tags = []string{"go", "go"} }, false},
		{"bad link", func(it *Item) { it.Links = []Ref{{Kind: KindNotebook, Slug: "x", UID: "y"}} }, false},
		{"nil meta", func(it *Item) { it.Meta = nil }, false},
		{"meta type mismatch", func(it *Item) { it.Meta = &MemoMeta{} }, false},
		{"invalid meta", func(it *Item) { it.Meta = &NoteMeta{Source: "nope"} }, false},
		{"schema 0", func(it *Item) { it.SchemaVer = 0 }, false},
		{"schema from future", func(it *Item) { it.SchemaVer = SchemaVersion + 1 }, false},
		{"body too large", func(it *Item) { it.Body = strings.Repeat("x", MaxBodySize+1) }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			it := validItem(TypeNote)
			c.mutate(it)
			err := it.Validate()
			if (err == nil) != c.ok {
				t.Fatalf("Validate() = %v, want ok=%v", err, c.ok)
			}
			if err != nil && !isValidation(err) {
				t.Fatalf("want ValidationError, got %T: %v", err, err)
			}
		})
	}
}

func TestItemJSONRoundTrip(t *testing.T) {
	for _, typ := range ItemTypes {
		t.Run(string(typ), func(t *testing.T) {
			it := validItem(typ)
			b, err := json.Marshal(it)
			if err != nil {
				t.Fatal(err)
			}
			var back Item
			if err := json.Unmarshal(b, &back); err != nil {
				t.Fatal(err)
			}
			b2, _ := json.Marshal(&back)
			if string(b) != string(b2) {
				t.Fatalf("round trip differs:\n%s\n%s", b, b2)
			}
			if back.Meta.ItemType() != typ {
				t.Fatalf("meta type %s", back.Meta.ItemType())
			}
		})
	}
	var it Item
	if err := json.Unmarshal([]byte(`{"type":"task"}`), &it); err == nil {
		t.Error("unknown type: want error")
	}
}

func TestCollectionValidate(t *testing.T) {
	base := func(k CollectionKind, comps ...Component) *Collection {
		return &Collection{ID: NewID(), Kind: k, Slug: "work", DisplayName: "Work", Components: comps}
	}
	cases := []struct {
		name string
		c    *Collection
		ok   bool
	}{
		{"calendar", base(KindCalendar, CompEvent, CompTodo), true},
		{"journal", base(KindCalendar, CompJournal), true},
		{"addressbook", base(KindAddressbook), true},
		{"notebook", base(KindNotebook), true},
		{"calendar no components", base(KindCalendar), false},
		{"calendar vcard", base(KindCalendar, CompCard), false},
		{"calendar duplicate", base(KindCalendar, CompEvent, CompEvent), false},
		{"notebook components", base(KindNotebook, CompEvent), false},
		{"bad kind", base("folder"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := c.c.Validate(); (err == nil) != c.ok {
				t.Fatalf("Validate() = %v, want ok=%v", err, c.ok)
			}
		})
	}

	fields := []struct {
		name   string
		mutate func(*Collection)
		ok     bool
	}{
		{"color", func(c *Collection) { c.Color = "#A1b2C3" }, true},
		{"color short", func(c *Collection) { c.Color = "#abc" }, false},
		{"color alpha", func(c *Collection) { c.Color = "#A1B2C3FF" }, true},
		{"color 7 digits", func(c *Collection) { c.Color = "#A1B2C3F" }, false},
		{"slug uuid", func(c *Collection) { c.Slug = "0F1E2D3C-aaaa" }, true},
		{"slug slash", func(c *Collection) { c.Slug = "a/b" }, false},
		{"slug dotdot", func(c *Collection) { c.Slug = ".." }, false},
		{"slug control", func(c *Collection) { c.Slug = "a\nb" }, false},
		{"slug empty", func(c *Collection) { c.Slug = "" }, false},
		{"no name", func(c *Collection) { c.DisplayName = "" }, false},
		{"bad id", func(c *Collection) { c.ID = "x" }, false},
	}
	for _, f := range fields {
		t.Run(f.name, func(t *testing.T) {
			c := base(KindNotebook)
			f.mutate(c)
			if err := c.Validate(); (err == nil) != f.ok {
				t.Fatalf("Validate() = %v, want ok=%v", err, f.ok)
			}
		})
	}
}

func TestDavObjectValidate(t *testing.T) {
	base := func() *DavObject {
		return &DavObject{ID: NewID(), CollectionID: NewID(), Href: "u1.ics", UID: "u1", Component: CompEvent, Raw: "BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"}
	}
	cases := []struct {
		name   string
		mutate func(*DavObject)
		ok     bool
	}{
		{"valid", func(*DavObject) {}, true},
		{"vcard", func(o *DavObject) { o.Component = CompCard }, true},
		{"bad component", func(o *DavObject) { o.Component = "VALARM" }, false},
		{"no uid", func(o *DavObject) { o.UID = "" }, false},
		{"href slash", func(o *DavObject) { o.Href = "a/b.ics" }, false},
		{"too large", func(o *DavObject) { o.Raw = strings.Repeat("x", MaxDavObjectSize+1) }, false},
		{"bad collection", func(o *DavObject) { o.CollectionID = "" }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o := base()
			c.mutate(o)
			if err := o.Validate(); (err == nil) != c.ok {
				t.Fatalf("Validate() = %v, want ok=%v", err, c.ok)
			}
		})
	}
}

func TestAttachmentValidate(t *testing.T) {
	base := func() *Attachment {
		return &Attachment{ID: NewID(), OwnerID: NewID(), Filename: "photo.jpg", MIME: "image/jpeg", Size: 10,
			SHA256: strings.Repeat("ab", 32), Created: Now()}
	}
	cases := []struct {
		name   string
		mutate func(*Attachment)
		ok     bool
	}{
		{"valid", func(*Attachment) {}, true},
		{"mime with params", func(a *Attachment) { a.MIME = "text/plain; charset=utf-8" }, true},
		{"unicode name", func(a *Attachment) { a.Filename = "été 2026.pdf" }, true},
		{"empty file", func(a *Attachment) { a.Size = 0 }, true},
		{"bad id", func(a *Attachment) { a.ID = "x" }, false},
		{"bad owner", func(a *Attachment) { a.OwnerID = "" }, false},
		{"empty name", func(a *Attachment) { a.Filename = "" }, false},
		{"slash", func(a *Attachment) { a.Filename = "a/b.jpg" }, false},
		{"backslash", func(a *Attachment) { a.Filename = `a\b.jpg` }, false},
		{"dot dot", func(a *Attachment) { a.Filename = ".." }, false},
		{"control", func(a *Attachment) { a.Filename = "a\nb" }, false},
		{"padded", func(a *Attachment) { a.Filename = " a.jpg" }, false},
		{"long name", func(a *Attachment) { a.Filename = strings.Repeat("a", 256) }, false},
		{"bad utf-8", func(a *Attachment) { a.Filename = "a\xff" }, false},
		{"bad mime", func(a *Attachment) { a.MIME = "jpeg" }, false},
		{"negative size", func(a *Attachment) { a.Size = -1 }, false},
		{"upper-case hash", func(a *Attachment) { a.SHA256 = strings.Repeat("AB", 32) }, false},
		{"short hash", func(a *Attachment) { a.SHA256 = "abcd" }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := base()
			c.mutate(a)
			if err := a.Validate(); (err == nil) != c.ok {
				t.Fatalf("Validate() = %v, want ok=%v", err, c.ok)
			}
		})
	}
}
