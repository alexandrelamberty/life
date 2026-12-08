package mdimport

import (
	"sort"
	"strings"
)

// mergeSpellings makes every level of the categories one spelling: the
// same words in another case or with a plural "s" (Software, software,
// Softwares) take the spelling most notes use, the first in sort order on
// a tie. It returns the changes, old category to new, for the report.
func mergeSpellings(notes []*source) map[string]string {
	keys := map[string]bool{}
	for _, n := range notes {
		for _, l := range levels(n.category) {
			keys[strings.ToLower(l)] = true
		}
	}
	// A plural joins its singular when both are used.
	group := func(l string) string {
		k := strings.ToLower(l)
		if s, ok := strings.CutSuffix(k, "s"); ok && keys[s] {
			return s
		}
		return k
	}
	uses := map[string]map[string]int{} // group -> spelling -> uses
	for _, n := range notes {
		for _, l := range levels(n.category) {
			g := group(l)
			if uses[g] == nil {
				uses[g] = map[string]int{}
			}
			uses[g][l]++
		}
	}
	best := map[string]string{}
	for g, sp := range uses {
		var all []string
		for s := range sp {
			all = append(all, s)
		}
		sort.Slice(all, func(i, j int) bool {
			if sp[all[i]] != sp[all[j]] {
				return sp[all[i]] > sp[all[j]]
			}
			return all[i] < all[j]
		})
		best[g] = all[0]
	}
	changed := map[string]string{}
	for _, n := range notes {
		ls := levels(n.category)
		for i, l := range ls {
			ls[i] = best[group(l)]
		}
		if c := strings.Join(ls, " / "); c != n.category {
			changed[n.category] = c
			n.category = c
		}
	}
	return changed
}

func levels(c string) []string {
	if c == "" {
		return nil
	}
	return strings.Split(c, " / ")
}
