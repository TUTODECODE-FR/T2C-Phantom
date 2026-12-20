package trust

import (
	"os"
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
	g, err := NewVersionGuard(p)
	if err != nil {
		t.Fatal(err)
	}
	if g.Last("relays-cat") != 0 {
		t.Fatal("valeur initiale non nulle")
	}
	if err := g.Accept("relays-cat", 7); err != nil {
		t.Fatal(err)
	}
	g2, err := NewVersionGuard(p)
	if err != nil {
		t.Fatal(err)
	}
	if g2.Last("relays-cat") != 7 {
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

func TestVersionGuardEchecFerme(t *testing.T) {
	d := t.TempDir()
	// fichier corrompu : erreur, pas de garde vide
	p := filepath.Join(d, "v.json")
	if err := os.WriteFile(p, []byte("{pas du json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if g, err := NewVersionGuard(p); err == nil || g != nil {
		t.Fatal("versions.json corrompu accepté")
	}
	// illisible (répertoire) : erreur
	rep := filepath.Join(d, "rep")
	if err := os.Mkdir(rep, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := NewVersionGuard(rep); err == nil {
		t.Fatal("versions.json illisible accepté")
	}
	// absent : garde vide
	if g, err := NewVersionGuard(filepath.Join(d, "absent.json")); err != nil || g.Last("x") != 0 {
		t.Fatalf("fichier absent : %v", err)
	}
}

func TestVersionGuardErreurEcriturePropagee(t *testing.T) {
	p := filepath.Join(t.TempDir(), "v.json")
	if err := os.Mkdir(p+".tmp", 0o700); err != nil { // l'écriture du fichier temporaire échoue
		t.Fatal(err)
	}
	g, err := NewVersionGuard(p)
	if err != nil {
		t.Fatal(err)
	}
	if g.Accept("catalog", 3) == nil {
		t.Fatal("erreur d'écriture avalée")
	}
	if g.Last("catalog") != 0 {
		t.Fatal("version mémorisée malgré l'échec de persistance")
	}
}
