package items

import (
	"errors"
	"testing"

	"life/core/model"
)

func TestSetWebStatus(t *testing.T) {
	const today = model.Date("2026-12-21")
	cases := []struct {
		name    string
		from    model.WebFields
		st      model.WebStatus
		on      model.Date
		want    model.WebFields
		changed bool
	}{
		{"publish a draft: today", model.WebFields{Status: model.WebDraft}, model.WebPublished, "",
			model.WebFields{Status: model.WebPublished, Published: today}, true},
		{"publish keeps the planned date", model.WebFields{Status: model.WebDraft, Published: "2027-01-05"}, model.WebPublished, "",
			model.WebFields{Status: model.WebPublished, Published: "2027-01-05"}, true},
		{"publish on a day: scheduled", model.WebFields{Status: model.WebDraft, Published: "2026-12-01"}, model.WebPublished, "2027-02-01",
			model.WebFields{Status: model.WebPublished, Published: "2027-02-01"}, true},
		{"published again: nothing", model.WebFields{Status: model.WebPublished, Published: "2026-12-01"}, model.WebPublished, "",
			model.WebFields{Status: model.WebPublished, Published: "2026-12-01"}, false},
		{"unpublish keeps the date", model.WebFields{Status: model.WebPublished, Published: "2026-12-01", Summary: "S"}, model.WebDraft, "",
			model.WebFields{Status: model.WebDraft, Published: "2026-12-01", Summary: "S"}, true},
		{"draft planned for a day", model.WebFields{Status: model.WebDraft}, model.WebDraft, "2027-03-01",
			model.WebFields{Status: model.WebDraft, Published: "2027-03-01"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			it := &model.Item{Type: model.TypeArticle, Meta: &model.ArticleMeta{WebFields: c.from}}
			changed, err := SetWebStatus(it, c.st, c.on, today)
			if err != nil {
				t.Fatal(err)
			}
			if got := it.Meta.(*model.ArticleMeta).WebFields; got != c.want || changed != c.changed {
				t.Errorf("got %+v changed %v, want %+v %v", got, changed, c.want, c.changed)
			}
		})
	}
	var ve *model.ValidationError
	note := &model.Item{Type: model.TypeNote, Meta: &model.NoteMeta{}}
	if _, err := SetWebStatus(note, model.WebPublished, "", today); !errors.As(err, &ve) {
		t.Errorf("a note: %v", err)
	}
	art := &model.Item{Type: model.TypeArticle, Meta: &model.ArticleMeta{WebFields: model.WebFields{Status: model.WebDraft}}}
	for _, bad := range []struct {
		st model.WebStatus
		on model.Date
	}{{"scheduled", ""}, {model.WebPublished, "soon"}} {
		if _, err := SetWebStatus(art, bad.st, bad.on, today); !errors.As(err, &ve) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	if art.Meta.(*model.ArticleMeta).Status != model.WebDraft {
		t.Error("a refused change changed the item")
	}
}
