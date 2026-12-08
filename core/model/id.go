package model

import (
	"crypto/rand"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/oklog/ulid/v2"
)

var (
	idMu      sync.Mutex
	idEntropy = ulid.Monotonic(rand.Reader, 0)
)

// NewID returns a new ULID (D7). IDs created by one process are strictly
// increasing, also within the same millisecond.
func NewID() string {
	idMu.Lock()
	defer idMu.Unlock()
	return ulid.MustNew(ulid.Timestamp(time.Now()), idEntropy).String()
}

// NewIDAt returns a new ULID whose time part is t, for objects that keep
// an older creation time (an import). Its random part is fresh. A time
// before 1970, which a ULID cannot hold, gives the time now.
func NewIDAt(t time.Time) string {
	if t.UnixMilli() < 0 {
		t = time.Now()
	}
	return ulid.MustNew(ulid.Timestamp(t), rand.Reader).String()
}

// IsID reports whether s is a canonical (upper-case) ULID.
func IsID(s string) bool {
	id, err := ulid.ParseStrict(s)
	return err == nil && id.String() == s
}

// NewUID returns a new UUID for a DAV object's UID (D7).
func NewUID() string { return uuid.NewString() }
