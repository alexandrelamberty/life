package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"life/core/dav"
	"life/core/davdoc"
	"life/core/model"
)

func (e *env) taskCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "task",
		Aliases: []string{"tasks", "todo"},
		Short:   "Tasks: add, list, done, show, edit, rm",
		Args:    noArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(e.taskAddCmd(), e.taskListCmd(), e.taskDoneCmd(), e.davShowCmd(davdoc.Task),
		e.davEditCmd(davdoc.Task), e.davRmCmd(davdoc.Task))
	return cmd
}

func (e *env) taskAddCmd() *cobra.Command {
	var due, start, project, list string
	var categories []string
	var priority int
	var edit bool
	cmd := &cobra.Command{
		Use:   "add <summary>",
		Short: `Add a task: life task add "Call bank" --due fri --priority 1`,
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			summary := strings.TrimSpace(strings.Join(args, " "))
			if summary == "" && !edit {
				return usagef("usage: life task add <summary> (or --edit)")
			}
			if cmd.Flags().Changed("priority") && (priority < 1 || priority > 9) {
				return &model.ValidationError{Field: "priority", Msg: fmt.Sprintf("%d: want 1 (highest) to 9 (lowest)", priority)}
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			var f davdoc.Fields
			if summary != "" {
				f.Summary = &summary
			}
			if cmd.Flags().Changed("priority") {
				f.Priority = &priority
			}
			f.Categories = categories
			for name, v := range map[string]struct {
				in  string
				out **davdoc.When
			}{"due": {due, &f.Due}, "start": {start, &f.Start}} {
				if v.in == "" {
					continue
				}
				w, err := e.parseWhen(a, name, v.in)
				if err != nil {
					return err
				}
				*v.out = &w
			}
			if project != "" {
				p, err := e.resolve(ctx, a, model.TypeProject, project)
				if err != nil {
					return fmt.Errorf("--project: %w", err)
				}
				f.Project = &p.ID
			}
			if body, ok, err := e.readBody(); err != nil {
				return err
			} else if ok {
				f.Body = body
			}
			return e.saveNew(ctx, a, davdoc.Task, list, f, edit)
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&due, "due", "", "due date: fri, tomorrow 17:00, 2026-12-24, +3d")
	fl.StringVar(&start, "start", "", "start date")
	fl.IntVar(&priority, "priority", 0, "1 (highest) to 9 (lowest)")
	fl.StringVar(&project, "project", "", "project ref: the task gets the category project:<id>")
	fl.StringArrayVar(&categories, "category", nil, "category (repeatable)")
	fl.StringVar(&list, "list", "", "task list (calendar) slug (default: life collections default, or the only one)")
	fl.BoolVar(&edit, "edit", false, "open the new task in the editor before saving")
	e.completeCollections(cmd, "list", model.KindCalendar)
	cmd.RegisterFlagCompletionFunc("project", e.completeRefs(model.TypeProject))
	return cmd
}

func (e *env) taskListCmd() *cobra.Command {
	var today, overdue, all bool
	var project string
	var lists []string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "Open tasks by due date (--today, --overdue, --all)",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			n := 0
			show := "open"
			for v, s := range map[string]bool{"today": today, "overdue": overdue, "all": all} {
				if s {
					n++
					show = v
				}
			}
			if n > 1 {
				return usagef("--today, --overdue and --all cannot be combined")
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			if err := e.checkCollections(ctx, a, model.KindCalendar, lists); err != nil {
				return err
			}
			f := dav.TaskFilter{Show: show, Lists: lists}
			if project != "" {
				p, err := e.resolve(ctx, a, model.TypeProject, project)
				if err != nil {
					return fmt.Errorf("--project: %w", err)
				}
				f.Project = p.ID
			}
			return e.listTasks(ctx, a, f)
		},
	}
	fl := cmd.Flags()
	fl.BoolVar(&today, "today", false, "open tasks due today or earlier")
	fl.BoolVar(&overdue, "overdue", false, "open tasks past their due date")
	fl.BoolVar(&all, "all", false, "also completed and cancelled tasks")
	fl.StringVar(&project, "project", "", "only tasks of this project")
	fl.StringArrayVar(&lists, "list", nil, "only this task list (repeatable)")
	e.completeCollections(cmd, "list", model.KindCalendar)
	cmd.RegisterFlagCompletionFunc("project", e.completeRefs(model.TypeProject))
	return cmd
}

// taskJSON is a task in `life task list --json` (docs/setup.md).
type taskJSON struct {
	ID        string  `json:"id"`
	List      string  `json:"list"`
	Summary   string  `json:"summary"`
	Status    string  `json:"status"`
	Priority  *int    `json:"priority"`
	Due       *string `json:"due"`
	Completed *string `json:"completed"`
	Project   *string `json:"project"`
}

func (e *env) listTasks(ctx context.Context, a *app, f dav.TaskFilter) error {
	ts, err := a.dav.Tasks(ctx, f)
	if err != nil {
		return err
	}
	if e.format == "json" {
		out := make([]taskJSON, 0, len(ts))
		for _, t := range ts {
			j := taskJSON{ID: t.ID, List: t.List, Summary: t.Summary, Status: strings.ToLower(t.Status), Priority: t.Priority}
			if t.Due != nil {
				s := e.dueText(a, t, time.RFC3339)
				j.Due = &s
			}
			if t.Completed != nil {
				s := t.Completed.UTC().Format(time.RFC3339)
				j.Completed = &s
			}
			if t.Project != "" {
				j.Project = &t.Project
			}
			out = append(out, j)
		}
		return writeJSON(e.stdout, out)
	}
	if len(ts) == 0 && e.format != "plain" {
		fmt.Fprintln(e.stderr, "no tasks")
		return nil
	}
	now := a.dav.Now()
	tb := e.newTable("ID", "DUE", "P", "SUMMARY", "LIST", "STATUS")
	for _, t := range ts {
		id, summary := shortID(t.ID), truncate(t.Summary, 50)
		if tb.plain {
			id, summary = t.ID, t.Summary
		}
		due := ""
		if t.Due != nil {
			due = e.dueText(a, t, a.cfg.Config.DateFormat+" 15:04")
			if !t.Done() && t.Due.Before(now) && (!t.DueDate || t.Due.Before(e.today(a))) && !tb.plain {
				due += " !"
			}
		}
		p := ""
		if t.Priority != nil && *t.Priority > 0 {
			p = strconv.Itoa(*t.Priority)
		}
		tb.row(id, due, p, summary, t.List, strings.ToLower(t.Status))
	}
	tb.flush()
	return nil
}

// dueText formats a due date: a date alone, or a time in the local zone.
func (e *env) dueText(a *app, t dav.Task, timeLayout string) string {
	if t.DueDate {
		if timeLayout == time.RFC3339 {
			return t.Due.Format(time.DateOnly)
		}
		return t.Due.Format(a.cfg.Config.DateFormat)
	}
	return t.Due.In(a.dav.Location()).Format(timeLayout)
}

func (e *env) taskDoneCmd() *cobra.Command {
	return &cobra.Command{
		Use:               "done <ref>",
		Short:             "Mark a task completed (a recurring task: the whole series)",
		Args:              exactArgs(1, "<ref>"),
		ValidArgsFunction: e.completeDav(davdoc.Task),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			o, err := e.resolveDav(ctx, a, davdoc.Task, args[0])
			if err != nil {
				return err
			}
			recurring, err := a.dav.Done(ctx, o)
			if err != nil {
				return err
			}
			if recurring {
				fmt.Fprintln(e.stderr, "life: warning: this task repeats; the whole series is now completed (completing one occurrence is a later feature)")
			}
			return e.reportDav(ctx, a, "completed", o)
		},
	}
}

// projectTasksCmd is `life project tasks <ref>`.
func (e *env) projectTasksCmd() *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:               "tasks <ref>",
		Short:             "Tasks of a project (category project:<id>)",
		Args:              exactArgs(1, "<ref>"),
		ValidArgsFunction: e.completeRefs(model.TypeProject),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			p, err := e.resolve(ctx, a, model.TypeProject, args[0])
			if err != nil {
				return err
			}
			f := dav.TaskFilter{Project: p.ID}
			if all {
				f.Show = "all"
			}
			return e.listTasks(ctx, a, f)
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "also completed and cancelled tasks")
	return cmd
}
