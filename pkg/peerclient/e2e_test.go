package peerclient

import (
	"bytes"
	"encoding/binary"
	"testing"

	"t2c/pkg/peerid"
	"t2c/pkg/wire"
)

func ident(t *testing.T) *peerid.Identity {
	t.Helper()
	id, err := peerid.New(4)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// echange : demande chiffrée de a vers b (qui croit parler à aID), réponse en
// plusieurs parties. Renvoie la réponse reçue par a, ou l'erreur.
func echange(t *testing.T, a *peerid.Identity, bID string, bNoise []byte, b *peerid.Identity, aID string, reponse []byte) ([]byte, error) {
	t.Helper()
	hi, err := newInitiator(a, bID, bNoise)
	if err != nil {
		return nil, err
	}
	msg1, _, _, err := hi.WriteMessage(nil, []byte(`{"root":"r","index":0}`))
	if err != nil {
		return nil, err
	}
	hr, _ := newResponder(b, aID)
	req, _, _, err := hr.ReadMessage(nil, msg1)
	if err != nil {
		return nil, err
	}
	if string(req) != `{"root":"r","index":0}` {
		t.Fatalf("demande altérée : %q", req)
	}
	resp := encodeResponse(stOK, reponse)
	first := resp[:min(len(resp), partSize)]
	msg2, _, csR, err := hr.WriteMessage(nil, first)
	if err != nil {
		return nil, err
	}
	var asm responseAssembler
	plain, _, csI, err := hi.ReadMessage(nil, msg2)
	if err != nil {
		return nil, err
	}
	done, err := asm.add(plain, 1<<20)
	for off := len(first); err == nil && !done; off += partSize {
		var ct, p []byte
		ct, err = csR.Encrypt(nil, nil, resp[off:min(off+partSize, len(resp))])
		if err == nil {
			p, err = csI.Decrypt(nil, nil, ct)
		}
		if err == nil {
			done, err = asm.add(p, 1<<20)
		}
	}
	if err != nil {
		return nil, err
	}
	st, body := asm.result()
	if st != stOK {
		t.Fatalf("statut %d", st)
	}
	return body, nil
}

func TestE2EAllerRetour(t *testing.T) {
	a, b := ident(t), ident(t)
	gros := bytes.Repeat([]byte("morceau "), 20000) // 160 Ko : 3 parties chiffrées
	got, err := echange(t, a, b.ID(), b.Noise.PublicKey().Bytes(), b, a.ID(), gros)
	if err != nil || !bytes.Equal(got, gros) {
		t.Fatalf("réponse : %d octets, %v", len(got), err)
	}
}

// Le VPS relaie sans pouvoir se faire passer pour le bénévole ni rediriger la demande.
func TestE2EHommeDuMilieu(t *testing.T) {
	a, b, m := ident(t), ident(t), ident(t)
	// a vise b mais le VPS livre à m (qui n'a pas la clé de b) : m ne lit rien
	if _, err := echange(t, a, b.ID(), b.Noise.PublicKey().Bytes(), m, a.ID(), []byte("x")); err == nil {
		t.Fatal("un autre pair a déchiffré une demande qui ne lui était pas destinée")
	}
	// mêmes clés, mais le pair annoncé n'est pas celui qui répond : le prologue diffère
	if _, err := echange(t, a, m.ID(), b.Noise.PublicKey().Bytes(), b, a.ID(), []byte("x")); err == nil {
		t.Fatal("identité du bénévole non liée à la session")
	}
	// trame modifiée en route
	hi, _ := newInitiator(a, b.ID(), b.Noise.PublicKey().Bytes())
	msg1, _, _, _ := hi.WriteMessage(nil, []byte("demande"))
	msg1[len(msg1)-1] ^= 1
	hr, _ := newResponder(b, a.ID())
	if _, _, _, err := hr.ReadMessage(nil, msg1); err == nil {
		t.Fatal("message altéré accepté")
	}
}

func TestResponseAssembler(t *testing.T) {
	var ok responseAssembler
	r := encodeResponse(stErr, []byte("non hébergé"))
	if done, err := ok.add(r[:3], 100); done || err != nil {
		t.Fatal("réponse incomplète terminée")
	}
	if done, err := ok.add(r[3:], 100); !done || err != nil {
		t.Fatalf("réponse complète non terminée : %v", err)
	}
	if st, body := ok.result(); st != stErr || string(body) != "non hébergé" {
		t.Fatalf("%d %q", st, body)
	}
	var trop responseAssembler
	h := make([]byte, 5)
	binary.BigEndian.PutUint32(h[1:], 0xffffffff) // annonce 4 Go : refusée avant allocation
	if _, err := trop.add(h, 1<<20); err == nil {
		t.Fatal("taille annoncée géante acceptée")
	}
	var long responseAssembler
	if _, err := long.add(append(encodeResponse(stOK, []byte("ab")), 'x'), 100); err == nil {
		t.Fatal("octets en trop acceptés")
	}
	vide := responseAssembler{}
	if done, err := vide.add(encodeResponse(stOK, nil), 100); !done || err != nil {
		t.Fatal("réponse vide refusée")
	}
}

func TestReputation(t *testing.T) {
	r := NewReputation()
	r.Good("a")
	r.Good("a")
	r.Bad("b")
	if r.Score("a") != 2 || r.Score("b") != -3 || r.Score("inconnu") != 0 {
		t.Fatal("scores")
	}
	for i := 0; i < 4; i++ {
		r.Bad("c") // -12 : encore proposé
	}
	r.Bad("d")
	for i := 0; i < 5; i++ {
		r.Bad("d") // -18 : écarté
	}
	r.Ban("e")
	if !r.Banned("e") || r.Banned("a") {
		t.Fatal("bannissement")
	}
	hosts := []wire.HostInfo{{Peer: "b"}, {Peer: "a"}, {Peer: "c"}, {Peer: "d"}, {Peer: "e", Score: 100}, {Peer: "f", Score: 5}}
	got := r.rank(hosts)
	var ids []string
	for _, h := range got {
		ids = append(ids, h.Peer)
	}
	want := []string{"f", "a", "b", "c"}
	if len(ids) != len(want) {
		t.Fatalf("classement : %v", ids)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("classement : %v, attendu %v", ids, want)
		}
	}
	if hosts[0].Peer != "b" {
		t.Fatal("rank a modifié la liste d'origine")
	}
}
