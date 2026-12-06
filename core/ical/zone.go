package ical

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // IANA zones on systems without a zone database (Windows, Android)

	goical "github.com/emersion/go-ical"
	"github.com/teambition/rrule-go"
)

// A zone converts between wall-clock times and absolute times. Wall-clock
// times are carried as time.Time values in time.UTC whose fields are the
// local reading; recurrence rules expand on them (RFC 5545 §3.3.10).
type zone interface {
	toUTC(wall time.Time) time.Time
	toWall(t time.Time) time.Time
}

func wallOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}

type utcZone struct{}

func (utcZone) toUTC(w time.Time) time.Time  { return w }
func (utcZone) toWall(t time.Time) time.Time { return t.UTC() }

type locZone struct{ loc *time.Location }

func (z locZone) toUTC(w time.Time) time.Time {
	return time.Date(w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute(), w.Second(), w.Nanosecond(), z.loc).UTC()
}
func (z locZone) toWall(t time.Time) time.Time { return wallOf(t.In(z.loc)) }

// Value is a DATE or DATE-TIME value.
type Value struct {
	Wall time.Time // the local reading, in time.UTC
	Date bool      // VALUE=DATE
	// zone is nil for floating times and dates: they are read in the
	// time zone of whoever asks (the query's, or UTC).
	zone zone
	// Unknown is set when a TZID could not be resolved; the value is then
	// treated as floating.
	Unknown bool
}

// Floating reports whether the value has no fixed time zone.
func (v Value) Floating() bool { return v.zone == nil }

// At returns the absolute time of the value, reading floating values in loc.
func (v Value) At(loc *time.Location) time.Time {
	if v.zone != nil {
		return v.zone.toUTC(v.Wall)
	}
	if loc == nil {
		loc = time.UTC
	}
	return locZone{loc}.toUTC(v.Wall)
}

// UTC returns the absolute time, reading floating values as UTC.
func (v Value) UTC() time.Time { return v.At(time.UTC) }

// resolver finds the zone of a TZID, per calendar.
type resolver struct {
	vtz   map[string]*goical.Component
	mu    sync.Mutex
	cache map[string]zone
}

func newResolver(cal *goical.Calendar) *resolver {
	r := &resolver{vtz: map[string]*goical.Component{}, cache: map[string]zone{}}
	for _, c := range cal.Children {
		if c.Name == goical.CompTimezone {
			if id := propValue(c, goical.PropTimezoneID); id != "" {
				r.vtz[id] = c
			}
		}
	}
	return r
}

// zone resolves a TZID: an IANA name (also behind a vendor prefix such as
// /mozilla.org/20050126_1/Europe/Berlin), then the calendar's own VTIMEZONE,
// then a Windows zone name. It returns nil when nothing matches.
func (r *resolver) zone(tzid string) zone {
	r.mu.Lock()
	defer r.mu.Unlock()
	if z, ok := r.cache[tzid]; ok {
		return z
	}
	z := r.lookup(tzid)
	r.cache[tzid] = z
	return z
}

func (r *resolver) lookup(tzid string) zone {
	id := strings.Trim(strings.TrimSpace(tzid), `"`)
	switch strings.ToUpper(id) {
	case "UTC", "GMT", "Z", "ETC/UTC", "ETC/GMT":
		return utcZone{}
	}
	if loc := ianaLocation(id); loc != nil {
		return locZone{loc}
	}
	if c, ok := r.vtz[tzid]; ok {
		if z := newVTZone(c); z != nil {
			return z
		}
	}
	if name, ok := windowsZones[id]; ok {
		if loc, err := time.LoadLocation(name); err == nil {
			return locZone{loc}
		}
	}
	return nil
}

func ianaLocation(id string) *time.Location {
	parts := strings.Split(strings.Trim(id, "/"), "/")
	for i := range parts {
		cand := strings.Join(parts[i:], "/")
		if cand == "" || cand == "Local" || !strings.Contains(cand, "/") {
			continue
		}
		if loc, err := time.LoadLocation(cand); err == nil {
			return loc
		}
	}
	return nil
}

// value parses a single DATE or DATE-TIME property value.
func (r *resolver) value(p *goical.Prop) (Value, error) {
	vs, err := r.values(p)
	if err != nil {
		return Value{}, err
	}
	if len(vs) != 1 {
		return Value{}, fmt.Errorf("want one value, got %d", len(vs))
	}
	return vs[0].Value, nil
}

// Period is one value of an RDATE or EXDATE: a time, and for RDATE;VALUE=PERIOD
// an explicit end.
type Period struct {
	Value
	End    *Value
	EndDur *duration
}

// values parses a comma-separated list of DATE, DATE-TIME or PERIOD values.
func (r *resolver) values(p *goical.Prop) ([]Period, error) {
	var z zone
	unknown := false
	if tzid := p.Params.Get(goical.PropTimezoneID); tzid != "" {
		if z = r.zone(tzid); z == nil {
			unknown = true
		}
	}
	kind := strings.ToUpper(p.Params.Get(goical.ParamValue))
	var out []Period
	for _, s := range strings.Split(strings.TrimSpace(p.Value), ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		var per Period
		if start, end, ok := strings.Cut(s, "/"); ok {
			v, err := parseValue(start, kind, z)
			if err != nil {
				return nil, err
			}
			per.Value = v
			if strings.HasPrefix(end, "P") || strings.HasPrefix(end, "+P") || strings.HasPrefix(end, "-P") {
				d, err := parseDuration(end)
				if err != nil {
					return nil, err
				}
				per.EndDur = &d
			} else {
				e, err := parseValue(end, kind, z)
				if err != nil {
					return nil, err
				}
				per.End = &e
			}
		} else {
			v, err := parseValue(s, kind, z)
			if err != nil {
				return nil, err
			}
			per.Value = v
		}
		per.Unknown = unknown
		out = append(out, per)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty value")
	}
	return out, nil
}

func parseValue(s, kind string, z zone) (Value, error) {
	if kind == "DATE" || (kind != "DATE-TIME" && kind != "PERIOD" && len(s) == 8) {
		t, err := time.Parse("20060102", s)
		if err != nil {
			return Value{}, fmt.Errorf("invalid DATE %q", s)
		}
		return Value{Wall: t, Date: true}, nil
	}
	if strings.HasSuffix(s, "Z") || strings.HasSuffix(s, "z") {
		t, err := time.Parse("20060102T150405", s[:len(s)-1])
		if err != nil {
			return Value{}, fmt.Errorf("invalid DATE-TIME %q", s)
		}
		return Value{Wall: t, zone: utcZone{}}, nil
	}
	t, err := time.Parse("20060102T150405", s)
	if err != nil {
		return Value{}, fmt.Errorf("invalid DATE-TIME %q", s)
	}
	return Value{Wall: t, zone: z}, nil
}

// duration is an iCalendar DURATION: days are nominal (a day is a calendar
// day, 23 or 25 hours across DST), the rest is exact (RFC 5545 §3.3.6).
type duration struct {
	Days int
	Secs int64
}

func (d duration) neg() bool { return d.Days < 0 || d.Secs < 0 }

// addTo adds d to a wall-clock time.
func (d duration) addTo(w time.Time) time.Time {
	return w.AddDate(0, 0, d.Days).Add(time.Duration(d.Secs) * time.Second)
}

func parseDuration(s string) (duration, error) {
	orig := s
	s = strings.ToUpper(strings.TrimSpace(s))
	sign := 1
	switch {
	case strings.HasPrefix(s, "-"):
		sign, s = -1, s[1:]
	case strings.HasPrefix(s, "+"):
		s = s[1:]
	}
	if !strings.HasPrefix(s, "P") || len(s) < 3 {
		return duration{}, fmt.Errorf("invalid DURATION %q", orig)
	}
	s = s[1:]
	var d duration
	inTime, timeUnits := false, 0
	for s != "" {
		if s[0] == 'T' {
			if inTime {
				return duration{}, fmt.Errorf("invalid DURATION %q", orig)
			}
			inTime, s = true, s[1:]
			continue
		}
		i := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == 0 || i == len(s) || i > 9 {
			return duration{}, fmt.Errorf("invalid DURATION %q", orig)
		}
		n, _ := strconv.ParseInt(s[:i], 10, 64)
		switch unit := s[i]; {
		case unit == 'W' && !inTime:
			d.Days += int(n) * 7
		case unit == 'D' && !inTime:
			d.Days += int(n)
		case unit == 'H' && inTime:
			d.Secs += n * 3600
			timeUnits++
		case unit == 'M' && inTime:
			d.Secs += n * 60
			timeUnits++
		case unit == 'S' && inTime:
			d.Secs += n
			timeUnits++
		default:
			return duration{}, fmt.Errorf("invalid DURATION %q", orig)
		}
		s = s[i+1:]
	}
	if inTime && timeUnits == 0 {
		return duration{}, fmt.Errorf("invalid DURATION %q", orig)
	}
	d.Days *= sign
	d.Secs *= int64(sign)
	return d, nil
}

// vtZone is a time zone defined by a VTIMEZONE's STANDARD and DAYLIGHT
// observances.
type vtZone struct {
	obs   []observance
	once  sync.Once
	trans []transition // sorted by at
}

type observance struct {
	start    time.Time // wall-clock onset, read in offsetFrom
	from, to int       // seconds east of UTC
	rule     *rrule.ROption
	utcUntil bool // the rule's UNTIL ends in Z
	rdates   []time.Time
}

type transition struct {
	at     time.Time
	offset int
}

// vtzHorizon bounds the transitions computed from recurring observances.
// Later times use the last offset in force.
var vtzHorizon = time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC)

func newVTZone(c *goical.Component) *vtZone {
	z := &vtZone{}
	for _, sub := range c.Children {
		if sub.Name != goical.CompTimezoneStandard && sub.Name != goical.CompTimezoneDaylight {
			continue
		}
		from, err1 := parseOffset(propValue(sub, goical.PropTimezoneOffsetFrom))
		to, err2 := parseOffset(propValue(sub, goical.PropTimezoneOffsetTo))
		start, err3 := parseValue(propValue(sub, goical.PropDateTimeStart), "", nil)
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		o := observance{start: start.Wall, from: from, to: to}
		if p := sub.Props.Get(goical.PropRecurrenceRule); p != nil {
			if opt, err := parseRule(p.Value); err == nil {
				o.rule, o.utcUntil = opt, untilIsUTC(p.Value)
			}
		}
		for i := range sub.Props[goical.PropRecurrenceDates] {
			for _, s := range strings.Split(sub.Props[goical.PropRecurrenceDates][i].Value, ",") {
				if v, err := parseValue(strings.TrimSpace(s), "", nil); err == nil {
					o.rdates = append(o.rdates, v.Wall)
				}
			}
		}
		z.obs = append(z.obs, o)
	}
	if len(z.obs) == 0 {
		return nil
	}
	return z
}

func parseOffset(s string) (int, error) {
	if len(s) != 5 && len(s) != 7 || (s[0] != '+' && s[0] != '-') {
		return 0, fmt.Errorf("invalid UTC offset %q", s)
	}
	h, err1 := strconv.Atoi(s[1:3])
	m, err2 := strconv.Atoi(s[3:5])
	sec := 0
	var err3 error
	if len(s) == 7 {
		sec, err3 = strconv.Atoi(s[5:7])
	}
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, fmt.Errorf("invalid UTC offset %q", s)
	}
	off := h*3600 + m*60 + sec
	if s[0] == '-' {
		off = -off
	}
	return off, nil
}

func (z *vtZone) build() {
	for _, o := range z.obs {
		onset := func(w time.Time) {
			z.trans = append(z.trans, transition{at: w.Add(-time.Duration(o.from) * time.Second), offset: o.to})
		}
		onset(o.start)
		for _, d := range o.rdates {
			onset(d)
		}
		if o.rule == nil {
			continue
		}
		opt := *o.rule
		opt.Dtstart = o.start
		if o.utcUntil {
			// UNTIL in an observance is UTC; compare it in wall time.
			opt.Until = opt.Until.Add(time.Duration(o.from) * time.Second)
		}
		next := ruleIter(opt)
		for n := 0; n < 1000; n++ {
			w, ok := next()
			if !ok || w.After(vtzHorizon) {
				break
			}
			if !w.Equal(o.start) {
				onset(w)
			}
		}
	}
	sort.SliceStable(z.trans, func(i, j int) bool { return z.trans[i].at.Before(z.trans[j].at) })
}

func (z *vtZone) offsetAt(t time.Time) int {
	z.once.Do(z.build)
	i := sort.Search(len(z.trans), func(i int) bool { return z.trans[i].at.After(t) })
	if i == 0 {
		// Before the first onset: the earliest observance's offsetFrom.
		earliest := z.obs[0]
		for _, o := range z.obs[1:] {
			if o.start.Before(earliest.start) {
				earliest = o
			}
		}
		return earliest.from
	}
	return z.trans[i-1].offset
}

func (z *vtZone) toWall(t time.Time) time.Time {
	return t.UTC().Add(time.Duration(z.offsetAt(t)) * time.Second)
}

// toUTC reads a wall time: of two possible readings (a fall-back overlap) it
// takes the first, and a time in a spring-forward gap uses the offset before
// the gap (RFC 5545 §3.3.5).
func (z *vtZone) toUTC(w time.Time) time.Time {
	before := z.offsetAt(w.Add(-14 * time.Hour))
	after := z.offsetAt(w.Add(14 * time.Hour))
	for _, off := range []int{before, after} {
		u := w.Add(-time.Duration(off) * time.Second)
		if z.offsetAt(u) == off {
			return u
		}
	}
	return w.Add(-time.Duration(before) * time.Second)
}

// parseRule parses an RRULE value. UNTIL is returned as written: a UTC
// time when it ends in Z, otherwise a wall-clock time (in time.UTC).
func parseRule(s string) (*rrule.ROption, error) {
	opt, err := rrule.StrToROptionInLocation(s, time.UTC)
	if err != nil {
		return nil, err
	}
	if opt.Count < 0 || opt.Interval < 0 {
		return nil, fmt.Errorf("negative COUNT or INTERVAL")
	}
	return opt, nil
}

// untilIsUTC reports whether an RRULE value has an UNTIL ending in Z.
func untilIsUTC(s string) bool {
	for _, part := range strings.Split(s, ";") {
		k, v, _ := strings.Cut(part, "=")
		if strings.EqualFold(strings.TrimSpace(k), "UNTIL") {
			return strings.HasSuffix(strings.ToUpper(strings.TrimSpace(v)), "Z")
		}
	}
	return false
}

// windowsZones maps common Windows time zone names (Outlook, Exchange) to
// IANA zones, after the CLDR windowsZones table. A VTIMEZONE in the object
// is tried first, so this only matters when it is missing.
var windowsZones = map[string]string{
	"Dateline Standard Time":          "Etc/GMT+12",
	"Hawaiian Standard Time":          "Pacific/Honolulu",
	"Alaskan Standard Time":           "America/Anchorage",
	"Pacific Standard Time":           "America/Los_Angeles",
	"US Mountain Standard Time":       "America/Phoenix",
	"Mountain Standard Time":          "America/Denver",
	"Central America Standard Time":   "America/Guatemala",
	"Central Standard Time":           "America/Chicago",
	"Central Standard Time (Mexico)":  "America/Mexico_City",
	"Canada Central Standard Time":    "America/Regina",
	"SA Pacific Standard Time":        "America/Bogota",
	"Eastern Standard Time":           "America/New_York",
	"US Eastern Standard Time":        "America/Indianapolis",
	"Atlantic Standard Time":          "America/Halifax",
	"Newfoundland Standard Time":      "America/St_Johns",
	"E. South America Standard Time":  "America/Sao_Paulo",
	"Argentina Standard Time":         "America/Buenos_Aires",
	"Greenland Standard Time":         "America/Godthab",
	"Azores Standard Time":            "Atlantic/Azores",
	"UTC":                             "Etc/UTC",
	"GMT Standard Time":               "Europe/London",
	"Greenwich Standard Time":         "Atlantic/Reykjavik",
	"W. Europe Standard Time":         "Europe/Berlin",
	"Central Europe Standard Time":    "Europe/Budapest",
	"Romance Standard Time":           "Europe/Paris",
	"Central European Standard Time":  "Europe/Warsaw",
	"W. Central Africa Standard Time": "Africa/Lagos",
	"GTB Standard Time":               "Europe/Bucharest",
	"E. Europe Standard Time":         "Europe/Chisinau",
	"Egypt Standard Time":             "Africa/Cairo",
	"FLE Standard Time":               "Europe/Kiev",
	"Israel Standard Time":            "Asia/Jerusalem",
	"South Africa Standard Time":      "Africa/Johannesburg",
	"Turkey Standard Time":            "Europe/Istanbul",
	"Arab Standard Time":              "Asia/Riyadh",
	"Russian Standard Time":           "Europe/Moscow",
	"E. Africa Standard Time":         "Africa/Nairobi",
	"Iran Standard Time":              "Asia/Tehran",
	"Arabian Standard Time":           "Asia/Dubai",
	"Afghanistan Standard Time":       "Asia/Kabul",
	"Pakistan Standard Time":          "Asia/Karachi",
	"India Standard Time":             "Asia/Calcutta",
	"Nepal Standard Time":             "Asia/Katmandu",
	"Bangladesh Standard Time":        "Asia/Dhaka",
	"Myanmar Standard Time":           "Asia/Rangoon",
	"SE Asia Standard Time":           "Asia/Bangkok",
	"China Standard Time":             "Asia/Shanghai",
	"Singapore Standard Time":         "Asia/Singapore",
	"W. Australia Standard Time":      "Australia/Perth",
	"Taipei Standard Time":            "Asia/Taipei",
	"Tokyo Standard Time":             "Asia/Tokyo",
	"Korea Standard Time":             "Asia/Seoul",
	"Cen. Australia Standard Time":    "Australia/Adelaide",
	"AUS Central Standard Time":       "Australia/Darwin",
	"E. Australia Standard Time":      "Australia/Brisbane",
	"AUS Eastern Standard Time":       "Australia/Sydney",
	"Tasmania Standard Time":          "Australia/Hobart",
	"New Zealand Standard Time":       "Pacific/Auckland",
	"Tonga Standard Time":             "Pacific/Tongatapu",
}
