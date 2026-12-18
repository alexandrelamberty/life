package browsersync

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"life/core/bookmarks"
	"life/core/items"
	"life/core/model"
	"life/core/store"
)

// HostName is the native messaging host's name, as the extension calls it
// and the browsers find its manifest.
const HostName = "org.lifesuite.bookmarks"

// Limits of the native messaging protocol: a browser takes at most 1 MiB
// from the host in one message, so changes go in pages; what the host
// takes is capped well above a big bookmark tree.
const (
	maxOut  = 1 << 20
	pageOut = 768 << 10
	maxIn   = 64 << 20
)

// ReadMessage reads one native message: a length in the machine's byte
// order, then that much JSON.
func ReadMessage(r io.Reader, v any) error {
	var n uint32
	if err := binary.Read(r, binary.NativeEndian, &n); err != nil {
		return err // io.EOF: the browser closed the port
	}
	if n > maxIn {
		return fmt.Errorf("browsersync: message of %d bytes", n)
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// WriteMessage writes one native message.
func WriteMessage(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(b) > maxOut {
		return fmt.Errorf("browsersync: reply of %d bytes", len(b))
	}
	if err := binary.Write(w, binary.NativeEndian, uint32(len(b))); err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

// Request is a message from the extension.
type Request struct {
	Type    string   `json:"type"` // sync, applied, status
	Target  string   `json:"target"`
	Browser string   `json:"browser"`
	Label   string   `json:"label"`
	Version string   `json:"version"`
	Roots   []string `json:"roots"`
	Nodes   []Node   `json:"nodes"`
	Results []Result `json:"results"`
}

// Result is what the extension did with one change.
type Result struct {
	N     int    `json:"n"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	Node  *Node  `json:"node,omitempty"` // the bookmark as it ends, for create and update
}

// Op is a change as the extension gets it: a BrowserOp numbered.
type Op struct {
	N int `json:"n"`
	BrowserOp
}

// Reply is a message to the extension.
type Reply struct {
	Type   string `json:"type"` // ops, done, status, error
	Ops    []Op   `json:"ops,omitempty"`
	More   bool   `json:"more,omitempty"`
	Stats  *Stats `json:"stats,omitempty"`
	Paused bool   `json:"paused,omitempty"`
	Held   string `json:"held,omitempty"`
	Error  string `json:"error,omitempty"`
	Host   string `json:"host,omitempty"` // the host's version
	Pairs  int    `json:"pairs,omitempty"`
	Last   string `json:"last_sync,omitempty"`
}

// Stats is what a sync did.
type Stats struct {
	LifeCreated    int `json:"life_created"`
	LifeUpdated    int `json:"life_updated"`
	LifeArchived   int `json:"life_archived"`
	LifeRestored   int `json:"life_restored"`
	BrowserCreated int `json:"browser_created"`
	BrowserUpdated int `json:"browser_updated"`
	BrowserRemoved int `json:"browser_removed"`
	Skipped        int `json:"skipped"`
	Failed         int `json:"failed"`
}

// Session is one connection of the extension: a sync, then the pages of
// browser changes until the extension has done them all.
type Session struct {
	Items   *items.Service
	Version string
	Now     func() time.Time // nil = time.Now

	target  *store.BrowserTarget
	pending []BrowserOp // the sync's browser changes, by number
	next    int         // the first not sent yet
	stats   Stats
	lastErr string
}

func (s *Session) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Serve answers the extension's messages until it closes the port.
func (s *Session) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	for {
		var req Request
		if err := ReadMessage(r, &req); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		rep, err := s.Handle(ctx, &req)
		if err != nil {
			rep = &Reply{Type: "error", Error: err.Error()}
		}
		if err := WriteMessage(w, rep); err != nil {
			return err
		}
	}
}

// Handle answers one message.
func (s *Session) Handle(ctx context.Context, req *Request) (*Reply, error) {
	switch req.Type {
	case "sync":
		return s.sync(ctx, req)
	case "applied":
		return s.applied(ctx, req)
	case "status":
		return s.status(ctx, req)
	}
	return nil, fmt.Errorf("unknown message %q", req.Type)
}

// targetID checks an extension's install ID: it names rows and logs.
func targetID(id string) error {
	if id == "" || len(id) > 64 || strings.ContainsAny(id, " \t\r\n/\\") {
		return fmt.Errorf("bad target %q", id)
	}
	return nil
}

func (s *Session) status(ctx context.Context, req *Request) (*Reply, error) {
	if err := targetID(req.Target); err != nil {
		return nil, err
	}
	rep := &Reply{Type: "status", Host: s.Version}
	err := s.Items.DB.Update(ctx, func(tx *store.Tx) error {
		bt, err := tx.BrowserTarget(req.Target)
		if errors.Is(err, store.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		ps, err := tx.BrowserPairs(req.Target)
		rep.Paused, rep.Held, rep.Last, rep.Pairs, rep.Error = bt.Paused, bt.Held, bt.LastSync, len(ps), bt.LastError
		return err
	})
	return rep, err
}

// holdLimit is how many removals a sync may make without being allowed:
// more is held back, as a browser that lost its bookmarks or a mistake
// would remove them everywhere.
func holdLimit(pairs int) int {
	return max(20, pairs/10)
}

func (s *Session) sync(ctx context.Context, req *Request) (*Reply, error) {
	if err := targetID(req.Target); err != nil {
		return nil, err
	}
	roots := cleanRoots(req.Roots)
	if len(roots) == 0 {
		return nil, errors.New("no root folders")
	}
	s.pending, s.next, s.stats, s.lastErr = nil, 0, Stats{}, ""
	now := s.now().UTC()
	var rep *Reply
	err := s.Items.DB.Update(ctx, func(tx *store.Tx) error {
		bt, err := tx.BrowserTarget(req.Target)
		if errors.Is(err, store.ErrNotFound) {
			bt = &store.BrowserTarget{ID: req.Target, Created: now.Format(time.RFC3339)}
		} else if err != nil {
			return err
		}
		rb, _ := json.Marshal(roots)
		bt.Browser, bt.Label, bt.Roots = clip(req.Browser, 40), clip(req.Label, 120), string(rb)
		s.target = bt
		if err := tx.PutBrowserTarget(bt); err != nil { // before its pairs
			return err
		}
		if bt.Paused {
			return nil
		}
		life, err := lifeBookmarks(tx)
		if err != nil {
			return err
		}
		sp, err := tx.BrowserPairs(bt.ID)
		if err != nil {
			return err
		}
		pairs := make([]Pair, len(sp))
		for i, p := range sp {
			pairs[i] = Pair{Node: p.Node, Item: p.Item, LTitle: p.LTitle, LURL: p.LURL, LCategory: p.LCategory,
				BTitle: p.BTitle, BURL: p.BURL, BCategory: p.BCategory}
		}
		plan := Merge(life, req.Nodes, pairs, roots)
		if n := plan.Removals(); n > holdLimit(len(pairs)) && !bt.AllowOnce {
			bt.Held = fmt.Sprintf("%d bookmarks would be removed", n)
			rep = &Reply{Type: "done", Held: bt.Held}
			return tx.PutBrowserTarget(bt)
		}
		bt.Held, bt.AllowOnce = "", false
		if err := s.applyLife(tx, plan, now); err != nil {
			return err
		}
		for _, p := range plan.Pairs {
			if err := tx.PutBrowserPair(storePair(bt.ID, p)); err != nil {
				return err
			}
		}
		for _, n := range plan.Drop {
			if err := tx.DeleteBrowserPair(bt.ID, n); err != nil {
				return err
			}
		}
		s.stats.Skipped = plan.Skipped
		s.pending = plan.Browser
		if len(s.pending) == 0 {
			rep = s.finishTx(tx, now)
		}
		return tx.PutBrowserTarget(bt)
	})
	if err != nil || rep != nil {
		return rep, err
	}
	if s.target.Paused {
		return &Reply{Type: "done", Paused: true}, nil
	}
	return s.page(), nil
}

func cleanRoots(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range in {
		if _, ok := rootNames[r]; ok && !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		s = s[:n]
	}
	return s
}

func storePair(target string, p Pair) store.BrowserPair {
	return store.BrowserPair{Target: target, Node: p.Node, Item: p.Item, LTitle: p.LTitle, LURL: p.LURL, LCategory: p.LCategory,
		BTitle: p.BTitle, BURL: p.BURL, BCategory: p.BCategory}
}

// lifeBookmarks is every bookmark item, archived ones too.
func lifeBookmarks(tx *store.Tx) ([]Life, error) {
	its, err := tx.Items(store.ItemFilter{Type: model.TypeBookmark, Archived: store.ArchivedInclude})
	if err != nil {
		return nil, err
	}
	out := make([]Life, 0, len(its))
	for _, it := range its {
		m, ok := it.Meta.(*model.BookmarkMeta)
		if !ok {
			continue
		}
		out = append(out, Life{ID: it.ID, Title: it.Title, URL: m.URL, Category: m.Category, Archived: it.Archived})
	}
	return out, nil
}

// applyLife writes the plan's item changes; one that fails (an invalid URL
// from the browser) is counted and left out.
func (s *Session) applyLife(tx *store.Tx, plan *Plan, now time.Time) error {
	var nb *model.Collection
	for _, op := range plan.Life {
		var it *model.Item
		switch op.Kind {
		case LifeCreate:
			b := bookmarks.Bookmark{Title: op.Title, URL: op.URL, Added: now}
			if op.Category != "" {
				b.Folder = strings.Split(op.Category, " / ")
			}
			var err error
			if it, err = bookmarks.ToItem(b, now); err != nil {
				s.fail(fmt.Sprintf("%s: %v", op.URL, err))
				continue
			}
			it.Meta.(*model.BookmarkMeta).AddedVia = model.ViaBrowser // decision 0119
			if nb == nil {
				if nb, err = items.NotebookTx(tx, bookmarks.DefaultNotebook, now); err != nil {
					return err
				}
			}
			it.CollectionID = nb.ID
			s.stats.LifeCreated++
		default:
			var err error
			if it, err = tx.Item(op.Item); err != nil {
				return err
			}
			m := it.Meta.(*model.BookmarkMeta)
			switch op.Kind {
			case LifeArchive:
				it.Archived = true
				s.stats.LifeArchived++
			case LifeUnarchive:
				it.Archived = false
				s.stats.LifeRestored++
				fallthrough
			case LifeUpdate:
				it.Title, m.URL, m.Category = op.Title, op.URL, model.NormalizeCategory(op.Category)
				m.Site = siteOf(op.URL)
				if err := m.Validate(); err != nil {
					s.fail(fmt.Sprintf("%s: %v", op.URL, err))
					continue
				}
				if op.Kind == LifeUpdate {
					s.stats.LifeUpdated++
				}
			}
		}
		if err := s.Items.SaveTx(tx, it, ""); err != nil {
			return err
		}
		if op.Pair != nil {
			p := *op.Pair
			p.Item = it.ID
			if err := tx.PutBrowserPair(storePair(s.target.ID, p)); err != nil {
				return err
			}
		}
	}
	return nil
}

func siteOf(raw string) string {
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok || (scheme != "http" && scheme != "https") {
		return ""
	}
	host, _, _ := strings.Cut(rest, "/")
	host, _, _ = strings.Cut(host, "?")
	host, _, _ = strings.Cut(host, "#")
	if host == "" {
		return ""
	}
	return scheme + "://" + host
}

func (s *Session) fail(msg string) {
	s.stats.Failed++
	s.lastErr = clip(msg, 300)
}

// page is the next changes for the extension, as many as fit in one
// message.
func (s *Session) page() *Reply {
	rep := &Reply{Type: "ops"}
	size := 0
	for s.next < len(s.pending) {
		op := Op{N: s.next, BrowserOp: s.pending[s.next]}
		b, _ := json.Marshal(op)
		if size+len(b) > pageOut && len(rep.Ops) > 0 {
			break
		}
		size += len(b) + 1
		rep.Ops = append(rep.Ops, op)
		s.next++
	}
	rep.More = s.next < len(s.pending)
	return rep
}

// applied records what the extension did: the pairs of the changes done;
// a change not done is tried again by the next sync.
func (s *Session) applied(ctx context.Context, req *Request) (*Reply, error) {
	if s.target == nil {
		return nil, errors.New("no sync in progress")
	}
	now := s.now().UTC()
	var rep *Reply
	err := s.Items.DB.Update(ctx, func(tx *store.Tx) error {
		for _, r := range req.Results {
			if r.N < 0 || r.N >= s.next {
				return fmt.Errorf("no change %d", r.N)
			}
			op := s.pending[r.N]
			if !r.OK {
				s.fail(r.Error)
				continue
			}
			switch op.Kind {
			case BrowserRemove:
				s.stats.BrowserRemoved++
				if err := tx.DeleteBrowserPair(s.target.ID, op.Node); err != nil {
					return err
				}
				continue
			case BrowserCreate:
				s.stats.BrowserCreated++
			case BrowserUpdate:
				s.stats.BrowserUpdated++
			}
			if r.Node == nil || r.Node.ID == "" {
				s.fail("no bookmark in the result")
				continue
			}
			p := Pair{Node: r.Node.ID, Item: op.Item, LTitle: op.LTitle, LURL: op.LURL, LCategory: op.LCategory,
				BTitle: r.Node.Title, BURL: r.Node.URL, BCategory: CategoryOf(r.Node.Path)}
			if err := tx.PutBrowserPair(storePair(s.target.ID, p)); err != nil {
				return err
			}
		}
		if s.next >= len(s.pending) {
			rep = s.finishTx(tx, now)
			return tx.PutBrowserTarget(s.target)
		}
		return nil
	})
	if err != nil || rep != nil {
		return rep, err
	}
	return s.page(), nil
}

// finishTx ends a sync: the target's last sync, error and stats.
func (s *Session) finishTx(tx *store.Tx, now time.Time) *Reply {
	st := s.stats
	b, _ := json.Marshal(st)
	s.target.LastSync, s.target.LastError, s.target.Stats = now.Format(time.RFC3339), s.lastErr, string(b)
	s.pending, s.next = nil, 0
	return &Reply{Type: "done", Stats: &st, Error: s.lastErr}
}
