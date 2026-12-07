package services

import (
	"strings"
	"time"
)

// ParseZone reads the device's time zone from the output of
// `getprop persist.sys.timezone` (Android, decision 0034). It returns ""
// when the output names no zone Go knows, so the caller keeps the old one.
func ParseZone(getprop string) string {
	name := strings.TrimSpace(getprop)
	if name == "" || name == "Local" || strings.ContainsAny(name, " \t\n") {
		return ""
	}
	if _, err := time.LoadLocation(name); err != nil {
		return ""
	}
	return name
}
