package peerclient

import (
	"bytes"
	"crypto/mlkem"
	"crypto/rand"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"t2c/pkg/peerid"
)

func e2ePeers(t testing.TB) (a, b *peerid.Identity) {
	t.Helper()
	a, err := peerid.New(0)
	if err != nil {
		t.Fatal(err)
	}
	if b, err = peerid.New(0); err != nil {
		t.Fatal(err)
	}
	return a, b
}

// legacyServe : ce que fait un pair déployé (v2.6.x/v2.7.0) d'un msg1 : le
// champ « pq » inconnu est ignoré, la demande vide n'est pas hébergée.
func legacyServe(t testing.TB, b *peerid.Identity, from string, msg1 []byte) []byte {
	t.Helper()
	hs, err := newResponder(b, from)
	if err != nil {
		t.Fatal(err)
	}
	payload, _, _, err := hs.ReadMessage(nil, msg1)
	if err != nil {
		t.Fatal(err)
	}
	var req struct {
		Root  string `json:"root"`
		Index int    `json:"index"`
	}
	resp := encodeResponse(stErr, []byte("requête invalide"))
	if json.Unmarshal(payload, &req) == nil {
		resp = encodeResponse(stErr, []byte("non hébergé"))
		if req.Root == "r1" {
			resp = encodeResponse(stOK, []byte("ancien"))
		}
	}
	msg2, _, _, err := hs.WriteMessage(nil, resp)
	if err != nil {
		t.Fatal(err)
	}
	return msg2
}

// readAll : parties de la réponse lues par l'initiateur, réassemblées.
func readAll(t testing.TB, e *e2eInitiator, parts [][]byte) (byte, []byte) {
	t.Helper()
	var asm responseAssembler
	for i, p := range parts {
		plain, msg3, err := e.read(p)
		if err != nil || msg3 != nil {
			t.Fatalf("partie %d : %v", i, err)
		}
		done, err := asm.add(plain, 1<<20)
		if err != nil || done != (i == len(parts)-1) {
			t.Fatalf("partie %d : fin=%v %v", i, done, err)
		}
	}
	return asm.result()
}

func TestE2EHybridSession(t *testing.T) {
	a, b := e2ePeers(t)
	e, msg1, err := newE2EInitiator(a, b.ID(), b.Noise.PublicKey().Bytes(), chunkReq{Root: "r1", Index: 3}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(msg1, []byte("r1")) {
		t.Fatal("demande envoyée avant la session hybride")
	}
	r, req, msg2, err := e2eAccept(b, a.ID(), msg1, false)
	if err != nil || req != nil || msg2 == nil || r.sess == nil {
		t.Fatalf("offre hybride refusée : %v", err)
	}
	if len(msg2) != 32+HybridAcceptLen+16 { // e ‖ chiffré(0x02 ‖ ct)
		t.Fatalf("msg2 : %d octets", len(msg2))
	}
	plain, msg3, err := e.read(msg2)
	if err != nil || plain != nil || msg3 == nil || !e.postQuantum() {
		t.Fatalf("session hybride non établie : %v", err)
	}
	q, err := r.readRequest(msg3)
	if err != nil || q == nil || q.Root != "r1" || q.Index != 3 {
		t.Fatalf("demande : %+v %v", q, err)
	}
	if _, err := r.readRequest(msg3); err == nil {
		t.Fatal("demande rejouée acceptée")
	}
	data := make([]byte, 2*partSize+123)
	_, _ = rand.Read(data)
	parts, err := r.seal(encodeResponse(stOK, data))
	if err != nil || len(parts) != 3 {
		t.Fatalf("réponse : %d parties, %v", len(parts), err)
	}
	if st, body := readAll(t, e, parts); st != stOK || !bytes.Equal(body, data) {
		t.Fatal("réponse altérée")
	}
	t.Logf("msg1 %d o, msg2 %d o, msg3 %d o", len(msg1), len(msg2), len(msg3))
}

// Pair déployé : l'offre hybride est ignorée, l'initiateur recommence en
// classique ; un pair à jour sert encore les initiateurs déployés.
func TestE2ELegacyFallback(t *testing.T) {
	a, b := e2ePeers(t)
	bNoise := b.Noise.PublicKey().Bytes()
	e, msg1, _ := newE2EInitiator(a, b.ID(), bNoise, chunkReq{Root: "r1"}, true, false)
	if _, _, err := e.read(legacyServe(t, b, a.ID(), msg1)); !errors.Is(err, errLegacyPeer) {
		t.Fatalf("pair déployé non reconnu : %v", err)
	}
	e, msg1, _ = newE2EInitiator(a, b.ID(), bNoise, chunkReq{Root: "r1"}, true, true)
	if _, _, err := e.read(legacyServe(t, b, a.ID(), msg1)); !errors.Is(err, errE2EDowngrade) {
		t.Fatalf("repli accepté alors que l'hybride est exigé : %v", err)
	}
	// repli : forme classique, comprise du pair déployé
	e, msg1, _ = newE2EInitiator(a, b.ID(), bNoise, chunkReq{Root: "r1"}, false, false)
	if st, body := readAll(t, e, [][]byte{legacyServe(t, b, a.ID(), msg1)}); st != stOK || string(body) != "ancien" {
		t.Fatal("repli classique en échec")
	}
	if e.postQuantum() {
		t.Fatal("session classique annoncée hybride")
	}
	// initiateur déployé (forme classique) → répondeur à jour
	e, msg1, _ = newE2EInitiator(a, b.ID(), bNoise, chunkReq{Root: "r2", Index: 1}, false, false)
	r, req, msg2, err := e2eAccept(b, a.ID(), msg1, false)
	if err != nil || msg2 != nil || req == nil || req.Root != "r2" || req.Index != 1 {
		t.Fatalf("demande classique refusée : %v", err)
	}
	parts, _ := r.seal(encodeResponse(stOK, []byte("ok")))
	if st, body := readAll(t, e, parts); st != stOK || string(body) != "ok" {
		t.Fatal("réponse classique altérée")
	}
	if _, _, _, err := e2eAccept(b, a.ID(), msg1, true); !errors.Is(err, errE2EDowngrade) {
		t.Fatal("demande classique servie alors que l'hybride est exigé")
	}
}

// hybridMsg1 : msg1 hybride construit à la main (offre arbitraire).
func hybridMsg1(t testing.TB, a, b *peerid.Identity, dk *mlkem.DecapsulationKey1024, offer []byte) (*e2eInitiator, []byte) {
	t.Helper()
	hs, err := newInitiator(a, b.ID(), b.Noise.PublicKey().Bytes())
	if err != nil {
		t.Fatal(err)
	}
	req, _ := json.Marshal(chunkReq{Root: "r1"})
	payload, _ := json.Marshal(chunkReq{PQ: offer})
	msg1, _, _, err := hs.WriteMessage(nil, payload)
	if err != nil {
		t.Fatal(err)
	}
	return &e2eInitiator{hs: hs, own: a.Noise.PublicKey().Bytes(), dk: dk, req: req}, msg1
}

// hybridMsg2 : répondeur malveillant (ou lien altéré sous Noise) : la
// charge de msg2 est remplacée, le répondeur garde les clés honnêtes.
func hybridMsg2(t testing.TB, b *peerid.Identity, from string, msg1 []byte, alter func(ct []byte) []byte) ([]byte, *e2eResponder) {
	t.Helper()
	hs, _ := newResponder(b, from)
	payload, _, _, err := hs.ReadMessage(nil, msg1)
	if err != nil {
		t.Fatal(err)
	}
	_, ek, err := parseOffer(payload, false)
	if err != nil || ek == nil {
		t.Fatal("offre illisible")
	}
	ss, ct := ek.Encapsulate()
	msg2, cs1, cs2, err := hs.WriteMessage(nil, alter(append([]byte{E2EHybrid}, ct...)))
	if err != nil {
		t.Fatal(err)
	}
	s, err := newE2ESession(false, hs, cs1, cs2, b.Noise.PublicKey().Bytes(), ss, ek.Bytes(), ct)
	if err != nil {
		t.Fatal(err)
	}
	return msg2, &e2eResponder{hs: hs, sess: s}
}

func TestE2ETampering(t *testing.T) {
	a, b := e2ePeers(t)
	bNoise := b.Noise.PublicKey().Bytes()
	// sur le fil : Noise refuse toute altération de msg1 (ek) ou de msg2 (ct)
	_, msg1, _ := newE2EInitiator(a, b.ID(), bNoise, chunkReq{Root: "r1"}, true, false)
	for _, i := range []int{0, 40, 100, 1000, len(msg1) - 1} {
		m := bytes.Clone(msg1)
		m[i] ^= 1
		if _, _, _, err := e2eAccept(b, a.ID(), m, false); err == nil {
			t.Fatalf("msg1 altéré (octet %d) accepté", i)
		}
	}
	e, msg1, _ := newE2EInitiator(a, b.ID(), bNoise, chunkReq{Root: "r1"}, true, false)
	_, _, msg2, _ := e2eAccept(b, a.ID(), msg1, false)
	m := bytes.Clone(msg2)
	m[len(m)/2] ^= 1
	if _, _, err := e.read(m); err == nil {
		t.Fatal("msg2 altéré accepté")
	}

	// ct altéré sous Noise : rejet implicite ML-KEM, clés différentes, la
	// demande ne s'ouvre pas chez le répondeur
	e, msg1, _ = newE2EInitiator(a, b.ID(), bNoise, chunkReq{Root: "r1"}, true, false)
	msg2, r := hybridMsg2(t, b, a.ID(), msg1, func(p []byte) []byte { p[10] ^= 1; return p })
	_, msg3, err := e.read(msg2)
	if err != nil || msg3 == nil {
		t.Fatalf("ct altéré : %v", err)
	}
	if _, err := r.readRequest(msg3); err == nil {
		t.Fatal("session établie malgré un ct altéré")
	}

	// ek altéré sous Noise : le répondeur encapsule vers une autre clé
	var dk *mlkem.DecapsulationKey1024
	var ek []byte
	for { // premier coefficient altéré mais encore valide (< q)
		dk, _ = mlkem.GenerateKey1024()
		ek = append([]byte{E2EHybrid}, dk.EncapsulationKey().Bytes()...)
		ek[1] ^= 1
		if _, err := mlkem.NewEncapsulationKey1024(ek[1:]); err == nil {
			break
		}
	}
	e, msg1 = hybridMsg1(t, a, b, dk, ek)
	r, _, msg2, err = e2eAccept(b, a.ID(), msg1, false)
	if err != nil {
		t.Fatalf("offre altérée mais bien formée : %v", err)
	}
	if _, msg3, err = e.read(msg2); err != nil || msg3 == nil {
		t.Fatalf("ek altéré : %v", err)
	}
	if _, err := r.readRequest(msg3); err == nil {
		t.Fatal("session établie malgré un ek altéré")
	}

	// octet de version : offre et réponse inconnues refusées
	bad := bytes.Clone(ek)
	bad[0] = 3
	_, msg1 = hybridMsg1(t, a, b, dk, bad)
	if _, _, _, err := e2eAccept(b, a.ID(), msg1, false); !errors.Is(err, errE2EHandshake) {
		t.Fatalf("offre en version 3 acceptée : %v", err)
	}
	for name, alter := range map[string]func([]byte) []byte{
		"version 3": func(p []byte) []byte { p[0] = 3; return p },
		"tronquée":  func(p []byte) []byte { return p[:len(p)-1] },
		"vide":      func(p []byte) []byte { return nil },
	} {
		e, msg1, _ = newE2EInitiator(a, b.ID(), bNoise, chunkReq{Root: "r1"}, true, false)
		msg2, _ = hybridMsg2(t, b, a.ID(), msg1, alter)
		if _, _, err := e.read(msg2); !errors.Is(err, errE2EHandshake) {
			t.Fatalf("réponse %s acceptée : %v", name, err)
		}
	}
	// offre de taille fausse, ou portant aussi une demande en clair
	for _, offer := range [][]byte{ek[:HybridOfferLen-1], append(bytes.Clone(ek), 0)} {
		_, msg1 = hybridMsg1(t, a, b, dk, offer)
		if _, _, _, err := e2eAccept(b, a.ID(), msg1, false); !errors.Is(err, errE2EHandshake) {
			t.Fatalf("offre de %d octets acceptée", len(offer))
		}
	}
	if _, _, err := parseOffer([]byte(`{"root":"r1","pq":"`+b64(ek)+`"}`), false); !errors.Is(err, errE2EHandshake) {
		t.Fatal("offre hybride avec demande en clair acceptée")
	}
}

func b64(b []byte) string {
	j, _ := json.Marshal(b)
	return string(j[1 : len(j)-1])
}

// Chaque élément de la transcription (et du secret) change les clés.
func TestE2ETranscriptBinding(t *testing.T) {
	f := func(n int, v byte) []byte { return bytes.Repeat([]byte{v}, n) }
	base := func() *e2eTranscript {
		return &e2eTranscript{si: f(32, 1), sr: f(32, 2), ei: f(32, 3), er: f(32, 4),
			ek: f(mlkem.EncapsulationKeySize1024, 5), ct: f(mlkem.CiphertextSize1024, 6), h: f(32, 7)}
	}
	ss := f(32, 8)
	var k1, k2 [32]byte
	k1[0], k2[0] = 9, 10
	i2r, r2i, err := deriveE2E(ss, k1, k2, base())
	if err != nil || bytes.Equal(i2r, r2i) || bytes.Equal(i2r, k1[:]) || bytes.Equal(r2i, k2[:]) {
		t.Fatal("clés hybrides mal séparées")
	}
	alters := map[string]func(t *e2eTranscript){
		"si": func(t *e2eTranscript) { t.si[0] ^= 1 },
		"sr": func(t *e2eTranscript) { t.sr[0] ^= 1 },
		"ei": func(t *e2eTranscript) { t.ei[0] ^= 1 },
		"er": func(t *e2eTranscript) { t.er[0] ^= 1 },
		"ek": func(t *e2eTranscript) { t.ek[0] ^= 1 },
		"ct": func(t *e2eTranscript) { t.ct[0] ^= 1 },
		"h":  func(t *e2eTranscript) { t.h[0] ^= 1 },
		"ei↔er": func(t *e2eTranscript) {
			t.ei, t.er = t.er, t.ei
		},
		"frontière ek|ct": func(t *e2eTranscript) { t.ct = append(t.ek[len(t.ek)-1:], t.ct...); t.ek = t.ek[:len(t.ek)-1] },
	}
	for name, alter := range alters {
		tr := base()
		alter(tr)
		a, b, _ := deriveE2E(ss, k1, k2, tr)
		if bytes.Equal(a, i2r) || bytes.Equal(b, r2i) {
			t.Fatalf("transcription non liée : %s", name)
		}
	}
	for name, in := range map[string]func() ([]byte, [32]byte, [32]byte){
		"ss": func() ([]byte, [32]byte, [32]byte) { return f(32, 0), k1, k2 },
		"k1": func() ([]byte, [32]byte, [32]byte) { k := k1; k[1] = 1; return ss, k, k2 },
		"k2": func() ([]byte, [32]byte, [32]byte) { k := k2; k[1] = 1; return ss, k1, k },
	} {
		s, a1, a2 := in()
		a, b, _ := deriveE2E(s, a1, a2, base())
		if bytes.Equal(a, i2r) || bytes.Equal(b, r2i) {
			t.Fatalf("secret non lié : %s", name)
		}
	}
}

// Un pair vu en hybride ne peut plus répondre en classique (repli refusé) ;
// un pair jamais vu peut (déployé, pas encore à jour).
func TestE2EDowngradeRefused(t *testing.T) {
	a, b := e2ePeers(t)
	bNoise := b.Noise.PublicKey().Bytes()
	c := &Client{}
	peer := b.ID()
	if c.legacyPeer(peer) || c.peerSeenPQ(peer) {
		t.Fatal("pair inconnu déjà classé")
	}
	c.markLegacyPeer(peer)
	if !c.legacyPeer(peer) {
		t.Fatal("pair déployé non mémorisé")
	}
	// session hybride établie avec ce pair
	e, msg1, _ := newE2EInitiator(a, peer, bNoise, chunkReq{Root: "r1"}, true, c.peerSeenPQ(peer))
	_, _, msg2, _ := e2eAccept(b, a.ID(), msg1, false)
	if _, msg3, err := e.read(msg2); err != nil || msg3 == nil {
		t.Fatal(err)
	}
	c.markPeerPQ(peer)
	if c.legacyPeer(peer) || !c.peerSeenPQ(peer) {
		t.Fatal("pair hybride encore contacté en classique")
	}
	// plus tard : réponse classique (forgée, ou pair rétrogradé) refusée
	e, msg1, _ = newE2EInitiator(a, peer, bNoise, chunkReq{Root: "r1"}, true, c.peerSeenPQ(peer))
	if _, _, err := e.read(legacyServe(t, b, a.ID(), msg1)); !errors.Is(err, errE2EDowngrade) {
		t.Fatalf("repli classique accepté d'un pair vu en hybride : %v", err)
	}
	if _, _, err := newE2EInitiator(a, peer, bNoise, chunkReq{Root: "r1"}, false, true); !errors.Is(err, errE2EDowngrade) {
		t.Fatal("demande classique envoyée alors que l'hybride est exigé")
	}
}

// Sessions acceptées en attente de msg3 : bornées, usage unique, expirées.
func TestE2EPendingIn(t *testing.T) {
	c := &Client{}
	r := &e2eResponder{}
	for i := range maxPendingIn {
		if !c.addPendingIn("p", uint64(i), r) {
			t.Fatal("table pleine trop tôt")
		}
	}
	if c.addPendingIn("p", maxPendingIn, r) {
		t.Fatal("table non bornée")
	}
	if c.takePendingIn("p", 1) != r || c.takePendingIn("p", 1) != nil || c.takePendingIn("q", 2) != nil {
		t.Fatal("session en attente : usage unique et pair exigés")
	}
	c.addPendingIn("p", 1, r) // de nouveau pleine
	c.mu.Lock()
	for k, p := range c.ins {
		p.exp = time.Now().Add(-time.Second)
		c.ins[k] = p
	}
	c.mu.Unlock()
	if c.takePendingIn("p", 2) != nil {
		t.Fatal("session expirée acceptée")
	}
	c.addPendingIn("p", 2, r) // pleine, toutes expirées sauf celle-ci
	if !c.addPendingIn("p", 1000, r) || len(c.ins) != 2 {
		t.Fatal("sessions expirées non purgées")
	}
}

// Messages de pairs inconnus : jamais de panique, et rien de forgé ne
// s'ouvre (offre, réponse, demande ou partie d'une autre session).
func FuzzE2E(f *testing.F) {
	a, b := e2ePeers(f)
	bNoise := b.Noise.PublicKey().Bytes()
	_, msg1, _ := newE2EInitiator(a, b.ID(), bNoise, chunkReq{Root: "r1"}, true, false)
	_, legacy1, _ := newE2EInitiator(a, b.ID(), bNoise, chunkReq{Root: "r1"}, false, false)
	r, _, msg2, _ := e2eAccept(b, a.ID(), msg1, false)
	dk, _ := mlkem.GenerateKey1024()
	offer := append([]byte{E2EHybrid}, dk.EncapsulationKey().Bytes()...)
	payload, _ := json.Marshal(chunkReq{PQ: offer})
	for _, s := range [][]byte{
		msg1, legacy1, msg2, payload, offer,
		append([]byte{E2EHybrid}, make([]byte, mlkem.CiphertextSize1024)...),
		encodeResponse(stErr, []byte("non hébergé")),
		[]byte(`{"root":"r1","index":2}`), []byte(`{"pq":""}`), {}, {3},
	} {
		f.Add(s)
	}
	// session hybride établie hors corpus : ses vrais messages n'y sont jamais
	ve, vmsg1, _ := newE2EInitiator(a, b.ID(), bNoise, chunkReq{Root: "r1"}, true, false)
	vr, _, vmsg2, _ := e2eAccept(b, a.ID(), vmsg1, false)
	if _, _, err := ve.read(vmsg2); err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, m []byte) {
		if q, ek, err := parseOffer(m, false); err == nil && ek != nil && q != nil {
			t.Fatal("offre et demande à la fois")
		}
		if _, ek, err := parseOffer(m, true); err == nil && ek == nil {
			t.Fatal("demande classique acceptée alors que l'hybride est exigé")
		}
		if hybrid, err := classifyAnswer(m); err == nil && hybrid && (len(m) != HybridAcceptLen || m[0] != E2EHybrid) {
			t.Fatal("réponse hybride mal formée acceptée")
		}
		_, _, _, _ = e2eAccept(b, a.ID(), m, false)
		victim, _, _ := newE2EInitiator(a, b.ID(), bNoise, chunkReq{Root: "r1"}, true, false)
		if _, _, err := victim.read(m); err == nil {
			t.Fatal("msg2 forgé accepté")
		}
		if q, err := vr.readRequest(m); err == nil || q != nil {
			t.Fatal("demande forgée acceptée")
		}
		if _, err := ve.sess.open(m); err == nil {
			t.Fatal("partie forgée acceptée")
		}
		_, _ = r.readRequest(m)
	})
}
