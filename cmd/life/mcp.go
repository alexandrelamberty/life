package main

import (
	"io"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"life/core/config"
	"life/core/mcp"
	"life/internal/buildinfo"
)

// mcpCommand is `life mcp`: the MCP server on stdin/stdout (decision 0044).
func (e *env) mcpCommand() *cobra.Command {
	var toolsets []string
	var readOnly bool
	opts := func(cfg *config.Loaded, cmd *cobra.Command) mcp.Options {
		o := mcp.Options{Toolsets: cfg.Config.MCP.Toolsets, ReadOnly: cfg.Config.MCP.ReadOnly, Version: buildinfo.String()}
		if cmd.Flags().Changed("toolsets") {
			o.Toolsets = toolsets
		}
		o.ReadOnly = o.ReadOnly || readOnly
		return o
	}
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Serve the MCP tools on stdin/stdout for an AI assistant",
		Long: `Serve Life Suite's MCP tools on stdin and stdout, for an AI assistant
such as Claude Code ("claude mcp add life -- life mcp").

The tools work on the local database, offline, like the other commands; what
they change syncs like any other change. [mcp] in config.toml chooses the
toolsets and read-only mode; the flags override it. "life mcp tools" lists
the tools a server would offer.`,
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			in, out := e.stdin, e.stdout
			e.stdout = e.stderr // stdout carries the protocol only
			a, err := e.open(cmd.Context())
			if err != nil {
				return err
			}
			s, err := mcp.New(a.c, opts(a.cfg, cmd))
			if err != nil {
				return usageError{err}
			}
			return s.Run(cmd.Context(), &sdk.IOTransport{Reader: io.NopCloser(in), Writer: nopWriteCloser{out}})
		},
	}
	cmd.PersistentFlags().StringSliceVar(&toolsets, "toolsets", nil, "toolsets to offer, comma-separated (default [mcp] toolsets, else all)")
	cmd.PersistentFlags().BoolVar(&readOnly, "read-only", false, "offer only the tools that change nothing")

	cmd.AddCommand(&cobra.Command{
		Use:   "tools",
		Short: "List the MCP tools that \"life mcp\" offers",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := e.loadConfig()
			if err != nil {
				return err
			}
			tools, err := mcp.Tools(opts(cfg, cmd))
			if err != nil {
				return usageError{err}
			}
			if e.format == "json" {
				return writeJSON(e.stdout, tools)
			}
			tb := e.newTable("TOOLSET", "TOOL", "ACCESS", "TITLE")
			for _, t := range tools {
				tb.row(t.Toolset, t.Name, t.Access, t.Title)
			}
			tb.flush()
			return nil
		},
	})
	return cmd
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }
