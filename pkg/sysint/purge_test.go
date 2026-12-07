package sysint

import (
	"slices"
	"testing"
)

func TestStaleKeychainCerts(t *testing.T) {
	out := `SHA-256 hash: AAAA
SHA-1 hash: 1111
keychain: "/x/login.keychain-db"
    "labl"<blob>="tutodecode CA"
SHA-256 hash: BBBB
SHA-1 hash: 2222
    "labl"<blob>="tutodecode CA 0a1b2c3d"
SHA-256 hash: CCCC
SHA-1 hash: 3333
`
	got := staleKeychainCerts(out, "bbbb")
	if !slices.Equal(got, []string{"1111", "3333"}) {
		t.Fatalf("got %v", got)
	}
	if len(staleKeychainCerts(out, "")) != 3 {
		t.Fatal("empty keep fingerprint must mark every entry stale")
	}
}
