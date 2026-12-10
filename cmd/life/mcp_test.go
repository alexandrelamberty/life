package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPTools(t *testing.T) {
	c := newCLI(t)
	if out := c.ok("mcp", "tools"); !strings.HasPrefix(out, "TOOLSET") || !strings.Contains(out, "note_update") || !strings.Contains(out, "article_set_status") {
		t.Errorf("mcp tools: %q", out)
	}
	var tools []struct{ Toolset, Name, Access string }
	if err := json.Unmarshal([]byte(c.ok("mcp", "tools", "--json", "--read-only", "--toolsets", "notes")), &tools); err != nil {
		t.Fatal(err)
	}
	for _, tl := range tools {
		if tl.Access != "read" || tl.Toolset != "notes" {
			t.Errorf("read-only notes: %+v", tl)
		}
	}
	if len(tools) == 0 {
		t.Error("no tools")
	}
	if errOut := c.fails(exitUsage, "mcp", "tools", "--toolsets", "nope"); !strings.Contains(errOut, `unknown toolset "nope"`) {
		t.Errorf("stderr %q", errOut)
	}
	cfg := filepath.Join(c.vars["XDG_CONFIG_HOME"], "life", "config.toml")
	if err := os.MkdirAll(filepath.Dir(cfg), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte("[mcp]\ntoolsets = [\"nope\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.fails(exitUsage, "mcp", "tools")
	c.fails(exitUsage, "mcp")
}

// TestMCPStdio speaks the protocol on stdin and reads stdout: only JSON-RPC
// messages may appear there.
func TestMCPStdio(t *testing.T) {
	c := newCLI(t)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	var errb bytes.Buffer
	e := &env{stdin: inR, stdout: outW, stderr: &errb, getenv: func(k string) string { return c.vars[k] }}
	done := make(chan int)
	go func() { code := e.run([]string{"mcp"}); outW.Close(); done <- code }()

	lines := bufio.NewScanner(outR)
	lines.Buffer(nil, 4<<20) // tools/list of every toolset is one long line
	ask := func(req string) map[string]any {
		t.Helper()
		if _, err := io.WriteString(inW, req+"\n"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(req, `"id"`) {
			if !lines.Scan() {
				t.Fatalf("no answer to %s: %v %s", req, lines.Err(), errb.String())
			}
			var msg map[string]any
			if err := json.Unmarshal(lines.Bytes(), &msg); err != nil {
				t.Fatalf("not JSON on stdout: %q", lines.Text())
			}
			return msg
		}
		return nil
	}
	init := ask(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	res, _ := init["result"].(map[string]any)
	if info, _ := res["serverInfo"].(map[string]any); info["name"] != "life" {
		t.Errorf("initialize: %v", init)
	}
	ask(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if list := ask(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`); list["result"] == nil {
		t.Errorf("tools/list: %v", list)
	}
	created := ask(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"note_create","arguments":{"title":"From the assistant","tags":["mcp"]}}}`)
	if res, _ := created["result"].(map[string]any); res == nil || res["isError"] == true {
		t.Errorf("note_create: %v", created)
	}
	inW.Close()
	if code := <-done; code != exitOK {
		t.Errorf("exit %d: %s", code, errb.String())
	}
	if lines.Scan() {
		t.Errorf("more on stdout: %q", lines.Text())
	}
	if out := c.ok("note", "list", "--tag", "mcp"); !strings.Contains(out, "From the assistant") {
		t.Errorf("note list: %q", out)
	}
}
