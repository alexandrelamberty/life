package items

import (
	"fmt"

	"life/core/model"
)

// SetWebStatus publishes or unpublishes a website item (decision 0127).
// Publishing sets the publish date to on when given, else keeps the one it
// has, else sets today: a date after today schedules it. Unpublishing
// makes it a draft again and keeps its date, the day it is planned for.
// It reports whether anything changed.
func SetWebStatus(it *model.Item, st model.WebStatus, on, today model.Date) (bool, error) {
	w, ok := it.Meta.(model.WebMeta)
	if !ok {
		return false, &model.ValidationError{Field: "type", Msg: fmt.Sprintf("a %s is no website item: publish it with the globe", it.Type)}
	}
	if err := on.Validate(); err != nil {
		return false, &model.ValidationError{Field: "published", Msg: err.Error()}
	}
	f := w.Web()
	before := *f
	switch st {
	case model.WebPublished:
		switch {
		case on != "":
			f.Published = on
		case f.Published == "":
			f.Published = today
		}
	case model.WebDraft:
		if on != "" {
			f.Published = on
		}
	default:
		return false, &model.ValidationError{Field: "status", Msg: fmt.Sprintf("%q: want draft or published", st)}
	}
	f.Status = st
	return *f != before, nil
}
