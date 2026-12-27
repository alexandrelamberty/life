package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SchemaVersion is the current version of the item schema (items.schema_ver).
// Bump it, and add a migration of meta/extra, whenever a type's fields change.
//
// Version 2 (decision 0127) made articles the user's own writing: website
// fields instead of read_status, rating and site. Meta of version 1 is
// migrated when it is decoded (legacyKeys), so it needs no rewrite.
const SchemaVersion = 2

// Meta holds the type-specific fields of an item (section 5).
type Meta interface {
	ItemType() ItemType
	Validate() error
}

type IdeaStatus string

const (
	IdeaSeed    IdeaStatus = "seed"
	IdeaGrowing IdeaStatus = "growing"
	IdeaReady   IdeaStatus = "ready"
	IdeaDone    IdeaStatus = "done"
	IdeaDropped IdeaStatus = "dropped"
)

type ProjectStatus string

const (
	ProjectPlanned   ProjectStatus = "planned"
	ProjectActive    ProjectStatus = "active"
	ProjectPaused    ProjectStatus = "paused"
	ProjectDone      ProjectStatus = "done"
	ProjectCancelled ProjectStatus = "cancelled"
)

type ReadStatus string

const (
	ReadUnread  ReadStatus = "unread"
	ReadReading ReadStatus = "reading"
	ReadRead    ReadStatus = "read"
)

type MemoMeta struct {
	Due Date `json:"due,omitempty"`
}

type NoteMeta struct {
	Source string `json:"source,omitempty"`
	// Category groups notes, projects and articles: free text, levels
	// separated by " / " ("Software Engineering / Tools"); see
	// NormalizeCategory. Decisions 0041, 0080.
	Category string `json:"category,omitempty"`
}

type IdeaMeta struct {
	Status     IdeaStatus `json:"status"`
	PromotedTo string     `json:"promoted_to,omitempty"` // project ID
}

type ProjectMeta struct {
	Status ProjectStatus `json:"status"`
	Start  Date          `json:"start,omitempty"`
	Due    Date          `json:"due,omitempty"`
	Area   string        `json:"area,omitempty"`
	// Category: as a note's (decision 0080).
	Category string `json:"category,omitempty"`
	// TaskList was the project's CalDAV task list (a collection slug). Projects
	// have no tasks since decision 0077: it is still read, so meta written
	// before that decodes, but it is no frontmatter field (meta:"-") and is
	// dropped the next time the project is saved from its document.
	TaskList string `json:"task_list,omitempty" meta:"-"`
	// Sources are where the project's source code is (repositories), and
	// Websites its sites, each a list of absolute http(s) URLs (decision 0065).
	Sources  []string `json:"sources,omitempty"`
	Websites []string `json:"websites,omitempty"`
}

// MaxURLs is the most URLs a project's sources or websites hold.
const MaxURLs = 20

// WebStatus is where a website item is in its life: a draft, or published.
// A published item whose date is still to come is scheduled: the site
// leaves it out until that day (decision 0127).
type WebStatus string

const (
	WebDraft     WebStatus = "draft"
	WebPublished WebStatus = "published"
)

// WebFields are the fields every website type has (decision 0127): its
// status, the day it is published on, a summary for lists and the page's
// description, and its cover picture, one of its own attachments.
type WebFields struct {
	Status    WebStatus `json:"status"`
	Published Date      `json:"published,omitempty"`
	Summary   string    `json:"summary,omitempty"`
	Cover     string    `json:"cover,omitempty"` // attachment ID
}

// Web returns the website fields; it makes every website meta a WebMeta.
func (w *WebFields) Web() *WebFields { return w }

// WebMeta is the meta of a website type.
type WebMeta interface {
	Meta
	Web() *WebFields
}

// MaxSummary is the longest summary of a website item, in characters.
const MaxSummary = 1000

// Validate checks the website fields.
func (w *WebFields) Validate() error {
	switch w.Status {
	case WebDraft, WebPublished:
	default:
		return invalid("status", "%q: want draft or published", w.Status)
	}
	if err := dateField("published", w.Published); err != nil {
		return err
	}
	if utf8.RuneCountInString(w.Summary) > MaxSummary {
		return invalid("summary", "longer than %d characters", MaxSummary)
	}
	if strings.ContainsFunc(w.Summary, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }) {
		return invalid("summary", "contains a control character")
	}
	if w.Cover != "" && !IsID(w.Cover) {
		return invalid("cover", "%q is not an attachment ID", w.Cover)
	}
	return nil
}

// IsScheduled reports whether the item is published with a date after
// today (YYYY-MM-DD, in the user's time zone).
func (w *WebFields) IsScheduled(today Date) bool {
	return w.Status == WebPublished && w.Published != "" && w.Published > today
}

// IsLive reports whether the item is on the site on day today: published,
// with no date or a date that has come.
func (w *WebFields) IsLive(today Date) bool {
	return w.Status == WebPublished && !w.IsScheduled(today)
}

// ArticleMeta is a piece of the user's own writing for the website
// (decision 0127). url is where it was first published, when that is
// elsewhere (the page's canonical address).
type ArticleMeta struct {
	WebFields
	URL      string `json:"url,omitempty"`
	Author   string `json:"author,omitempty"`
	Category string `json:"category,omitempty"` // as a note's (decision 0080)
}

// WorkMeta is a piece of the website's portfolio (decision 0131): what you
// made, your role, for whom, when; project is the ID of the personal
// project it shows, if any (a link both ways in the app; on the site only
// when that project is published). url is where to see it, sources where
// its source code is.
type WorkMeta struct {
	WebFields
	Project  string   `json:"project,omitempty"`
	Role     string   `json:"role,omitempty"`
	Client   string   `json:"client,omitempty"`
	Start    Date     `json:"start,omitempty"`
	End      Date     `json:"end,omitempty"`
	URL      string   `json:"url,omitempty"`
	Sources  []string `json:"sources,omitempty"`
	Category string   `json:"category,omitempty"` // as a note's (decision 0080)
}

// MaxWorkText bounds a work's role and client.
const MaxWorkText = 200

func (m *WorkMeta) Validate() error {
	if err := m.WebFields.Validate(); err != nil {
		return err
	}
	if m.Project != "" && !IsID(m.Project) {
		return invalid("project", "%q is not a project ID", m.Project)
	}
	for name, v := range map[string]string{"role": m.Role, "client": m.Client} {
		if len(v) > MaxWorkText {
			return invalid(name, "longer than %d bytes", MaxWorkText)
		}
		if strings.ContainsFunc(v, unicode.IsControl) {
			return invalid(name, "contains a control character")
		}
	}
	if err := dateField("start", m.Start); err != nil {
		return err
	}
	if err := dateField("end", m.End); err != nil {
		return err
	}
	if m.Start != "" && m.End != "" && m.End < m.Start {
		return invalid("end", "%s is before the start, %s", m.End, m.Start)
	}
	if err := optWebURL("url", m.URL); err != nil {
		return err
	}
	if len(m.Sources) > MaxURLs {
		return invalid("sources", "%d URLs: at most %d", len(m.Sources), MaxURLs)
	}
	for _, u := range m.Sources {
		if err := webURL("sources", u); err != nil {
			return err
		}
	}
	return ValidateCategory(m.Category)
}

// NewsMeta is a short announcement on the website (decision 0130): a
// release, an event, a change. url is where to read more, when that is
// elsewhere.
type NewsMeta struct {
	WebFields
	URL string `json:"url,omitempty"`
}

func (m *NewsMeta) Validate() error {
	if err := m.WebFields.Validate(); err != nil {
		return err
	}
	return optWebURL("url", m.URL)
}

// GalleryMeta is photos on the website (decision 0132): the website fields
// only. Its body is the photo list, one image line each
// (![caption](attachment:id)), with any text between them, so photos are
// added, captioned, ordered and merged as text is.
type GalleryMeta struct {
	WebFields
}

func (m *GalleryMeta) Validate() error { return m.WebFields.Validate() }

// PageMeta is a page of the website (decision 0129): the home page, about,
// a CV. section is the site section it belongs to ("" = the site's root, or
// the home section with a site per section); path is its place in that
// section ("" = the section's own page, else "about" or "work/cv"). menu
// "true" puts it in the site's main menu, at weight.
type PageMeta struct {
	WebFields
	Section string `json:"section,omitempty"`
	Path    string `json:"path,omitempty"`
	Menu    string `json:"menu,omitempty"`
	Weight  int    `json:"weight,omitempty"`
}

// InMenu reports whether the page is in the site's main menu.
func (m *PageMeta) InMenu() bool { return m.Menu == "true" }

// MaxPageWeight bounds a page's menu weight.
const MaxPageWeight = 10000

// pageSegment is one level of a page path or a section name: a URL path
// segment, as site.toml's section names.
var pageSegment = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// MaxPageDepth is the most levels a page path has.
const MaxPageDepth = 4

func (m *PageMeta) Validate() error {
	if err := m.WebFields.Validate(); err != nil {
		return err
	}
	if m.Section != "" && !pageSegment.MatchString(m.Section) {
		return invalid("section", "%q: lower-case letters, digits, - and _", m.Section)
	}
	if m.Path != "" {
		segs := strings.Split(m.Path, "/")
		if len(segs) > MaxPageDepth {
			return invalid("path", "%q: at most %d levels", m.Path, MaxPageDepth)
		}
		for _, sg := range segs {
			if !pageSegment.MatchString(sg) {
				return invalid("path", "%q: levels of lower-case letters, digits, - and _, joined with /", m.Path)
			}
		}
	}
	switch m.Menu {
	case "", "true", "false":
	default:
		return invalid("menu", "%q: want true or false", m.Menu)
	}
	if m.Weight < -MaxPageWeight || m.Weight > MaxPageWeight {
		return invalid("weight", "%d: want %d to %d", m.Weight, -MaxPageWeight, MaxPageWeight)
	}
	return nil
}

// BookmarkMeta is a web link (decision 0112). The category holds the folder
// the browser keeps it in ("Toolbar / Dev / Go"); read_status is empty for a
// plain bookmark and unread while it is on the read-later list.
type BookmarkMeta struct {
	URL        string     `json:"url"`
	Site       string     `json:"site,omitempty"`
	Category   string     `json:"category,omitempty"` // as a note's (decision 0080)
	ReadStatus ReadStatus `json:"read_status,omitempty"`
	// AddedVia says where the bookmark came from (decision 0119): app, cli,
	// mcp, share (another app on the phone), browser (browser sync), feed
	// (an entry saved from Feeds), import:<browser> or import:file. Empty
	// for bookmarks made before it existed.
	AddedVia string `json:"added_via,omitempty"`
}

// Where a bookmark came from (BookmarkMeta.AddedVia, decision 0119).
const (
	ViaApp     = "app"
	ViaCLI     = "cli"
	ViaMCP     = "mcp"
	ViaShare   = "share"
	ViaBrowser = "browser"
	ViaFeed    = "feed"
	ViaImport  = "import:" // followed by the browser's ID or "file"
)

// maxVia caps added_via: a short word, not a description.
const maxVia = 40

// FeedKind is the format of a feed; "" until it is known.
type FeedKind string

const (
	FeedRSS     FeedKind = "rss"
	FeedAtom    FeedKind = "atom"
	FeedJSON    FeedKind = "json"
	FeedYouTube FeedKind = "youtube"
)

// FeedMeta is a feed the server reads (decision 0112): url is the feed
// itself (a feed without one is not read), site the web site it belongs to, refresh how often it is read in
// minutes (0 = the server's default). open is how the app shows its entries
// (reader, the default, or original), muted ("true") keeps it read but out of
// the unread views and counts, and hide lists title rules: a new entry whose
// title has one of them arrives read (decision 0118).
type FeedMeta struct {
	URL      string   `json:"url"`
	Kind     FeedKind `json:"kind,omitempty"`
	Site     string   `json:"site,omitempty"`
	Category string   `json:"category,omitempty"` // as a note's (decision 0080)
	Refresh  int      `json:"refresh,omitempty"`
	Open     string   `json:"open,omitempty"`
	Muted    string   `json:"muted,omitempty"`
	Hide     []string `json:"hide,omitempty"`
}

// Feed open values: how the app shows a feed's entries.
const (
	FeedOpenReader   = "reader"
	FeedOpenOriginal = "original"
)

// MaxFeedHideRules and MaxFeedHideRule bound a feed's hide rules.
const (
	MaxFeedHideRules = 50
	MaxFeedHideRule  = 200
)

// IsMuted reports whether the feed is muted.
func (m *FeedMeta) IsMuted() bool { return m.Muted == "true" }

// Feed refresh limits, in minutes: a quarter of an hour to a week.
const (
	MinFeedRefresh = 15
	MaxFeedRefresh = 7 * 24 * 60
)

// MaxURLLength is the longest bookmark or feed URL, in bytes; a bookmarklet
// can be long.
const MaxURLLength = 64 << 10

func (*MemoMeta) ItemType() ItemType     { return TypeMemo }
func (*NoteMeta) ItemType() ItemType     { return TypeNote }
func (*IdeaMeta) ItemType() ItemType     { return TypeIdea }
func (*ProjectMeta) ItemType() ItemType  { return TypeProject }
func (*ArticleMeta) ItemType() ItemType  { return TypeArticle }
func (*PageMeta) ItemType() ItemType     { return TypePage }
func (*NewsMeta) ItemType() ItemType     { return TypeNews }
func (*WorkMeta) ItemType() ItemType     { return TypeWork }
func (*GalleryMeta) ItemType() ItemType  { return TypeGallery }
func (*BookmarkMeta) ItemType() ItemType { return TypeBookmark }
func (*FeedMeta) ItemType() ItemType     { return TypeFeed }

func (m *MemoMeta) Validate() error { return dateField("due", m.Due) }

func (m *NoteMeta) Validate() error {
	if err := urlField("source", m.Source); err != nil {
		return err
	}
	return ValidateCategory(m.Category)
}

// Categorized reports whether items of type t have a category: notes
// (decision 0041), projects and articles (decision 0080), bookmarks and
// feeds (decision 0112).
func Categorized(t ItemType) bool {
	return slices.Contains(CategorizedTypes, t)
}

// CategorizedTypes are the item types with a category, in schema order.
var CategorizedTypes = []ItemType{TypeNote, TypeProject, TypeArticle, TypeWork, TypeBookmark, TypeFeed}

// CategoryOf returns the category of a categorized item's meta ("" for
// other types).
func CategoryOf(m Meta) string {
	switch m := m.(type) {
	case *NoteMeta:
		return m.Category
	case *ProjectMeta:
		return m.Category
	case *ArticleMeta:
		return m.Category
	case *WorkMeta:
		return m.Category
	case *BookmarkMeta:
		return m.Category
	case *FeedMeta:
		return m.Category
	}
	return ""
}

// SetCategory sets the category of a categorized item's meta. It reports
// false for a type without categories.
func SetCategory(m Meta, c string) bool {
	switch m := m.(type) {
	case *NoteMeta:
		m.Category = c
	case *ProjectMeta:
		m.Category = c
	case *ArticleMeta:
		m.Category = c
	case *WorkMeta:
		m.Category = c
	case *BookmarkMeta:
		m.Category = c
	case *FeedMeta:
		m.Category = c
	default:
		return false
	}
	return true
}

// CategoryLevels splits a normalized category into its levels ("" has none).
func CategoryLevels(c string) []string {
	if c == "" {
		return nil
	}
	return strings.Split(c, " / ")
}

// CategoryParent is the category one level up ("" at the top).
func CategoryParent(c string) string {
	l := CategoryLevels(c)
	if len(l) < 2 {
		return ""
	}
	return strings.Join(l[:len(l)-1], " / ")
}

// RewriteCategory moves category c from under the category from to under
// to: from's levels at the start of c are replaced by to's, case ignored,
// and the lower levels kept. "Home / Garden" rewritten from "home" to
// "House" gives "House / Garden"; an empty to drops the levels. ok is false
// when c is not from or under it (decision 0081).
func RewriteCategory(c, from, to string) (string, bool) {
	if !CategoryUnder(c, from) {
		return c, false
	}
	rest := CategoryLevels(c)[len(CategoryLevels(NormalizeCategory(from))):]
	return NormalizeCategory(strings.Join(append(CategoryLevels(NormalizeCategory(to)), rest...), " / ")), true
}

// MaxCategory is the longest category, in bytes.
const MaxCategory = 200

// NormalizeCategory writes a category the one way it is stored: levels
// split on "/", each trimmed with its inner spaces collapsed, empty levels
// dropped, joined with " / ". "software engineering/ tools" stays in its
// case: "software engineering / tools".
func NormalizeCategory(s string) string {
	var levels []string
	for _, l := range strings.Split(s, "/") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			levels = append(levels, l)
		}
	}
	return strings.Join(levels, " / ")
}

// ValidateCategory checks a normalized category ("" = none).
func ValidateCategory(s string) error {
	switch {
	case s == "":
		return nil
	case len(s) > MaxCategory:
		return invalid("category", "longer than %d bytes", MaxCategory)
	case strings.ContainsFunc(s, unicode.IsControl):
		return invalid("category", "%q contains a control character", s)
	case s != NormalizeCategory(s):
		return invalid("category", "%q: write levels as %q", s, NormalizeCategory(s))
	}
	return nil
}

// CategoryUnder reports whether category c is cat or one of its lower
// levels, case ignored: "Software / Tools" is under "software".
func CategoryUnder(c, cat string) bool {
	c, cat = strings.ToLower(c), strings.ToLower(NormalizeCategory(cat))
	return cat != "" && (c == cat || strings.HasPrefix(c, cat+" / "))
}

func (m *IdeaMeta) Validate() error {
	switch m.Status {
	case IdeaSeed, IdeaGrowing, IdeaReady, IdeaDone, IdeaDropped:
	default:
		return invalid("status", "%q: want seed, growing, ready, done or dropped", m.Status)
	}
	if m.PromotedTo != "" && !IsID(m.PromotedTo) {
		return invalid("promoted_to", "%q is not a ULID", m.PromotedTo)
	}
	return nil
}

func (m *ProjectMeta) Validate() error {
	switch m.Status {
	case ProjectPlanned, ProjectActive, ProjectPaused, ProjectDone, ProjectCancelled:
	default:
		return invalid("status", "%q: want planned, active, paused, done or cancelled", m.Status)
	}
	if err := dateField("start", m.Start); err != nil {
		return err
	}
	if err := dateField("due", m.Due); err != nil {
		return err
	}
	if err := ValidateCategory(m.Category); err != nil {
		return err
	}
	if m.TaskList != "" {
		if err := ValidateSlug(m.TaskList); err != nil {
			return invalid("task_list", "%v", err)
		}
	}
	for _, f := range []struct {
		name string
		urls []string
	}{{"sources", m.Sources}, {"websites", m.Websites}} {
		name, urls := f.name, f.urls
		if len(urls) > MaxURLs {
			return invalid(name, "%d URLs: at most %d", len(urls), MaxURLs)
		}
		for _, u := range urls {
			if err := webURL(name, u); err != nil {
				return err
			}
		}
	}
	return nil
}

// webURL checks a URL of a project's sources or websites: http or https,
// with a host.
func webURL(name, s string) error {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return invalid(name, "%q: want an http:// or https:// URL", s)
	}
	return nil
}

func (m *ArticleMeta) Validate() error {
	if err := m.WebFields.Validate(); err != nil {
		return err
	}
	if err := urlField("url", m.URL); err != nil {
		return err
	}
	return ValidateCategory(m.Category)
}

func (m *BookmarkMeta) Validate() error {
	if err := linkURL("url", m.URL); err != nil {
		return err
	}
	if err := optWebURL("site", m.Site); err != nil {
		return err
	}
	if err := ValidateCategory(m.Category); err != nil {
		return err
	}
	switch m.ReadStatus {
	case "", ReadUnread, ReadReading, ReadRead:
	default:
		return invalid("read_status", "%q: want unread, reading or read, or nothing", m.ReadStatus)
	}
	if len(m.AddedVia) > maxVia || strings.IndexFunc(m.AddedVia, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == ':' || r == '-' || r == '_')
	}) >= 0 {
		return invalid("added_via", "%q: want a short lower-case word such as app, share or import:firefox", m.AddedVia)
	}
	return nil
}

func (m *FeedMeta) Validate() error {
	if len(m.URL) > MaxURLLength {
		return invalid("url", "longer than %d bytes", MaxURLLength)
	}
	if err := optWebURL("url", m.URL); err != nil {
		return err
	}
	switch m.Kind {
	case "", FeedRSS, FeedAtom, FeedJSON, FeedYouTube:
	default:
		return invalid("kind", "%q: want rss, atom, json or youtube", m.Kind)
	}
	if err := optWebURL("site", m.Site); err != nil {
		return err
	}
	if err := ValidateCategory(m.Category); err != nil {
		return err
	}
	if m.Refresh != 0 && (m.Refresh < MinFeedRefresh || m.Refresh > MaxFeedRefresh) {
		return invalid("refresh", "%d minutes: want %d to %d", m.Refresh, MinFeedRefresh, MaxFeedRefresh)
	}
	switch m.Open {
	case "", FeedOpenReader, FeedOpenOriginal:
	default:
		return invalid("open", "%q: want reader or original", m.Open)
	}
	switch m.Muted {
	case "", "true", "false":
	default:
		return invalid("muted", "%q: want true or false", m.Muted)
	}
	if len(m.Hide) > MaxFeedHideRules {
		return invalid("hide", "%d rules: at most %d", len(m.Hide), MaxFeedHideRules)
	}
	for _, r := range m.Hide {
		if len(r) > MaxFeedHideRule {
			return invalid("hide", "a rule longer than %d bytes", MaxFeedHideRule)
		}
	}
	return nil
}

// linkURL checks a bookmark's URL: absolute with any scheme (http, file,
// ftp, a javascript: bookmarklet…), no control characters. Empty is allowed
// as a new item's default, as an article's.
func linkURL(name, s string) error {
	switch {
	case s == "":
		return nil
	case len(s) > MaxURLLength:
		return invalid(name, "longer than %d bytes", MaxURLLength)
	case strings.ContainsFunc(s, unicode.IsControl):
		return invalid(name, "contains a control character")
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" {
		return invalid(name, "%q is not an absolute URL", s)
	}
	if (u.Scheme == "http" || u.Scheme == "https") && u.Host == "" {
		return invalid(name, "%q has no host", s)
	}
	return nil
}

// optWebURL checks an optional http(s) URL.
func optWebURL(name, s string) error {
	if s == "" {
		return nil
	}
	return webURL(name, s)
}

// URLOf returns the URL of an article, bookmark or feed ("" for other types).
func URLOf(m Meta) string {
	switch m := m.(type) {
	case *ArticleMeta:
		return m.URL
	case *BookmarkMeta:
		return m.URL
	case *FeedMeta:
		return m.URL
	}
	return ""
}

// NewMeta returns the default meta for a new item of type t.
func NewMeta(t ItemType) (Meta, error) {
	switch t {
	case TypeMemo:
		return &MemoMeta{}, nil
	case TypeNote:
		return &NoteMeta{}, nil
	case TypeIdea:
		return &IdeaMeta{Status: IdeaSeed}, nil
	case TypeProject:
		return &ProjectMeta{Status: ProjectPlanned}, nil
	case TypeArticle:
		return &ArticleMeta{WebFields: WebFields{Status: WebDraft}}, nil
	case TypePage:
		return &PageMeta{WebFields: WebFields{Status: WebDraft}}, nil
	case TypeNews:
		return &NewsMeta{WebFields: WebFields{Status: WebDraft}}, nil
	case TypeWork:
		return &WorkMeta{WebFields: WebFields{Status: WebDraft}}, nil
	case TypeGallery:
		return &GalleryMeta{WebFields: WebFields{Status: WebDraft}}, nil
	case TypeBookmark:
		return &BookmarkMeta{}, nil
	case TypeFeed:
		return &FeedMeta{}, nil
	}
	return nil, invalid("type", "unknown item type %q", t)
}

// DecodeMeta decodes the meta JSON of an item of type t. Unknown keys are an
// error rather than silently dropped: meta written by a newer schema must not
// lose fields when an older client reads it.
//
// Keys a type had in an older schema (LegacyKey) are dropped first, and a
// website item without a status is a draft, so meta of schema 1 decodes as
// schema 2 (decision 0127): an older client's push, a base snapshot or an
// old export is read as if it were new.
func DecodeMeta(t ItemType, data []byte) (Meta, error) {
	m, err := NewMeta(t)
	if err != nil {
		return nil, err
	}
	if WebType(t) {
		if data, err = dropLegacy(t, data); err != nil {
			return nil, fmt.Errorf("decode %s meta: %w", t, err)
		}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(m); err != nil {
		return nil, fmt.Errorf("decode %s meta: %w", t, err)
	}
	if dec.More() {
		return nil, fmt.Errorf("decode %s meta: trailing data", t)
	}
	if w, ok := m.(WebMeta); ok && w.Web().Status == "" {
		w.Web().Status = WebDraft
	}
	return m, nil
}

// legacyKeys are the meta keys a type had in an older schema and no longer
// has: read without an error and dropped (decision 0127).
var legacyKeys = map[ItemType][]string{
	TypeArticle: {"read_status", "rating", "site"}, // schema 1: articles were read later
}

// LegacyKey reports whether name is a field type t had in an older schema:
// a document or meta that still has it is read without it.
func LegacyKey(t ItemType, name string) bool {
	return slices.Contains(legacyKeys[t], name)
}

// dropLegacy removes type t's legacy keys from a meta object. Data without
// them is returned unchanged.
func dropLegacy(t ItemType, data []byte) ([]byte, error) {
	keys := legacyKeys[t]
	if len(keys) == 0 || !slices.ContainsFunc(keys, func(k string) bool { return bytes.Contains(data, []byte(`"`+k+`"`)) }) {
		return data, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, err
	}
	for _, k := range keys {
		delete(obj, k)
	}
	return json.Marshal(obj)
}

func dateField(name string, d Date) error {
	if err := d.Validate(); err != nil {
		return invalid(name, "%v", err)
	}
	return nil
}

func urlField(name, s string) error {
	if s == "" {
		return nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return invalid(name, "%q is not an absolute URL", s)
	}
	return nil
}
