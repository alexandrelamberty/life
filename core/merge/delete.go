package merge

// Outcome says how to reconcile a local change with a remote change to the
// same object when either is a delete (section 9, "Delete versus edit").
type Outcome int

const (
	// MergeBoth: both sides wrote the object; merge field by field.
	MergeBoth Outcome = iota
	// KeepLocal: local edit, remote delete. The edit wins: the object is
	// recreated with the local content on top of the tombstone; notify.
	KeepLocal
	// KeepRemote: local delete, remote edit. The edit wins: the local delete
	// is dropped and the remote version kept; notify.
	KeepRemote
	// BothDeleted: nothing to do but drop the local delete.
	BothDeleted
)

func (o Outcome) String() string {
	switch o {
	case MergeBoth:
		return "merge"
	case KeepLocal:
		return "keep-local"
	case KeepRemote:
		return "keep-remote"
	case BothDeleted:
		return "both-deleted"
	}
	return "unknown"
}

// Resolve applies the delete-versus-edit table. Losing an edit is worse than
// seeing an object come back, so an edit always beats a delete.
func Resolve(localDeleted, remoteDeleted bool) Outcome {
	switch {
	case localDeleted && remoteDeleted:
		return BothDeleted
	case localDeleted:
		return KeepRemote
	case remoteDeleted:
		return KeepLocal
	}
	return MergeBoth
}
