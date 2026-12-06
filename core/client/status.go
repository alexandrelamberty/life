package client

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"life/core/merge"
	"life/core/model"
	"life/core/store"
)

// Status is the sync state of this device (`life sync status --json`, the
// desktop status bar). Its JSON is stable.
type Status struct {
	Server        string           `json:"server"`
	DeviceID      string           `json:"device_id"`
	DeviceName    string           `json:"device_name"`
	Cursor        string           `json:"cursor"`
	Epoch         string           `json:"epoch"`
	LastSync      string           `json:"last_sync"`
	LastError     string           `json:"last_error"`
	LastErrorAt   string           `json:"last_error_at"`
	Pending       int              `json:"pending"`
	Rejected      []RejectedChange `json:"rejected"`
	OpenConflicts int              `json:"open_conflicts"`
}

// RejectedChange is an outbox row the server refused as invalid.
type RejectedChange struct {
	Entity string `json:"entity"`
	ID     string `json:"id"`
	Error  string `json:"error"`
}

// Status reads the sync state, the outbox and the open conflicts.
func (c *Client) Status(ctx context.Context) (*Status, error) {
	st := &Status{Rejected: []RejectedChange{}}
	var err error
	for k, p := range map[string]*string{store.StateServerURL: &st.Server, store.StateDeviceID: &st.DeviceID,
		store.StateDeviceName: &st.DeviceName, store.StateCursor: &st.Cursor, store.StateEpoch: &st.Epoch,
		store.StateLastSync: &st.LastSync, store.StateLastError: &st.LastError, store.StateLastErrorAt: &st.LastErrorAt} {
		if *p, err = c.DB.SyncState(ctx, k); err != nil {
			return nil, err
		}
	}
	ob, err := c.DB.Outbox(ctx)
	if err != nil {
		return nil, err
	}
	st.Pending = len(ob)
	for _, o := range ob {
		if o.Rejected {
			st.Rejected = append(st.Rejected, RejectedChange{Entity: string(o.Entity), ID: o.EntityID, Error: o.LastError})
		}
	}
	cs, err := c.DB.Conflicts(ctx, false)
	if err != nil {
		return nil, err
	}
	st.OpenConflicts = len(cs)
	return st, nil
}

// Conflict is a field conflict, a calendar or contact conflict, or a
// conflict copy (`life conflicts --json`, the desktop conflicts view). Its
// JSON is stable.
type Conflict struct {
	ID       string                `json:"id"`
	Kind     string                `json:"kind"` // field | copy | dav
	Entity   string                `json:"entity"`
	ObjectID string                `json:"object_id"`
	Title    string                `json:"title"`
	Fields   []merge.FieldConflict `json:"fields,omitempty"`
	// Properties and Local: a calendar or contact conflict keeps the
	// properties both sides changed and this device's whole version.
	Properties []string `json:"properties,omitempty"`
	Local      string   `json:"local,omitempty"`
	Created    string   `json:"created"`
}

// Conflict kinds.
const (
	ConflictField = "field"
	ConflictCopy  = "copy"
	ConflictDav   = "dav"
)

// Conflicts returns field conflicts (newest first; all includes resolved
// ones), then conflict copies.
func (c *Client) Conflicts(ctx context.Context, all bool) ([]Conflict, error) {
	cs, err := c.DB.Conflicts(ctx, all)
	if err != nil {
		return nil, err
	}
	out := []Conflict{}
	for _, row := range cs {
		cj := Conflict{ID: row.ID, Kind: ConflictField, Entity: string(row.Entity), ObjectID: row.EntityID, Created: row.Created.String()}
		var lv struct {
			Fields     []merge.FieldConflict `json:"fields"`
			Properties []string              `json:"properties"`
			Local      struct {
				Raw string `json:"raw"`
			} `json:"local"`
		}
		json.Unmarshal(row.LosingVersion, &lv)
		cj.Fields = lv.Fields
		if row.Entity == model.EntityDav {
			cj.Kind, cj.Properties, cj.Local = ConflictDav, lv.Properties, lv.Local.Raw
			if o, err := c.DB.DavAny(ctx, row.EntityID); err == nil && o.Summary != nil {
				cj.Title = *o.Summary
			}
		}
		if it, err := c.DB.ItemAny(ctx, row.EntityID); err == nil {
			cj.Title = it.DisplayTitle()
		}
		out = append(out, cj)
	}
	copies, err := c.DB.Items(ctx, store.ItemFilter{Tags: []string{merge.ConflictTag}, Archived: store.ArchivedInclude})
	if err != nil {
		return nil, err
	}
	for _, it := range copies {
		out = append(out, Conflict{ID: it.ID, Kind: ConflictCopy, Entity: string(model.EntityItem), ObjectID: it.ID,
			Title: it.DisplayTitle(), Created: it.Created.String()})
	}
	return out, nil
}

// AmbiguousConflictError: a prefix matches more than one field conflict.
type AmbiguousConflictError struct {
	Ref string
	N   int
}

func (e *AmbiguousConflictError) Error() string {
	return fmt.Sprintf("%q matches %d conflicts; give more of the ID", e.Ref, e.N)
}

// FindConflict finds a field conflict (resolved or not) by ID or unique ID
// prefix.
func (c *Client) FindConflict(ctx context.Context, ref string) (*Conflict, error) {
	cs, err := c.Conflicts(ctx, true)
	if err != nil {
		return nil, err
	}
	var found []Conflict
	for _, x := range cs {
		if x.Kind != ConflictCopy && strings.HasPrefix(x.ID, strings.ToUpper(ref)) {
			found = append(found, x)
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("no field conflict %q: %w", ref, store.ErrNotFound)
	case 1:
		return &found[0], nil
	}
	return nil, &AmbiguousConflictError{Ref: ref, N: len(found)}
}
