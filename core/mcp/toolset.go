package mcp

import (
	"context"
	"fmt"
	"slices"
	"sort"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Access says what a tool does to the data.
type Access int

const (
	Read        Access = iota // changes nothing
	Write                     // adds or changes data; nothing is lost
	Destructive               // may remove data (archive, delete)
)

func (a Access) String() string {
	switch a {
	case Read:
		return "read"
	case Write:
		return "write"
	}
	return "destructive"
}

// Tool is one MCP tool, defined once and bound to a client when a server is
// built.
type Tool struct {
	Name        string // snake_case, unique over every toolset
	Title       string
	Description string
	Access      Access
	Idempotent  bool // calling it again with the same input changes nothing more
	// Shared marks a tool several toolsets offer (notebooks_list): a server
	// offers it once, when any of them is selected.
	Shared bool
	add    func(s *sdk.Server, t *sdk.Tool, env *Env)
}

// NewTool defines a tool whose input and output are Go types: the SDK
// infers their JSON schemas (descriptions from `jsonschema` tags) and
// validates the input. An error from h becomes a tool error the model reads.
func NewTool[In, Out any](t Tool, h func(ctx context.Context, env *Env, in In) (Out, error)) Tool {
	t.add = func(s *sdk.Server, st *sdk.Tool, env *Env) {
		sdk.AddTool(s, st, func(ctx context.Context, _ *sdk.CallToolRequest, in In) (*sdk.CallToolResult, Out, error) {
			if t.Access != Read {
				env.writing.Lock()
				defer env.writing.Unlock()
			}
			out, err := h(ctx, env, in)
			if err != nil {
				var zero Out
				return nil, zero, toolError(err)
			}
			if t.Access != Read {
				env.wrote()
			}
			return nil, out, nil
		})
	}
	return t
}

func (t Tool) sdkTool() *sdk.Tool {
	ann := &sdk.ToolAnnotations{
		Title:          t.Title,
		ReadOnlyHint:   t.Access == Read,
		IdempotentHint: t.Idempotent || t.Access == Read,
		OpenWorldHint:  ptr(false), // the user's own database
	}
	if t.Access != Read {
		ann.DestructiveHint = ptr(t.Access == Destructive)
	}
	return &sdk.Tool{Name: t.Name, Title: t.Title, Description: t.Description, Annotations: ann}
}

func ptr[T any](v T) *T { return &v }

// Toolset is the tools of one domain (notes, articles, later tasks,
// calendar…). A toolset registers itself from its own file, so a new domain
// is a new file.
type Toolset struct {
	Name        string
	Description string
	Tools       []Tool
}

var toolsets = map[string]Toolset{}

// register adds a toolset; called from init.
func register(ts Toolset) {
	if _, dup := toolsets[ts.Name]; dup {
		panic("mcp: toolset registered twice: " + ts.Name)
	}
	for _, t := range ts.Tools {
		for _, other := range toolsets {
			if slices.ContainsFunc(other.Tools, func(o Tool) bool { return o.Name == t.Name && !(o.Shared && t.Shared) }) {
				panic(fmt.Sprintf("mcp: tool %s in toolsets %s and %s", t.Name, other.Name, ts.Name))
			}
		}
	}
	toolsets[ts.Name] = ts
}

// Toolsets lists every toolset, by name.
func Toolsets() []Toolset {
	out := make([]Toolset, 0, len(toolsets))
	for _, ts := range toolsets {
		out = append(out, ts)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// UnknownToolsetError names a toolset that does not exist.
type UnknownToolsetError struct {
	Name  string
	Known []string
}

func (e *UnknownToolsetError) Error() string {
	return fmt.Sprintf("mcp: unknown toolset %q; known: %v", e.Name, e.Known)
}

// selected returns the toolsets o asks for, in name order.
func selected(o Options) ([]Toolset, error) {
	all := Toolsets()
	if len(o.Toolsets) == 0 {
		return all, nil
	}
	var known []string
	for _, ts := range all {
		known = append(known, ts.Name)
	}
	var out []Toolset
	for _, ts := range all {
		if slices.Contains(o.Toolsets, ts.Name) {
			out = append(out, ts)
		}
	}
	for _, name := range o.Toolsets {
		if !slices.Contains(known, name) {
			return nil, &UnknownToolsetError{Name: name, Known: known}
		}
	}
	return out, nil
}

// Entry is one tool a server offers, with its toolset.
type Entry struct {
	Toolset string `json:"toolset"`
	Tool    Tool   `json:"-"`
	Name    string `json:"name"`
	Access  string `json:"access"`
	Title   string `json:"title"`
}

// Tools lists the tools a server built with o offers, in toolset then
// definition order: what `life mcp tools` prints.
func Tools(o Options) ([]Entry, error) {
	sets, err := selected(o)
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	seen := map[string]bool{}
	for _, ts := range sets {
		for _, t := range ts.Tools {
			if (o.ReadOnly && t.Access != Read) || seen[t.Name] {
				continue
			}
			seen[t.Name] = true
			out = append(out, Entry{Toolset: ts.Name, Tool: t, Name: t.Name, Access: t.Access.String(), Title: t.Title})
		}
	}
	return out, nil
}
