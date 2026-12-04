package merge

import (
	"slices"
	"strings"
)

// Text merges two versions of a text that both started from base, line by
// line (diff3). It returns the merged text and true, or "" and false when
// both sides changed the same region differently. It never writes conflict
// markers (section 9).
//
// Changes on adjacent lines count as overlapping, as in diff3 and git: a
// region of the base is either kept by both sides or merged as one hunk.
//
// Bodies are stored without a trailing newline, so text is split on "\n"
// and joined back the same way.
func Text(base, local, remote string) (string, bool) {
	switch {
	case local == remote, base == remote:
		return local, true
	case base == local:
		return remote, true
	}
	o, a, b := splitLines(base), splitLines(local), splitLines(remote)
	out, ok := lines3(o, a, b)
	if !ok {
		return "", false
	}
	return strings.Join(out, "\n"), true
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// lines3 is diff3 on line slices. A "stable" line of the base is matched in
// both sides at the current positions; between stable lines lie unstable
// chunks, resolved by taking the side that changed when only one did.
func lines3(o, a, b []string) ([]string, bool) {
	ids := lineIDs{}
	oi, ai, bi := ids.of(o), ids.of(a), ids.of(b)
	ma, mb := lcsMatch(oi, ai), lcsMatch(oi, bi)
	var out []string
	lo, la, lb := 0, 0, 0
	for {
		// Stable line: the next base line is matched at the current position on both sides.
		if lo < len(o) && ma[lo] == la && mb[lo] == lb {
			out = append(out, o[lo])
			lo, la, lb = lo+1, la+1, lb+1
			continue
		}
		// Find the next base line matched on both sides; the region before it is unstable.
		next := lo
		for next < len(o) && (ma[next] < 0 || mb[next] < 0) {
			next++
		}
		ea, eb := len(a), len(b)
		if next < len(o) {
			ea, eb = ma[next], mb[next]
		}
		co, ca, cb := o[lo:next], a[la:ea], b[lb:eb]
		switch {
		case slices.Equal(ca, cb), slices.Equal(co, cb):
			out = append(out, ca...)
		case slices.Equal(co, ca):
			out = append(out, cb...)
		default:
			return nil, false
		}
		if next == len(o) {
			return out, true
		}
		lo, la, lb = next, ea, eb
	}
}
