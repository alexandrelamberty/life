package mcp

import (
	"strings"
	"testing"
)

func TestContacts(t *testing.T) {
	c := openDavClient(t)
	cs := connect(t, c, Options{Toolsets: []string{"contacts"}})
	var ada, bob davSummary
	decode(t, cs, "contact_create", map[string]any{"fields": map[string]any{
		"name": "Ada Lovelace", "given": "Ada", "family": "Lovelace", "emails": []string{"ada@example.org"},
		"phones": []string{"+32 470 12 34 56"}, "birthday": "--12-10",
		"addresses": []map[string]string{{"type": "home", "street": "Rue Haute 3", "locality": "Bruxelles", "country": "Belgium"}}},
		"body": "Met at the conference."}, &ada)
	decode(t, cs, "contact_create", map[string]any{"fields": map[string]any{"name": "Bob Martin", "org": "Acme"}}, &bob)
	if ada.Collection != "contacts" || ada.Fields["birthday"] != "--12-10" {
		t.Errorf("ada %+v", ada)
	}

	tests := []struct {
		query, want string
	}{
		{"", "Ada Lovelace, Bob Martin"},
		{"love", "Ada Lovelace"},
		{"ADA@EXAMPLE", "Ada Lovelace"},
		{"0470 12 34 56", "Ada Lovelace"},
		{"nobody", ""},
	}
	for _, tt := range tests {
		var out contactsOutput
		decode(t, cs, "contacts_search", map[string]any{"query": tt.query}, &out)
		var names []string
		for _, e := range out.Contacts {
			names = append(names, e.Name)
		}
		if got := strings.Join(names, ", "); got != tt.want {
			t.Errorf("search %q: %q, want %q", tt.query, got, tt.want)
		}
	}

	// A property the fields do not show keeps its bytes.
	o, err := c.Dav.Resolve(ctx, contactKind.Kind, ada.ID)
	if err != nil {
		t.Fatal(err)
	}
	photo := "PHOTO;ENCODING=b;TYPE=JPEG:/9j/4AAQSkZJRgABAQ\r\n"
	if err := c.Dav.SaveRaw(ctx, o, strings.Replace(o.Raw, "END:VCARD", photo+"END:VCARD", 1), ""); err != nil {
		t.Fatal(err)
	}
	var got davFull
	decode(t, cs, "contact_get", map[string]any{"ref": "Ada Lovelace"}, &got)
	if got.Body != "Met at the conference." || len(got.Fields["addresses"].([]any)) != 1 {
		t.Errorf("get %+v", got)
	}
	var up davSummary
	decode(t, cs, "contact_update", map[string]any{"ref": ada.ID, "updated": got.Updated,
		"fields": map[string]any{"phones": []string{"+32 470 12 34 56", "+32 2 555 00 00"}, "title": "Analyst"}}, &up)
	if len(up.Fields["phones"].([]any)) != 2 || up.Fields["title"] != "Analyst" {
		t.Errorf("updated %v", up.Fields)
	}
	o, _ = c.Dav.Resolve(ctx, contactKind.Kind, ada.ID)
	if !strings.Contains(o.Raw, photo) || !strings.Contains(o.Raw, "TITLE:Analyst") {
		t.Errorf("raw:\n%s", o.Raw)
	}

	for _, tt := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"contact_create", map[string]any{"fields": map[string]any{"org": "Nameless"}}, "a contact needs a name"},
		{"contact_create", map[string]any{"fields": map[string]any{"name": "X", "birthday": "1990-01-01 10:00"}}, "a birthday is a date"},
		{"contact_create", map[string]any{"fields": map[string]any{"name": "X", "summary": "y"}}, `"summary": a contact has the fields name`},
		{"contact_update", map[string]any{"ref": bob.ID, "updated": "2000-01-01T00:00:00.000Z", "fields": map[string]any{"org": "B"}}, "changed since you read it"},
		{"contact_update", map[string]any{"ref": bob.ID, "updated": bob.Updated, "collection": "work"}, `no address book "work"`},
	} {
		if err := fails(t, cs, tt.tool, tt.args); !strings.Contains(err, tt.want) {
			t.Errorf("%s %v: %q, want %q", tt.tool, tt.args, err, tt.want)
		}
	}

	var books addressbooksOutput
	decode(t, cs, "addressbooks_list", map[string]any{}, &books)
	if len(books.Addressbooks) != 1 || books.Addressbooks[0].Slug != "contacts" || books.Addressbooks[0].Contacts != 2 {
		t.Errorf("address books %+v", books.Addressbooks)
	}
}
