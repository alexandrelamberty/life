// Package buildinfo reports the version of the life, lifed and app binaries.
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

// Info describes the running binary.
type Info struct {
	Version  string // Version
	Revision string // the commit it was built from, 7 characters; "" = unknown
	Modified bool   // built with uncommitted changes
	Time     string // the commit's time, RFC 3339; "" = unknown
	Go       string // e.g. go1.26.0
	OS, Arch string
	deps     map[string]string
}

// Read returns the running binary's build information.
func Read() Info {
	bi, _ := debug.ReadBuildInfo()
	return read(bi)
}

func read(bi *debug.BuildInfo) Info {
	in := Info{Version: Version, Go: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH, deps: map[string]string{}}
	if bi == nil {
		return in
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			in.Revision = s.Value
			if len(in.Revision) > 7 {
				in.Revision = in.Revision[:7]
			}
		case "vcs.modified":
			in.Modified = s.Value == "true"
		case "vcs.time":
			in.Time = s.Value
		}
	}
	for _, d := range bi.Deps {
		if d.Replace != nil {
			d = d.Replace
		}
		in.deps[d.Path] = d.Version
	}
	return in
}

// Module is the version of a module built into the binary ("" = none).
func (in Info) Module(path string) string { return in.deps[path] }

// String returns e.g. "dev (3f2a9c1, modified) go1.26.0 linux/amd64".
func (in Info) String() string {
	out := in.Version
	if in.Revision != "" {
		rev := in.Revision
		if in.Modified {
			rev += ", modified"
		}
		out += " (" + rev + ")"
	}
	return fmt.Sprintf("%s %s %s/%s", out, in.Go, in.OS, in.Arch)
}

// String returns Read().String().
func String() string { return Read().String() }
