package peerclient

import "testing"

func TestPaddedRequest(t *testing.T) {
	cases := []struct {
		idx         []int
		total, want int
	}{
		{[]int{0}, 10, 1},
		{[]int{3, 4, 5}, 10, 4},
		{[]int{1, 2, 3, 4, 5}, 6, 6},
		{[]int{2, 2, 7}, 20, 2},
		{nil, 5, 1},
	}
	for _, c := range cases {
		all, decoy := paddedRequest(c.idx, c.total)
		if len(all) != c.want || len(decoy) != len(all) {
			t.Fatalf("%v/%d: got %d, want %d", c.idx, c.total, len(all), c.want)
		}
		seen := map[int]bool{}
		for _, i := range all {
			if i < 0 || i >= c.total || seen[i] {
				t.Fatalf("bad or duplicate index %d in %v", i, all)
			}
			seen[i] = true
		}
		for _, i := range c.idx {
			if !seen[i] {
				t.Fatalf("requested chunk %d missing from %v", i, all)
			}
		}
	}
}
