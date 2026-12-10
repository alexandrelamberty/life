package mcp

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"life/core/collections"
	"life/core/dav"
	"life/core/davdoc"
	"life/core/model"
	"life/core/store"
	"life/core/when"
)

// The generic tools of the DAV kinds (event, task, journal entry, contact):
// get, create and update, with fields as the editor shows them (spec
// section 10). A change goes through davdoc.Apply like an edit in the
// editor: only the properties whose field changed are rewritten, every other
// line of the iCalendar or vCard keeps its bytes (D2). There is no delete
// tool (decision 0044).

// davKind names a DAV kind in tool names and texts.
type davKind struct {
	Kind davdoc.Kind
	One  string // task: in tool names
	Many string // tasks
	Noun string // in texts when not One: "journal entry"
	// Fields describes the kind's fields for the model: names, formats and
	// allowed values.
	Fields string
}

func (k davKind) noun() string {
	if k.Noun != "" {
		return k.Noun
	}
	return k.One
}

func (k davKind) a() string {
	if strings.ContainsRune("aeiou", rune(k.noun()[0])) {
		return "an " + k.noun()
	}
	return "a " + k.noun()
}

// collection is the name of the collection the kind lives in.
func (k davKind) collection() string {
	if k.Kind == davdoc.Contact {
		return "address book"
	}
	return "calendar"
}

// whenHelp is how the model writes dates and times in fields.
const whenHelp = "Dates are YYYY-MM-DD; times YYYY-MM-DD HH:MM, in the user's time zone unless followed by an IANA zone (2026-12-01 14:00 Europe/Brussels) or UTC. Words work too: today, tomorrow 9:00, fri, next mon, +3d."

// davFull is one object with every field and its body.
type davFull struct {
	ID         string         `json:"id"`
	Kind       string         `json:"kind"`
	Collection string         `json:"collection" jsonschema:"slug of its calendar or address book"`
	Fields     map[string]any `json:"fields" jsonschema:"every field of the kind; null when unset"`
	Body       string         `json:"body" jsonschema:"the description (the note for a contact), plain text"`
	Notes      []string       `json:"notes,omitempty" jsonschema:"facts to know before changing it"`
	UID        string         `json:"uid"`
	Created    string         `json:"created"`
	Updated    string         `json:"updated" jsonschema:"last change, UTC; pass it to the update tool"`
}

// davSummary is an object in a result of create or update.
type davSummary struct {
	ID         string         `json:"id"`
	Collection string         `json:"collection"`
	Fields     map[string]any `json:"fields"`
	Updated    string         `json:"updated" jsonschema:"last change, UTC; pass it to the update tool"`
}

// slugs maps collection IDs to slugs.
func slugs(ctx context.Context, env *Env, kind model.CollectionKind) (map[string]string, error) {
	cs, err := env.C.DB.Collections(ctx, kind)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(cs))
	for _, c := range cs {
		out[c.ID] = c.Slug
	}
	return out, nil
}

func collectionKind(k davdoc.Kind) model.CollectionKind {
	return collections.Of(k).Kind()
}

func (k davKind) full(ctx context.Context, env *Env, o *model.DavObject) (davFull, error) {
	_, f, notes, err := davdoc.Extract(o.Raw)
	if err != nil {
		return davFull{}, err
	}
	sl, err := slugs(ctx, env, collectionKind(k.Kind))
	if err != nil {
		return davFull{}, err
	}
	out := davFull{ID: o.ID, Kind: string(k.Kind), Collection: sl[o.CollectionID], Fields: davdoc.Values(k.Kind, f),
		Body: f.Body, UID: o.UID, Created: o.Created.String(), Updated: o.Updated.String()}
	if notes.Overrides > 0 {
		out.Notes = append(out.Notes, fmt.Sprintf("this recurring event has %d changed occurrences; a change applies to the series, those occurrences keep their own times and text", notes.Overrides))
	}
	if notes.Alarms > 0 {
		out.Notes = append(out.Notes, fmt.Sprintf("it has %d alarms; they are kept", notes.Alarms))
	}
	return out, nil
}

func (k davKind) summary(ctx context.Context, env *Env, o *model.DavObject) (davSummary, error) {
	f, err := k.full(ctx, env, o)
	if err != nil {
		return davSummary{}, err
	}
	return davSummary{ID: f.ID, Collection: f.Collection, Fields: f.Fields, Updated: f.Updated}, nil
}

// --- fields

// lineRe is the "line 3: " a document error starts with: the model wrote no
// document, so the line means nothing to it.
var lineRe = regexp.MustCompile(`^line \d+: `)

// now is the current time of the client.
func (e *Env) now() time.Time {
	if e.C.Dav.Now != nil {
		return e.C.Dav.Now()
	}
	return time.Now()
}

// parser reads dates in words (tomorrow 9:00, fri, +3d) in the local zone,
// as the CLI does.
func (e *Env) parser() when.Parser {
	ws, _ := when.Weekday(e.C.Config().Config.WeekStart)
	return when.Parser{Now: e.now(), Loc: e.C.Dav.Location(), WeekStart: ws}
}

// whenKeys are the fields that hold a date or a time.
var whenKeys = []string{"start", "end", "due", "date", "birthday"}

// davFields turns field values in document form (strings, numbers,
// booleans, lists, null to clear) into davdoc fields: set over base, read
// back by the editor's own parser, so the tools and the editor accept the
// same values. A date may also be written in words (tomorrow, fri 14:00).
func davFields(env *Env, kind davdoc.Kind, base map[string]any, set map[string]any) (davdoc.Fields, error) {
	keys := davdoc.FieldKeys[kind]
	merged := map[string]any{}
	for k, v := range base {
		merged[k] = v
	}
	for k, v := range set {
		if !slices.Contains(keys, k) {
			return davdoc.Fields{}, &model.ValidationError{Field: "fields",
				Msg: fmt.Sprintf("%q: a %s has the fields %s", k, kind, strings.Join(keys, ", "))}
		}
		if s, ok := v.(string); ok && slices.Contains(whenKeys, k) && strings.TrimSpace(s) != "" {
			if _, err := davdoc.ParseWhen(s); err != nil {
				w, err := env.parser().Parse(s)
				if err != nil {
					return davdoc.Fields{}, &model.ValidationError{Field: k, Msg: err.Error() + "; or 2026-12-01 14:00 Europe/Brussels"}
				}
				v = davdoc.FromTime(w.Time, w.HasTime, env.C.Dav.ZoneName()).String()
			}
		}
		merged[k] = v
	}
	y, err := yaml.Marshal(merged)
	if err != nil {
		return davdoc.Fields{}, err
	}
	_, f, err := davdoc.Parse([]byte("---\n"+string(y)+"---\n"), kind)
	var ve *model.ValidationError
	if errors.As(err, &ve) {
		return f, &model.ValidationError{Field: ve.Field, Msg: lineRe.ReplaceAllString(ve.Msg, "")}
	}
	return f, err
}

// --- get

type davGetInput struct {
	Ref string `json:"ref" jsonschema:"the full ID, as the tools return it; a UID or the summary (a contact's name) also works"`
}

func davGetTool(k davKind) Tool {
	return NewTool(Tool{Name: k.One + "_get", Title: "Read " + k.a(), Access: Read,
		Description: "Read one " + k.noun() + " with every field, its " + k.collection() + " and its text."},
		func(ctx context.Context, env *Env, in davGetInput) (davFull, error) {
			o, err := env.C.Dav.Resolve(ctx, k.Kind, in.Ref)
			if err != nil {
				return davFull{}, err
			}
			return k.full(ctx, env, o)
		})
}

// --- create

type davCreateInput struct {
	Collection string         `json:"collection,omitempty" jsonschema:"slug of the calendar or address book; default: the default one"`
	Fields     map[string]any `json:"fields" jsonschema:"the fields by name"`
	Body       string         `json:"body,omitempty" jsonschema:"the description (the note for a contact), plain text"`
}

// prepareFunc changes the fields the model gave before they are read, such
// as a project title turned into its ID. It runs outside any transaction.
type prepareFunc func(ctx context.Context, env *Env, fields map[string]any) error

// finishFunc fills defaults into the fields of a new object.
type finishFunc func(f *davdoc.Fields)

// davCreate creates an object of k's kind.
func davCreate(ctx context.Context, env *Env, k davKind, in davCreateInput, prepare prepareFunc, finish finishFunc) (davSummary, error) {
	if in.Fields == nil {
		in.Fields = map[string]any{}
	}
	if prepare != nil {
		if err := prepare(ctx, env, in.Fields); err != nil {
			return davSummary{}, err
		}
	}
	f, err := davFields(env, k.Kind, nil, in.Fields)
	if err != nil {
		return davSummary{}, err
	}
	f.Body = in.Body
	if finish != nil {
		finish(&f)
	}
	o, err := env.C.Dav.Create(ctx, k.Kind, in.Collection, f)
	if err != nil {
		return davSummary{}, err
	}
	return k.summary(ctx, env, o)
}

func davCreateTool(k davKind, more string, prepare prepareFunc, finish finishFunc) Tool {
	return NewTool(Tool{Name: k.One + "_create", Title: "Create " + k.a(), Access: Write,
		Description: "Create " + k.a() + " in the default " + k.collection() + " or the one named. Its fields: " + k.Fields + ". " + more + whenHelp},
		func(ctx context.Context, env *Env, in davCreateInput) (davSummary, error) {
			return davCreate(ctx, env, k, in, prepare, finish)
		})
}

// --- update

type davUpdateInput struct {
	Ref        string         `json:"ref" jsonschema:"the full ID, as the tools return it; a UID or the summary also works"`
	Updated    string         `json:"updated" jsonschema:"the updated value you read; the update is refused if it changed since"`
	Collection string         `json:"collection,omitempty" jsonschema:"move it to this calendar or address book (slug)"`
	Fields     map[string]any `json:"fields,omitempty" jsonschema:"the fields to change, by name; null clears one"`
	Body       *string        `json:"body,omitempty" jsonschema:"the whole new text; not with edits or append"`
	Edits      []textEdit     `json:"edits,omitempty" jsonschema:"replacements in the text, applied in order"`
	Append     string         `json:"append,omitempty" jsonschema:"text added at the end, after a blank line"`
}

// davUpdate changes an object.
func davUpdate(ctx context.Context, env *Env, k davKind, in davUpdateInput, prepare prepareFunc) (davSummary, error) {
	found, err := env.C.Dav.Resolve(ctx, k.Kind, in.Ref)
	if err != nil {
		return davSummary{}, err
	}
	if prepare != nil && len(in.Fields) > 0 {
		if err := prepare(ctx, env, in.Fields); err != nil {
			return davSummary{}, err
		}
	}
	bodyChange := in.Body != nil || len(in.Edits) > 0 || in.Append != ""
	if len(in.Fields) == 0 && in.Collection == "" && !bodyChange {
		return davSummary{}, &model.ValidationError{Field: "update", Msg: "nothing to change"}
	}
	var o *model.DavObject
	err = env.C.DB.Update(ctx, func(tx *store.Tx) error {
		// Compare and change in one transaction: a sync or another program
		// cannot slip in between.
		cur, err := tx.DavByID(found.ID)
		if err != nil {
			return err
		}
		if cur.Updated.String() != in.Updated {
			return &StaleError{What: k.noun(), Read: in.Updated, Now: cur.Updated.String()}
		}
		_, old, _, err := davdoc.Extract(cur.Raw)
		if err != nil {
			return err
		}
		f, err := davFields(env, k.Kind, davdoc.Values(k.Kind, old), in.Fields)
		if err != nil {
			return err
		}
		if f.Body, err = editBody(old.Body, in.Body, in.Edits, in.Append); err != nil {
			return err
		}
		if in.Append != "" && !strings.HasSuffix(old.Body, "\n") {
			// A description is plain text, not a Markdown file: appending
			// adds no final newline it did not have.
			f.Body = strings.TrimRight(f.Body, "\n")
		}
		raw, err := davdoc.Apply(cur.Raw, k.Kind, old, f, env.C.Dav.Options())
		if err != nil {
			return err
		}
		moved := false
		if in.Collection != "" {
			c, err := tx.CollectionBySlug(collectionKind(k.Kind), in.Collection)
			if errors.Is(err, store.ErrNotFound) {
				return &model.ValidationError{Field: "collection", Msg: fmt.Sprintf("no %s %q", k.collection(), in.Collection)}
			}
			if err != nil {
				return err
			}
			if !collections.Takes(c, collections.Of(k.Kind)) {
				return &model.ValidationError{Field: "collection", Msg: fmt.Sprintf("%s %q does not take %s", k.collection(), in.Collection, k.Many)}
			}
			moved = c.ID != cur.CollectionID
			cur.CollectionID = c.ID
		}
		o = cur
		if raw == cur.Raw && !moved {
			return nil // nothing differs: keep the object and its updated
		}
		cur.Raw = raw
		return env.C.Dav.SaveTx(tx, cur)
	})
	if err != nil {
		return davSummary{}, err
	}
	return k.summary(ctx, env, o)
}

func davUpdateTool(k davKind, prepare prepareFunc) Tool {
	return NewTool(Tool{Name: k.One + "_update", Title: "Change " + k.a(), Access: Write,
		Description: "Change " + k.a() + ": its fields (" + k.Fields + "), its text (whole, by exact replacements, or by appending) and its " +
			k.collection() + ". Only what you give changes; the rest of the object keeps its exact text. " + whenHelp +
			" Read it with " + k.One + "_get first and pass its updated value."},
		func(ctx context.Context, env *Env, in davUpdateInput) (davSummary, error) {
			return davUpdate(ctx, env, k, in, prepare)
		})
}

// --- shared: calendars

type calendar struct {
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Takes       []string `json:"takes" jsonschema:"what new objects it accepts: event, task, journal"`
	DefaultFor  []string `json:"default_for,omitempty" jsonschema:"new objects of these kinds go here when no calendar is named"`
}

type calendarsOutput struct {
	Calendars []calendar `json:"calendars"`
}

func purposes(ps []collections.Purpose) []string {
	out := []string{}
	for _, p := range ps {
		out = append(out, string(p))
	}
	return out
}

var calendarsTool = NewTool(Tool{Name: "calendars_list", Title: "List calendars", Access: Read, Shared: true,
	Description: "List the calendars events, tasks and journal entries live in, by slug, with what each takes and is the default for. A task list is a calendar."},
	func(ctx context.Context, env *Env, _ noInput) (calendarsOutput, error) {
		cs, err := env.C.Collections.List(ctx, model.KindCalendar)
		if err != nil {
			return calendarsOutput{}, err
		}
		out := calendarsOutput{Calendars: []calendar{}}
		for _, c := range cs {
			cal := calendar{Slug: c.Slug, Name: c.DisplayName, Description: c.Description, Takes: []string{},
				DefaultFor: purposes(c.DefaultFor)}
			for _, h := range c.Holding {
				if h.Takes {
					cal.Takes = append(cal.Takes, string(h.Purpose))
				}
			}
			out.Calendars = append(out.Calendars, cal)
		}
		return out, nil
	})

// davAmbiguous is the tool error for a ref that matches several objects.
func davAmbiguous(amb *dav.AmbiguousError) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%v; use the full ID, as the tools return it:", amb)
	for _, o := range amb.Matches[:min(len(amb.Matches), maxMatches)] {
		s := "(untitled)"
		if o.Summary != nil && *o.Summary != "" {
			s = *o.Summary
		}
		fmt.Fprintf(&b, "\n%s  %s  %s", o.ID, davdoc.KindOf(o.Component), s)
	}
	if n := len(amb.Matches) - maxMatches; n > 0 {
		fmt.Fprintf(&b, "\n… and %d more", n)
	}
	return errors.New(b.String())
}
