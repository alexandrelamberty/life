package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"life/core/dav"
	"life/core/davdoc"
	"life/core/model"
)

// The tasks toolset: VTODOs in calendars (task lists), with a due date,
// priority, status, categories, a parent task and a project (spec section
// 11).

var taskKind = davKind{Kind: davdoc.Task, One: "task", Many: "tasks",
	Fields: "summary, due and start (date or time), status (needs-action, in-process, completed or cancelled), " +
		"priority (1 highest to 9 lowest; null = none), percent (0 to 100), categories (list), " +
		"parent (the parent task: its ID, UID or summary), project (a project: its ID or title)"}

type tasksListInput struct {
	Show     string   `json:"show,omitempty" jsonschema:"open (default: not completed or cancelled), today (open and due by the end of today), overdue or all"`
	Lists    []string `json:"lists,omitempty" jsonschema:"only these task lists (calendar slugs)"`
	Project  string   `json:"project,omitempty" jsonschema:"only the tasks of this project: its ID or title"`
	Category string   `json:"category,omitempty" jsonschema:"only tasks with this category (exact)"`
	Limit    int      `json:"limit,omitempty" jsonschema:"at most this many tasks; default 50, at most 200"`
}

type taskEntry struct {
	ID        string `json:"id"`
	List      string `json:"list" jsonschema:"calendar slug"`
	Summary   string `json:"summary"`
	Status    string `json:"status"`
	Priority  int    `json:"priority,omitempty"`
	Due       string `json:"due,omitempty" jsonschema:"YYYY-MM-DD, or YYYY-MM-DD HH:MM in the user's time zone"`
	Overdue   bool   `json:"overdue,omitempty"`
	Completed string `json:"completed,omitempty"`
	Project   string `json:"project,omitempty" jsonschema:"project ID"`
}

type tasksOutput struct {
	Tasks []taskEntry `json:"tasks" jsonschema:"by due date (none last), then priority"`
	More  bool        `json:"more" jsonschema:"more tasks match than the limit allowed"`
	Now   string      `json:"now" jsonschema:"the user's current local time, for reading due dates"`
}

// projectID resolves a project ref (ID or title) to its ID.
func projectID(ctx context.Context, env *Env, ref string) (string, error) {
	p, err := env.C.Items.Resolve(ctx, model.TypeProject, ref)
	if err != nil {
		return "", fmt.Errorf("project: %w", err)
	}
	return p.ID, nil
}

var tasksListTool = NewTool(Tool{Name: "tasks_list", Title: "List tasks", Access: Read,
	Description: "List tasks by due date, then priority: open ones by default, or due today, overdue, or all. Filter by task list, project or category."},
	func(ctx context.Context, env *Env, in tasksListInput) (tasksOutput, error) {
		n, err := limit(in.Limit)
		if err != nil {
			return tasksOutput{}, err
		}
		switch in.Show {
		case "", "open", "today", "overdue", "all":
		default:
			return tasksOutput{}, &model.ValidationError{Field: "show", Msg: fmt.Sprintf("%q: want open, today, overdue or all", in.Show)}
		}
		f := dav.TaskFilter{Show: in.Show, Lists: in.Lists, Category: in.Category}
		if in.Project != "" {
			if f.Project, err = projectID(ctx, env, in.Project); err != nil {
				return tasksOutput{}, err
			}
		}
		ts, err := env.C.Dav.Tasks(ctx, f)
		if err != nil {
			return tasksOutput{}, err
		}
		loc := env.C.Dav.Location()
		now := env.now().In(loc)
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		out := tasksOutput{Tasks: []taskEntry{}, More: len(ts) > n, Now: now.Format("2006-01-02 15:04 Monday")}
		for _, t := range ts[:min(n, len(ts))] {
			e := taskEntry{ID: t.ID, List: t.List, Summary: t.Summary, Status: strings.ToLower(t.Status), Project: t.Project}
			if t.Priority != nil {
				e.Priority = *t.Priority
			}
			if t.Due != nil {
				if t.DueDate {
					e.Due = t.Due.Format("2006-01-02")
					e.Overdue = !t.Done() && t.Due.Before(today)
				} else {
					e.Due = t.Due.In(loc).Format("2006-01-02 15:04")
					e.Overdue = !t.Done() && t.Due.Before(now)
				}
			}
			if t.Completed != nil {
				e.Completed = t.Completed.In(loc).Format("2006-01-02 15:04")
			}
			out.Tasks = append(out.Tasks, e)
		}
		return out, nil
	})

// taskRefs turns the project and parent the model gave (a title, a
// summary) into what the task stores: the project's ID, the parent's UID.
func taskRefs(ctx context.Context, env *Env, fields map[string]any) error {
	if ref, ok := fields["project"].(string); ok && strings.TrimSpace(ref) != "" {
		id, err := projectID(ctx, env, ref)
		if err != nil {
			return err
		}
		fields["project"] = id
	}
	if ref, ok := fields["parent"].(string); ok && strings.TrimSpace(ref) != "" {
		o, err := env.C.Dav.Resolve(ctx, davdoc.Task, ref)
		if errors.Is(err, dav.ErrNotFound) {
			return &model.ValidationError{Field: "parent", Msg: fmt.Sprintf("no task matches %q", ref)}
		}
		if err != nil {
			return err
		}
		fields["parent"] = o.UID
	}
	return nil
}

type taskDoneInput struct {
	Ref string `json:"ref" jsonschema:"the full ID, as the tools return it; a UID or the summary also works"`
}

type taskDoneOutput struct {
	davSummary
	Changed   bool `json:"changed" jsonschema:"false when it already was completed"`
	Recurring bool `json:"recurring,omitempty" jsonschema:"the task repeats: the whole series is now completed"`
}

var taskDoneTool = NewTool(Tool{Name: "task_done", Title: "Complete a task", Access: Write, Idempotent: true,
	Description: "Mark a task completed. A repeating task is completed as a whole series. Needs no updated value: it changes only the status. " +
		"To reopen or cancel a task, set its status with task_update."},
	func(ctx context.Context, env *Env, in taskDoneInput) (taskDoneOutput, error) {
		o, err := env.C.Dav.Resolve(ctx, davdoc.Task, in.Ref)
		if err != nil {
			return taskDoneOutput{}, err
		}
		before := o.Raw
		recurring, err := env.C.Dav.Done(ctx, o)
		if err != nil {
			return taskDoneOutput{}, err
		}
		s, err := taskKind.summary(ctx, env, o)
		if err != nil {
			return taskDoneOutput{}, err
		}
		return taskDoneOutput{davSummary: s, Changed: o.Raw != before, Recurring: recurring}, nil
	})

func init() {
	register(Toolset{
		Name:        "tasks",
		Description: "Tasks: to-dos in task lists (calendars), with due dates, priority, status, categories, subtasks and projects.",
		Tools: []Tool{
			tasksListTool,
			davGetTool(taskKind),
			davCreateTool(taskKind, "", taskRefs, nil),
			davUpdateTool(taskKind, taskRefs),
			taskDoneTool,
			calendarsTool,
		},
	})
}
