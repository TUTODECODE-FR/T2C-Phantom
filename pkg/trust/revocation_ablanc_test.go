package trust

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// « Révocation à blanc » (docs/REVOCATION-URGENCE.md §2 et §3) : uniquement des
// clés générées par le test, aucune vraie clé.

// wireCatalog : catalogue signé racine, relayé en JSON comme sur le fil, puis
// vérifié par Catalog.Verify : c'est la fonction qui applique la révocation
// (types.go), côté application (peerclient.Catalog) comme côté relais
// (broker.catalogDoc).
func wireCatalog(t *testing.T, rootPub ed25519.PublicKey, rootPriv ed25519.PrivateKey, pol *NetworkPolicy, rr *RelayRelease, rl *RelayList) *Catalog {
	t.Helper()
	cat := &Catalog{Version: 1, Issued: time.Now().Unix()}
	if err := cat.Sign(rootPriv); err != nil {
		t.Fatal(err)
	}
	cat.Relays, cat.Policy, cat.RelayRelease = rl, pol, rr
	raw, err := json.Marshal(cat)
	if err != nil {
		t.Fatal(err)
	}
	var got Catalog
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if err := got.Verify(rootPub); err != nil {
		t.Fatalf("catalogue: %v", err)
	}
	return &got
}

func signedRelayList(t *testing.T, rootPriv ed25519.PrivateKey, version uint64, revoked ...string) *RelayList {
	t.Helper()
	rl := &RelayList{Version: version, Issued: time.Now().Unix(), Relays: []string{"wss://relais.test/v1/ws"}, Revoked: revoked}
	if err := rl.Sign(rootPriv); err != nil {
		t.Fatal(err)
	}
	return rl
}

// 1. Consigne réseau d'une clé de service déléguée : acceptée, puis refusée
// dès que la liste racine la révoque ; la consigne racine n'est jamais touchée.
func TestRevocationABlancPolicy(t *testing.T) {
	rootPub, rootPriv := keys(t)
	svcPub, svcPriv := keys(t)
	svc := hex.EncodeToString(svcPub)
	now := time.Now()
	d, err := NewDelegation(rootPriv, svcPub, time.Hour, ScopePolicy)
	if err != nil {
		t.Fatal(err)
	}
	pol := &NetworkPolicy{Version: 1, Issued: now.Unix(), Expires: now.Add(time.Hour).Unix(), Emergency: true}
	if err := pol.SignDelegated(svcPriv, d); err != nil {
		t.Fatal(err)
	}
	if err := pol.Verify(rootPub, now); err != nil {
		t.Fatalf("consigne déléguée valide refusée : %v", err)
	}
	if pol.Signer() != svc {
		t.Fatal("signataire inexact")
	}

	if wireCatalog(t, rootPub, rootPriv, pol, nil, signedRelayList(t, rootPriv, 1)).Policy == nil {
		t.Fatal("avant révocation : consigne déléguée écartée")
	}
	rl := signedRelayList(t, rootPriv, 2, svc)
	if !rl.Revokes(svc) {
		t.Fatal("RelayList.Revokes ne voit pas la clé révoquée")
	}
	if wireCatalog(t, rootPub, rootPriv, pol, nil, rl).Policy != nil {
		t.Fatal("après révocation : consigne d'une clé révoquée acceptée")
	}
	// la révocation est immédiate : la délégation (1 h) est encore valide
	if err := pol.Verify(rootPub, now); err != nil {
		t.Fatalf("la délégation devait rester valide : %v", err)
	}

	// consigne signée par la racine : jamais écartée par la liste
	rootPol := &NetworkPolicy{Version: 2, Issued: now.Unix(), Expires: now.Add(time.Hour).Unix()}
	if err := rootPol.SignDelegated(rootPriv, nil); err != nil {
		t.Fatal(err)
	}
	if rootPol.Signer() != "root" || wireCatalog(t, rootPub, rootPriv, rootPol, nil, rl).Policy == nil {
		t.Fatal("consigne racine écartée")
	}
}

// 2a. Une release « relay-update » déléguée est écartée du catalogue (et donc
// du broker du relais) une fois sa clé révoquée.
func TestRevocationABlancRelayReleaseCatalog(t *testing.T) {
	rootPub, rootPriv := keys(t)
	updPub, updPriv := keys(t)
	upd := hex.EncodeToString(updPub)
	d, err := NewDelegation(rootPriv, updPub, time.Hour, ScopeRelayUpdate)
	if err != nil {
		t.Fatal(err)
	}
	rr := testRelease()
	if err := rr.SignDelegated(updPriv, d); err != nil {
		t.Fatal(err)
	}
	if rr.Signer() != upd {
		t.Fatal("signataire inexact")
	}
	if wireCatalog(t, rootPub, rootPriv, nil, rr, signedRelayList(t, rootPriv, 1)).RelayRelease == nil {
		t.Fatal("avant révocation : release déléguée écartée")
	}
	if wireCatalog(t, rootPub, rootPriv, nil, rr, signedRelayList(t, rootPriv, 2, upd)).RelayRelease != nil {
		t.Fatal("après révocation : release d'une clé révoquée gardée dans le catalogue")
	}
	// RelayRelease.Verify seule ne connaît pas la révocation (signature + délégation) :
	// le contrôle vit dans Catalog.Verify, d'où le test de pkg/updater côté relais.
	if err := rr.Verify(rootPub, time.Now()); err != nil {
		t.Fatalf("Verify seule : %v", err)
	}
}

// 3. Une RelayList plus ancienne (rejouée, sans la révocation) ne peut pas
// annuler la révocation : VersionGuard (utilisé par peerclient.Catalog pour
// « relays » et « catalog ») la refuse, et l'état persisté survit au redémarrage.
func TestRevocationABlancNoRollback(t *testing.T) {
	rootPub, rootPriv := keys(t)
	svcPub, _ := keys(t)
	svc := hex.EncodeToString(svcPub)
	old := signedRelayList(t, rootPriv, 1)
	cur := signedRelayList(t, rootPriv, 2, svc)
	for _, rl := range []*RelayList{old, cur} {
		if err := rl.Verify(rootPub); err != nil {
			t.Fatal(err) // les deux listes sont authentiques : seul l'anti-retour les départage
		}
	}
	path := t.TempDir() + "/guard.json"
	g := NewVersionGuard(path)
	if err := g.Accept("relays", cur.Version); err != nil {
		t.Fatal(err)
	}
	for _, g := range []*VersionGuard{g, NewVersionGuard(path)} { // même processus, puis après redémarrage
		err := g.Accept("relays", old.Version)
		if err == nil || !strings.Contains(err.Error(), "rollback refusé") {
			t.Fatalf("liste plus ancienne acceptée : %v", err)
		}
		if g.Last("relays") != cur.Version {
			t.Fatal("version mémorisée abaissée")
		}
	}
	if !cur.Revokes(svc) || old.Revokes(svc) {
		t.Fatal("contenu des listes inattendu")
	}
}
