package bookmarks

// Checking many links (decision 0119): which addresses are due, and a
// checker that asks each site once at a time, a few sites at once, and
// keeps what it found in the client's bookmark_state.

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"sync"
	"time"

	"life/core/items"
	"life/core/store"
)

// How often an address is checked again.
const (
	CheckEvery = 30 * 24 * time.Hour // a link that answered (or is gone)
	RetryAfter = 24 * time.Hour      // a link that failed: once more the next day
)

// Target is one address to check: its URL key and a URL with it.
type Target struct {
	Key string
	URL string
}

// Due picks the addresses of bms to check at now, at most limit (0: all):
// never checked first (oldest bookmark first), then those checked longest
// ago. One check covers every bookmark with the address (items.URLKey); an
// address that is not a web one is never due. With force, every web
// address is due, in the same order.
func Due(bms []Saved, states map[string]*store.BookmarkState, now time.Time, limit int, force bool) []Target {
	type cand struct {
		Target
		checked time.Time // zero: never
		created time.Time
	}
	seen := map[string]bool{}
	var cs []cand
	for _, b := range bms {
		if Host(b.URL) == "" {
			continue
		}
		k := items.URLKey(b.URL)
		if seen[k] {
			continue
		}
		seen[k] = true
		c := cand{Target: Target{Key: k, URL: b.URL}, created: b.Created}
		if s := states[k]; s != nil && s.Checked != "" {
			c.checked, _ = time.Parse(time.RFC3339, s.Checked)
			wait := CheckEvery
			if s.Status == string(LinkError) {
				wait = RetryAfter
			}
			if !force && !c.checked.IsZero() && now.Sub(c.checked) < wait {
				continue
			}
		}
		cs = append(cs, c)
	}
	sort.SliceStable(cs, func(i, j int) bool {
		a, b := cs[i], cs[j]
		if a.checked.IsZero() != b.checked.IsZero() {
			return a.checked.IsZero()
		}
		if !a.checked.Equal(b.checked) {
			return a.checked.Before(b.checked)
		}
		if !a.created.Equal(b.created) {
			return a.created.Before(b.created)
		}
		return a.Key < b.Key
	})
	if limit > 0 && len(cs) > limit {
		cs = cs[:limit]
	}
	out := make([]Target, len(cs))
	for i, c := range cs {
		out[i] = c.Target
	}
	return out
}

// ErrOffline: every check of a batch failed without an answer; nothing was
// stored, as the network, not the links, is the likely cause.
var ErrOffline = errors.New("bookmarks: no site answered; offline?")

// offlineAfter is how many checks must all fail, none answering, before a
// batch counts as offline.
const offlineAfter = 3

// Checker checks links and stores what it finds.
type Checker struct {
	DB      *store.DB
	Client  *http.Client
	Sites   int           // sites checked at once; 0 = 2
	Pause   time.Duration // between two addresses of one site
	Timeout time.Duration // one check; 0 = 15 s
	Now     func() time.Time
}

// Summary counts what a run found.
type Summary struct {
	Checked int                `json:"checked"`
	Status  map[LinkStatus]int `json:"status"`
}

// Run checks targets: the addresses of one site one after another (Pause
// apart), Sites sites at once. Results are stored when all are in; when
// at least offlineAfter checks all failed unanswered, none is stored and
// Run returns ErrOffline. progress, when not nil, is called after each
// check. A cancelled ctx stops the run; what was checked is stored.
func (c *Checker) Run(ctx context.Context, targets []Target, progress func(done, total int)) (Summary, error) {
	sites := c.Sites
	if sites <= 0 {
		sites = 2
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	now := c.Now
	if now == nil {
		now = time.Now
	}
	// One queue per site, in the order the targets came.
	var hosts []string
	byHost := map[string][]Target{}
	for _, t := range targets {
		h := Host(t.URL)
		if _, ok := byHost[h]; !ok {
			hosts = append(hosts, h)
		}
		byHost[h] = append(byHost[h], t)
	}
	type found struct {
		key string
		res CheckResult
		at  time.Time
	}
	var (
		mu   sync.Mutex
		out  []found
		next int
		wg   sync.WaitGroup
	)
	take := func() []Target {
		mu.Lock()
		defer mu.Unlock()
		if next >= len(hosts) {
			return nil
		}
		q := byHost[hosts[next]]
		next++
		return q
	}
	for w := 0; w < sites; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for q := take(); q != nil; q = take() {
				for i, t := range q {
					if ctx.Err() != nil {
						return
					}
					if i > 0 && c.Pause > 0 {
						select {
						case <-ctx.Done():
							return
						case <-time.After(c.Pause):
						}
					}
					cctx, cancel := context.WithTimeout(ctx, timeout)
					res := Check(cctx, c.Client, t.URL)
					cancel()
					if ctx.Err() != nil { // stopped, not the site's fault
						return
					}
					mu.Lock()
					out = append(out, found{t.Key, res, now()})
					done := len(out)
					mu.Unlock()
					if progress != nil {
						progress(done, len(targets))
					}
				}
			}
		}()
	}
	wg.Wait()

	sum := Summary{Status: map[LinkStatus]int{}}
	answered := false
	for _, f := range out {
		if f.res.Status != LinkError || f.res.Code != 0 {
			answered = true
		}
	}
	if !answered && len(out) >= offlineAfter {
		return sum, ErrOffline
	}
	for _, f := range out {
		err := c.DB.PutLinkCheck(context.WithoutCancel(ctx), f.key, store.LinkCheck{
			Status: string(f.res.Status), Code: f.res.Code, FinalURL: f.res.FinalURL, Error: f.res.Err,
			Description: f.res.Description, Image: f.res.Image,
		}, f.at)
		if err != nil {
			return sum, err
		}
		sum.Checked++
		sum.Status[f.res.Status]++
	}
	return sum, ctx.Err()
}
