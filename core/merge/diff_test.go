package merge

import (
	"testing"
)

// lcsLen is the textbook dynamic-programming LCS length, the reference for
// lcsMatch on small inputs.
func lcsLen(a, b []int) int {
	dp := make([][]int, len(a)+1)
	for i := range dp {
		dp[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	return dp[0][0]
}

// checkMatch verifies that m is a valid common subsequence of maximal length.
func checkMatch(t *testing.T, a, b []int) {
	t.Helper()
	m := lcsMatch(a, b)
	n, last := 0, -1
	for i, j := range m {
		if j < 0 {
			continue
		}
		if j <= last || j >= len(b) || a[i] != b[j] {
			t.Fatalf("a=%v b=%v: invalid match %v", a, b, m)
		}
		last = j
		n++
	}
	if want := lcsLen(a, b); n != want {
		t.Fatalf("a=%v b=%v: matched %d, LCS is %d (%v)", a, b, n, want, m)
	}
}

func TestLCSMatch(t *testing.T) {
	cases := []struct{ a, b []int }{
		{nil, nil},
		{[]int{1}, nil},
		{nil, []int{1}},
		{[]int{1, 2, 3}, []int{1, 2, 3}},
		{[]int{1, 2, 3}, []int{3, 2, 1}},
		{[]int{1, 2}, []int{2, 1}},
		{[]int{1, 2, 3, 4, 5}, []int{1, 9, 3, 9, 5}},
		{[]int{1, 1, 1, 2}, []int{2, 1, 1, 1}},
		{[]int{1, 2, 3, 1, 2, 3}, []int{3, 2, 1, 3, 2, 1}},
		{[]int{7, 8, 9}, []int{1, 2, 3}},
		{[]int{1, 2, 3, 4, 5, 6, 7, 8}, []int{2, 4, 6, 8, 1, 3, 5, 7}},
	}
	for _, c := range cases {
		checkMatch(t, c.a, c.b)
	}
}

func FuzzLCSMatch(f *testing.F) {
	f.Add([]byte{1, 2, 3}, []byte{3, 2, 1})
	f.Add([]byte{0, 0, 1, 0}, []byte{1, 0, 0})
	f.Fuzz(func(t *testing.T, x, y []byte) {
		if len(x) > 60 || len(y) > 60 {
			return
		}
		a, b := make([]int, len(x)), make([]int, len(y))
		for i, v := range x {
			a[i] = int(v % 4) // a small alphabet makes many partial matches
		}
		for i, v := range y {
			b[i] = int(v % 4)
		}
		checkMatch(t, a, b)
	})
}
