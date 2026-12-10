package mcp

import "life/core/model"

// The memos toolset: short captures, a body without a title of their own
// (the first line shows as the title), optionally with a due date.

var memoKind = itemKind{Type: model.TypeMemo, One: "memo", Many: "memos",
	Fields: "due (YYYY-MM-DD)"}

func init() {
	register(Toolset{
		Name:        "memos",
		Description: "Memos: short captures in Markdown; the first line is the title; an optional due date.",
		Tools: []Tool{
			listTool[listCommon](memoKind, "Filter by notebook, tags, text of the first line or archive state.", nil),
			searchTool(memoKind),
			getTool(memoKind),
			createTool(memoKind, nil),
			updateTool(memoKind),
			archiveTool(memoKind),
			notebooksTool,
			tagsTool,
		},
	})
}
