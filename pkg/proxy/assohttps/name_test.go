package assohttps

import "testing"

func TestIsCAName(t *testing.T) {
	for cn, want := range map[string]bool{
		"tutodecode CA":          true,
		"tutodecode CA 0a1b2c3d": true,
		"tutodecode CAx":         false,
		"other CA":               false,
	} {
		if isCAName(cn) != want {
			t.Errorf("isCAName(%q) = %v", cn, !want)
		}
	}
}
