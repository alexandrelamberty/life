package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"life/core/client"
	"life/core/config"
	"life/core/items"
	"life/core/model"
)

var ctx = context.Background()

// clock ticks one second per reading, so every save has its own updated
// value.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() model.Timestamp {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(time.Second)
	return model.Timestamp{Time: c.t}
}

// openClient opens a client on a fresh database in a temporary directory.
func openClient(t *testing.T) *client.Client {
	t.Helper()
	dir := t.TempDir()
	cfg, err := config.Load(config.Options{Getenv: func(string) string { return "" }, GOOS: runtime.GOOS, Root: dir})
	if err != nil {
		t.Fatal(err)
	}
	c, err := client.Open(ctx, cfg, client.Options{Program: "test",
		Now: (&clock{t: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}).now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// withToolsets replaces the registry for one test.
func withToolsets(t *testing.T, sets ...Toolset) {
	t.Helper()
	saved := toolsets
	toolsets = map[string]Toolset{}
	t.Cleanup(func() { toolsets = saved })
	for _, ts := range sets {
		register(ts)
	}
}

type echoIn struct {
	Text string `json:"text" jsonschema:"the text to echo"`
}
type echoOut struct {
	Text string `json:"text"`
}
type memoIn struct {
	Body string `json:"body"`
}
type memoOut struct {
	ID string `json:"id"`
}

var errAmbiguous = &items.AmbiguousError{Ref: "01J", Matches: []*model.Item{
	{ID: "01JAAAAAAAAAAAAAAAAAAAAAAA", Type: model.TypeNote, Title: "One"},
	{ID: "01JBBBBBBBBBBBBBBBBBBBBBBB", Type: model.TypeNote, Title: "Two"},
}}

var (
	echo = NewTool(Tool{Name: "fake_echo", Title: "Echo", Description: "Echo the text.", Access: Read},
		func(_ context.Context, _ *Env, in echoIn) (echoOut, error) {
			if in.Text == "ambiguous" {
				return echoOut{}, errAmbiguous
			}
			return echoOut{Text: in.Text}, nil
		})
	memo = NewTool(Tool{Name: "fake_memo", Title: "New memo", Description: "Save a memo.", Access: Write},
		func(ctx context.Context, env *Env, in memoIn) (memoOut, error) {
			it, slug, err := env.C.NewItem(model.TypeMemo)
			if err != nil {
				return memoOut{}, err
			}
			it.Body = in.Body
			return memoOut{ID: it.ID}, env.C.Items.Save(ctx, it, slug)
		})
	drop = NewTool(Tool{Name: "other_drop", Title: "Drop", Description: "Drop.", Access: Destructive},
		func(context.Context, *Env, echoIn) (echoOut, error) { return echoOut{}, nil })
	fake  = Toolset{Name: "fake", Description: "Test tools.", Tools: []Tool{echo, memo}}
	other = Toolset{Name: "other", Description: "More test tools.", Tools: []Tool{drop}}
)

func names(es []Entry) string {
	var out []string
	for _, e := range es {
		out = append(out, e.Toolset+"/"+e.Name+":"+e.Access)
	}
	return strings.Join(out, " ")
}

func TestTools(t *testing.T) {
	withToolsets(t, other, fake)
	tests := []struct {
		name string
		o    Options
		want string
		err  string
	}{
		{"all by default", Options{}, "fake/fake_echo:read fake/fake_memo:write other/other_drop:destructive", ""},
		{"one toolset", Options{Toolsets: []string{"other"}}, "other/other_drop:destructive", ""},
		{"read only", Options{ReadOnly: true}, "fake/fake_echo:read", ""},
		{"read only, nothing left", Options{Toolsets: []string{"other"}, ReadOnly: true}, "", ""},
		{"unknown toolset", Options{Toolsets: []string{"fake", "tasks"}}, "", `unknown toolset "tasks"; known: [fake other]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Tools(tt.o)
			if tt.err != "" {
				var ue *UnknownToolsetError
				if !errors.As(err, &ue) || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("err %v, want %q", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if names(got) != tt.want {
				t.Errorf("tools %q, want %q", names(got), tt.want)
			}
		})
	}
}

func TestRegisterRejectsDuplicates(t *testing.T) {
	tests := []struct {
		name string
		sets []Toolset
	}{
		{"same toolset name", []Toolset{fake, {Name: "fake"}}},
		{"same tool name", []Toolset{fake, {Name: "copy", Tools: []Tool{echo}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("no panic")
				}
			}()
			withToolsets(t, tt.sets...)
		})
	}
}

// connect serves New(c, o) over in-memory transports and returns the MCP
// client's session.
func connect(t *testing.T, c *client.Client, o Options) *sdk.ClientSession {
	t.Helper()
	s, err := New(c, o)
	if err != nil {
		t.Fatal(err)
	}
	st, ct := sdk.NewInMemoryTransports()
	ss, err := s.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ss.Close() })
	cs, err := sdk.NewClient(&sdk.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// call calls a tool; it fails the test on a protocol error, not on a tool
// error.
func call(t *testing.T, cs *sdk.ClientSession, name string, args any) *sdk.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return res
}

// text is the text content of a result.
func text(res *sdk.CallToolResult) string {
	var b strings.Builder
	for _, ct := range res.Content {
		if tc, ok := ct.(*sdk.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

// decode calls a tool that must succeed and decodes its structured output
// into out.
func decode(t *testing.T, cs *sdk.ClientSession, name string, args any, out any) {
	t.Helper()
	res := call(t, cs, name, args)
	if res.IsError {
		t.Fatalf("%s: %s", name, text(res))
	}
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		t.Fatalf("%s: %v in %s", name, err, b)
	}
}

// fails calls a tool that must fail and returns its message.
func fails(t *testing.T, cs *sdk.ClientSession, name string, args any) string {
	t.Helper()
	res := call(t, cs, name, args)
	if !res.IsError {
		t.Fatalf("%s: no error: %s", name, text(res))
	}
	return text(res)
}

func TestServer(t *testing.T) {
	withToolsets(t, fake, other)
	c := openClient(t)
	writes := 0
	cs := connect(t, c, Options{Toolsets: []string{"fake", "other"}, Version: "test", Wrote: func() { writes++ }})

	if init := cs.InitializeResult(); init.ServerInfo.Name != "life" || init.Instructions != Instructions {
		t.Errorf("server info %+v", init.ServerInfo)
	}

	list, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	hints := map[string]string{}
	for _, tl := range list.Tools {
		a := tl.Annotations
		h := "read"
		if !a.ReadOnlyHint {
			h = "write"
			if a.DestructiveHint != nil && *a.DestructiveHint {
				h = "destructive"
			}
		}
		if a.OpenWorldHint == nil || *a.OpenWorldHint {
			t.Errorf("%s: open world", tl.Name)
		}
		hints[tl.Name] = h
	}
	want := map[string]string{"fake_echo": "read", "fake_memo": "write", "other_drop": "destructive"}
	if len(hints) != len(want) {
		t.Errorf("tools %v, want %v", hints, want)
	}
	for n, h := range want {
		if hints[n] != h {
			t.Errorf("%s: %s, want %s", n, hints[n], h)
		}
	}

	call := func(name string, args map[string]any) *sdk.CallToolResult {
		t.Helper()
		return call(t, cs, name, args)
	}

	t.Run("read tool", func(t *testing.T) {
		res := call("fake_echo", map[string]any{"text": "hello"})
		if res.IsError || res.StructuredContent == nil || !strings.Contains(text(res), `"hello"`) {
			t.Errorf("result %+v %s", res, text(res))
		}
		if writes != 0 {
			t.Errorf("Wrote called %d times after a read", writes)
		}
	})

	t.Run("invalid input", func(t *testing.T) {
		res := call("fake_echo", map[string]any{"text": 3})
		if !res.IsError {
			t.Errorf("no error: %s", text(res))
		}
	})

	t.Run("ambiguous reference", func(t *testing.T) {
		res := call("fake_echo", map[string]any{"text": "ambiguous"})
		got := text(res)
		if !res.IsError || !strings.Contains(got, "use the full ID") || !strings.Contains(got, "01JBBBBBBBBBBBBBBBBBBBBBBB  note  Two") {
			t.Errorf("result %q", got)
		}
	})

	t.Run("write tool writes its outbox row", func(t *testing.T) {
		before, err := c.OutboxSeq(ctx)
		if err != nil {
			t.Fatal(err)
		}
		res := call("fake_memo", map[string]any{"body": "from the assistant"})
		if res.IsError {
			t.Fatal(text(res))
		}
		after, _ := c.OutboxSeq(ctx)
		if after <= before {
			t.Errorf("outbox seq %d, was %d", after, before)
		}
		if writes != 1 {
			t.Errorf("Wrote called %d times, want 1", writes)
		}
	})
}

func TestServerReadOnly(t *testing.T) {
	withToolsets(t, fake)
	cs := connect(t, openClient(t), Options{ReadOnly: true})
	res, err := cs.CallTool(ctx, &sdk.CallToolParams{Name: "fake_memo", Arguments: map[string]any{"body": "x"}})
	if err == nil && !res.IsError {
		t.Error("a write tool ran in read-only mode")
	}
}

func TestNewUnknownToolset(t *testing.T) {
	withToolsets(t, fake)
	if _, err := New(openClient(t), Options{Toolsets: []string{"nope"}}); err == nil {
		t.Error("no error")
	}
}

func TestSharedToolOfferedOnce(t *testing.T) {
	shared := echo
	shared.Name, shared.Shared = "shared_echo", true
	withToolsets(t, Toolset{Name: "a", Tools: []Tool{shared}}, Toolset{Name: "b", Tools: []Tool{drop, shared}})
	tests := []struct {
		toolsets []string
		want     string
	}{
		{nil, "a/shared_echo:read b/other_drop:destructive"},
		{[]string{"b"}, "b/other_drop:destructive b/shared_echo:read"},
	}
	for _, tt := range tests {
		got, err := Tools(Options{Toolsets: tt.toolsets})
		if err != nil {
			t.Fatal(err)
		}
		if names(got) != tt.want {
			t.Errorf("%v: %s, want %s", tt.toolsets, names(got), tt.want)
		}
	}
	if _, err := New(openClient(t), Options{}); err != nil {
		t.Fatal(err)
	}
}
