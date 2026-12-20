package trust

import (
	"path/filepath"
	"strings"
	"testing"
)

// Une tête signée par une clé de site révoquée par la liste racine est écartée.
func TestSiteHeadRevokedKey(t *testing.T) {
	root, rootPriv, svc, d, cat := headFixture(t)
	rl := &RelayList{Version: 1, Relays: []string{"wss://a/v1/ws"}, Revoked: []string{d.Key}}
	if err := rl.Sign(rootPriv); err != nil {
		t.Fatal(err)
	}
	c := reload(t, cat)
	c.Relays = rl
	c.Heads = []SiteHead{signedHead(t, svc, d, "repo", strings.Repeat("c", 64), 300)}
	if err := c.Verify(root); err != nil {
		t.Fatal(err)
	}
	if e, _ := c.Find("repo"); e.Root == strings.Repeat("c", 64) || len(c.Heads) != 0 {
		t.Fatal("tête d'une clé révoquée appliquée")
	}
}

func TestVersionGuardLast(t *testing.T) {
	p := filepath.Join(t.TempDir(), "v.json")
	g := NewVersionGuard(p)
	if g.Last("relays-cat") != 0 {
		t.Fatal("valeur initiale non nulle")
	}
	if err := g.Accept("relays-cat", 7); err != nil {
		t.Fatal(err)
	}
	if NewVersionGuard(p).Last("relays-cat") != 7 {
		t.Fatal("dernière version non persistée")
	}
}

func TestSecureVolunteerURL(t *testing.T) {
	ok := []string{"wss://vol.example/v1/ws", "ws://127.0.0.1:8443/v1/ws", "ws://localhost:1/v1/ws", "ws://[::1]:1/x", "ws://127.0.0.1:8080"}
	bad := []string{"ws://198.51.100.1:8443/v1/ws", "ws://vol.example/v1/ws", "http://x", "", "ws://127.0.0.1.evil.com", "ws://localhost.evil.com/x", "ws://127.0.0.1@evil.com", "wss://" + strings.Repeat("a", MaxVolunteerURL)}
	for _, u := range ok {
		if !SecureVolunteerURL(u) {
			t.Errorf("refusée à tort : %s", u)
		}
	}
	for _, u := range bad {
		if SecureVolunteerURL(u) {
			t.Errorf("acceptée à tort : %.40s", u)
		}
	}
}
