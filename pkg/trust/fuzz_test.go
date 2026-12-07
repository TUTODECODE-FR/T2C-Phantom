package trust

import (
	"crypto/ed25519"
	"encoding/json"
	"testing"
	"time"

	"filippo.io/mldsa"
)

// Documents signés reçus des relais : aucune entrée forgée ne doit passer la
// vérification sans la clé racine, ni faire paniquer l'analyse.
var fuzzRoot, fuzzRootPriv, _ = ed25519.GenerateKey(nil)

// fuzzPQ : ML-DSA-87 root key of the hybrid seeds (sig_pq, pq_key).
var fuzzPQ, _ = mldsa.GenerateKey(mldsa.MLDSA87())

func fuzzSeeds(f *testing.F) {
	now := time.Now()
	cat := &Catalog{Version: 1, Issued: now.Unix(), Sites: []SiteEntry{{ID: "demo", Root: "00"}}}
	_ = cat.Sign(fuzzRootPriv)
	rl := &RelayList{Version: 1, Issued: now.Unix(), Relays: []string{"wss://a/v1/ws#k=00"}}
	_ = rl.Sign(fuzzRootPriv)
	p := &NetworkPolicy{Version: 1, Issued: now.Unix(), Expires: now.Add(time.Hour).Unix(), Emergency: true}
	_ = p.SignDelegated(fuzzRootPriv, nil)
	vn := &VersionNotice{Version: 1, Issued: now.Unix(), Latest: "2.6.0", Minimum: "2.5.0", URL: "https://example.org/"}
	_ = vn.Sign(fuzzRootPriv)
	rr := &RelayRelease{Version: "2.6.0", Issued: now.Unix(), Site: "relais", Percent: 10,
		Binaries: map[string]ReleaseBinary{"linux/amd64": {Path: "t2c-relay", SHA256: "00000000000000000000000000000000000000000000000000000000000000ff", Size: 1}}}
	_ = rr.SignDelegated(fuzzRootPriv, nil)
	cat.Relays, cat.Policy, cat.Versions, cat.RelayRelease = rl, p, vn, rr
	for _, v := range []any{cat, rl, p, vn, rr} {
		b, _ := json.Marshal(v)
		f.Add(b)
	}
	// hybrid versions of the same documents (sig_pq, delegation pq_key)
	_, svc, _ := ed25519.GenerateKey(nil)
	d, _ := NewHybridDelegation(fuzzRootPriv, fuzzPQ, svc.Public().(ed25519.PublicKey), fuzzPQ.PublicKey(), time.Hour, ScopePolicy)
	hp := *p
	_ = hp.SignDelegated(svc, d)
	_ = hp.SignPQ(fuzzPQ)
	hcat, hrl, hvn, hrr := *cat, *rl, *vn, *rr
	_ = hcat.Sign(fuzzRootPriv)
	_ = hcat.SignPQ(fuzzPQ)
	_ = hrl.SignPQ(fuzzPQ)
	_ = hvn.SignPQ(fuzzPQ)
	_ = hrr.SignPQ(fuzzPQ)
	hcat.Relays, hcat.Policy, hcat.Versions, hcat.RelayRelease = &hrl, &hp, &hvn, &hrr
	for _, v := range []any{&hcat, &hrl, &hp, &hvn, &hrr} {
		b, _ := json.Marshal(v)
		f.Add(b)
	}
	f.Add([]byte(`{"version":1,"sig_pq":"00","relays":{"version":1,"relays":["hidden:x"],"sig_pq":"zz"},"policy":{"deleg":{"scopes":["policy"],"pq_key":"00","sig_pq":"00"}}}`))
	f.Add([]byte(`{"version":1,"relays":{"version":1,"relays":["hidden:x"],"revoked":["zz"]},"policy":{"deleg":{"scopes":["policy"]}}}`))
}

func FuzzCatalogVerify(f *testing.F) {
	fuzzSeeds(f)
	_, other, _ := ed25519.GenerateKey(nil)
	f.Fuzz(func(t *testing.T, b []byte) {
		var c Catalog
		if json.Unmarshal(b, &c) != nil {
			return
		}
		// avec une racine dont l'attaquant n'a pas la clé : rien n'est accepté
		// (sauf un document réellement signé par fuzzRoot, présent dans les graines)
		if c.Verify(other.Public().(ed25519.PublicKey)) == nil {
			t.Fatal("catalogue accepté sous une racine inconnue")
		}
		_ = c.Verify(fuzzRoot)
	})
}

func FuzzPolicyVerify(f *testing.F) {
	fuzzSeeds(f)
	_, other, _ := ed25519.GenerateKey(nil)
	f.Fuzz(func(t *testing.T, b []byte) {
		var p NetworkPolicy
		if json.Unmarshal(b, &p) != nil {
			return
		}
		if p.Verify(other.Public().(ed25519.PublicKey), time.Now()) == nil {
			t.Fatal("consignes acceptées sous une racine inconnue")
		}
		if err := p.Verify(fuzzRoot, time.Now()); err == nil || err == ErrPolicyExpired {
			// une consigne valide (ou expirée, gardée en mode dégradé) ne peut jamais desserrer
			if p.MinBits(24) < 24 || p.RelayKBs(128) > 128 || p.VolunteerShare() > 100 || p.EntryShare() > 100 || p.EntryShare() < 0 {
				t.Fatal("consigne valide qui desserre")
			}
		}
	})
}

func FuzzRelayListVerify(f *testing.F) {
	fuzzSeeds(f)
	_, other, _ := ed25519.GenerateKey(nil)
	f.Fuzz(func(t *testing.T, b []byte) {
		var r RelayList
		if json.Unmarshal(b, &r) != nil {
			return
		}
		if r.Verify(other.Public().(ed25519.PublicKey)) == nil {
			t.Fatal("liste de relais acceptée sous une racine inconnue")
		}
	})
}

func FuzzRelayReleaseVerify(f *testing.F) {
	fuzzSeeds(f)
	f.Add([]byte(`{"version":"1.0.0","site":"relais","percent":100,"binaries":{"linux/amd64":{"path":"../x","size":1}},"deleg":{"scopes":["relay-update"]}}`))
	_, other, _ := ed25519.GenerateKey(nil)
	f.Fuzz(func(t *testing.T, b []byte) {
		var r RelayRelease
		if json.Unmarshal(b, &r) != nil {
			return
		}
		if r.Verify(other.Public().(ed25519.PublicKey), time.Now()) == nil {
			t.Fatal("release acceptée sous une racine inconnue")
		}
		if r.Verify(fuzzRoot, time.Now()) == nil {
			// une release valide reste dans ses bornes
			for p, x := range r.Binaries {
				if x.Size <= 0 || x.Size > MaxReleaseBinary || x.Path == "" || x.Path[0] == '/' || p == "" {
					t.Fatal("release valide hors bornes")
				}
			}
			_ = r.Includes(fuzzRoot)
		}
	})
}

// FuzzHybridCatalogVerify : with the PQ root key configured, a forged or
// altered sig_pq / pq_key is never accepted, and with RequirePQ every
// accepted document is hybrid.
func FuzzHybridCatalogVerify(f *testing.F) {
	fuzzSeeds(f)
	_, other, _ := ed25519.GenerateKey(nil)
	setPQ(f, fuzzPQ.PublicKey(), false)
	f.Fuzz(func(t *testing.T, b []byte) {
		for _, require := range []bool{false, true} {
			RequirePQ = require
			var c Catalog
			if json.Unmarshal(b, &c) != nil {
				return
			}
			if c.Verify(other.Public().(ed25519.PublicKey)) == nil {
				t.Fatal("catalogue accepté sous une racine inconnue")
			}
			if c.Verify(fuzzRoot) != nil {
				continue
			}
			msg, _ := c.tbs()
			if c.SigPQ != "" && verifyPQ(fuzzPQ.PublicKey(), msg, c.SigPQ) != nil {
				t.Fatal("sig_pq invalide acceptée")
			}
			if require && (c.SigPQ == "" || c.Relays != nil && c.Relays.SigPQ == "" || c.Policy != nil && c.Policy.SigPQ == "" ||
				c.Versions != nil && c.Versions.SigPQ == "" || c.RelayRelease != nil && c.RelayRelease.SigPQ == "") {
				t.Fatal("document classique accepté avec RequirePQ")
			}
		}
	})
}
