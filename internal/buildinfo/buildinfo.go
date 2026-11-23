// Package buildinfo reports the version of the life and lifed binaries.
package buildinfo

import (
	"fmt"
	"runtime"
	"runtime/debug"
)

// Version is set at release time:
//
//	go build -ldflags "-X life/internal/buildinfo.Version=v0.1.0"
var Version = "dev"

// String returns e.g. "dev (3f2a9c1, modified) go1.26.0 linux/amd64".
func String() string {
	rev, modified := "", false
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				rev = s.Value
			case "vcs.modified":
				modified = s.Value == "true"
			}
		}
	}
	out := Version
	if rev != "" {
		if len(rev) > 7 {
			rev = rev[:7]
		}
		if modified {
			rev += ", modified"
		}
		out += " (" + rev + ")"
	}
	return fmt.Sprintf("%s %s %s/%s", out, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}
