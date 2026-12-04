package merge

import (
	"fmt"
	"slices"

	"life/core/model"
)

// ConflictTag marks conflict copies.
const ConflictTag = "conflict"

// ConflictCopy builds the item that keeps a local body diff3 could not merge
// (section 9, "Body conflict copy"): same type and fields as merged, the
// local body, title "<title> (conflict <device> <date>)", tag conflict and a
// link to the original. It is a new item (id, rev 0) in the same notebook.
// now is passed in so the function stays pure.
func ConflictCopy(merged *model.Item, localBody, id, device string, now model.Timestamp) *model.Item {
	c := *merged
	c.ID, c.Rev, c.Deleted = id, 0, false
	c.Body = localBody
	c.Title = fmt.Sprintf("%s (conflict %s %s)", merged.DisplayTitle(), device, now.Time.Format(model.DateLayout))
	c.Tags = slices.Clone(merged.Tags)
	if !slices.Contains(c.Tags, ConflictTag) {
		c.Tags = append(c.Tags, ConflictTag)
	}
	c.Links = append(slices.Clone(merged.Links), model.Ref{ItemID: merged.ID})
	c.Pinned = false
	c.Extra = map[string]any{}
	for k, v := range merged.Extra {
		c.Extra[k] = v
	}
	c.Created, c.Updated = now, now
	return &c
}
