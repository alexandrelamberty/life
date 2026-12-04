// Package merge holds the pure, deterministic 3-way merge functions of
// section 9: field merge, set merge and diff3 line merge for items, and
// property merge for collections. It does no I/O; core/sync and
// core/editflow decide what to do with the results.
package merge

// lcsMatch returns, for each element of a, the index of the element of b it
// is matched to in a longest common subsequence, or -1. Matches are strictly
// increasing in both sequences. It uses Myers' O(ND) algorithm with the
// linear-space bisection (as in diff-match-patch), after trimming the common
// prefix and suffix.
func lcsMatch(a, b []int) []int {
	m := make([]int, len(a))
	for i := range m {
		m[i] = -1
	}
	d := differ{a: a, b: b, match: m}
	d.diff(0, len(a), 0, len(b))
	return m
}

type differ struct {
	a, b  []int
	match []int
}

func (d *differ) diff(aLo, aHi, bLo, bHi int) {
	for aLo < aHi && bLo < bHi && d.a[aLo] == d.b[bLo] {
		d.match[aLo] = bLo
		aLo++
		bLo++
	}
	for aLo < aHi && bLo < bHi && d.a[aHi-1] == d.b[bHi-1] {
		d.match[aHi-1] = bHi - 1
		aHi--
		bHi--
	}
	if aLo == aHi || bLo == bHi {
		return
	}
	x, y, ok := d.bisect(aLo, aHi, bLo, bHi)
	n, m := aHi-aLo, bHi-bLo
	if !ok || (x == 0 && y == 0) || (x == n && y == m) {
		return // nothing in common (or no progress possible): no matches here
	}
	d.diff(aLo, aLo+x, bLo, bLo+y)
	d.diff(aLo+x, aHi, bLo+y, bHi)
}

// bisect finds the middle of an optimal edit path through a[aLo:aHi] and
// b[bLo:bHi], returned relative to aLo and bLo.
func (d *differ) bisect(aLo, aHi, bLo, bHi int) (x, y int, ok bool) {
	a, b := d.a[aLo:aHi], d.b[bLo:bHi]
	n, m := len(a), len(b)
	maxD := (n + m + 1) / 2
	off := maxD
	size := 2*maxD + 2
	v1 := make([]int, size)
	v2 := make([]int, size)
	for i := range v1 {
		v1[i], v2[i] = -1, -1
	}
	v1[off+1], v2[off+1] = 0, 0
	delta := n - m
	front := delta%2 != 0
	k1start, k1end, k2start, k2end := 0, 0, 0, 0
	for dd := 0; dd < maxD; dd++ {
		for k1 := -dd + k1start; k1 <= dd-k1end; k1 += 2 {
			k1o := off + k1
			var x1 int
			if k1 == -dd || (k1 != dd && v1[k1o-1] < v1[k1o+1]) {
				x1 = v1[k1o+1]
			} else {
				x1 = v1[k1o-1] + 1
			}
			y1 := x1 - k1
			for x1 < n && y1 < m && a[x1] == b[y1] {
				x1++
				y1++
			}
			v1[k1o] = x1
			switch {
			case x1 > n:
				k1end += 2
			case y1 > m:
				k1start += 2
			case front:
				k2o := off + delta - k1
				if k2o >= 0 && k2o < size && v2[k2o] != -1 && x1 >= n-v2[k2o] {
					return x1, y1, true
				}
			}
		}
		for k2 := -dd + k2start; k2 <= dd-k2end; k2 += 2 {
			k2o := off + k2
			var x2 int
			if k2 == -dd || (k2 != dd && v2[k2o-1] < v2[k2o+1]) {
				x2 = v2[k2o+1]
			} else {
				x2 = v2[k2o-1] + 1
			}
			y2 := x2 - k2
			for x2 < n && y2 < m && a[n-x2-1] == b[m-y2-1] {
				x2++
				y2++
			}
			v2[k2o] = x2
			switch {
			case x2 > n:
				k2end += 2
			case y2 > m:
				k2start += 2
			case !front:
				k1o := off + delta - k2
				if k1o >= 0 && k1o < size && v1[k1o] != -1 {
					x1 := v1[k1o]
					y1 := off + x1 - k1o
					if x1 >= n-x2 {
						return x1, y1, true
					}
				}
			}
		}
	}
	return 0, 0, false
}

// lineIDs interns lines as integers so the diff compares ints.
type lineIDs map[string]int

func (ids lineIDs) of(lines []string) []int {
	out := make([]int, len(lines))
	for i, l := range lines {
		id, ok := ids[l]
		if !ok {
			id = len(ids)
			ids[l] = id
		}
		out[i] = id
	}
	return out
}
