// Package bookmarks reads and writes browser bookmarks (decision 0113):
// Firefox's places.sqlite, the Bookmarks file of the Chromium family
// (Chrome, Chromium, Brave, Edge, Vivaldi) and the Netscape HTML every
// browser exports. It finds browser profiles, knows the default browser,
// and turns bookmarks into bookmark items.
package bookmarks

import (
	"strings"
	"time"
)

// The root folders of a browser, by the one name they get in every browser
// and language: a bookmark's category starts with one of them (decision
// 0113).
const (
	RootToolbar = "Toolbar" // Firefox's Bookmarks Toolbar, Chromium's Bookmarks bar
	RootMenu    = "Menu"    // Firefox's Bookmarks Menu
	RootOther   = "Other"   // Firefox's Other Bookmarks, Chromium's Other bookmarks
	RootMobile  = "Mobile"  // Mobile Bookmarks in both
)

// Roots lists the browser roots in the order browsers show them.
var Roots = []string{RootToolbar, RootMenu, RootOther, RootMobile}

// RootOf returns the browser root category is under, by its first level
// (case ignored), as Roots spells it; "" when it is under none.
func RootOf(category string) string {
	first, _, _ := strings.Cut(category, " / ")
	first = strings.TrimSpace(first)
	for _, r := range Roots {
		if strings.EqualFold(first, r) {
			return r
		}
	}
	return ""
}

// Bookmark is one bookmark as a browser keeps it.
type Bookmark struct {
	Title       string
	URL         string
	Folder      []string // root first, e.g. [Toolbar Dev Go]; empty when the source has none
	Tags        []string // Firefox tags, an HTML file's TAGS
	Description string   // an HTML file's <DD>
	Added       time.Time
	Modified    time.Time
}

// fromMicros turns Firefox's microseconds since 1970 into a time; 0 is none.
func fromMicros(us int64) time.Time {
	if us <= 0 {
		return time.Time{}
	}
	return time.UnixMicro(us).UTC()
}

// webkitEpoch is Chromium's time zero, 1601-01-01, in microseconds before
// 1970.
const webkitEpoch = 11644473600000000

// fromWebkit turns Chromium's microseconds since 1601 into a time; 0 is none.
func fromWebkit(us int64) time.Time {
	if us <= webkitEpoch {
		return time.Time{}
	}
	return time.UnixMicro(us - webkitEpoch).UTC()
}

// folderName is a folder's name as a category level: a "/" would start a
// new level, so it becomes "-"; spaces are tidied.
func folderName(s string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(s, "/", "-")), " ")
}

// skipped reports whether a URL is not a bookmark of its own: Firefox's
// place: queries (smart folders) and empty ones.
func skipped(url string) bool {
	return url == "" || strings.HasPrefix(url, "place:")
}
