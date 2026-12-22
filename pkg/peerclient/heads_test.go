package peerclient

import (
	"crypto/ed25519"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"t2c/pkg/trust"
	"t2c/pkg/wire"
)

// catalogue v (sites repo et tutodecode) vérifié, avec une tête de repo
// datée issued (0 : sans tête).
func headCatalog(t *testing.T, rootPriv, svc ed25519.PrivateKey, d *trust.Delegation, v uint64, issued int64) *trust.Catalog {
	t.Helper()
	cat := &trust.Catalog{Version: v, Issued: 1, Sites: []trust.SiteEntry{
		{ID: "repo", Alias: "repo", Root: strings.Repeat("a", 64), Size: 10},
		{ID: "tutodecode", Alias: "tutodecode", Root: strings.Repeat("b", 64), Size: 10},
	}}
	if err := cat.Sign(rootPriv); err != nil {
		t.Fatal(err)
	}
	if issued != 0 {
		h := trust.SiteHead{Site: "repo", Root: strings.Repeat("c", 64), Size: 42, Issued: issued}
		if err := h.SignDelegated(svc, d); err != nil {
			t.Fatal(err)
		}
		cat.Heads = []trust.SiteHead{h}
	}
	b, err := json.Marshal(cat)
	if err != nil {
		t.Fatal(err)
	}
	var out trust.Catalog
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if err := out.Verify(rootPriv.Public().(ed25519.PublicKey)); err != nil {
		t.Fatal(err)
	}
	return &out
}

// Une tête plus ancienne que la dernière vue n'écarte que son site ; une tête
// retirée d'un catalogue de même version fait toujours refuser le catalogue.
func TestGuardHeadsStaleHeadDropsSiteOnly(t *testing.T) {
	_, rootPriv, _ := ed25519.GenerateKey(nil)
	_, svc, _ := ed25519.GenerateKey(nil)
	d, err := trust.NewDelegation(rootPriv, svc.Public().(ed25519.PublicKey), time.Hour, trust.ScopeSite("repo"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	g := trust.NewVersionGuard("")

	cat := headCatalog(t, rootPriv, svc, d, 3, now-10)
	if err := guardHeads(g, cat); err != nil {
		t.Fatal(err)
	}
	if e, ok := cat.Find("repo"); !ok || e.Root != strings.Repeat("c", 64) {
		t.Fatal("tête valide non appliquée")
	}

	stale := headCatalog(t, rootPriv, svc, d, 4, now-100)
	if err := guardHeads(g, stale); err != nil {
		t.Fatalf("tête ancienne : tout le catalogue refusé: %v", err)
	}
	if _, ok := stale.Find("repo"); ok {
		t.Fatal("site à tête ancienne gardé (retour arrière)")
	}
	if _, ok := stale.Find("tutodecode"); !ok {
		t.Fatal("autre site écarté")
	}

	if err := guardHeads(g, headCatalog(t, rootPriv, svc, d, 3, 0)); err == nil {
		t.Fatal("tête retirée d'un catalogue de même version acceptée")
	}
}

// Délais et erreurs de transport pénalisent peu : un pair honnête que le
// relais fait échouer reste classé bien plus longtemps qu'avec Bad.
func TestReputationSlow(t *testing.T) {
	r := NewReputation()
	hosts := []wire.HostInfo{{Peer: "lent"}, {Peer: "mauvais"}}
	for range 5 {
		r.Slow("lent")
		r.Bad("mauvais")
	}
	got := r.rank(hosts)
	if len(got) != 1 || got[0].Peer != "lent" || r.Banned("lent") {
		t.Fatalf("classement : %+v", got)
	}
	for range 10 {
		r.Slow("lent")
	}
	if len(r.rank(hosts)) != 0 {
		t.Fatal("pair qui ne répond jamais toujours classé")
	}
}
