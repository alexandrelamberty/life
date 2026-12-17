package davdoc

import (
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Card is what the duplicate finder compares of a contact.
type Card struct {
	ID     string
	Name   string // FN
	Emails []string
	Phones []string
}

// Reasons two contacts are taken for the same person, strongest first.
const (
	SamePhone = "phone"
	SameEmail = "email"
	SameName  = "name"
)

// Duplicate is a pair of contacts that look like the same person: A < B by
// ID, and the strongest reason found.
type Duplicate struct {
	A, B   string
	Reason string
}

// minPhoneDigits is the shortest number compared: shorter ones (an
// extension, a short code) match too much.
const minPhoneDigits = 6

// phoneTail is the last digits a number is compared by, so that a number
// with its country code and the national one match: +32 470 12 34 56,
// 0032 470… and 0470 12 34 56; +32 81 22 33 44 and 081 22 33 44.
const phoneTail = 8

// PhoneKey is the form phone numbers are compared in: digits only, the
// last eight of a longer number; "" for a number too short to compare.
func PhoneKey(p string) string {
	var b strings.Builder
	for _, r := range p {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := b.String()
	if len(d) < minPhoneDigits {
		return ""
	}
	if len(d) > phoneTail {
		d = d[len(d)-phoneTail:]
	}
	return d
}

// Fold lower-cases s and removes its accents (Raphaël → raphael), for
// comparing and searching names.
func Fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(s) {
		if !unicode.Is(unicode.Mn, r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// NameKey is the form names are compared in: folded words in sorted
// order, so "Dubois, Raphaël" and "Raphael Dubois" match; "" for a name of
// one word, which matches too much.
func NameKey(name string) string {
	words := strings.FieldsFunc(Fold(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) < 2 {
		return ""
	}
	slices.Sort(words)
	return strings.Join(words, " ")
}

// Duplicates finds the pairs of contacts that share a phone number, an
// e-mail address (any case) or a name of two words or more (accents and
// word order ignored). Each pair comes once, with its strongest reason,
// sorted by A then B. It is pure: the caller drops the pairs the user
// said are not the same.
func Duplicates(cards []Card) []Duplicate {
	reasons := map[[2]string]string{}
	rank := map[string]int{SamePhone: 0, SameEmail: 1, SameName: 2}
	index := func(reason string, keys func(Card) []string) {
		seen := map[string][]string{} // key → IDs
		for _, c := range cards {
			done := map[string]bool{}
			for _, k := range keys(c) {
				if k == "" || done[k] {
					continue
				}
				done[k] = true
				for _, other := range seen[k] {
					if other == c.ID {
						continue
					}
					p := [2]string{min(other, c.ID), max(other, c.ID)}
					if r, ok := reasons[p]; !ok || rank[reason] < rank[r] {
						reasons[p] = reason
					}
				}
				seen[k] = append(seen[k], c.ID)
			}
		}
	}
	index(SamePhone, func(c Card) []string {
		var ks []string
		for _, p := range c.Phones {
			ks = append(ks, PhoneKey(p))
		}
		return ks
	})
	index(SameEmail, func(c Card) []string {
		var ks []string
		for _, e := range c.Emails {
			ks = append(ks, strings.ToLower(strings.TrimSpace(e)))
		}
		return ks
	})
	index(SameName, func(c Card) []string { return []string{NameKey(c.Name)} })

	out := make([]Duplicate, 0, len(reasons))
	for p, r := range reasons {
		out = append(out, Duplicate{A: p[0], B: p[1], Reason: r})
	}
	slices.SortFunc(out, func(x, y Duplicate) int {
		if c := strings.Compare(x.A, y.A); c != 0 {
			return c
		}
		return strings.Compare(x.B, y.B)
	})
	return out
}
