package services

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"life/core/bookmarks"
	"life/core/model"
	"life/core/store"
)

// The library's view options (decision 0119) are device settings in the
// client's settings table, never synced: which browser roots the library
// shows, and whether the roots it shows appear as folders.
const (
	settingHiddenRoots = "bookmarks.hidden_roots" // a JSON list of roots; unset = Mobile
	settingRootFolders = "bookmarks.root_folders" // "true" = the roots show as folders
)

// defaultHidden are the roots left out until the device says otherwise: the
// phone's own bookmarks, which a computer has little use for.
var defaultHidden = []string{bookmarks.RootMobile}

// LibraryOptions are the library's view options on this device.
type LibraryOptions struct {
	// RootFolders shows the browser roots (Toolbar, Menu, Other) as folders;
	// false lifts their subfolders to the top level.
	RootFolders bool `json:"root_folders"`
	// Hidden lists the roots whose bookmarks the library leaves out
	// everywhere: folders, views, counts, search and triage.
	Hidden []string `json:"hidden"`
}

// LibrarySource is where bookmarks come from: a browser root, the folders
// outside every root (Kind "outside"), or no folder (Kind "none").
type LibrarySource struct {
	Kind    string `json:"kind"` // root, outside, none
	Root    string `json:"root"` // the root, for Kind root
	Count   int    `json:"count"`
	Folders int    `json:"folders"` // the folders in and below it
	Hidden  bool   `json:"hidden"`
}

// LibraryView is the view options with the sources they choose among.
type LibraryView struct {
	LibraryOptions
	Sources []LibrarySource `json:"sources"`
}

// options reads the view options; a database without settings (not a
// client) gets the defaults.
func (s *BookmarkService) options(ctx context.Context) LibraryOptions {
	o := LibraryOptions{Hidden: slices.Clone(defaultHidden)}
	if v, err := s.a.c.DB.Setting(ctx, settingHiddenRoots); err == nil && v != "" {
		var h []string
		if json.Unmarshal([]byte(v), &h) == nil {
			o.Hidden = cleanRoots(h)
		}
	}
	if v, err := s.a.c.DB.Setting(ctx, settingRootFolders); err == nil {
		o.RootFolders = v == "true"
	}
	return o
}

// cleanRoots keeps the known roots of h, spelt as bookmarks.Roots does,
// each once, in Roots' order.
func cleanRoots(h []string) []string {
	out := []string{}
	for _, r := range bookmarks.Roots {
		if slices.ContainsFunc(h, func(x string) bool { return bookmarks.RootOf(x) == r && len(x) == len(r) }) {
			out = append(out, r)
		}
	}
	return out
}

// shownCount is how many of all, the live unarchived bookmarks, the library
// shows: those under a hidden root left out, as in its views.
func (s *BookmarkService) shownCount(ctx context.Context, all int) (int, error) {
	hide := s.options(ctx).Hidden
	if len(hide) == 0 {
		return all, nil
	}
	its, err := s.a.c.DB.Items(ctx, store.ItemFilter{Type: model.TypeBookmark})
	if err != nil {
		return 0, err
	}
	n := 0
	for _, it := range its {
		if m, _ := it.Meta.(*model.BookmarkMeta); m == nil || !slices.Contains(hide, bookmarks.RootOf(m.Category)) {
			n++
		}
	}
	return n, nil
}

// LibraryOptions returns the view options and, for each source, how many
// live bookmarks and folders come from it.
func (s *BookmarkService) LibraryOptions() (*LibraryView, error) {
	ctx := context.Background()
	o := s.options(ctx)
	all, err := bookmarks.LoadLibrary(ctx, s.a.c.DB)
	if err != nil {
		return nil, err
	}
	src := map[string]*LibrarySource{}
	order := []string{}
	add := func(key string, ls LibrarySource) *LibrarySource {
		if src[key] == nil {
			src[key] = &ls
			order = append(order, key)
		}
		return src[key]
	}
	for _, r := range bookmarks.Roots {
		add(r, LibrarySource{Kind: "root", Root: r, Hidden: slices.Contains(o.Hidden, r)})
	}
	add("outside", LibrarySource{Kind: "outside"})
	add("none", LibrarySource{Kind: "none"})
	folders := map[string]map[string]bool{}
	for _, r := range all.Rows {
		if r.Archived {
			continue
		}
		key := bookmarks.RootOf(r.Category)
		switch {
		case key != "":
		case r.Category == "":
			key = "none"
		default:
			key = "outside"
		}
		src[key].Count++
		if key == "none" {
			continue
		}
		if folders[key] == nil {
			folders[key] = map[string]bool{}
		}
		// Every level of the path below the root is a folder.
		lv := levels(r.Category)
		from := 1
		if key == "outside" {
			from = 0
		}
		for i := from; i < len(lv); i++ {
			folders[key][joinLevels(lv[:i+1])] = true
		}
	}
	v := &LibraryView{LibraryOptions: o}
	for _, k := range order {
		src[k].Folders = len(folders[k])
		v.Sources = append(v.Sources, *src[k])
	}
	return v, nil
}

// SetLibraryOptions changes the view options on this device.
func (s *BookmarkService) SetLibraryOptions(o LibraryOptions) (*LibraryView, error) {
	h, err := json.Marshal(cleanRoots(o.Hidden))
	if err != nil {
		return nil, err
	}
	folders := ""
	if o.RootFolders {
		folders = "true"
	}
	err = s.a.c.DB.Update(context.Background(), func(tx *store.Tx) error {
		if err := tx.SetSetting(settingHiddenRoots, string(h)); err != nil {
			return err
		}
		return tx.SetSetting(settingRootFolders, folders)
	})
	if err != nil {
		return nil, err
	}
	return s.LibraryOptions()
}

// levels splits a category into its folder names.
func levels(category string) []string {
	var out []string
	for _, p := range strings.Split(category, " / ") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, strings.ToLower(p))
		}
	}
	return out
}

func joinLevels(l []string) string { return strings.Join(l, " / ") }
