package model

// Component is the main component of a DAV object.
type Component string

const (
	CompEvent   Component = "VEVENT"
	CompTodo    Component = "VTODO"
	CompJournal Component = "VJOURNAL"
	CompCard    Component = "VCARD"
)

// Calendar reports whether c lives in a calendar collection.
func (c Component) Calendar() bool {
	return c == CompEvent || c == CompTodo || c == CompJournal
}

func (c Component) Valid() bool { return c.Calendar() || c == CompCard }

// MaxDavObjectSize is the limit on raw iCalendar/vCard bytes (section 14).
const MaxDavObjectSize = 1 << 20

// DavObject is an iCalendar or vCard resource. Raw is the source of truth and
// is stored byte for byte (D2); the other fields are an index extracted from
// it on every write. Pointer fields are NULL when absent.
type DavObject struct {
	ID           string     `json:"id"`
	CollectionID string     `json:"collection_id"`
	Href         string     `json:"href"`
	UID          string     `json:"uid"`
	Component    Component  `json:"component"`
	Raw          string     `json:"raw"`
	ETag         string     `json:"etag"`
	Summary      *string    `json:"summary,omitempty"`
	DTStart      *Timestamp `json:"dtstart_utc,omitempty"`
	DTEnd        *Timestamp `json:"dtend_utc,omitempty"`
	AllDay       *bool      `json:"all_day,omitempty"`
	HasRRule     bool       `json:"has_rrule,omitempty"`
	RRuleUntil   *Timestamp `json:"rrule_until_utc,omitempty"` // nil = infinite
	Due          *Timestamp `json:"due_utc,omitempty"`
	Status       *string    `json:"status,omitempty"`
	Priority     *int       `json:"priority,omitempty"`
	Completed    *Timestamp `json:"completed_utc,omitempty"`
	Categories   []string   `json:"categories,omitempty"`
	Emails       []string   `json:"emails,omitempty"`
	Phones       []string   `json:"phones,omitempty"`
	Created      Timestamp  `json:"created"`
	Updated      Timestamp  `json:"updated"`
	Rev          int64      `json:"rev"`
	Deleted      bool       `json:"deleted,omitempty"`
}

// Validate checks identity fields and size. Parsing Raw belongs to core/ical.
func (o *DavObject) Validate() error {
	if !IsID(o.ID) {
		return invalid("id", "%q is not a ULID", o.ID)
	}
	if !IsID(o.CollectionID) {
		return invalid("collection_id", "%q is not a ULID", o.CollectionID)
	}
	if err := ValidateSlug(o.Href); err != nil {
		return invalid("href", "%v", err)
	}
	if o.UID == "" {
		return invalid("uid", "empty")
	}
	if !o.Component.Valid() {
		return invalid("component", "unknown component %q", o.Component)
	}
	if len(o.Raw) > MaxDavObjectSize {
		return invalid("raw", "larger than %d bytes", MaxDavObjectSize)
	}
	return nil
}
