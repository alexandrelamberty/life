package ical

import "testing"

func TestMatchCard(t *testing.T) {
	o, err := Parse(card("VERSION:4.0", "UID:c1", "FN:Émile Zola", "EMAIL;TYPE=work:emile@example.com", "TEL:+33 1 23"), "")
	if err != nil {
		t.Fatal(err)
	}
	tm := func(text, typ string) []TextMatch { return []TextMatch{{Text: text, MatchType: typ}} }
	tests := []struct {
		name  string
		f     CardFilter
		match bool
	}{
		{"empty filter", CardFilter{}, true},
		{"FN contains, unicode casemap", CardFilter{Props: []CardPropFilter{{Name: "FN", TextMatches: tm("émile", "")}}}, true},
		{"FN equals", CardFilter{Props: []CardPropFilter{{Name: "FN", TextMatches: tm("émile zola", "equals")}}}, true},
		{"FN starts-with", CardFilter{Props: []CardPropFilter{{Name: "FN", TextMatches: tm("zola", "starts-with")}}}, false},
		{"EMAIL ends-with", CardFilter{Props: []CardPropFilter{{Name: "EMAIL", TextMatches: tm("@example.com", "ends-with")}}}, true},
		{"TEL contains", CardFilter{Props: []CardPropFilter{{Name: "TEL", TextMatches: tm("1 23", "")}}}, true},
		{"anyof: one hit is enough", CardFilter{Props: []CardPropFilter{
			{Name: "FN", TextMatches: tm("nobody", "")}, {Name: "EMAIL", TextMatches: tm("emile", "")}}}, true},
		{"allof: both needed", CardFilter{AllOf: true, Props: []CardPropFilter{
			{Name: "FN", TextMatches: tm("nobody", "")}, {Name: "EMAIL", TextMatches: tm("emile", "")}}}, false},
		{"prop not defined", CardFilter{Props: []CardPropFilter{{Name: "NICKNAME", IsNotDefined: true}}}, true},
		{"prop defined", CardFilter{Props: []CardPropFilter{{Name: "EMAIL"}}}, true},
		{"param match", CardFilter{Props: []CardPropFilter{{Name: "EMAIL",
			Params: []ParamFilter{{Name: "TYPE", TextMatch: &TextMatch{Text: "work", MatchType: "equals"}}}}}}, true},
		{"negated", CardFilter{Props: []CardPropFilter{{Name: "FN", TextMatches: []TextMatch{{Text: "zola", Negate: true}}}}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := o.MatchCard(tt.f)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.match {
				t.Errorf("match = %v, want %v", got, tt.match)
			}
		})
	}
}
