package services

import (
	"cmp"
	"context"
	"os"
	"slices"
	"strings"

	"life/core/collections"
	"life/core/dav"
	"life/core/davdoc"
	"life/core/editflow"
	"life/core/model"
)

// ContactService serves contacts (vCard).
type ContactService struct{ a *App }

// ContactValue is an e-mail address or a phone number with its type and
// whether it is the preferred one (decision 0102).
type ContactValue struct {
	Value string `json:"value"`
	// Type is cell, home, work, fax, other, or what the card says; "" = none.
	Type string `json:"type"`
	Pref bool   `json:"pref"`
}

// ContactSummary is a row of the contact list.
type ContactSummary struct {
	ID      string `json:"id"`
	Book    string `json:"book"`
	Name    string `json:"name"`
	Org     string `json:"org,omitempty"`
	Title   string `json:"title,omitempty"` // job title
	Email   string `json:"email,omitempty"` // the preferred one, else the first
	Phone   string `json:"phone,omitempty"`
	Starred bool   `json:"starred,omitempty"`
}

// ContactDuplicate is another contact that looks like the same person:
// Reason is phone, email or name (davdoc.Duplicates).
type ContactDuplicate struct {
	ID     string `json:"id"`
	Book   string `json:"book"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Contact is a contact for the detail view and form.
type Contact struct {
	ID        string           `json:"id"`
	Ref       string           `json:"ref"` // dav:addressbooks/<slug>/<uid>, what links name
	Book      string           `json:"book"`
	Name      string           `json:"name"`
	Given     string           `json:"given"`
	Family    string           `json:"family"`
	Org       string           `json:"org"`
	Title     string           `json:"title"`
	Emails    []ContactValue   `json:"emails"`
	Phones    []ContactValue   `json:"phones"`
	URLs      []string         `json:"urls"`
	Addresses []davdoc.Address `json:"addresses"`
	Birthday  When             `json:"birthday"` // Date "--MM-DD" when the year is unknown
	// Tags are the categories, Starred apart.
	Tags     []string `json:"tags"`
	Starred  bool     `json:"starred"`
	Note     string   `json:"note"`
	NoteHTML string   `json:"note_html"`
	Updated  string   `json:"updated"`
	Version  string   `json:"version"` // vCard VERSION
	// Duplicates are the contacts, in any address book, that share a phone
	// number, an e-mail address or the name; SameCompany the others whose
	// organisation is the same (accents and case ignored), by name.
	Duplicates  []ContactDuplicate `json:"duplicates"`
	SameCompany []ContactSummary   `json:"same_company"`
}

// Books lists the address books.
func (s *ContactService) Books() ([]Collection, error) {
	return s.a.collectionsFor(collections.Contact)
}

// List lists every contact by name.
func (s *ContactService) List() ([]ContactSummary, error) { return s.Search("") }

// Search lists contacts whose name, e-mail, phone or company contains
// query.
func (s *ContactService) Search(query string) ([]ContactSummary, error) {
	ctx := context.Background()
	objs, err := s.a.c.Dav.FindContacts(ctx, strings.TrimSpace(query))
	if err != nil {
		return nil, err
	}
	books := map[string]string{}
	out := []ContactSummary{}
	for _, o := range objs {
		f, _ := dav.Parse(o.Raw) // a card that does not parse still lists by name
		out = append(out, s.summary(ctx, books, o, f))
	}
	return out, nil
}

// summary is a contact's row; books caches address book slugs by ID.
func (s *ContactService) summary(ctx context.Context, books map[string]string, o *model.DavObject, f davdoc.Fields) ContactSummary {
	if _, ok := books[o.CollectionID]; !ok {
		books[o.CollectionID] = s.a.slugOf(ctx, o)
	}
	c := ContactSummary{ID: o.ID, Book: books[o.CollectionID], Name: summaryOf(o), Org: deref(f.Org),
		Title: deref(f.Title), Starred: davdoc.IsStarred(f.Categories)}
	c.Email = preferred(values(f.Emails, f.EmailLabels))
	c.Phone = preferred(values(f.Phones, f.PhoneLabels))
	if c.Email == "" && len(o.Emails) > 0 {
		c.Email = o.Emails[0]
	}
	if c.Phone == "" && len(o.Phones) > 0 {
		c.Phone = o.Phones[0]
	}
	return c
}

// values pairs values with their labels.
func values(vs []string, labels map[string]davdoc.Label) []ContactValue {
	out := make([]ContactValue, 0, len(vs))
	for _, v := range vs {
		l := labels[v]
		out = append(out, ContactValue{Value: v, Type: l.Type, Pref: l.Pref})
	}
	return out
}

// preferred is the preferred value, else the first; "" when none.
func preferred(vs []ContactValue) string {
	for _, v := range vs {
		if v.Pref {
			return v.Value
		}
	}
	if len(vs) > 0 {
		return vs[0].Value
	}
	return ""
}

// Get returns a contact, with its duplicates and the people at its company.
func (s *ContactService) Get(id string) (*Contact, error) {
	ctx := context.Background()
	o, f, err := s.a.getDav(ctx, davdoc.Contact, id)
	if err != nil {
		return nil, err
	}
	c := &Contact{ID: o.ID, Ref: s.a.refOf(ctx, o.ID), Book: s.a.slugOf(ctx, o), Name: deref(f.Summary),
		Given: deref(f.Given), Family: deref(f.Family), Org: deref(f.Org), Title: deref(f.Title),
		Emails: values(f.Emails, f.EmailLabels), Phones: values(f.Phones, f.PhoneLabels), URLs: nonNil(f.URLs),
		Addresses: f.Addresses, Starred: davdoc.IsStarred(f.Categories), Note: f.Body,
		Updated: s.a.ts(o.Updated.Time), Duplicates: []ContactDuplicate{}, SameCompany: []ContactSummary{}}
	c.Tags = nonNil(davdoc.SetStarred(f.Categories, false))
	if c.Addresses == nil {
		c.Addresses = []davdoc.Address{}
	}
	if f.Birthday != nil {
		c.Birthday = When{Date: f.Birthday.String()}
	}
	if _, _, notes, err := davdoc.Extract(o.Raw); err == nil {
		c.Version = notes.Version
	}
	c.NoteHTML, _ = s.a.renderBody(f.Body)
	if err := s.related(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// related fills a contact's duplicates and same company from every card.
func (s *ContactService) related(ctx context.Context, c *Contact) error {
	objs, err := s.a.c.Dav.FindContacts(ctx, "")
	if err != nil {
		return err
	}
	books := map[string]string{}
	byID := map[string]ContactSummary{}
	cards := make([]davdoc.Card, 0, len(objs))
	company := davdoc.Fold(strings.TrimSpace(c.Org))
	for _, o := range objs {
		f, err := dav.Parse(o.Raw)
		if err != nil {
			continue
		}
		sum := s.summary(ctx, books, o, f)
		byID[o.ID] = sum
		cards = append(cards, davdoc.Card{ID: o.ID, Name: sum.Name, Emails: f.Emails, Phones: f.Phones})
		if o.ID != c.ID && company != "" && davdoc.Fold(strings.TrimSpace(sum.Org)) == company {
			c.SameCompany = append(c.SameCompany, sum)
		}
	}
	slices.SortFunc(c.SameCompany, func(a, b ContactSummary) int {
		return cmp.Or(strings.Compare(davdoc.Fold(a.Name), davdoc.Fold(b.Name)), strings.Compare(a.ID, b.ID))
	})
	for _, d := range davdoc.Duplicates(cards) {
		other := ""
		switch c.ID {
		case d.A:
			other = d.B
		case d.B:
			other = d.A
		default:
			continue
		}
		o := byID[other]
		c.Duplicates = append(c.Duplicates, ContactDuplicate{ID: other, Book: o.Book, Name: o.Name, Reason: d.Reason})
	}
	return nil
}

// ContactInput is the contact form. ID "" creates a contact.
type ContactInput struct {
	ID        string           `json:"id"`
	Book      string           `json:"book"` // "" = keep, or the default address book
	Name      string           `json:"name"`
	Given     string           `json:"given"`
	Family    string           `json:"family"`
	Org       string           `json:"org"`
	Title     string           `json:"title"`
	Emails    []ContactValue   `json:"emails"`
	Phones    []ContactValue   `json:"phones"`
	URLs      []string         `json:"urls"`
	Addresses []davdoc.Address `json:"addresses"`
	Birthday  string           `json:"birthday"` // YYYY-MM-DD or --MM-DD; "" = none
	Tags      []string         `json:"tags"`
	Starred   bool             `json:"starred"`
	Note      string           `json:"note"`
}

// Save creates or changes a contact. Only the properties that changed are
// written; a type or preference changed rewrites only that line.
func (s *ContactService) Save(in ContactInput) (*Contact, error) {
	ctx := context.Background()
	o, err := s.a.saveDav(ctx, davdoc.Contact, in.ID, in.Book, func(f *davdoc.Fields) error {
		f.Summary, f.Given, f.Family = strPtr(in.Name), strPtr(in.Given), strPtr(in.Family)
		f.Org, f.Title, f.Body = strPtr(in.Org), strPtr(in.Title), in.Note
		f.Emails, f.EmailLabels = labelled(in.Emails)
		f.Phones, f.PhoneLabels = labelled(in.Phones)
		f.URLs, f.Addresses = clean(in.URLs), in.Addresses
		f.Categories = davdoc.SetStarred(cleanTags(in.Tags), in.Starred)
		f.Birthday = nil
		if b := strings.TrimSpace(in.Birthday); b != "" {
			w, err := davdoc.ParseWhen(b)
			if err != nil {
				return &model.ValidationError{Field: "birthday", Msg: err.Error()}
			}
			f.Birthday = &w
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Get(o.ID)
}

// labelled splits the form's values into the values and their labels;
// blank values go, and only the first preferred value stays preferred.
func labelled(vs []ContactValue) ([]string, map[string]davdoc.Label) {
	var out []string
	labels := map[string]davdoc.Label{}
	pref := false
	for _, v := range vs {
		val := strings.TrimSpace(v.Value)
		if val == "" {
			continue
		}
		if _, dup := labels[val]; dup {
			continue
		}
		out = append(out, val)
		l := davdoc.Label{Type: strings.ToLower(strings.TrimSpace(v.Type)), Pref: v.Pref && !pref}
		pref = pref || l.Pref
		labels[val] = l
	}
	return out, labels
}

func clean(vs []string) []string {
	var out []string
	for _, v := range vs {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// Star stars or unstars a contact: the Starred category (decision 0102).
func (s *ContactService) Star(id string, on bool) (*Contact, error) {
	ctx := context.Background()
	o, err := s.a.saveDav(ctx, davdoc.Contact, id, "", func(f *davdoc.Fields) error {
		f.Categories = davdoc.SetStarred(f.Categories, on)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.Get(o.ID)
}

// VCard is a contact's vCard as stored, byte for byte: Share vCard copies
// it where the app cannot save a file.
func (s *ContactService) VCard(id string) (string, error) {
	o, _, err := s.a.getDav(context.Background(), davdoc.Contact, id)
	if err != nil {
		return "", err
	}
	return o.Raw, nil
}

// SaveVCard writes a contact's vCard, byte for byte, to the file dest.
func (s *ContactService) SaveVCard(id, dest string) error {
	raw, err := s.VCard(id)
	if err != nil {
		return err
	}
	return os.WriteFile(dest, []byte(raw), 0o644)
}

// Move moves contacts to another address book, all or none, and says how
// many moved (decision 0079).
func (s *ContactService) Move(ids []string, book string) (int, error) {
	return s.a.moveDav(davdoc.Contact, ids, book)
}

// Delete deletes a contact.
func (s *ContactService) Delete(id string) error { return s.a.deleteDav(davdoc.Contact, id) }

// Edit opens a contact in the app's editor.
func (s *ContactService) Edit(id string) (*editflow.Draft, error) {
	return s.a.editDav(davdoc.Contact, id)
}
