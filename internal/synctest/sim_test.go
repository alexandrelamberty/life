package synctest

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"life/core/ical"
	"life/core/merge"
	"life/core/model"
	"life/core/store"
	lsync "life/core/sync"
)

// TestSimulation is the sync simulation of section 16: one server and
// several clients make random offline edits and sync at random moments over
// a network that loses requests and answers. At the end every client must
// hold the server's state, and no local edit may have been lost along the
// way (each is checked after every sync, see checkEdits).
//
// The default size runs with `go test ./...` (smaller under -race). The M2 acceptance size
// (5 clients × 10,000 operations each) runs with LIFE_SIM_FULL=1, and a
// failing run is replayed with LIFE_SIM_SEED=<seed>.
func TestSimulation(t *testing.T) {
	clients, ops := 5, 300
	if testing.Short() || raceEnabled {
		// The race detector makes the pure-Go SQLite about ten times slower;
		// a -race run on every push stays near a minute (a new seed each run).
		ops = 60
	}
	if os.Getenv("LIFE_SIM_FULL") != "" {
		ops = 10000
	}
	seed := uint64(time.Now().UnixNano())
	if v := os.Getenv("LIFE_SIM_SEED"); v != "" {
		var err error
		if seed, err = strconv.ParseUint(v, 10, 64); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("seed %d (replay with LIFE_SIM_SEED=%d), %d clients × %d operations", seed, seed, clients, ops)
	sim := newSim(t, seed, clients)
	for range clients * ops {
		sim.step()
	}
	sim.settle()
	requireConverged(t, sim.srv, sim.clients...)
	sim.checkFiles()
	for _, c := range sim.clients {
		if st, _ := c.DB.OutboxStats(ctx); st.Rejected > 0 {
			t.Errorf("%s: %d rejected rows", c.Name, st.Rejected)
		}
	}
	t.Logf("%d syncs (%d failed on purpose), %d merges, %d field conflicts, %d conflict copies, %d edits checked",
		sim.syncs, sim.failed, sim.merged, sim.conflicts, sim.copies, sim.checked)
}

type sim struct {
	t       *testing.T
	rng     *rand.Rand
	srv     *Server
	clients []*Client
	slugs   []string

	syncs, failed, merged, conflicts, copies, checked int

	lastReport any
	lastErr    error
}

func newSim(t *testing.T, seed uint64, n int) *sim {
	s := &sim{t: t, rng: rand.New(rand.NewPCG(seed, 2)), srv: NewServer(t), slugs: []string{"work", "home", "ideas"}}
	for i := range n {
		f := NewFaults(seed + uint64(i))
		f.DropRequest, f.DropResponse = 0.05, 0.05
		s.clients = append(s.clients, s.srv.NewClient(t, fmt.Sprintf("c%d", i), f))
	}
	return s
}

var words = []string{"alpha", "beta", "gamma", "delta", "milk", "bike", "plan", "draft", "todo", "done"}

func (s *sim) word() string { return words[s.rng.IntN(len(words))] }

// liveItems returns the client's live items in a stable order.
func (s *sim) liveItems(c *Client) []*model.Item {
	its, err := c.DB.Items(ctx, store.ItemFilter{Archived: store.ArchivedInclude, Sort: "created"})
	if err != nil {
		s.t.Fatal(err)
	}
	slices.SortFunc(its, func(a, b *model.Item) int { return strings.Compare(a.ID, b.ID) })
	return its
}

func (s *sim) step() {
	c := s.clients[s.rng.IntN(len(s.clients))]
	switch r := s.rng.IntN(100); {
	case r < 20:
		s.davStep(c)
		return
	case r < 24:
		s.attachStep(c)
		return
	}
	its := s.liveItems(c)
	pick := func() *model.Item {
		if len(its) == 0 {
			return nil
		}
		return its[s.rng.IntN(len(its))]
	}
	save := func(it *model.Item, slug string) {
		if err := c.Items.Save(ctx, it, slug); err != nil {
			s.t.Fatalf("%s: save: %v", c.Name, err)
		}
	}
	switch r := s.rng.IntN(100); {
	case r < 25:
		s.sync(c)
	case r < 38 || len(its) == 0:
		typ := []model.ItemType{model.TypeMemo, model.TypeNote, model.TypeIdea}[s.rng.IntN(3)]
		c.NewItem(s.t, typ, s.word(), s.word()+"\n"+s.word())
	case r < 50:
		it := pick()
		it.Title = s.word() + " " + s.word()
		save(it, "")
	case r < 72:
		it := pick()
		lines := strings.Split(it.Body, "\n")
		i := s.rng.IntN(len(lines) + 1)
		switch s.rng.IntN(3) {
		case 0:
			lines = slices.Insert(lines, i, s.word())
		case 1:
			if i < len(lines) {
				lines[i] = s.word()
			}
		case 2:
			if i < len(lines) && len(lines) > 1 {
				lines = slices.Delete(lines, i, i+1)
			}
		}
		it.Body = strings.Join(lines, "\n")
		save(it, "")
	case r < 80:
		it := pick()
		tag := s.word()
		if slices.Contains(it.Tags, tag) {
			it.Tags = slices.DeleteFunc(it.Tags, func(x string) bool { return x == tag })
		} else {
			it.Tags = append(it.Tags, tag)
		}
		save(it, "")
	case r < 84:
		it := pick()
		if s.rng.IntN(2) == 0 {
			it.Pinned = !it.Pinned
		} else {
			it.Archived = !it.Archived
		}
		save(it, "")
	case r < 88:
		if err := c.Items.Delete(ctx, pick().ID); err != nil {
			s.t.Fatal(err)
		}
	case r < 91:
		slug := s.slugs[s.rng.IntN(len(s.slugs))]
		if _, err := c.DB.CollectionBySlug(ctx, model.KindNotebook, slug); errors.Is(err, store.ErrNotFound) {
			now := model.Now()
			nb := &model.Collection{ID: model.NewID(), Kind: model.KindNotebook, Slug: slug, DisplayName: slug, Created: now, Updated: now}
			if err := c.DB.Update(ctx, func(tx *store.Tx) error { return tx.PutCollection(nb) }); err != nil {
				s.t.Fatal(err)
			}
		}
	case r < 96:
		nbs, _ := c.DB.Collections(ctx, model.KindNotebook)
		it := pick()
		save(it, nbs[s.rng.IntN(len(nbs))].Slug)
	default:
		nbs, _ := c.DB.Collections(ctx, model.KindNotebook)
		nb := nbs[s.rng.IntN(len(nbs))]
		err := c.DB.Update(ctx, func(tx *store.Tx) error { return tx.DeleteCollection(nb.ID, model.Now()) })
		if err != nil && !errors.Is(err, store.ErrNotEmpty) {
			s.t.Fatal(err)
		}
	}
}

// pending is a local item change waiting in the outbox, with its base.
type pending struct {
	local *model.Item
	base  *model.Item
	opID  string
	rows  []string
}

// capture reads the client's pending item puts (the newest row per item).
func (s *sim) capture(c *Client) map[string]pending {
	ob, err := c.DB.Outbox(ctx)
	if err != nil {
		s.t.Fatal(err)
	}
	out := map[string]pending{}
	rows := map[string][]string{}
	for _, o := range ob {
		if o.Entity != model.EntityItem {
			continue
		}
		rows[o.EntityID] = append(rows[o.EntityID], fmt.Sprintf("%s op=%s base=%d attempts=%d rej=%v", o.OpID, o.Op, o.BaseRev, o.Attempts, o.Rejected))
		if o.Op == model.OpDelete {
			delete(out, o.EntityID)
			continue
		}
		var it model.Item
		if err := json.Unmarshal([]byte(o.Payload), &it); err != nil {
			s.t.Fatal(err)
		}
		p := pending{local: &it, opID: o.OpID}
		if prev, ok := out[o.EntityID]; ok {
			// An older row is still in flight: this edit was made on top of it.
			p.base = prev.local
			out[o.EntityID] = p
			continue
		}
		var snap string
		if err := c.DB.QueryRow(`SELECT snapshot FROM bases WHERE entity = 'item' AND entity_id = ?`, o.EntityID).Scan(&snap); err == nil {
			var b model.Item
			if json.Unmarshal([]byte(snap), &b) == nil {
				p.base = &b
			}
		}
		out[o.EntityID] = p
	}
	for id, p := range out {
		p.rows = rows[id]
		out[id] = p
	}
	return out
}

// liveDav returns the live DAV objects of a database in a stable order.
func liveDav(t *testing.T, db *store.DB) []*model.DavObject {
	cals, err := db.Collections(ctx, model.KindCalendar)
	if err != nil {
		t.Fatal(err)
	}
	var out []*model.DavObject
	for _, c := range cals {
		objs, err := db.DavObjects(ctx, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, objs...)
	}
	slices.SortFunc(out, func(a, b *model.DavObject) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// davStep is a calendar operation: on the client, or by a phone over /dav/.
func (s *sim) davStep(c *Client) {
	objs := liveDav(s.t, c.DB)
	pick := func() *model.DavObject { return objs[s.rng.IntN(len(objs))] }
	switch r := s.rng.IntN(100); {
	case r < 20 || len(objs) == 0:
		slug := []string{"personal", "work"}[s.rng.IntN(2)]
		c.NewEvent(s.t, c.Calendar(s.t, slug), s.word())
	case r < 40:
		c.EditDav(s.t, pick().ID, setProp("SUMMARY", s.word()+" "+s.word()))
	case r < 55:
		c.EditDav(s.t, pick().ID, setProp("LOCATION", s.word()))
	case r < 65:
		w := s.word()
		c.EditDav(s.t, pick().ID, func(n *ical.Node) {
			lines := []ical.Line{}
			for _, l := range n.Props("CATEGORIES") {
				if l.Value != w {
					lines = append(lines, *l)
				}
			}
			if len(lines) == len(n.Props("CATEGORIES")) {
				lines = append(lines, ical.NewLine("CATEGORIES", "", w))
			}
			n.SetProps("CATEGORIES", lines)
		})
	case r < 75:
		c.DeleteDav(s.t, pick().ID)
	case r < 95:
		srv := liveDav(s.t, s.srv.DB)
		if len(srv) == 0 {
			return
		}
		key := []string{"SUMMARY", "DESCRIPTION"}[s.rng.IntN(2)]
		s.srv.PhoneEdit(s.t, srv[s.rng.IntN(len(srv))].ID, setProp(key, "phone "+s.word()))
	default:
		cals, _ := c.DB.Collections(ctx, model.KindCalendar)
		if len(cals) == 0 {
			return
		}
		cal := cals[s.rng.IntN(len(cals))]
		err := c.DB.Update(ctx, func(tx *store.Tx) error { return tx.DeleteCollection(cal.ID, model.Now()) })
		if err != nil && !errors.Is(err, store.ErrNotEmpty) {
			s.t.Fatal(err)
		}
	}
}

// davPending is a local DAV change waiting in the outbox, with its base.
type davPending struct {
	local, base string // raw
	opID        string
}

func (s *sim) captureDav(c *Client) map[string]davPending {
	ob, err := c.DB.Outbox(ctx)
	if err != nil {
		s.t.Fatal(err)
	}
	out := map[string]davPending{}
	for _, o := range ob {
		if o.Entity != model.EntityDav {
			continue
		}
		if o.Op == model.OpDelete {
			delete(out, o.EntityID)
			continue
		}
		var d model.DavObject
		if err := json.Unmarshal([]byte(o.Payload), &d); err != nil {
			s.t.Fatal(err)
		}
		p := davPending{local: d.Raw, opID: o.OpID}
		if prev, ok := out[o.EntityID]; ok {
			p.base = prev.local
		} else {
			var snap string
			if err := c.DB.QueryRow(`SELECT snapshot FROM bases WHERE entity = 'dav' AND entity_id = ?`, o.EntityID).Scan(&snap); err == nil {
				var b model.DavObject
				if json.Unmarshal([]byte(snap), &b) == nil && !b.Deleted {
					p.base = b.Raw
				}
			}
		}
		out[o.EntityID] = p
	}
	return out
}

// checkDav verifies that no pending DAV edit was lost: unless the server
// stored it, the object is live and every property this device changed has
// its local value, or a conflict is recorded for the object.
func (s *sim) checkDav(c *Client, before map[string]davPending, srvRev int64) {
	conflicts, err := c.DB.Conflicts(ctx, true)
	if err != nil {
		s.t.Fatal(err)
	}
	for id, p := range before {
		s.checked++
		var stored int
		if err := s.srv.DB.QueryRow(`SELECT count(*) FROM changes WHERE entity_id = ? AND (op_id = ? OR (device_id = ? AND rev > ?))`,
			id, p.opID, c.Engine.DeviceID, srvRev).Scan(&stored); err != nil {
			s.t.Fatal(err)
		}
		if stored > 0 {
			continue
		}
		got, err := c.DB.DavByID(ctx, id)
		if err != nil {
			s.t.Fatalf("%s: DAV object %s with a pending edit is gone after sync: %v", c.Name, id, err)
		}
		recorded := slices.ContainsFunc(conflicts, func(cf store.Conflict) bool { return cf.EntityID == id })
		for _, key := range []string{"SUMMARY", "LOCATION"} {
			lv, bv, gv := rawProp(p.local, key), rawProp(p.base, key), rawProp(got.Raw, key)
			if p.base != "" && lv != bv && gv != lv && !recorded {
				s.t.Fatalf("%s: DAV object %s: local %s %q lost (now %q, base %q)", c.Name, id, key, lv, gv, bv)
			}
		}
	}
}

func rawProp(raw, key string) string {
	d, err := ical.ParseLines(raw)
	if err != nil {
		return ""
	}
	for _, n := range d.Root.Children("VEVENT") {
		if p := n.Prop(key); p != nil {
			return p.Value
		}
	}
	return ""
}

func (s *sim) sync(c *Client) {
	before := s.capture(c)
	beforeDav := s.captureDav(c)
	defer func(srvRev int64) { s.checkDav(c, beforeDav, srvRev) }(s.maxRev())
	srvRev, _ := s.srv.DB.MaxRev(ctx)
	r, err := c.Engine.Sync(ctx, false)
	s.lastReport, s.lastErr = r, err
	s.syncs++
	if err != nil {
		if !errors.Is(err, ErrNetwork) {
			s.t.Fatalf("%s: sync: %v", c.Name, err)
		}
		s.failed++
	}
	s.merged += r.Merged
	s.conflicts += r.Conflicts
	s.copies += r.ConflictCopies
	s.checkEdits(c, before, srvRev)
}

// checkEdits verifies that no pending local edit was lost by a sync. An edit
// is kept when the server stored it (its own op, or a merged version this
// device pushed during the sync: later changes by others were then made on
// top of it). Otherwise the item must be live (an edit beats a delete), and
// the local title and body must be in it, in a recorded conflict, or in a
// conflict copy.
func (s *sim) checkEdits(c *Client, before map[string]pending, srvRev int64) {
	conflicts, err := c.DB.Conflicts(ctx, true)
	if err != nil {
		s.t.Fatal(err)
	}
	recorded := func(id, field string) bool {
		for _, cf := range conflicts {
			if cf.EntityID != id {
				continue
			}
			var lv struct {
				Fields []merge.FieldConflict `json:"fields"`
				Error  string                `json:"error"`
			}
			json.Unmarshal(cf.LosingVersion, &lv)
			if lv.Error != "" {
				return true
			}
			for _, f := range lv.Fields {
				if f.Field == field {
					return true
				}
			}
		}
		return false
	}
	copies, _ := c.DB.Items(ctx, store.ItemFilter{Tags: []string{merge.ConflictTag}, Archived: store.ArchivedInclude})
	for id, p := range before {
		s.checked++
		var stored int
		if err := s.srv.DB.QueryRow(`SELECT count(*) FROM changes WHERE entity_id = ? AND (op_id = ? OR (device_id = ? AND rev > ?))`,
			id, p.opID, c.Engine.DeviceID, srvRev).Scan(&stored); err != nil {
			s.t.Fatal(err)
		}
		if stored > 0 {
			continue
		}
		got, err := c.DB.Item(ctx, id)
		if err != nil {
			any, _ := c.DB.ItemAny(ctx, id)
			srv, _ := s.srv.DB.ItemAny(ctx, id)
			s.t.Fatalf("%s: item %s with a pending edit is gone after sync: %v\nlocal %+v\nserver %+v\nreport %+v (err %v)\nrows before %v",
				c.Name, id, err, any, srv, s.lastReport, s.lastErr, p.rows)
		}
		var base model.Item
		if p.base != nil {
			base = *p.base
		}
		if p.local.Title != base.Title && got.Title != p.local.Title && !recorded(id, "title") {
			s.t.Fatalf("%s: item %s: local title %q lost (now %q, base %q)", c.Name, id, p.local.Title, got.Title, base.Title)
		}
		if strings.Contains(got.Body, "<<<<<<<") {
			s.t.Fatalf("%s: conflict markers in %s", c.Name, id)
		}
		if p.local.Body == base.Body || got.Body == p.local.Body {
			continue
		}
		if addedLinesKept(base.Body, p.local.Body, got.Body) {
			continue // every line this device added is in the merged body
		}
		if slices.ContainsFunc(copies, func(cp *model.Item) bool { return cp.Body == p.local.Body }) {
			continue
		}
		s.t.Fatalf("%s: item %s: local body lost\nbase  %q\nlocal %q\nnow   %q", c.Name, id, base.Body, p.local.Body, got.Body)
	}
}

// settle turns the faults off and syncs until nothing moves.
func (s *sim) settle() {
	for _, c := range s.clients {
		c.Faults.DropRequest, c.Faults.DropResponse = 0, 0
	}
	for round := 0; round < 10; round++ {
		moved := false
		for _, c := range s.clients {
			before, beforeDav := s.capture(c), s.captureDav(c)
			srvRev, _ := s.srv.DB.MaxRev(ctx)
			r := c.Sync(s.t)
			s.checkEdits(c, before, srvRev)
			s.checkDav(c, beforeDav, srvRev)
			if r.Pulled > 0 || r.Pushed > 0 || r.Merged > 0 {
				moved = true
			}
		}
		if !moved {
			return
		}
	}
	s.t.Fatal("clients did not settle in 10 rounds")
}

// addedLinesKept reports whether every line local added to base is in got.
// Merging several times can join hunks diff3 would not merge again, so the
// check is on lines, the unit of the text merge.
func addedLinesKept(base, local, got string) bool {
	have := map[string]bool{}
	for _, l := range strings.Split(got, "\n") {
		have[l] = true
	}
	inBase := map[string]bool{}
	for _, l := range strings.Split(base, "\n") {
		inBase[l] = true
	}
	for _, l := range strings.Split(local, "\n") {
		if !inBase[l] && !have[l] {
			return false
		}
	}
	return true
}

func (s *sim) maxRev() int64 {
	r, _ := s.srv.DB.MaxRev(ctx)
	return r
}

// attachStep attaches a small file to an item, deletes an attachment, or
// opens one (downloading its bytes when missing).
func (s *sim) attachStep(c *Client) {
	as, err := c.DB.Attachments(ctx)
	if err != nil {
		s.t.Fatal(err)
	}
	switch r := s.rng.IntN(3); {
	case r == 0 || len(as) == 0:
		its := s.liveItems(c)
		if len(its) == 0 {
			return
		}
		it := its[s.rng.IntN(len(its))]
		// Few distinct contents, so devices often share a file.
		c.Attach(s.t, it.ID, s.word()+".bin", []byte(s.word()))
	case r == 1:
		c.DeleteAttachment(s.t, as[s.rng.IntN(len(as))].ID)
	default:
		a := as[s.rng.IntN(len(as))]
		if err := c.Engine.Fetch(ctx, a.SHA256); err != nil && !errors.Is(err, ErrNetwork) && !errors.Is(err, lsync.ErrNoBlob) {
			s.t.Fatalf("%s: fetch %s: %v", c.Name, a.ID, err)
		}
	}
}

// checkFiles opens every attachment on every client at the end: the server
// has the bytes, and they arrive intact.
func (s *sim) checkFiles() {
	for _, c := range s.clients {
		as, err := c.DB.Attachments(ctx)
		if err != nil {
			s.t.Fatal(err)
		}
		for _, a := range as {
			if err := c.Engine.Fetch(ctx, a.SHA256); err != nil {
				s.t.Errorf("%s: attachment %s: %v", c.Name, a.ID, err)
				continue
			}
			if err := c.Blobs.Verify(a.SHA256); err != nil {
				s.t.Errorf("%s: attachment %s: %v", c.Name, a.ID, err)
			}
		}
	}
}
