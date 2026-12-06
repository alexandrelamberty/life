package radicale

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"life/core/ical"
	"life/core/model"
	"life/core/store"
)

// Options configure an import.
type Options struct {
	DryRun bool
	// RejectsDir receives a copy of every rejected file with a .reason.txt
	// next to it. Not written in a dry run.
	RejectsDir string
	// MaxObjectBytes is limits.dav_object_bytes; 0 = model.MaxDavObjectSize.
	MaxObjectBytes int64
}

// Report says what an import did (or, in a dry run, would do).
type Report struct {
	DryRun      bool
	Collections []*CollectionReport
	Skipped     []string // entries of the user folder that are not collections
	RejectsDir  string   // "" when nothing was rejected or in a dry run
}

// CollectionReport is one folder's outcome.
type CollectionReport struct {
	Slug   string
	Kind   model.CollectionKind // "" for a folder that is not a collection
	Action string               // created, updated, unchanged, skipped
	Reason string               // why it was skipped

	Added, Updated, Unchanged int
	UpdatedHrefs              []string // objects whose raw differed and were replaced
	OnlyInLifed               []string // live in lifed, absent from Radicale (kept)
	Rejected                  []Reject
	Skipped                   []string // files and folders left out, with the reason
}

// Reject is a file that could not be imported.
type Reject struct {
	File   string
	Reason string
}

// Rejects counts rejected files over all collections.
func (r *Report) Rejects() int {
	n := 0
	for _, c := range r.Collections {
		n += len(c.Rejected)
	}
	return n
}

var errDryRun = errors.New("dry run")

var colorRe = regexp.MustCompile(`^#[0-9A-Fa-f]{6}([0-9A-Fa-f]{2})?$`)

// Import reads <collection-root>/<user> and writes its calendars, address
// books and objects in one transaction, each object with its own changes row.
// It is idempotent: an object whose raw text is already stored at its href
// is left alone; one whose text differs is replaced and listed.
func Import(ctx context.Context, db *store.DB, dir string, opts Options) (*Report, error) {
	if opts.MaxObjectBytes <= 0 || opts.MaxObjectBytes > model.MaxDavObjectSize {
		opts.MaxObjectBytes = model.MaxDavObjectSize
	}
	folders, skipped, err := ReadUser(dir)
	if err != nil {
		return nil, err
	}
	rep := &Report{DryRun: opts.DryRun, Skipped: skipped}
	raws := map[*CollectionReport]map[string][]byte{} // rejected file contents, for the copies
	err = db.ServerUpdate(ctx, func(tx *store.Tx) error {
		for _, f := range folders {
			cr, rejected, err := importFolder(tx, f, opts)
			if err != nil {
				return fmt.Errorf("%s: %w", f.Name, err)
			}
			rep.Collections = append(rep.Collections, cr)
			raws[cr] = rejected
		}
		if opts.DryRun {
			return errDryRun
		}
		return nil
	})
	if err != nil && !errors.Is(err, errDryRun) {
		return nil, err
	}
	if opts.DryRun || rep.Rejects() == 0 {
		return rep, nil
	}
	rep.RejectsDir = opts.RejectsDir
	for _, cr := range rep.Collections {
		for _, rj := range cr.Rejected {
			if err := copyReject(opts.RejectsDir, cr.Slug, rj, raws[cr][rj.File]); err != nil {
				return rep, fmt.Errorf("copying reject %s/%s: %w", cr.Slug, rj.File, err)
			}
		}
	}
	return rep, nil
}

func copyReject(dir, slug string, rj Reject, raw []byte) error {
	d := filepath.Join(dir, slug)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(d, rj.File), raw, 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(d, rj.File+".reason.txt"), []byte(rj.Reason+"\n"), 0o600)
}

// collection builds the collection a folder describes.
func collection(f *Folder, k model.CollectionKind) *model.Collection {
	c := &model.Collection{Kind: k, Slug: f.Name, DisplayName: f.Name, Props: map[string]string{}}
	for rk, v := range f.Props {
		switch rk {
		case "D:displayname":
			if strings.TrimSpace(v) != "" {
				c.DisplayName = v
			}
			continue
		case "C:calendar-description", "CR:addressbook-description":
			c.Description = v
			continue
		case "ICAL:calendar-color":
			if colorRe.MatchString(v) {
				c.Color = v
				continue
			}
		case "C:supported-calendar-component-set":
			if k == model.KindCalendar {
				for _, s := range strings.Split(v, ",") {
					comp := model.Component(strings.ToUpper(strings.TrimSpace(s)))
					if comp.Calendar() && !slices.Contains(c.Components, comp) {
						c.Components = append(c.Components, comp)
					}
				}
				continue
			}
		}
		key, _ := propKey(rk)
		c.Props[key] = escapeXML(v)
	}
	if k == model.KindCalendar && len(c.Components) == 0 {
		c.Components = []model.Component{model.CompEvent, model.CompTodo, model.CompJournal}
	}
	if len(c.Props) == 0 {
		c.Props = nil
	}
	return c
}

func escapeXML(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func sameCollection(a, b *model.Collection) bool {
	if a.DisplayName != b.DisplayName || a.Description != b.Description || a.Color != b.Color ||
		!slices.Equal(a.Components, b.Components) || len(a.Props) != len(b.Props) {
		return false
	}
	for k, v := range a.Props {
		if b.Props[k] != v {
			return false
		}
	}
	return true
}

func importFolder(tx *store.Tx, f *Folder, opts Options) (*CollectionReport, map[string][]byte, error) {
	cr := &CollectionReport{Slug: f.Name, Skipped: f.Skipped}
	switch f.Tag {
	case "VCALENDAR":
		cr.Kind = model.KindCalendar
	case "VADDRESSBOOK":
		cr.Kind = model.KindAddressbook
	default:
		cr.Action = "skipped"
		cr.Reason = fmt.Sprintf("no calendar or address book tag in %s (%d files)", propsFile, len(f.Files))
		return cr, nil, nil
	}
	if err := model.ValidateSlug(f.Name); err != nil {
		cr.Action, cr.Reason = "skipped", "folder name is not a valid URL segment: "+err.Error()
		return cr, nil, nil
	}
	want := collection(f, cr.Kind)
	c, err := tx.CollectionBySlug(cr.Kind, f.Name)
	now := model.Now()
	switch {
	case errors.Is(err, store.ErrNotFound):
		want.ID, want.Created, want.Updated = model.NewID(), now, now
		if err := tx.PutCollection(want); err != nil {
			return nil, nil, err
		}
		c, cr.Action = want, "created"
	case err != nil:
		return nil, nil, err
	case sameCollection(want, c):
		cr.Action = "unchanged"
	default:
		want.ID, want.Created, want.Updated = c.ID, c.Created, now
		if err := tx.PutCollection(want); err != nil {
			return nil, nil, err
		}
		c, cr.Action = want, "updated"
	}

	existing, err := tx.DavObjects(c.ID)
	if err != nil {
		return nil, nil, err
	}
	byHref := map[string]*model.DavObject{}
	for _, o := range existing {
		byHref[o.Href] = o
	}
	rejected := map[string][]byte{}
	inRadicale := map[string]bool{}
	for _, name := range f.Files {
		inRadicale[name] = true
		raw, err := os.ReadFile(filepath.Join(f.Path, name))
		if err != nil {
			return nil, nil, err
		}
		reject := func(reason string) {
			cr.Rejected = append(cr.Rejected, Reject{File: name, Reason: reason})
			rejected[name] = raw
		}
		if int64(len(raw)) > opts.MaxObjectBytes {
			reject(fmt.Sprintf("larger than limits.dav_object_bytes (%d bytes)", opts.MaxObjectBytes))
			continue
		}
		if err := model.ValidateSlug(name); err != nil {
			reject("file name is not a valid URL segment: " + err.Error())
			continue
		}
		if cur, ok := byHref[name]; ok && cur.Raw == string(raw) {
			cr.Unchanged++
			continue
		}
		o := &model.DavObject{CollectionID: c.ID, Href: name, Raw: string(raw)}
		err = tx.Savepoint(func() error { return tx.PutDavObject(o) })
		if err != nil {
			reason, ok := explain(err, c)
			if !ok {
				return nil, nil, fmt.Errorf("%s: %w", name, err)
			}
			reject(reason)
			continue
		}
		if _, ok := byHref[name]; ok {
			cr.Updated++
			cr.UpdatedHrefs = append(cr.UpdatedHrefs, name)
		} else {
			cr.Added++
		}
	}
	for _, o := range existing {
		if !inRadicale[o.Href] {
			cr.OnlyInLifed = append(cr.OnlyInLifed, o.Href)
		}
	}
	return cr, rejected, nil
}

// explain turns a refused write into a reject reason; ok is false for
// errors that are not about the object (a database failure).
func explain(err error, c *model.Collection) (string, bool) {
	var ie *ical.Error
	var uc *store.UIDConflictError
	var ve *model.ValidationError
	switch {
	case errors.As(err, &ie):
		return "invalid object: " + ie.Msg, true
	case errors.As(err, &uc):
		return "its UID is already used by " + uc.Href + " in this collection", true
	case errors.Is(err, store.ErrComponentNotAllowed):
		if c.Kind == model.KindAddressbook {
			return "not a vCard: an address book holds contacts only", true
		}
		comps := make([]string, len(c.Components))
		for i, comp := range c.Components {
			comps[i] = string(comp)
		}
		return fmt.Sprintf("component not allowed: the calendar takes %s (C:supported-calendar-component-set)",
			strings.Join(comps, ", ")), true
	case errors.As(err, &ve):
		return "invalid: " + ve.Error(), true
	}
	return "", false
}
