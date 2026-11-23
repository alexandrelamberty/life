// Package core_test enforces the repository rules for core/ (CLAUDE.md,
// spec section 4): no imports of server/, cmd/ or app/, and no cgo (D10).
package core_test

import (
	"os/exec"
	"strings"
	"testing"
)

const module = "life"

var forbidden = []string{module + "/server", module + "/cmd", module + "/app"}

func goList(t *testing.T, args ...string) []string {
	t.Helper()
	cmd := exec.Command("go", append([]string{"list"}, args...)...)
	cmd.Env = append(cmd.Environ(), "CGO_ENABLED=1") // see every cgo file, whatever the host default
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("go list %v: %v\n%s", args, err, ee.Stderr)
		}
		t.Fatalf("go list %v: %v", args, err)
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}

func TestCoreImportsNoOuterLayers(t *testing.T) {
	// One line per core package: its path, then all transitive deps and the
	// direct imports of its tests.
	lines := goList(t, "-f", `{{.ImportPath}} {{join .Deps " "}} {{join .TestImports " "}} {{join .XTestImports " "}}`, "./...")
	checked := 0
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		checked++
		for _, dep := range fields[1:] {
			for _, f := range forbidden {
				if dep == f || strings.HasPrefix(dep, f+"/") {
					t.Errorf("%s depends on %s", fields[0], dep)
				}
			}
			if dep == "github.com/mattn/go-sqlite3" {
				t.Errorf("%s depends on %s; use modernc.org/sqlite (D10)", fields[0], dep)
			}
		}
	}
	if checked < 3 {
		t.Fatalf("only %d core packages listed; is the test running from core/?", checked)
	}
}

func TestCoreHasNoCgo(t *testing.T) {
	lines := goList(t, "-deps", "-f", `{{if not .Standard}}{{if .CgoFiles}}{{.ImportPath}}{{end}}{{end}}`, "./...")
	for _, pkg := range lines {
		if pkg != "" {
			t.Errorf("core depends on cgo package %s (D10)", pkg)
		}
	}
}
