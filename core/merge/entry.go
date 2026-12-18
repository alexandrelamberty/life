package merge

import "life/core/model"

// EntryState merges a device's read and starred state of a feed entry with
// the server's (decision 0116). Each flag merges three ways against base:
// the side that changed it gives its value. Without a base (an entry this
// device has not seen settle), read is sticky (read on either side stays
// read) and starred follows the server. Both sides of a flag can only
// differ from the base the same way, so a flag never conflicts.
func EntryState(base *model.EntryState, local, remote model.EntryState) model.EntryState {
	out := remote
	if base == nil {
		out.Read = local.Read || remote.Read
		return out
	}
	if remote.Read == base.Read {
		out.Read = local.Read
	}
	if remote.Starred == base.Starred {
		out.Starred = local.Starred
	}
	return out
}
