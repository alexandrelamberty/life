package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"life/core/davdoc"
	"life/core/model"
)

func (e *env) contactCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "contact",
		Aliases: []string{"contacts"},
		Short:   "Contacts: list, find, show, new, edit, rm",
		Args:    noArgs,
		RunE:    func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(e.contactListCmd(), e.contactFindCmd(), e.contactNewCmd(), e.davShowCmd(davdoc.Contact),
		e.davEditCmd(davdoc.Contact), e.davRmCmd(davdoc.Contact), e.davMvCmd(davdoc.Contact))
	return cmd
}

func (e *env) contactListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "All contacts by name",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return e.listContacts(cmd.Context(), "")
		},
	}
}

func (e *env) contactFindCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "find <query>",
		Short: "Contacts whose name, e-mail, phone number or company contains the query",
		Args:  minArgs(1, "<query>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			return e.listContacts(cmd.Context(), strings.Join(args, " "))
		},
	}
}

// contactJSON is a contact in `life contact list --json` (docs/setup.md).
type contactJSON struct {
	ID          string   `json:"id"`
	Addressbook string   `json:"addressbook"`
	Name        string   `json:"name"`
	Emails      []string `json:"emails"`
	Phones      []string `json:"phones"`
}

func (e *env) listContacts(ctx context.Context, query string) error {
	a, err := e.open(ctx)
	if err != nil {
		return err
	}
	objs, err := a.dav.FindContacts(ctx, query)
	if err != nil {
		return err
	}
	books := map[string]string{}
	if cs, err := a.db.Collections(ctx, model.KindAddressbook); err == nil {
		for _, c := range cs {
			books[c.ID] = c.Slug
		}
	}
	rows := make([]contactJSON, 0, len(objs))
	for _, o := range objs {
		r := contactJSON{ID: o.ID, Addressbook: books[o.CollectionID], Name: davTitle(o), Emails: o.Emails, Phones: o.Phones}
		if r.Emails == nil {
			r.Emails = []string{}
		}
		if r.Phones == nil {
			r.Phones = []string{}
		}
		rows = append(rows, r)
	}
	if e.format == "json" {
		return writeJSON(e.stdout, rows)
	}
	if len(rows) == 0 && e.format != "plain" {
		fmt.Fprintln(e.stderr, "no contacts")
		return nil
	}
	tb := e.newTable("ID", "NAME", "EMAIL", "PHONE")
	first := func(ss []string) string {
		if len(ss) == 0 {
			return ""
		}
		if len(ss) > 1 && !tb.plain {
			return fmt.Sprintf("%s (+%d)", ss[0], len(ss)-1)
		}
		return strings.Join(ss, ", ")
	}
	for _, r := range rows {
		id, name := shortID(r.ID), truncate(r.Name, 40)
		if tb.plain {
			id, name = r.ID, r.Name
		}
		tb.row(id, name, first(r.Emails), first(r.Phones))
	}
	tb.flush()
	return nil
}

func (e *env) contactNewCmd() *cobra.Command {
	var emails, phones []string
	var org, book string
	var noEdit bool
	cmd := &cobra.Command{
		Use:   "new [name]",
		Short: "Add a contact (opens the editor unless --no-edit or text is piped on stdin)",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			name := strings.TrimSpace(strings.Join(args, " "))
			if noEdit && name == "" {
				return usagef("--no-edit needs a name: life contact new \"Ann Lee\" --no-edit")
			}
			a, err := e.open(ctx)
			if err != nil {
				return err
			}
			f := davdoc.Fields{Emails: emails, Phones: phones}
			if name != "" {
				f.Summary = &name
			}
			if org != "" {
				f.Org = &org
			}
			edit := !noEdit
			if body, ok, err := e.readBody(); err != nil {
				return err
			} else if ok {
				f.Body, edit = body, name == ""
			}
			return e.saveNew(ctx, a, davdoc.Contact, book, f, edit)
		},
	}
	cmd.Flags().StringArrayVar(&emails, "email", nil, "e-mail address (repeatable)")
	cmd.Flags().StringArrayVar(&phones, "phone", nil, "phone number (repeatable)")
	cmd.Flags().StringVar(&org, "org", "", "organisation")
	cmd.Flags().StringVar(&book, "addressbook", "", "address book slug (default: life collections default, or the only one)")
	cmd.Flags().BoolVar(&noEdit, "no-edit", false, "save without opening the editor")
	e.completeCollections(cmd, "addressbook", model.KindAddressbook)
	return cmd
}
