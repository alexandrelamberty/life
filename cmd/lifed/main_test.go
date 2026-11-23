package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"life/core/store"
)

func lifed(t *testing.T, vars map[string]string, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(context.Background(), args, &out, &errb, func(k string) string { return vars[k] })
	return out.String(), errb.String(), code
}

var epochRe = regexp.MustCompile(`epoch ([0-9A-Z]{26})`)

func TestMigrateCreatesAndKeepsEpoch(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "nested", "data")
	vars := map[string]string{"LIFED_DATA_DIR": dataDir, "LIFED_CONFIG": filepath.Join(t.TempDir(), "none.toml")}
	// LIFED_CONFIG points at a missing file: it was asked for, so it must exist.
	if _, errOut, code := lifed(t, vars, "migrate"); code != 1 || !strings.Contains(errOut, "none.toml") {
		t.Fatalf("missing LIFED_CONFIG: code=%d err=%q", code, errOut)
	}

	cfg := filepath.Join(t.TempDir(), "lifed.toml")
	if err := os.WriteFile(cfg, []byte("log_level = \"warn\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	vars["LIFED_CONFIG"] = cfg
	out1, errOut, code := lifed(t, vars, "migrate")
	if code != 0 {
		t.Fatalf("migrate: code=%d err=%s", code, errOut)
	}
	if !strings.Contains(out1, fmt.Sprintf("schema version %d", store.LatestVersion(store.RoleServer))) {
		t.Fatalf("output: %q", out1)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "lifed.db")); err != nil {
		t.Fatal(err)
	}
	out2, _, code := lifed(t, vars, "migrate", "--config", cfg)
	if code != 0 {
		t.Fatal("second migrate failed")
	}
	e1, e2 := epochRe.FindStringSubmatch(out1), epochRe.FindStringSubmatch(out2)
	if e1 == nil || e2 == nil || e1[1] != e2[1] {
		t.Fatalf("epoch changed or missing: %q / %q", out1, out2)
	}
}

func TestMigrateRejectsBadConfig(t *testing.T) {
	_, errOut, code := lifed(t, map[string]string{"LIFED_DATA_DIR": t.TempDir(), "LIFED_LISTEN": "0.0.0.0:5232"},
		"migrate", "--config", filepath.Join(t.TempDir(), "absent.toml"))
	if code != 1 || errOut == "" {
		t.Fatalf("code=%d err=%q", code, errOut)
	}
}

func TestVersionAndUsage(t *testing.T) {
	out, _, code := lifed(t, nil, "version")
	if code != 0 || !strings.HasPrefix(out, "lifed dev") {
		t.Fatalf("version: code=%d out=%q", code, out)
	}
	if _, _, code := lifed(t, nil, "nope"); code != 1 {
		t.Fatalf("unknown command: code=%d", code)
	}
}
