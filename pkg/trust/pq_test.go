package trust

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/mldsa"
)

func pqKeyT(t testing.TB) *mldsa.PrivateKey {
	t.Helper()
	sk, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		t.Fatal(err)
	}
	return sk
}

// setPQ configures the PQ root key and RequirePQ for one test.
func setPQ(t testing.TB, pk *mldsa.PublicKey, require bool) {
	t.Helper()
	oldHex, oldReq := RootPQPubKeyHex, RequirePQ
	t.Cleanup(func() { RootPQPubKeyHex, RequirePQ = oldHex, oldReq })
	RootPQPubKeyHex, RequirePQ = "", require
	if pk != nil {
		RootPQPubKeyHex = pqKeyHex(pk)
	}
}

// hybridDoc : a hybrid-signed document, its signature fields and its check.
type hybridDoc struct {
	name   string
	sig    *string
	sigPQ  *string
	deleg  *Delegation // nil when signed by the root itself
	verify func() error
	strip  func() // removes every PQ field (what an old application sees)
}

func pqFixtures(t *testing.T) (ed25519.PublicKey, *mldsa.PrivateKey, []hybridDoc) {
	t.Helper()
	rootPub, rootPriv, _ := ed25519.GenerateKey(nil)
	rootPQ := pqKeyT(t)
	_, svc, _ := ed25519.GenerateKey(nil)
	svcPQ := pqKeyT(t)
	svcPub := svc.Public().(ed25519.PublicKey)
	deleg := func(scope string) *Delegation {
		d, err := NewHybridDelegation(rootPriv, rootPQ, svcPub, svcPQ.PublicKey(), time.Hour, scope)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	stripD := func(d *Delegation) {
		if d != nil {
			d.PQKey, d.SigPQ = "", ""
		}
	}
	var docs []hybridDoc

	cat := &Catalog{Version: 2, Issued: 1, Sites: []SiteEntry{{ID: "repo", Root: strings.Repeat("a", 64), Size: 1}}}
	must(cat.Sign(rootPriv))
	must(cat.SignPQ(rootPQ))
	docs = append(docs, hybridDoc{"catalogue", &cat.Sig, &cat.SigPQ, nil,
		func() error { return cat.Verify(rootPub) }, func() { cat.SigPQ = "" }})

	rl := &RelayList{Version: 1, Issued: 1, Relays: []string{"wss://a/v1/ws#k=" + strings.Repeat("0", 64)}}
	must(rl.Sign(rootPriv))
	must(rl.SignPQ(rootPQ))
	docs = append(docs, hybridDoc{"relais", &rl.Sig, &rl.SigPQ, nil,
		func() error { return rl.Verify(rootPub) }, func() { rl.SigPQ = "" }})

	vn := &VersionNotice{Version: 1, Issued: 1, Latest: "2.6.0"}
	must(vn.Sign(rootPriv))
	must(vn.SignPQ(rootPQ))
	docs = append(docs, hybridDoc{"versions", &vn.Sig, &vn.SigPQ, nil,
		func() error { return vn.Verify(rootPub) }, func() { vn.SigPQ = "" }})

	for _, delegated := range []bool{false, true} {
		var d *Delegation
		priv, pq, sfx := rootPriv, rootPQ, " racine"
		if delegated {
			priv, pq, sfx = svc, svcPQ, " déléguée"
		}

		p := &NetworkPolicy{Version: 1, Issued: now.Unix(), Expires: now.Add(time.Hour).Unix(), Emergency: true}
		if delegated {
			d = deleg(ScopePolicy)
		}
		must(p.SignDelegated(priv, d))
		must(p.SignPQ(pq))
		docs = append(docs, hybridDoc{"consignes" + sfx, &p.Sig, &p.SigPQ, d,
			func() error { return p.Verify(rootPub, time.Now()) }, func() { p.SigPQ = ""; stripD(p.Deleg) }})

		rr := testRelease()
		rr.Issued = now.Unix()
		if delegated {
			d = deleg(ScopeRelayUpdate)
		}
		must(rr.SignDelegated(priv, d))
		must(rr.SignPQ(pq))
		docs = append(docs, hybridDoc{"release" + sfx, &rr.Sig, &rr.SigPQ, d,
			func() error { return rr.Verify(rootPub, time.Now()) }, func() { rr.SigPQ = ""; stripD(rr.Deleg) }})

		m, err := BuildManifest("repo", bytes.NewReader([]byte("contenu")))
		must(err)
		if delegated {
			d = deleg(ScopeSite("repo"))
			must(m.SignDelegated(priv, d))
		} else {
			must(m.Sign(priv))
		}
		must(m.SignPQ(pq))
		docs = append(docs, hybridDoc{"manifeste" + sfx, &m.Sig, &m.SigPQ, d,
			func() error { return m.Verify(rootPub) }, func() { m.SigPQ = ""; stripD(m.Deleg) }})

		h := &HostsList{Version: 1, Issued: 1}
		if delegated {
			d = deleg(ScopeHosts)
			must(h.SignDelegated(priv, d))
		} else {
			must(h.Sign(priv))
		}
		must(h.SignPQ(pq))
		docs = append(docs, hybridDoc{"hosts" + sfx, &h.Sig, &h.SigPQ, d,
			func() error { return h.Verify(rootPub) }, func() { h.SigPQ = ""; stripD(h.Deleg) }})
	}

	sh := &SiteHead{Site: "repo", Root: strings.Repeat("c", 64), Size: 2, Issued: 5}
	d := deleg(ScopeSite("repo"))
	must(sh.SignDelegated(svc, d))
	must(sh.SignPQ(svcPQ))
	docs = append(docs, hybridDoc{"tête de site", &sh.Sig, &sh.SigPQ, d,
		func() error { return sh.Verify(rootPub) }, func() { sh.SigPQ = ""; stripD(sh.Deleg) }})
	return rootPub, rootPQ, docs
}

// flip changes one hex digit of *s, restored at the end of the test step.
func flip(s *string) func() {
	old := *s
	b := []byte(old)
	if b[10] == '0' {
		b[10] = '1'
	} else {
		b[10] = '0'
	}
	*s = string(b)
	return func() { *s = old }
}

func TestHybridRoundTripAndTamper(t *testing.T) {
	_, rootPQ, docs := pqFixtures(t)
	other := pqKeyT(t)
	for _, doc := range docs {
		t.Run(doc.name, func(t *testing.T) {
			if len(*doc.sigPQ) != 2*PQSignatureSize {
				t.Fatalf("sig_pq: %d caractères hex", len(*doc.sigPQ))
			}
			// stage 1: no PQ root key, sig_pq ignored
			setPQ(t, nil, false)
			if err := doc.verify(); err != nil {
				t.Fatal("hybride refusé sans clé PQ:", err)
			}
			undo := flip(doc.sigPQ)
			if err := doc.verify(); err != nil {
				t.Fatal("sig_pq doit être ignorée sans clé PQ racine:", err)
			}
			undo()

			// stage 2: PQ root key configured
			setPQ(t, rootPQ.PublicKey(), false)
			if err := doc.verify(); err != nil {
				t.Fatal("hybride refusé:", err)
			}
			undo = flip(doc.sig)
			if doc.verify() == nil {
				t.Fatal("partie Ed25519 falsifiée acceptée")
			}
			undo()
			undo = flip(doc.sigPQ)
			if err := doc.verify(); !errors.Is(err, ErrBadPQSignature) {
				t.Fatal("partie ML-DSA falsifiée acceptée:", err)
			}
			undo()
			old := *doc.sigPQ
			*doc.sigPQ = old[:len(old)-2]
			if doc.verify() == nil {
				t.Fatal("sig_pq tronquée acceptée")
			}
			*doc.sigPQ = ""
			if err := doc.verify(); err != nil {
				t.Fatal("document classique refusé avec RequirePQ=false:", err)
			}
			setPQ(t, rootPQ.PublicKey(), true)
			if err := doc.verify(); !errors.Is(err, ErrPQRequired) {
				t.Fatal("document classique accepté avec RequirePQ:", err)
			}
			*doc.sigPQ = old
			if err := doc.verify(); err != nil {
				t.Fatal("hybride refusé avec RequirePQ:", err)
			}

			// wrong PQ root key: root-signed docs and delegations no longer verify
			setPQ(t, other.PublicKey(), false)
			if doc.verify() == nil {
				t.Fatal("hybride accepté sous une autre clé PQ racine")
			}

			// RequirePQ without a configured PQ root key: fail closed
			setPQ(t, nil, true)
			if !errors.Is(doc.verify(), ErrPQRequired) {
				t.Fatal("RequirePQ sans clé PQ racine doit tout refuser")
			}

			// old applications drop the PQ fields: Ed25519 alone must still verify
			setPQ(t, nil, false)
			doc.strip()
			if err := doc.verify(); err != nil {
				t.Fatal("signature Ed25519 dépend des champs PQ:", err)
			}
		})
	}
}

// An old application re-encodes the delegation without the unknown fields:
// the bytes it verifies must be the Ed25519 signed bytes.
func TestHybridLegacyWire(t *testing.T) {
	_, _, docs := pqFixtures(t)
	setPQ(t, nil, false)
	type oldDeleg struct {
		Key     string   `json:"key"`
		Scopes  []string `json:"scopes"`
		Issued  int64    `json:"issued"`
		Expires int64    `json:"expires"`
		Sig     string   `json:"sig"`
	}
	for _, doc := range docs {
		if doc.deleg == nil {
			continue
		}
		var o oldDeleg
		b, _ := json.Marshal(doc.deleg)
		if err := json.Unmarshal(b, &o); err != nil {
			t.Fatal(err)
		}
		o.Sig = ""
		old, _ := payload(domDelegation, o)
		cur, _ := doc.deleg.edBytes()
		if !bytes.Equal(old, cur) {
			t.Fatalf("%s: octets Ed25519 de la délégation différents d'une ancienne application", doc.name)
		}
	}
}

func TestHybridDelegationPQKey(t *testing.T) {
	rootPub, rootPriv, _ := ed25519.GenerateKey(nil)
	rootPQ := pqKeyT(t)
	_, svc, _ := ed25519.GenerateKey(nil)
	svcPQ, intruder := pqKeyT(t), pqKeyT(t)
	svcPub := svc.Public().(ed25519.PublicKey)
	setPQ(t, rootPQ.PublicKey(), false)

	if _, err := NewHybridDelegation(rootPriv, rootPQ, svcPub, nil, time.Hour, ScopeHosts, ScopeTicket); err == nil {
		t.Fatal("portée ticket acceptée en hybride")
	}
	if _, err := NewHybridDelegation(rootPriv, nil, svcPub, nil, time.Hour, ScopeHosts); err == nil {
		t.Fatal("délégation hybride sans clé ML-DSA racine")
	}

	d, err := NewHybridDelegation(rootPriv, rootPQ, svcPub, svcPQ.PublicKey(), time.Hour, ScopeHosts)
	if err != nil {
		t.Fatal(err)
	}
	h := &HostsList{Version: 1}
	_ = h.SignDelegated(svc, d)
	_ = h.SignPQ(svcPQ)
	if err := h.Verify(rootPub); err != nil {
		t.Fatal(err)
	}
	// substituted service PQ key: root PQ signature of the delegation breaks
	good := d.PQKey
	d.PQKey = pqKeyHex(intruder.PublicKey())
	_ = h.SignPQ(intruder)
	if h.Verify(rootPub) == nil {
		t.Fatal("clé PQ de service substituée acceptée")
	}
	d.PQKey = good
	// document signed with a PQ key other than the delegated one
	if h.Verify(rootPub) == nil {
		t.Fatal("sig_pq d'une autre clé acceptée")
	}

	// delegation without service PQ key: a document carrying sig_pq is refused
	d2, _ := NewHybridDelegation(rootPriv, rootPQ, svcPub, nil, time.Hour, ScopeHosts)
	h2 := &HostsList{Version: 1}
	_ = h2.SignDelegated(svc, d2)
	if err := h2.Verify(rootPub); err != nil {
		t.Fatal(err)
	}
	_ = h2.SignPQ(svcPQ)
	if h2.Verify(rootPub) == nil {
		t.Fatal("sig_pq acceptée sans clé PQ déléguée")
	}

	// classical delegation (old ceremony) carrying an unsigned PQ key: ignored
	d3, _ := NewDelegation(rootPriv, svcPub, time.Hour, ScopeHosts)
	d3.PQKey = pqKeyHex(svcPQ.PublicKey())
	h3 := &HostsList{Version: 1}
	_ = h3.SignDelegated(svc, d3)
	if err := h3.Verify(rootPub); err != nil {
		t.Fatal("délégation classique refusée:", err)
	}
	_ = h3.SignPQ(svcPQ)
	if h3.Verify(rootPub) == nil {
		t.Fatal("clé PQ non signée par la racine utilisée")
	}
	setPQ(t, rootPQ.PublicKey(), true)
	h3.SigPQ = ""
	if !errors.Is(h3.Verify(rootPub), ErrPQRequired) {
		t.Fatal("délégation classique acceptée avec RequirePQ")
	}
}

// Tickets stay Ed25519 only (wire headers), even with RequirePQ.
func TestTicketClassical(t *testing.T) {
	rootPub, rootPriv, _ := ed25519.GenerateKey(nil)
	setPQ(t, pqKeyT(t).PublicKey(), true)
	_, svc, _ := ed25519.GenerateKey(nil)
	d, _ := NewDelegation(rootPriv, svc.Public().(ed25519.PublicKey), time.Hour, ScopeTicket)
	tk := &Ticket{Peer: "p", Site: "s", Root: "r", Expires: time.Now().Add(time.Hour).Unix()}
	_ = tk.SignDelegated(svc, d)
	if err := tk.Verify(rootPub); err != nil {
		t.Fatal(err)
	}
}

func TestHybridMalformedRootPQKey(t *testing.T) {
	_, _, docs := pqFixtures(t)
	setPQ(t, nil, false)
	RootPQPubKeyHex = "zz"
	for _, doc := range docs {
		if doc.verify() == nil {
			t.Fatalf("%s accepté avec une clé PQ racine mal formée", doc.name)
		}
	}
}

func TestPQKeyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "racine-pq.key")
	pub, err := GeneratePQKey(path)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(path)
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("permissions %o", st.Mode().Perm())
	}
	if _, err := GeneratePQKey(path); err == nil {
		t.Fatal("clé existante écrasée")
	}
	sk, err := LoadPQPrivateKey(path)
	if err != nil || !sk.PublicKey().Equal(pub) {
		t.Fatal("relecture:", err)
	}
	if k, err := ParsePQPublicKey(pqKeyHex(pub)); err != nil || !k.Equal(pub) {
		t.Fatal("clé publique hex:", err)
	}
	// an Ed25519 seed file is not an ML-DSA key
	edPath := filepath.Join(t.TempDir(), "ed.key")
	if _, err := GenerateKey(edPath); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPQPrivateKey(edPath); err == nil {
		t.Fatal("graine Ed25519 prise pour une clé ML-DSA")
	}
	_ = os.Chmod(path, 0o644)
	if _, err := LoadPQPrivateKey(path); err == nil {
		t.Fatal("clé lisible par tous acceptée")
	}
}
