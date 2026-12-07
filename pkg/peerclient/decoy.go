package peerclient

import "t2c/pkg/securerand"

// paddedRequest rounds the number of chunks requested for one page up to the
// next power of two (capped by the manifest size) by adding decoy chunks of
// the same site, then shuffles real and decoy requests together. The entry
// relay only sees a bucket (1, 2, 4, 8…) instead of the exact chunk count,
// which makes guessing the page from its size much harder.
// The returned bool slice marks decoys.
func paddedRequest(idx []int, total int) ([]int, []bool) {
	seen := make(map[int]bool, len(idx))
	out := make([]int, 0, len(idx))
	decoy := make([]bool, 0, len(idx))
	for _, i := range idx {
		if !seen[i] {
			seen[i] = true
			out = append(out, i)
			decoy = append(decoy, false)
		}
	}
	want := 1
	for want < len(out) {
		want <<= 1
	}
	want = min(want, total)
	free := make([]int, 0, max(0, total-len(seen)))
	for i := 0; i < total; i++ {
		if !seen[i] {
			free = append(free, i)
		}
	}
	securerand.R.Shuffle(len(free), func(a, b int) { free[a], free[b] = free[b], free[a] })
	for _, i := range free {
		if len(out) >= want {
			break
		}
		out = append(out, i)
		decoy = append(decoy, true)
	}
	securerand.R.Shuffle(len(out), func(a, b int) {
		out[a], out[b] = out[b], out[a]
		decoy[a], decoy[b] = decoy[b], decoy[a]
	})
	return out, decoy
}
