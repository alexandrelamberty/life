package services

import (
	"context"
	"errors"
	"path"
	"sort"
	"strings"
	"time"

	"life/core/client"
	"life/core/model"
	"life/core/shares"
)

// The Files screen's side of decisions 0104 and 0105: whether a share
// answers and how full it is, pinned folders, and a file's tags and links.

// ShareStatus is whether a share answers and how full it is.
type ShareStatus struct {
	Name   string `json:"name"`
	Online bool   `json:"online"`
	Error  string `json:"error,omitempty"` // why it is not online
	// Used and Total, in bytes, when the share says (HasUsage).
	HasUsage bool  `json:"has_usage"`
	Used     int64 `json:"used"`
	Total    int64 `json:"total"`
}

// statusTimeout bounds asking a share how it is: the locations pane waits
// for no share that does not answer.
const statusTimeout = 10 * time.Second

// Status connects to a share (or uses the kept connection) and asks how full
// it is. A share that cannot be reached is not an error: Online is false.
func (s *FileService) Status(share string) (*ShareStatus, error) {
	if _, err := s.a.c.Share(context.Background(), share); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), statusTimeout)
	defer cancel()
	st := &ShareStatus{Name: share}
	var u shares.Usage
	err := s.with(ctx, share, func(f shares.FS) error {
		if _, err := f.Stat(ctx, ""); err != nil {
			return err
		}
		var err error
		u, err = shares.UsageOf(ctx, f)
		if errors.Is(err, shares.ErrNoUsage) {
			return nil
		}
		if err != nil {
			s.a.log.Debug("share usage", "share", share, "err", err)
		}
		return nil
	})
	if err != nil {
		st.Error = err.Error()
		return st, nil
	}
	st.Online = true
	if u.Total > 0 {
		st.HasUsage, st.Used, st.Total = true, u.Used, u.Total
	}
	return st, nil
}

// PinnedFolders returns the pinned folders of this device.
func (s *FileService) PinnedFolders() ([]client.PinnedFolder, error) {
	return s.a.c.PinnedFolders(context.Background())
}

// SetPinnedFolders replaces the pinned folders, in the menu's order, and
// returns them as kept.
func (s *FileService) SetPinnedFolders(pins []client.PinnedFolder) ([]client.PinnedFolder, error) {
	return s.a.c.SetPinnedFolders(context.Background(), pins)
}

// FileInfo is what Life keeps about a file of a share, as the details pane
// shows it: its tags and what it is linked to.
type FileInfo struct {
	Tags  []string       `json:"tags"`
	Links []LinkedObject `json:"links"` // a missing one has Kind ""
}

func (s *FileService) info(ctx context.Context, m client.FileMeta) *FileInfo {
	out := &FileInfo{Tags: m.Tags, Links: []LinkedObject{}}
	if out.Tags == nil {
		out.Tags = []string{}
	}
	for _, r := range m.Links {
		lo := LinkedObject{Ref: r.String(), Title: r.String(), Via: "file"}
		if id, k, t, ok := s.a.resolveRef(ctx, r); ok {
			lo.ID, lo.Kind, lo.Title = id, k, t
		}
		out.Links = append(out.Links, lo)
	}
	return out
}

// Info returns a file's tags and links.
func (s *FileService) Info(share, p string) (*FileInfo, error) {
	ctx := context.Background()
	m, err := s.a.c.FileMeta(ctx, share, p)
	if err != nil {
		return nil, err
	}
	return s.info(ctx, m), nil
}

// SetTags replaces a file's tags.
func (s *FileService) SetTags(share, p string, tags []string) (*FileInfo, error) {
	ctx := context.Background()
	m, err := s.a.c.FileMeta(ctx, share, p)
	if err != nil {
		return nil, err
	}
	m.Tags = tags
	if m, err = s.a.c.SetFileMeta(ctx, share, p, m); err != nil {
		return nil, err
	}
	return s.info(ctx, m), nil
}

// linkRef reads what a file is linked to: an item ID, a dav: ref, or a DAV
// object's ID (a search result's), which becomes its dav: ref.
func (s *FileService) linkRef(ctx context.Context, ref string) (model.Ref, error) {
	r, err := model.ParseRef(s.a.refOf(ctx, strings.TrimSpace(ref)))
	if err != nil {
		return model.Ref{}, err
	}
	if _, _, _, ok := s.a.resolveRef(ctx, r); !ok {
		return model.Ref{}, &model.ValidationError{Field: "ref", Msg: "no such item"}
	}
	return r, nil
}

// Link links files of a share to an item, event, task, journal entry or
// contact (Link to…); one already linked to it stays as it is.
func (s *FileService) Link(share string, paths []string, ref string) (int, error) {
	ctx := context.Background()
	r, err := s.linkRef(ctx, ref)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range paths {
		m, err := s.a.c.FileMeta(ctx, share, p)
		if err != nil {
			return n, err
		}
		if _, err := s.a.c.SetFileMeta(ctx, share, p, client.FileMeta{Tags: m.Tags, Links: append(m.Links, r)}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// Unlink removes a link of a file.
func (s *FileService) Unlink(share, p, ref string) (*FileInfo, error) {
	ctx := context.Background()
	m, err := s.a.c.FileMeta(ctx, share, p)
	if err != nil {
		return nil, err
	}
	keep := []model.Ref{}
	for _, l := range m.Links {
		if l.String() != ref {
			keep = append(keep, l)
		}
	}
	m.Links = keep
	if m, err = s.a.c.SetFileMeta(ctx, share, p, m); err != nil {
		return nil, err
	}
	return s.info(ctx, m), nil
}

// FolderCount is how many entries a folder holds; -1 when it cannot be read.
type FolderCount struct {
	Path  string `json:"path"`
	Count int    `json:"count"`
}

// maxCounted is how many folders Counts reads at once.
const maxCounted = 200

// Counts returns how many entries each folder in dir holds (the list's
// "6 items"), for the first maxCounted folders, by name.
func (s *FileService) Counts(share, dir string) ([]FolderCount, error) {
	dir, err := sharePath(dir)
	if err != nil {
		return nil, err
	}
	ctx, cancel := ctxFiles()
	defer cancel()
	out := []FolderCount{}
	err = s.with(ctx, share, func(f shares.FS) error {
		ents, err := f.List(ctx, dir)
		if err != nil {
			return err
		}
		sort.SliceStable(ents, func(i, j int) bool { return strings.ToLower(ents[i].Name) < strings.ToLower(ents[j].Name) })
		out = out[:0]
		for _, e := range ents {
			if !e.Dir || len(out) == maxCounted {
				continue
			}
			p := path.Join(dir, e.Name)
			sub, err := f.List(ctx, p)
			n := len(sub)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				n = -1
			}
			out = append(out, FolderCount{Path: p, Count: n})
		}
		return nil
	})
	return out, err
}

// tagsOf adds what is kept about the listed files (their tags) to a listing.
func (s *FileService) tagsOf(ctx context.Context, l *FileListing) {
	metas, err := s.a.c.FileMetas(ctx, l.Share)
	if err != nil || len(metas) == 0 {
		return
	}
	for i := range l.Entries {
		if m, ok := metas[l.Entries[i].Path]; ok {
			l.Entries[i].Tags = m.Tags
			l.Entries[i].Links = len(m.Links)
		}
	}
}

// keepMeta carries a file's tags, links and pins to its new path; a failure
// is logged, the file has moved anyway.
func (s *FileService) keepMeta(share, from, to string) {
	var err error
	if to == "" {
		err = s.a.c.DropFileMeta(context.Background(), share, from)
	} else {
		err = s.a.c.MoveFileMeta(context.Background(), share, from, to)
	}
	if err != nil {
		s.a.log.Warn("file tags and links not carried over", "share", share, "from", from, "to", to, "err", err)
	}
}
