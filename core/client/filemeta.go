package client

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"life/core/model"
	"life/core/shares"
	"life/core/store"
)

// What this device keeps about the files of its shares (decisions 0104 and
// 0105): pinned folders, and a file's tags and the items it is linked to.
// They are in the settings table, as the shares are: per device, not
// synced, no outbox row (a share's name only means something on the
// device that has it).
//
//   - files.pinned: the pinned folders, as a JSON list in the menu's order;
//   - file.<share>:<path>: a file's FileMeta as JSON (share names have no ':').
//
// Renaming, moving or deleting a file or folder through the app carries
// them along (MoveFileMeta, DropFileMeta); a change made on the share by
// another program leaves them on the old path.

// SettingPinnedFolders keeps the pinned folders.
const SettingPinnedFolders = "files.pinned"

const settingFileMetaPrefix = "file."

// maxPinnedFolders is how many folders a device pins.
const maxPinnedFolders = 50

// maxFileTags and maxFileLinks bound a file's meta.
const (
	maxFileTags  = 50
	maxFileLinks = 100
)

// PinnedFolder is a folder of a share kept in Files' Pinned list.
type PinnedFolder struct {
	Share string `json:"share"`
	Path  string `json:"path"` // "" = the share's root
}

// FileMeta is what Life keeps about a file of a share.
type FileMeta struct {
	Tags  []string    `json:"tags,omitempty"`
	Links []model.Ref `json:"links,omitempty"` // items, events, tasks, journal entries, contacts
}

// Empty reports whether m keeps nothing.
func (m FileMeta) Empty() bool { return len(m.Tags) == 0 && len(m.Links) == 0 }

func fileMetaKey(share, p string) string { return settingFileMetaPrefix + share + ":" + p }

// normalizeFileMeta checks and cleans m: tags normalised and valid, links
// without repeats, within the bounds.
func normalizeFileMeta(m FileMeta) (FileMeta, error) {
	out := FileMeta{}
	for _, t := range model.NormalizeTags(m.Tags) {
		t = strings.TrimPrefix(t, "#")
		if err := model.ValidateTag(t); err != nil {
			return FileMeta{}, err
		}
		out.Tags = append(out.Tags, t)
	}
	out.Tags = model.NormalizeTags(out.Tags)
	seen := map[string]bool{}
	for _, l := range m.Links {
		k := l.String()
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out.Links = append(out.Links, l)
	}
	if len(out.Tags) > maxFileTags {
		return FileMeta{}, &model.ValidationError{Field: "tags", Msg: fmt.Sprintf("at most %d on a file", maxFileTags)}
	}
	if len(out.Links) > maxFileLinks {
		return FileMeta{}, &model.ValidationError{Field: "links", Msg: fmt.Sprintf("at most %d on a file", maxFileLinks)}
	}
	return out, nil
}

// cleanFilePath checks a path of a share; the root ("") has no meta.
func cleanFilePath(p string) (string, error) {
	c, err := shares.Clean(p)
	if err != nil {
		return "", &model.ValidationError{Field: "path", Msg: "no .. in a path"}
	}
	return c, nil
}

// FileMeta returns what is kept about a file (empty when nothing).
func (c *Client) FileMeta(ctx context.Context, share, p string) (FileMeta, error) {
	p, err := cleanFilePath(p)
	if err != nil {
		return FileMeta{}, err
	}
	v, err := c.DB.Setting(ctx, fileMetaKey(share, p))
	if err != nil || v == "" {
		return FileMeta{}, err
	}
	var m FileMeta
	if err := json.Unmarshal([]byte(v), &m); err != nil {
		return FileMeta{}, nil // unreadable: as if none
	}
	return m, nil
}

// SetFileMeta keeps m for a file and returns it as kept; an empty m
// forgets the file.
func (c *Client) SetFileMeta(ctx context.Context, share, p string, m FileMeta) (FileMeta, error) {
	p, err := cleanFilePath(p)
	if err != nil {
		return FileMeta{}, err
	}
	if p == "" {
		return FileMeta{}, &model.ValidationError{Field: "path", Msg: "the share's root has no tags or links"}
	}
	if _, err := c.Share(ctx, share); err != nil {
		return FileMeta{}, err
	}
	m, err = normalizeFileMeta(m)
	if err != nil {
		return FileMeta{}, err
	}
	v := ""
	if !m.Empty() {
		b, _ := json.Marshal(m)
		v = string(b)
	}
	return m, c.DB.SetSettings(ctx, map[string]string{fileMetaKey(share, p): v})
}

// FileMetas returns what is kept about the files of a share, by path.
func (c *Client) FileMetas(ctx context.Context, share string) (map[string]FileMeta, error) {
	kv, err := c.DB.SettingsPrefix(ctx, fileMetaKey(share, ""))
	if err != nil {
		return nil, err
	}
	out := map[string]FileMeta{}
	for k, v := range kv {
		var m FileMeta
		if json.Unmarshal([]byte(v), &m) == nil {
			out[strings.TrimPrefix(k, fileMetaKey(share, ""))] = m
		}
	}
	return out, nil
}

// movedPath is where p is once from has moved to to: p itself or a path
// under it moves, others stay (ok false). to "" drops them (deleted).
func movedPath(p, from, to string) (string, bool) {
	if from == "" {
		return "", false // the root does not move
	}
	switch {
	case p == from:
		return to, true
	case strings.HasPrefix(p, from+"/"):
		if to == "" {
			return "", true
		}
		return path.Join(to, strings.TrimPrefix(p, from+"/")), true
	}
	return "", false
}

// MoveFileMeta carries what is kept about from (a file, or a folder and
// what it holds) and the pins on it to its new path to.
func (c *Client) MoveFileMeta(ctx context.Context, share, from, to string) error {
	if to == "" {
		return &model.ValidationError{Field: "path", Msg: "no new path"}
	}
	return c.rekeyFiles(ctx, share, from, to)
}

// DropFileMeta forgets what is kept about p (a file, or a folder and what
// it holds) and the pins on it: it was deleted.
func (c *Client) DropFileMeta(ctx context.Context, share, p string) error {
	return c.rekeyFiles(ctx, share, p, "")
}

func (c *Client) rekeyFiles(ctx context.Context, share, from, to string) error {
	from, err := cleanFilePath(from)
	if err != nil {
		return err
	}
	if to, err = cleanFilePath(to); err != nil {
		return err
	}
	if from == "" || from == to {
		return nil
	}
	return c.DB.Update(ctx, func(tx *store.Tx) error {
		kv, err := tx.SettingsPrefix(fileMetaKey(share, from))
		if err != nil {
			return err
		}
		for k, v := range kv {
			np, ok := movedPath(strings.TrimPrefix(k, fileMetaKey(share, "")), from, to)
			if !ok {
				continue // file.s:a/bc is not under a/b
			}
			if err := tx.SetSetting(k, ""); err != nil {
				return err
			}
			if np != "" {
				if err := tx.SetSetting(fileMetaKey(share, np), v); err != nil {
					return err
				}
			}
		}
		pins, err := pinnedIn(tx)
		if err != nil {
			return err
		}
		return setPinnedIn(tx, movePins(pins, share, from, to))
	})
}

// movePins moves or (to "") drops the pins on from and under it.
func movePins(pins []PinnedFolder, share, from, to string) []PinnedFolder {
	out := []PinnedFolder{}
	for _, p := range pins {
		if p.Share == share {
			if np, ok := movedPath(p.Path, from, to); ok {
				if to == "" {
					continue
				}
				p.Path = np
			}
		}
		out = append(out, p)
	}
	return dedupePins(out)
}

func dedupePins(pins []PinnedFolder) []PinnedFolder {
	out := []PinnedFolder{}
	seen := map[PinnedFolder]bool{}
	for _, p := range pins {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func pinnedIn(tx *store.Tx) ([]PinnedFolder, error) {
	v, err := tx.Setting(SettingPinnedFolders)
	if err != nil || v == "" {
		return []PinnedFolder{}, err
	}
	var out []PinnedFolder
	if json.Unmarshal([]byte(v), &out) != nil {
		return []PinnedFolder{}, nil
	}
	return out, nil
}

func setPinnedIn(tx *store.Tx, pins []PinnedFolder) error {
	if len(pins) == 0 {
		return tx.SetSetting(SettingPinnedFolders, "")
	}
	b, _ := json.Marshal(pins)
	return tx.SetSetting(SettingPinnedFolders, string(b))
}

// PinnedFolders returns the pinned folders, in the menu's order.
func (c *Client) PinnedFolders(ctx context.Context) ([]PinnedFolder, error) {
	v, err := c.DB.Setting(ctx, SettingPinnedFolders)
	if err != nil || v == "" {
		return []PinnedFolder{}, err
	}
	var out []PinnedFolder
	if json.Unmarshal([]byte(v), &out) != nil {
		return []PinnedFolder{}, nil
	}
	return out, nil
}

// SetPinnedFolders replaces the pinned folders and returns them as kept:
// paths cleaned, repeats dropped, each on a share of this device.
func (c *Client) SetPinnedFolders(ctx context.Context, pins []PinnedFolder) ([]PinnedFolder, error) {
	if len(pins) > maxPinnedFolders {
		return nil, &model.ValidationError{Field: "pinned", Msg: fmt.Sprintf("at most %d pinned folders", maxPinnedFolders)}
	}
	have := map[string]bool{}
	list, err := c.Shares(ctx)
	if err != nil {
		return nil, err
	}
	for _, s := range list {
		have[s.Name] = true
	}
	clean := []PinnedFolder{}
	for _, p := range pins {
		if !have[p.Share] {
			return nil, fmt.Errorf("%w: %q", ErrNoShare, p.Share)
		}
		cp, err := cleanFilePath(p.Path)
		if err != nil {
			return nil, err
		}
		clean = append(clean, PinnedFolder{Share: p.Share, Path: cp})
	}
	clean = dedupePins(clean)
	err = c.DB.Update(ctx, func(tx *store.Tx) error { return setPinnedIn(tx, clean) })
	if err != nil {
		return nil, err
	}
	return clean, nil
}

// forgetShareFiles drops the pins and file meta of a share (it is removed).
func (c *Client) forgetShareFiles(ctx context.Context, share string) error {
	return c.DB.Update(ctx, func(tx *store.Tx) error {
		kv, err := tx.SettingsPrefix(fileMetaKey(share, ""))
		if err != nil {
			return err
		}
		for k := range kv {
			if err := tx.SetSetting(k, ""); err != nil {
				return err
			}
		}
		pins, err := pinnedIn(tx)
		if err != nil {
			return err
		}
		keep := []PinnedFolder{}
		for _, p := range pins {
			if p.Share != share {
				keep = append(keep, p)
			}
		}
		return setPinnedIn(tx, keep)
	})
}
