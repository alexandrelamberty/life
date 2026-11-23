package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	cases := []struct {
		name string
		args []string
		code int
		out  string
	}{
		{"version", []string{"version"}, exitOK, "life dev"},
		{"help", nil, exitOK, "Usage:"},
		{"unknown command", []string{"frobnicate"}, exitUsage, ""},
		{"unknown flag", []string{"version", "--nope"}, exitUsage, ""},
		{"extra argument", []string{"version", "x"}, exitUsage, ""},
		{"db flag accepted", []string{"--db", "/tmp/x.db", "version"}, exitOK, "life dev"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			code := run(c.args, &out, &errb)
			if code != c.code {
				t.Fatalf("code = %d, want %d (stderr %q)", code, c.code, errb.String())
			}
			if !strings.Contains(out.String(), c.out) {
				t.Fatalf("stdout = %q, want it to contain %q", out.String(), c.out)
			}
		})
	}
}
