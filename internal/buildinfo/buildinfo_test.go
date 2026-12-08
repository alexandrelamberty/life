package buildinfo

import (
	"runtime"
	"runtime/debug"
	"testing"
)

func TestRead(t *testing.T) {
	bi := &debug.BuildInfo{
		Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: "3f2a9c1d0e5b"},
			{Key: "vcs.modified", Value: "true"},
			{Key: "vcs.time", Value: "2026-12-08T09:00:00Z"},
		},
		Deps: []*debug.Module{
			{Path: "github.com/wailsapp/wails/v3", Version: "v3.0.0"},
			{Path: "example.org/old", Version: "v1.0.0", Replace: &debug.Module{Path: "example.org/new", Version: "v1.1.0"}},
		},
	}
	in := read(bi)
	if in.Revision != "3f2a9c1" || !in.Modified || in.Time != "2026-12-08T09:00:00Z" || in.Version != Version {
		t.Fatalf("%+v", in)
	}
	if in.Module("github.com/wailsapp/wails/v3") != "v3.0.0" || in.Module("example.org/new") != "v1.1.0" || in.Module("x") != "" {
		t.Errorf("modules: %v", in.deps)
	}
	want := Version + " (3f2a9c1, modified) " + runtime.Version() + " " + runtime.GOOS + "/" + runtime.GOARCH
	if in.String() != want {
		t.Errorf("String() = %q, want %q", in.String(), want)
	}

	none := read(nil)
	if none.Revision != "" || none.String() != Version+" "+runtime.Version()+" "+runtime.GOOS+"/"+runtime.GOARCH {
		t.Errorf("without build info: %q", none.String())
	}
}
