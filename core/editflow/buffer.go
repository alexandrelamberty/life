// Package editflow implements editing an item in an external editor
// (section 10, "Edit flow"): the buffer in the state directory, the
// validate-and-reopen loop, and `life recover` for buffers left behind by a
// crash. The desktop app's "Edit in $EDITOR" uses the same code (decision
// 0011).
package editflow

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"life/core/davdoc"
	"life/core/model"
)

// Sidecar is stored next to each buffer as <id>.json. It records what the
// buffer was rendered from, so an edit can be finished after a crash.
type Sidecar struct {
	ID         string          `json:"id"`
	Type       model.ItemType  `json:"type"`
	New        bool            `json:"new"`        // a `new` buffer: the item is not in the database yet
	Hash       string          `json:"hash"`       // sha256 of the rendered buffer
	Rev        int64           `json:"rev"`        // item rev when rendered
	Updated    model.Timestamp `json:"updated"`    // item updated when rendered
	Created    model.Timestamp `json:"created"`    // read-only, restored if edited
	Collection string          `json:"collection"` // notebook slug when rendered
	Base       string          `json:"base"`       // rendered text, the base of a later 3-way merge (M2)
	Started    model.Timestamp `json:"started"`
	Owner      *Owner          `json:"owner,omitempty"` // the process that has it open; nil in buffers from before M5

	// An event, task, journal entry or contact (M4) has Entity "dav", its
	// Kind instead of Type, its UID, and Raw: the object's text when
	// rendered, the base of the merge in step 7 (Base is not needed).
	Entity string      `json:"entity,omitempty"` // "" = an item
	Kind   davdoc.Kind `json:"kind,omitempty"`
	UID    string      `json:"uid,omitempty"`
	Raw    string      `json:"raw,omitempty"`
}

// IsDav reports whether the buffer holds a DAV object.
func (sc *Sidecar) IsDav() bool { return sc.Entity == EntityDav }

// EntityDav is the Sidecar.Entity of DAV objects.
const EntityDav = "dav"

func hashOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Buffers is the edits/ directory.
type Buffers struct{ Dir string }

func (b Buffers) mdPath(id string) string   { return filepath.Join(b.Dir, id+".md") }
func (b Buffers) jsonPath(id string) string { return filepath.Join(b.Dir, id+".json") }

// ErrInProgress means a buffer for this item already exists.
var ErrInProgress = errors.New("an edit of this item is already in progress")

// create writes a new buffer and its sidecar. The sidecar is written first
// and both are written atomically, so a crash never leaves a buffer without
// one.
func (b Buffers) create(sc *Sidecar, rendered []byte) error {
	if err := os.MkdirAll(b.Dir, 0o700); err != nil {
		return err
	}
	if _, err := os.Stat(b.mdPath(sc.ID)); err == nil {
		return fmt.Errorf("%w: %s (finish it with: life recover)", ErrInProgress, b.mdPath(sc.ID))
	}
	sc.Hash = hashOf(rendered)
	sc.Base = string(rendered)
	if err := b.writeSidecar(sc); err != nil {
		return err
	}
	return writeAtomic(b.mdPath(sc.ID), rendered)
}

func (b Buffers) writeSidecar(sc *Sidecar) error {
	js, err := json.MarshalIndent(sc, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(b.jsonPath(sc.ID), js)
}

// read returns a buffer's sidecar and current content.
func (b Buffers) read(id string) (*Sidecar, []byte, error) {
	js, err := os.ReadFile(b.jsonPath(id))
	if err != nil {
		return nil, nil, err
	}
	var sc Sidecar
	if err := json.Unmarshal(js, &sc); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", b.jsonPath(id), err)
	}
	content, err := os.ReadFile(b.mdPath(id))
	if err != nil {
		return nil, nil, err
	}
	return &sc, content, nil
}

func (b Buffers) write(id string, content []byte) error { return writeAtomic(b.mdPath(id), content) }

// remove deletes a buffer and its sidecar.
func (b Buffers) remove(id string) error {
	err1 := os.Remove(b.mdPath(id))
	err2 := os.Remove(b.jsonPath(id))
	if errors.Is(err1, fs.ErrNotExist) {
		err1 = nil
	}
	if errors.Is(err2, fs.ErrNotExist) {
		err2 = nil
	}
	return errors.Join(err1, err2)
}

// Pending describes a buffer left in edits/.
type Pending struct {
	ID       string         `json:"id"`
	Type     model.ItemType `json:"type,omitempty"`
	Kind     davdoc.Kind    `json:"kind,omitempty"` // a DAV object: event, task, journal or contact
	New      bool           `json:"new"`
	Changed  bool           `json:"changed"` // the buffer differs from what was rendered
	Title    string         `json:"title"`
	Started  time.Time      `json:"started"`
	Modified time.Time      `json:"modified"`
	Path     string         `json:"path"`
	// InUse is another running process that has the buffer open (the
	// desktop app, or a `life` command still in its editor); nil when none does.
	InUse *Owner `json:"in_use,omitempty"`
}

// List returns the buffers in edits/, oldest first. A buffer without a
// sidecar (written by hand) is skipped.
func (b Buffers) List() ([]Pending, error) {
	entries, err := os.ReadDir(b.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Pending
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".md")
		if !ok || e.IsDir() {
			continue
		}
		sc, content, err := b.read(id)
		if err != nil {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		p := Pending{ID: id, Type: sc.Type, Kind: sc.Kind, New: sc.New, Changed: hashOf(content) != sc.Hash,
			Started: sc.Started.Time, Modified: info.ModTime(), Path: b.mdPath(id)}
		if sc.Owner.alive() && sc.Owner.PID != os.Getpid() {
			p.InUse = sc.Owner
		}
		p.Title = titleOf(content)
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started.Before(out[j].Started) })
	return out, nil
}

// titleOf finds a display title in a buffer without fully parsing it (the
// buffer may be invalid).
func titleOf(content []byte) string {
	for _, line := range strings.Split(string(content), "\n") {
		for _, key := range []string{"title:", "summary:", "name:"} {
			if v, ok := strings.CutPrefix(line, key); ok {
				if v = strings.Trim(strings.TrimSpace(v), `"'`); v != "" {
					return v
				}
			}
		}
	}
	return ""
}

// writeAtomic writes via a temporary file and rename, so a reader (or a
// crash) never sees a half-written file.
func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}
