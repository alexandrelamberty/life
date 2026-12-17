package services

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestContacts(t *testing.T) {
	a, _ := newApp(t, newEnv(t), nil)
	s := a.Contacts
	c := must[*Contact](t)(s.Save(ContactInput{Name: "Ada Lovelace", Given: "Ada", Family: "Lovelace", Org: "Analytical",
		Emails: []ContactValue{{Value: "ada@example.org", Type: "home"}, {Value: " "}},
		Phones: []ContactValue{{Value: "+32 470 12 34 56", Type: "cell", Pref: true}},
		URLs:   []string{"https://ada.example", ""}, Tags: []string{"#maths"}, Birthday: "--12-10"}))
	if c.Book != "contacts" || len(c.Emails) != 1 || c.Birthday.Date != "--12-10" || c.Version != "4.0" ||
		!strings.HasPrefix(c.Ref, "dav:addressbooks/contacts/") {
		t.Errorf("saved %+v", c)
	}
	if c.Emails[0] != (ContactValue{Value: "ada@example.org", Type: "home"}) ||
		c.Phones[0] != (ContactValue{Value: "+32 470 12 34 56", Type: "cell", Pref: true}) {
		t.Errorf("labels %+v %+v", c.Emails, c.Phones)
	}
	if !slices.Equal(c.URLs, []string{"https://ada.example"}) || !slices.Equal(c.Tags, []string{"maths"}) || c.Starred {
		t.Errorf("urls %q tags %q starred %v", c.URLs, c.Tags, c.Starred)
	}
	must[*Contact](t)(s.Save(ContactInput{Name: "Grace Hopper"}))
	if got := must[[]ContactSummary](t)(s.Search("0470 12 34")); len(got) != 1 || got[0].ID != c.ID || got[0].Org != "Analytical" {
		t.Errorf("by phone %+v", got)
	}
	if got := must[[]ContactSummary](t)(s.Search("analytical")); len(got) != 1 || got[0].ID != c.ID {
		t.Errorf("by company %+v", got)
	}
	if got := must[[]ContactSummary](t)(s.List()); len(got) != 2 || got[0].Name != "Ada Lovelace" {
		t.Errorf("list %+v", got)
	}

	// A second number made the preferred one: only the lines that changed
	// are rewritten, and the list shows the preferred number.
	before := must[string](t)(s.VCard(c.ID))
	in := ContactInput{ID: c.ID, Name: c.Name, Given: c.Given, Family: c.Family, Org: c.Org, Emails: c.Emails,
		Phones: []ContactValue{{Value: "+32 470 12 34 56", Type: "cell"}, {Value: "+32 2 123 45 67", Type: "work", Pref: true}},
		URLs:   c.URLs, Tags: c.Tags, Birthday: c.Birthday.Date}
	got := must[*Contact](t)(s.Save(in))
	if len(got.Phones) != 2 || got.Phones[0].Pref || !got.Phones[1].Pref || got.Phones[1].Type != "work" {
		t.Errorf("phones %+v", got.Phones)
	}
	after := must[string](t)(s.VCard(c.ID))
	for _, l := range strings.Split(before, "\r\n") {
		if strings.HasPrefix(l, "EMAIL") || strings.HasPrefix(l, "URL") || strings.HasPrefix(l, "FN") {
			if !strings.Contains(after, l+"\r\n") {
				t.Errorf("line %q was rewritten:\n%s", l, after)
			}
		}
	}
	if !strings.Contains(after, "TEL;VALUE=TEXT;TYPE=cell:+32 470 12 34 56\r\n") ||
		!strings.Contains(after, "TEL;VALUE=TEXT;TYPE=work;PREF=1:+32 2 123 45 67\r\n") {
		t.Errorf("phones written:\n%s", after)
	}
	if l := must[[]ContactSummary](t)(s.Search("ada")); len(l) != 1 || l[0].Phone != "+32 2 123 45 67" {
		t.Errorf("preferred phone %+v", l)
	}

	// Starred is a category; it keeps the tags.
	st := must[*Contact](t)(s.Star(c.ID, true))
	if !st.Starred || !slices.Equal(st.Tags, []string{"maths"}) {
		t.Errorf("starred %+v", st)
	}
	if l := must[[]ContactSummary](t)(s.Search("ada")); !l[0].Starred {
		t.Error("the list does not show the star")
	}
	if raw := must[string](t)(s.VCard(c.ID)); !strings.Contains(raw, "CATEGORIES:maths,starred\r\n") {
		t.Errorf("starred written:\n%s", raw)
	}
	if st = must[*Contact](t)(s.Star(c.ID, false)); st.Starred {
		t.Error("still starred")
	}

	// Duplicates and the same company, across address books.
	dup := must[*Contact](t)(s.Save(ContactInput{Name: "A. Lovelace", Org: "ANALYTICAL", Title: "Clerk",
		Phones: []ContactValue{{Value: "0470 12 34 56"}}}))
	got = must[*Contact](t)(s.Get(c.ID))
	if len(got.Duplicates) != 1 || got.Duplicates[0].ID != dup.ID || got.Duplicates[0].Reason != "phone" {
		t.Errorf("duplicates %+v", got.Duplicates)
	}
	if len(got.SameCompany) != 1 || got.SameCompany[0].ID != dup.ID || got.SameCompany[0].Title != "Clerk" {
		t.Errorf("same company %+v", got.SameCompany)
	}

	dest := filepath.Join(t.TempDir(), "ada.vcf")
	if err := s.SaveVCard(c.ID, dest); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dest); string(b) != must[string](t)(s.VCard(c.ID)) {
		t.Error("the saved vCard differs from the stored one")
	}
	if _, err := s.Save(ContactInput{Name: "x", Birthday: "tomorrow"}); err == nil {
		t.Error("bad birthday accepted")
	}
	if err := s.Delete(c.ID); err != nil {
		t.Fatal(err)
	}
}

func TestLabelled(t *testing.T) {
	vals, labels := labelled([]ContactValue{{Value: " a ", Type: " Work ", Pref: true}, {Value: "b", Pref: true}, {Value: "a"}, {Value: ""}})
	if !slices.Equal(vals, []string{"a", "b"}) {
		t.Errorf("values %q", vals)
	}
	if l := labels["a"]; l.Type != "work" || !l.Pref {
		t.Errorf("a %+v", l)
	}
	if labels["b"].Pref {
		t.Error("two preferred values")
	}
}
