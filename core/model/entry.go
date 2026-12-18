package model

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Entry is one entry of a feed (decision 0116): a post, an episode, a
// video. The server reads feeds and writes their entries; devices change
// only Read and Starred (EntryState). Entries are not items: they are many,
// short-lived and written by the server.
type Entry struct {
	ID        string      `json:"id"`      // ULID, made by the server
	FeedID    string      `json:"feed_id"` // the feed item
	Key       string      `json:"key"`     // the feed's own ID for it (feeds.Entry.Key)
	URL       string      `json:"url"`
	Title     string      `json:"title"`
	Author    string      `json:"author"`
	Published Timestamp   `json:"published"` // the feed's date, else when the server first read it
	Updated   Timestamp   `json:"updated"`   // the feed's update date, else Published
	Summary   string      `json:"summary"`   // HTML or text, as the feed gives it
	Content   string      `json:"content"`   // the full HTML, when the feed has it
	Image     string      `json:"image"`
	Enclosure *EntryMedia `json:"enclosure,omitempty"`
	Read      bool        `json:"read"`
	Starred   bool        `json:"starred"`
	Created   Timestamp   `json:"created"` // when the server first read it
	Rev       int64       `json:"rev"`
	Deleted   bool        `json:"deleted"`
}

// EntryMedia is an entry's attached file: a podcast episode's audio.
type EntryMedia struct {
	URL    string `json:"url"`
	Type   string `json:"type,omitempty"`
	Length int64  `json:"length,omitempty"`
}

// EntryState is what a device changes on an entry and pushes: the whole
// pushed object of an entry (decision 0116).
type EntryState struct {
	ID      string `json:"id"`
	FeedID  string `json:"feed_id,omitempty"`
	Read    bool   `json:"read"`
	Starred bool   `json:"starred"`
}

// State is the entry's read and starred state.
func (e *Entry) State() EntryState {
	return EntryState{ID: e.ID, FeedID: e.FeedID, Read: e.Read, Starred: e.Starred}
}

// Limits on what an entry keeps: a longer field is dropped by the server,
// so devices are not filled by one feed (decision 0116).
const (
	MaxEntryTitle   = 1000
	MaxEntrySummary = 64 << 10
	MaxEntryContent = 256 << 10
	MaxEntryKey     = 2048
)

// Validate checks an entry as the server writes it.
func (e *Entry) Validate() error {
	switch {
	case !IsID(e.ID):
		return invalid("id", "%q is not a ULID", e.ID)
	case !IsID(e.FeedID):
		return invalid("feed_id", "%q is not a ULID", e.FeedID)
	case e.Key == "" || len(e.Key) > MaxEntryKey:
		return invalid("key", "empty or longer than %d bytes", MaxEntryKey)
	case len(e.Title) > MaxEntryTitle*4 || utf8.RuneCountInString(e.Title) > MaxEntryTitle:
		return invalid("title", "longer than %d characters", MaxEntryTitle)
	case len(e.Summary) > MaxEntrySummary:
		return invalid("summary", "longer than %d bytes", MaxEntrySummary)
	case len(e.Content) > MaxEntryContent:
		return invalid("content", "longer than %d bytes", MaxEntryContent)
	case len(e.URL) > MaxURLLength || len(e.Image) > MaxURLLength:
		return invalid("url", "longer than %d bytes", MaxURLLength)
	case e.Published.IsZero():
		return invalid("published", "missing")
	}
	for name, u := range map[string]string{"url": e.URL, "image": e.Image} {
		if err := optWebURL(name, u); err != nil {
			return err
		}
	}
	if e.Enclosure != nil {
		if err := optWebURL("enclosure", e.Enclosure.URL); err != nil || e.Enclosure.URL == "" {
			return invalid("enclosure", "%q is not a web address", e.Enclosure.URL)
		}
	}
	if strings.ContainsFunc(e.Key, func(r rune) bool { return r < ' ' }) {
		return &ValidationError{Field: "key", Msg: fmt.Sprintf("%q contains a control character", e.Key)}
	}
	return nil
}
