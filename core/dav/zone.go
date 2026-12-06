package dav

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// LocalZone finds the IANA name of the local time zone, for times typed
// without one: the configured name if set, else $TZ, else the target of
// /etc/localtime, else /etc/timezone. It returns "" when none is a zone Go
// can load: new times are then written floating, and the caller should say
// so (decision 0026). Apps pass the platform's zone name as configured.
func LocalZone(configured string) string {
	return localZone(configured, os.Getenv("TZ"), "/etc/localtime", "/etc/timezone")
}

func localZone(configured, env, localtime, timezone string) string {
	ok := func(name string) bool {
		if name == "" || name == "Local" {
			return false
		}
		_, err := time.LoadLocation(name)
		return err == nil
	}
	if ok(configured) {
		return configured
	}
	if env = strings.TrimPrefix(env, ":"); ok(env) {
		return env
	}
	if target, err := filepath.EvalSymlinks(localtime); err == nil {
		if i := strings.Index(target, "zoneinfo/"); i >= 0 {
			if name := target[i+len("zoneinfo/"):]; ok(name) {
				return name
			}
		}
	}
	if b, err := os.ReadFile(timezone); err == nil {
		if name := strings.TrimSpace(string(b)); ok(name) {
			return name
		}
	}
	return ""
}
