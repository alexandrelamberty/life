package dav

import (
	"sync/atomic"
	"time"
)

// Local is the zone a client shows and reads times in. It can change while
// the client runs (a phone that travels, decision 0034), so the services ask
// it each time instead of keeping a copy. Its methods are safe for
// concurrent use; a nil *Local is the zone of "".
type Local struct {
	v atomic.Pointer[zoneValue]
}

type zoneValue struct {
	name string // IANA name; "" = unknown
	loc  *time.Location
}

// NewLocal returns the zone named name. "" means the zone could not be
// named: days follow time.Local and times typed without a zone are UTC, as
// in Service without Local. An unknown name is the same as "".
func NewLocal(name string) *Local {
	l := &Local{}
	if l.Set(name) != nil {
		l.Set("")
	}
	return l
}

// Set changes the zone. An unknown name is an error and changes nothing.
func (l *Local) Set(name string) error {
	loc := time.Local
	if name != "" {
		var err error
		if loc, err = time.LoadLocation(name); err != nil {
			return err
		}
	}
	l.v.Store(&zoneValue{name: name, loc: loc})
	return nil
}

// Name is the zone's IANA name, for times typed without a zone ("" = UTC).
func (l *Local) Name() string {
	if l == nil {
		return ""
	}
	if z := l.v.Load(); z != nil {
		return z.name
	}
	return ""
}

// Location is the zone, for days and for showing times.
func (l *Local) Location() *time.Location {
	if l == nil {
		return time.Local
	}
	if z := l.v.Load(); z != nil {
		return z.loc
	}
	return time.Local
}
