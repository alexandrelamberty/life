package mcp

import (
	"context"
	"errors"
	"strings"
	"time"

	"life/core/dav"
	"life/core/davdoc"
	"life/core/model"
)

// The journal toolset: VJOURNAL entries, one per day as `life journal
// today` keeps them, dated and with a free text.

var journalKind = davKind{Kind: davdoc.Journal, One: "journal", Many: "journal entries", Noun: "journal entry",
	Fields: "summary (a title), date (the day it is about), mood (rough, meh, okay, good or great), categories (list, its tags), status (draft, final or cancelled)"}

type journalListInput struct {
	From  string `json:"from,omitempty" jsonschema:"only entries dated on or after this day: YYYY-MM-DD or words (-7d, mon)"`
	To    string `json:"to,omitempty" jsonschema:"only entries dated on or before this day"`
	Limit int    `json:"limit,omitempty" jsonschema:"at most this many entries; default 50, at most 200"`
}

type journalEntry struct {
	ID      string `json:"id"`
	Date    string `json:"date"`
	Summary string `json:"summary,omitempty"`
	Words   int    `json:"words"`
	Excerpt string `json:"excerpt,omitempty" jsonschema:"start of the text"`
	Updated string `json:"updated"`
}

type journalListOutput struct {
	Entries []journalEntry `json:"entries" jsonschema:"newest first"`
	More    bool           `json:"more"`
	Today   string         `json:"today" jsonschema:"the user's current day"`
}

// day reads a day: YYYY-MM-DD or words, in the local zone.
func day(env *Env, field, s string) (time.Time, error) {
	t, _, err := instant(env, field, s)
	if err != nil {
		return t, err
	}
	y, m, d := t.In(env.C.Dav.Location()).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, env.C.Dav.Location()), nil
}

func whenDay(w *davdoc.When, loc *time.Location) time.Time {
	if w == nil {
		return time.Time{}
	}
	return time.Date(w.Year, time.Month(w.Month), w.Day, 0, 0, 0, 0, loc)
}

var journalListTool = NewTool(Tool{Name: "journal_list", Title: "List journal entries", Access: Read,
	Description: "List journal entries, newest first, with their date, title, length and the start of their text."},
	func(ctx context.Context, env *Env, in journalListInput) (journalListOutput, error) {
		n, err := limit(in.Limit)
		if err != nil {
			return journalListOutput{}, err
		}
		var from, to time.Time
		if in.From != "" {
			if from, err = day(env, "from", in.From); err != nil {
				return journalListOutput{}, err
			}
		}
		if in.To != "" {
			if to, err = day(env, "to", in.To); err != nil {
				return journalListOutput{}, err
			}
		}
		objs, err := env.C.Dav.Journals(ctx, 0)
		if err != nil {
			return journalListOutput{}, err
		}
		loc := env.C.Dav.Location()
		out := journalListOutput{Entries: []journalEntry{}, Today: env.now().In(loc).Format("2006-01-02 Monday")}
		for _, o := range objs {
			_, f, _, err := davdoc.Extract(o.Raw)
			if err != nil {
				continue
			}
			d := whenDay(f.Date, loc)
			if (!from.IsZero() && d.Before(from)) || (!to.IsZero() && d.After(to)) {
				continue
			}
			if len(out.Entries) == n {
				out.More = true
				break
			}
			e := journalEntry{ID: o.ID, Words: len(strings.Fields(f.Body)), Excerpt: excerpt(f.Body, 200), Updated: o.Updated.String()}
			if f.Summary != nil {
				e.Summary = *f.Summary
			}
			if f.Date != nil {
				e.Date = f.Date.String()
			}
			out.Entries = append(out.Entries, e)
		}
		return out, nil
	})

type journalGetInput struct {
	Ref  string `json:"ref,omitempty" jsonschema:"the full ID, as the tools return it; or give date"`
	Date string `json:"date,omitempty" jsonschema:"the entry of this day: YYYY-MM-DD, today, yesterday…"`
}

// journalOn finds the entry of a day; nil when there is none.
func journalOn(ctx context.Context, env *Env, s string) (*model.DavObject, time.Time, error) {
	d, err := day(env, "date", s)
	if err != nil {
		return nil, d, err
	}
	o, err := env.C.Dav.JournalOn(ctx, d)
	if errors.Is(err, dav.ErrNotFound) {
		return nil, d, nil
	}
	return o, d, err
}

var journalGetTool = NewTool(Tool{Name: "journal_get", Title: "Read a journal entry", Access: Read,
	Description: "Read one journal entry, by ID or by day, with its fields and its text."},
	func(ctx context.Context, env *Env, in journalGetInput) (davFull, error) {
		if (in.Ref == "") == (in.Date == "") {
			return davFull{}, &model.ValidationError{Field: "ref", Msg: "give ref or date, one of them"}
		}
		if in.Ref != "" {
			o, err := env.C.Dav.Resolve(ctx, davdoc.Journal, in.Ref)
			if err != nil {
				return davFull{}, err
			}
			return journalKind.full(ctx, env, o)
		}
		o, d, err := journalOn(ctx, env, in.Date)
		if err != nil {
			return davFull{}, err
		}
		if o == nil {
			return davFull{}, &model.ValidationError{Field: "date", Msg: "no journal entry on " + d.Format("2006-01-02") + "; journal_write starts one"}
		}
		return journalKind.full(ctx, env, o)
	})

type journalWriteInput struct {
	Date       string   `json:"date,omitempty" jsonschema:"the day: YYYY-MM-DD or words; default today"`
	Text       string   `json:"text" jsonschema:"the text to add"`
	Summary    string   `json:"summary,omitempty" jsonschema:"a title, for a new entry (kept when the entry has one)"`
	Categories []string `json:"categories,omitempty" jsonschema:"for a new entry"`
	Collection string   `json:"collection,omitempty" jsonschema:"calendar slug, for a new entry; default: the default one"`
}

type journalWriteOutput struct {
	davSummary
	Created bool `json:"created" jsonschema:"true when the day had no entry yet"`
}

var journalWriteTool = NewTool(Tool{Name: "journal_write", Title: "Write in the journal", Access: Write,
	Description: "Add text to the journal entry of a day (today by default), after a blank line; starts the entry when the day has none. " +
		"Needs no updated value: it only adds. To change or remove text, use journal_update."},
	func(ctx context.Context, env *Env, in journalWriteInput) (journalWriteOutput, error) {
		if strings.TrimSpace(in.Text) == "" {
			return journalWriteOutput{}, &model.ValidationError{Field: "text", Msg: "empty"}
		}
		if in.Date == "" {
			in.Date = "today"
		}
		o, d, err := journalOn(ctx, env, in.Date)
		if err != nil {
			return journalWriteOutput{}, err
		}
		if o == nil {
			fields := map[string]any{"date": d.Format("2006-01-02")}
			if in.Summary != "" {
				fields["summary"] = in.Summary
			}
			if len(in.Categories) > 0 {
				fields["categories"] = in.Categories
			}
			s, err := davCreate(ctx, env, journalKind, davCreateInput{Collection: in.Collection, Fields: fields,
				Body: strings.TrimRight(in.Text, "\n")}, nil, nil)
			return journalWriteOutput{davSummary: s, Created: true}, err
		}
		up := davUpdateInput{Ref: o.ID, Updated: o.Updated.String(), Append: in.Text}
		if in.Summary != "" && (o.Summary == nil || *o.Summary == "") {
			up.Fields = map[string]any{"summary": in.Summary}
		}
		s, err := davUpdate(ctx, env, journalKind, up, nil)
		return journalWriteOutput{davSummary: s}, err
	})

func init() {
	register(Toolset{
		Name:        "journal",
		Description: "Journal: dated entries of free text, one per day.",
		Tools: []Tool{
			journalListTool,
			journalGetTool,
			journalWriteTool,
			davUpdateTool(journalKind, nil),
			calendarsTool,
		},
	})
}
