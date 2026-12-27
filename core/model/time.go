package model

import (
	"database/sql/driver"
	"fmt"
	"time"
)

// TimeLayout is the only timestamp format stored or exchanged: UTC with fixed
// millisecond precision. The fixed width makes lexical order equal
// chronological order, which SQL ORDER BY on TEXT columns relies on.
// See docs/decisions/0002-timestamp-format.md.
const TimeLayout = "2006-01-02T15:04:05.000Z"

// DateLayout is the format of calendar dates in item meta (due, start, ...).
const DateLayout = "2006-01-02"

// FormatTime returns t in UTC using TimeLayout. Sub-millisecond precision is
// truncated.
func FormatTime(t time.Time) string { return t.UTC().Format(TimeLayout) }

// ParseTime parses a timestamp in exactly TimeLayout.
func ParseTime(s string) (time.Time, error) {
	t, err := time.Parse(TimeLayout, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid timestamp %q: want %s", s, TimeLayout)
	}
	return t, nil
}

// Timestamp is a time.Time that serialises to TimeLayout in JSON, text and SQL.
type Timestamp struct{ time.Time }

// Now returns the current time truncated to millisecond precision, so that a
// value survives a format/parse round trip unchanged.
func Now() Timestamp { return Timestamp{time.Now().UTC().Truncate(time.Millisecond)} }

func (t Timestamp) String() string { return FormatTime(t.Time) }

func (t Timestamp) MarshalText() ([]byte, error) { return []byte(FormatTime(t.Time)), nil }

func (t *Timestamp) UnmarshalText(b []byte) error {
	v, err := ParseTime(string(b))
	if err != nil {
		return err
	}
	t.Time = v
	return nil
}

// Value implements driver.Valuer.
func (t Timestamp) Value() (driver.Value, error) { return FormatTime(t.Time), nil }

// Scan implements sql.Scanner.
func (t *Timestamp) Scan(src any) error {
	switch v := src.(type) {
	case string:
		return t.UnmarshalText([]byte(v))
	case []byte:
		return t.UnmarshalText(v)
	default:
		return fmt.Errorf("cannot scan %T into Timestamp", src)
	}
}

// Date is a calendar date in DateLayout. The zero value "" means unset.
type Date string

// DateOf is the calendar date of t in its location.
func DateOf(t time.Time) Date { return Date(t.Format(DateLayout)) }

// Validate reports whether d is empty or a valid DateLayout date.
func (d Date) Validate() error {
	if d == "" {
		return nil
	}
	if _, err := time.Parse(DateLayout, string(d)); err != nil {
		return fmt.Errorf("invalid date %q: want YYYY-MM-DD", string(d))
	}
	return nil
}
