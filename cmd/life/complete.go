package main

import (
	"github.com/spf13/cobra"

	"life/core/model"
	"life/core/store"
)

// Dynamic shell completion from the local database (section 11, "Shell
// integration"). Errors give no suggestions rather than failing.

type completeFunc = func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective)

// completeRefs suggests item IDs, with titles as descriptions, for the first
// argument.
func (e *env) completeRefs(t model.ItemType) completeFunc {
	return func(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		a, err := e.open(cmd.Context())
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		list, err := a.db.Items(cmd.Context(), store.ItemFilter{Type: t, Archived: store.ArchivedInclude, Limit: 500})
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		out := make([]string, 0, len(list))
		for _, it := range list {
			out = append(out, it.ID+"\t"+truncate(it.DisplayTitle(), 60))
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}

func (e *env) completeTags(cmd *cobra.Command) {
	cmd.RegisterFlagCompletionFunc("tag", func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		a, err := e.open(cmd.Context())
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		tags, err := a.db.Tags(cmd.Context())
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		out := make([]string, 0, len(tags))
		for _, t := range tags {
			out = append(out, t.Tag)
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	})
}

func (e *env) completeNotebooks(cmd *cobra.Command, flag string) {
	cmd.RegisterFlagCompletionFunc(flag, func(cmd *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
		return e.notebookSlugs(cmd), cobra.ShellCompDirectiveNoFileComp
	})
}

func (e *env) notebookSlugs(cmd *cobra.Command) []string {
	a, err := e.open(cmd.Context())
	if err != nil {
		return nil
	}
	cs, err := a.db.Collections(cmd.Context(), model.KindNotebook)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Slug+"\t"+c.DisplayName)
	}
	return out
}
