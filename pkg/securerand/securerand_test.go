package securerand

import "testing"

func TestR(t *testing.T) {
	seen := map[int]bool{}
	for range 2000 {
		seen[R.IntN(10)] = true
	}
	if len(seen) != 10 {
		t.Fatalf("valeurs manquantes : %v", seen)
	}
	s := []int{1, 2, 3, 4, 5, 6, 7, 8}
	R.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
	if len(s) != 8 {
		t.Fatal("mélange")
	}
}
