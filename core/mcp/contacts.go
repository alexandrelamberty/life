package mcp

import (
	"context"

	"life/core/davdoc"
	"life/core/model"
)

// The contacts toolset: vCards in address books. A change rewrites only the
// properties whose field changed; photos, custom fields and everything the
// fields do not show keep their exact text.

var contactKind = davKind{Kind: davdoc.Contact, One: "contact", Many: "contacts",
	Fields: "name (the full name shown; required), given, family, org, title (job title), emails (list), phones (list), urls (list of websites), " +
		"addresses (list of {type, street, locality, region, code, country}), birthday (YYYY-MM-DD, or --MM-DD without the year), " +
		"categories (list; \"starred\" stars the contact)"}

type contactsSearchInput struct {
	Query string `json:"query,omitempty" jsonschema:"part of a name (accents ignored), e-mail or company, or a phone number (digits compared, 0470… matches +32 470…); empty lists every contact"`
	Limit int    `json:"limit,omitempty" jsonschema:"at most this many contacts; default 50, at most 200"`
}

type contactEntry struct {
	ID          string   `json:"id"`
	Addressbook string   `json:"addressbook" jsonschema:"address book slug"`
	Name        string   `json:"name"`
	Emails      []string `json:"emails"`
	Phones      []string `json:"phones"`
	Updated     string   `json:"updated"`
}

type contactsOutput struct {
	Contacts []contactEntry `json:"contacts" jsonschema:"by name"`
	More     bool           `json:"more"`
}

var contactsSearchTool = NewTool(Tool{Name: "contacts_search", Title: "Find contacts", Access: Read,
	Description: "Find contacts by part of their name, e-mail or company, or by phone number; without a query, list them all. By name."},
	func(ctx context.Context, env *Env, in contactsSearchInput) (contactsOutput, error) {
		n, err := limit(in.Limit)
		if err != nil {
			return contactsOutput{}, err
		}
		objs, err := env.C.Dav.FindContacts(ctx, in.Query)
		if err != nil {
			return contactsOutput{}, err
		}
		books, err := slugs(ctx, env, model.KindAddressbook)
		if err != nil {
			return contactsOutput{}, err
		}
		out := contactsOutput{Contacts: []contactEntry{}, More: len(objs) > n}
		for _, o := range objs[:min(n, len(objs))] {
			e := contactEntry{ID: o.ID, Addressbook: books[o.CollectionID], Name: "(no name)",
				Emails: orEmpty(o.Emails), Phones: orEmpty(o.Phones), Updated: o.Updated.String()}
			if o.Summary != nil && *o.Summary != "" {
				e.Name = *o.Summary
			}
			out.Contacts = append(out.Contacts, e)
		}
		return out, nil
	})

type addressbook struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Contacts    int    `json:"contacts"`
	Default     bool   `json:"default" jsonschema:"new contacts go here when no address book is named"`
}

type addressbooksOutput struct {
	Addressbooks []addressbook `json:"addressbooks"`
}

var addressbooksTool = NewTool(Tool{Name: "addressbooks_list", Title: "List address books", Access: Read,
	Description: "List the address books contacts live in, by slug."},
	func(ctx context.Context, env *Env, _ noInput) (addressbooksOutput, error) {
		cs, err := env.C.Collections.List(ctx, model.KindAddressbook)
		if err != nil {
			return addressbooksOutput{}, err
		}
		out := addressbooksOutput{Addressbooks: []addressbook{}}
		for _, c := range cs {
			out.Addressbooks = append(out.Addressbooks, addressbook{Slug: c.Slug, Name: c.DisplayName,
				Description: c.Description, Contacts: c.Count, Default: len(c.DefaultFor) > 0})
		}
		return out, nil
	})

func init() {
	register(Toolset{
		Name:        "contacts",
		Description: "Contacts: people and organisations in address books, with e-mails, phones, addresses and birthdays.",
		Tools: []Tool{
			contactsSearchTool,
			davGetTool(contactKind),
			davCreateTool(contactKind, "", nil, nil),
			davUpdateTool(contactKind, nil),
			addressbooksTool,
		},
	})
}
