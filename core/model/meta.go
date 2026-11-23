package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
)

// SchemaVersion is the current version of the item schema (items.schema_ver).
// Bump it, and add a migration of meta/extra, whenever a type's fields change.
const SchemaVersion = 1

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
}

type IdeaMeta struct {
	Status     IdeaStatus `json:"status"`
	PromotedTo string     `json:"promoted_to,omitempty"` // project ID
}

type ProjectMeta struct {
	Status   ProjectStatus `json:"status"`
	Start    Date          `json:"start,omitempty"`
	Due      Date          `json:"due,omitempty"`
	Area     string        `json:"area,omitempty"`
	TaskList string        `json:"task_list,omitempty"` // calendar collection slug
}

type ArticleMeta struct {
	URL        string     `json:"url,omitempty"`
	Author     string     `json:"author,omitempty"`
	Site       string     `json:"site,omitempty"`
	Published  Date       `json:"published,omitempty"`
	ReadStatus ReadStatus `json:"read_status"`
	Rating     int        `json:"rating,omitempty"` // 0 = unrated, else 1–5
}

func (*MemoMeta) ItemType() ItemType    { return TypeMemo }
func (*NoteMeta) ItemType() ItemType    { return TypeNote }
func (*IdeaMeta) ItemType() ItemType    { return TypeIdea }
func (*ProjectMeta) ItemType() ItemType { return TypeProject }
func (*ArticleMeta) ItemType() ItemType { return TypeArticle }

func (m *MemoMeta) Validate() error { return dateField("due", m.Due) }

func (m *NoteMeta) Validate() error { return urlField("source", m.Source) }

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
	if m.TaskList != "" {
		if err := ValidateSlug(m.TaskList); err != nil {
			return invalid("task_list", "%v", err)
		}
	}
	return nil
}

func (m *ArticleMeta) Validate() error {
	if err := urlField("url", m.URL); err != nil {
		return err
	}
	if err := dateField("published", m.Published); err != nil {
		return err
	}
	switch m.ReadStatus {
	case ReadUnread, ReadReading, ReadRead:
	default:
		return invalid("read_status", "%q: want unread, reading or read", m.ReadStatus)
	}
	if m.Rating < 0 || m.Rating > 5 {
		return invalid("rating", "%d: want 1–5", m.Rating)
	}
	return nil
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
		return &ArticleMeta{ReadStatus: ReadUnread}, nil
	}
	return nil, invalid("type", "unknown item type %q", t)
}

// DecodeMeta decodes the meta JSON of an item of type t. Unknown keys are an
// error rather than silently dropped: meta written by a newer schema must not
// lose fields when an older client reads it.
func DecodeMeta(t ItemType, data []byte) (Meta, error) {
	m, err := NewMeta(t)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(m); err != nil {
		return nil, fmt.Errorf("decode %s meta: %w", t, err)
	}
	if dec.More() {
		return nil, fmt.Errorf("decode %s meta: trailing data", t)
	}
	return m, nil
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
