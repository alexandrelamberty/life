package editflow

import (
	"fmt"
	"os"
)

// Owner is the process that has a buffer open: a `life` command running the
// editor, or the desktop app showing it in its editor. `life recover` leaves
// a buffer alone while its owner still runs.
type Owner struct {
	PID     int    `json:"pid"`
	Program string `json:"program"`
}

func (o *Owner) String() string { return fmt.Sprintf("%s (pid %d)", o.Program, o.PID) }

// alive reports whether the owner process still runs. A process ID reused by
// an unrelated process after a crash keeps the buffer marked in use until
// that process exits; `life recover` then names it, so the user can tell.
func (o *Owner) alive() bool {
	if o == nil || o.PID <= 0 {
		return false
	}
	if o.PID == os.Getpid() {
		return true
	}
	return processAlive(o.PID)
}

// ErrInUse means another running process has the buffer open.
type ErrInUse struct {
	ID    string
	Owner Owner
}

func (e *ErrInUse) Error() string {
	return fmt.Sprintf("the edit of %s is open in %s; finish it there", e.ID, e.Owner.String())
}

// owner returns the current process as an owner.
func (f *Flow) owner() *Owner {
	p := f.Program
	if p == "" {
		p = "life"
	}
	return &Owner{PID: os.Getpid(), Program: p}
}
