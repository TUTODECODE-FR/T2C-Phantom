package trust_test

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"filippo.io/mldsa"

	"t2c/pkg/trust"
	"t2c/pkg/wire"
)

// A fully hybrid catalog (every embedded document hybrid, delegated documents
// with a PQ service key) must still fit in one wire frame (TData, TMeshRPCResp)
// and verify end to end with RequirePQ.
func TestHybridCatalogFitsWire(t *testing.T) {
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	gen := func() *mldsa.PrivateKey {
		sk, err := mldsa.GenerateKey(mldsa.MLDSA87())
		ok(err)
		return sk
	}
	rootPub, rootPriv, _ := ed25519.GenerateKey(nil)
	rootPQ := gen()
	oldHex, oldReq := trust.RootPQPubKeyHex, trust.RequirePQ
	t.Cleanup(func() { trust.RootPQPubKeyHex, trust.RequirePQ = oldHex, oldReq })
	trust.RootPQPubKeyHex, trust.RequirePQ = hex.EncodeToString(rootPQ.PublicKey().Bytes()), true

	_, svc, _ := ed25519.GenerateKey(nil)
	svcPQ := gen()
	deleg := func(scope string) *trust.Delegation {
		d, err := trust.NewHybridDelegation(rootPriv, rootPQ, svc.Public().(ed25519.PublicKey), svcPQ.PublicKey(), 24*time.Hour, scope)
		ok(err)
		return d
	}
	now := time.Now()
	hexKey := func(i int) string { return fmt.Sprintf("%064x", i+1) }

	const nSites, nHeads = 40, 4
	cat := &trust.Catalog{Version: 9, Issued: now.Unix()}
	for i := range nSites {
		cat.Sites = append(cat.Sites, trust.SiteEntry{ID: fmt.Sprintf("site-%02d", i), Alias: fmt.Sprintf("site%02d", i),
			Title: strings.Repeat("Titre ", 8), Publisher: "TUTODECODE", Root: strings.Repeat("a", 64), Size: 1 << 20})
	}
	ok(cat.Sign(rootPriv))
	ok(cat.SignPQ(rootPQ))
	for i := range nHeads {
		id := cat.Sites[i].ID
		h := trust.SiteHead{Site: id, Root: strings.Repeat("b", 64), Size: 2 << 20, Issued: now.Unix()}
		ok(h.SignDelegated(svc, deleg(trust.ScopeSite(id))))
		ok(h.SignPQ(svcPQ))
		cat.Heads = append(cat.Heads, h)
	}
	rl := &trust.RelayList{Version: 3, Issued: now.Unix()}
	for i := range 16 {
		rl.Relays = append(rl.Relays, fmt.Sprintf("wss://relais-%02d.example.org/v1/ws#k=%s", i, hexKey(i)))
	}
	for i := range 8 {
		rl.Revoked = append(rl.Revoked, hexKey(100+i))
	}
	ok(rl.Sign(rootPriv))
	ok(rl.SignPQ(rootPQ))
	p := &trust.NetworkPolicy{Version: 4, Issued: now.Unix(), Expires: now.Add(time.Hour).Unix(), VolunteerPercent: 50}
	for i := range trust.MaxDelegatedBans {
		p.BannedRelays = append(p.BannedRelays, hexKey(200+i))
	}
	ok(p.SignDelegated(svc, deleg(trust.ScopePolicy)))
	ok(p.SignPQ(svcPQ))
	vn := &trust.VersionNotice{Version: 5, Issued: now.Unix(), Latest: "2.7.0", Minimum: "2.5.0",
		Notes: strings.Repeat("n", trust.MaxVersionNotes), URL: "https://tutodecode.org/"}
	ok(vn.Sign(rootPriv))
	ok(vn.SignPQ(rootPQ))
	rr := &trust.RelayRelease{Version: "2.7.0", Issued: now.Unix(), Site: trust.DefaultReleaseSite, Percent: 10,
		Notes: strings.Repeat("r", trust.MaxReleaseNotes), Binaries: map[string]trust.ReleaseBinary{}}
	for _, pl := range trust.ReleasePlatforms {
		rr.Binaries[pl] = trust.ReleaseBinary{Path: "t2c-relay-" + strings.ReplaceAll(pl, "/", "-"), SHA256: strings.Repeat("c", 64), Size: 20 << 20}
	}
	ok(rr.SignDelegated(svc, deleg(trust.ScopeRelayUpdate)))
	ok(rr.SignPQ(svcPQ))
	cat.Relays, cat.Policy, cat.Versions, cat.RelayRelease = rl, p, vn, rr

	b, err := json.Marshal(cat)
	ok(err)
	rlb, _ := json.Marshal(rl)
	t.Logf("catalogue hybride : %d octets (%d sites, %d têtes) ; limite wire.MaxPayload %d ; liste de relais seule %d",
		len(b), nSites, nHeads, wire.MaxPayload, len(rlb))
	if len(b) > wire.MaxPayload {
		t.Fatalf("catalogue hybride %d > wire.MaxPayload %d", len(b), wire.MaxPayload)
	}
	var got trust.Catalog
	ok(json.Unmarshal(b, &got))
	ok(got.Verify(rootPub))
	if got.Relays == nil || got.Policy == nil || got.Versions == nil || got.RelayRelease == nil || len(got.Heads) != nHeads {
		t.Fatal("document hybride écarté après transport")
	}
}
