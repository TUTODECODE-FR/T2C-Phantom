package onion

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mlkem"
	"crypto/rand"
	"testing"
)

func relayKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

// sameKeys : both sides hold the same forward and backward keys.
func sameKeys(t *testing.T, c, r *Hop) {
	t.Helper()
	p, err := r.OpenForward(c.SealForward([]byte("aller")))
	if err != nil || string(p) != "aller" {
		t.Fatal("clés avant différentes")
	}
	p, err = c.OpenBackward(r.SealBackward([]byte("retour")))
	if err != nil || string(p) != "retour" {
		t.Fatal("clés arrière différentes")
	}
}

func TestHybridHandshake(t *testing.T) {
	pub, priv := relayKey(t)
	c, err := NewClient(pub)
	if err != nil {
		t.Fatal(err)
	}
	msg := c.Message()
	if len(msg) != HybridMsgLen || msg[MsgLen] != HandshakeHybrid {
		t.Fatalf("message hybride : %d octets", len(msg))
	}
	reply, rh, err := Respond(priv, msg)
	if err != nil {
		t.Fatal(err)
	}
	if len(reply) != HybridReplyLen || reply[ReplyLen] != HandshakeHybrid {
		t.Fatalf("réponse hybride : %d octets", len(reply))
	}
	ch, err := c.Finish(reply)
	if err != nil {
		t.Fatal(err)
	}
	if !ch.PostQuantum() || !rh.PostQuantum() {
		t.Fatal("saut hybride non marqué post-quantique")
	}
	sameKeys(t, ch, rh)
}

// An old relay only reads the classical X (the tail travels apart and is
// ignored) and answers classically: the new client falls back, unless hybrid
// is required.
func TestClassicalFallback(t *testing.T) {
	pub, priv := relayKey(t)
	c, _ := NewClient(pub)
	reply, rh, err := respond(priv, c.Message()[:MsgLen], false)
	if err != nil {
		t.Fatal(err)
	}
	if len(reply) != ReplyLen || rh.PostQuantum() {
		t.Fatal("réponse classique attendue")
	}
	ch, err := c.Finish(reply)
	if err != nil {
		t.Fatal(err)
	}
	if ch.PostQuantum() {
		t.Fatal("saut classique marqué post-quantique")
	}
	sameKeys(t, ch, rh)

	// classical-only client (hop reached through an old relay) with a new relay
	cc, _ := NewClassicClient(pub)
	if len(cc.Message()) != MsgLen {
		t.Fatal("message classique de taille inattendue")
	}
	reply, rh, err = Respond(priv, cc.Message())
	if err != nil {
		t.Fatal(err)
	}
	ch, err = cc.Finish(reply)
	if err != nil {
		t.Fatal(err)
	}
	sameKeys(t, ch, rh)

	// policy "hybrid required": classical refused on both sides
	c2, _ := NewClient(pub)
	c2.requireHybrid = true
	reply, _, _ = respond(priv, c2.Message()[:MsgLen], false)
	if _, err := c2.Finish(reply); err != ErrHandshake {
		t.Fatal("repli classique accepté alors que l'hybride est exigé")
	}
	if _, _, err := respond(priv, c2.Message()[:MsgLen], true); err != ErrHandshake {
		t.Fatal("relais : message classique accepté alors que l'hybride est exigé")
	}
	if _, _, err := respond(priv, c2.Message(), true); err != nil {
		t.Fatal(err)
	}
}

func TestHybridTampering(t *testing.T) {
	pub, priv := relayKey(t)
	fresh := func() (*ClientHandshake, []byte, []byte) {
		c, _ := NewClient(pub)
		msg := c.Message()
		reply, _, err := Respond(priv, msg)
		if err != nil {
			t.Fatal(err)
		}
		return c, msg, reply
	}

	// ciphertext altered in transit (ML-KEM implicit rejection → MAC fails)
	c, _, reply := fresh()
	reply[len(reply)-1] ^= 1
	if _, err := c.Finish(reply); err != ErrHandshake {
		t.Fatal("chiffré ML-KEM altéré accepté")
	}
	// MAC, Y, version byte altered
	for _, i := range []int{0, 40, ReplyLen} {
		c, _, reply := fresh()
		reply[i] ^= 1
		if _, err := c.Finish(reply); err != ErrHandshake {
			t.Fatalf("réponse altérée (octet %d) acceptée", i)
		}
	}
	// encapsulation key altered in transit: the relay encapsulates to another
	// key (or rejects it), the client cannot finish
	c, msg, _ := fresh()
	msg[MsgLen+1+100] ^= 1
	if reply, _, err := Respond(priv, msg); err == nil {
		if _, err := c.Finish(reply); err != ErrHandshake {
			t.Fatal("clé ML-KEM altérée acceptée")
		}
	}
	// malformed messages refused by the relay
	for _, bad := range [][]byte{
		append([]byte{}, msg[:HybridMsgLen-1]...),                                                                  // short
		append(append([]byte{}, msg...), 0),                                                                        // long
		append(append(append([]byte{}, msg[:MsgLen]...), 9), msg[MsgLen+1:]...),                                    // unknown version
		append(append([]byte{}, msg[:MsgLen+1]...), bytes.Repeat([]byte{0xff}, mlkem.EncapsulationKeySize1024)...), // invalid ek
	} {
		if _, _, err := Respond(priv, bad); err != ErrHandshake {
			t.Fatalf("message malformé accepté (%d octets)", len(bad))
		}
	}
}

// Transcript binding: pieces of another session or a stripped tail never
// produce matching keys.
func TestHybridTranscriptBinding(t *testing.T) {
	pub, priv := relayKey(t)
	c, _ := NewClient(pub)
	reply, _, _ := Respond(priv, c.Message())

	// stripping the reply's tail (downgrade attempt by a passive-then-active
	// attacker): the relay keyed the hop with the ML-KEM secret, the MAC fails
	if _, err := c.Finish(reply[:ReplyLen]); err != ErrHandshake {
		t.Fatal("réponse hybride tronquée acceptée comme classique")
	}

	// ciphertext of another session to the same client key
	other, _, _ := Respond(priv, c.Message())
	spliced := append(append([]byte{}, reply[:ReplyLen+1]...), other[ReplyLen+1:]...)
	if _, err := c.Finish(spliced); err != ErrHandshake {
		t.Fatal("chiffré d'une autre session accepté")
	}

	// attacker swaps the client's ML-KEM key for its own: it learns ss, but the
	// keys are bound to the transcript (ek), so the client still refuses
	evil, _ := mlkem.GenerateKey1024()
	msg := append(append([]byte{}, c.Message()[:MsgLen+1]...), evil.EncapsulationKey().Bytes()...)
	swapped, _, _ := Respond(priv, msg)
	if _, err := c.Finish(swapped); err != ErrHandshake {
		t.Fatal("clé ML-KEM substituée acceptée")
	}

	// hybrid and classical keys differ for the same X25519 exchange (domain separation)
	s := bytes.Repeat([]byte{7}, 64)
	kf1, _, _, _ := derive(s, pub, s[:32], s[:32])
	kf2, _, _, _ := deriveHybrid(s, pub, s[:32], s[:32], nil, nil)
	if bytes.Equal(kf1, kf2) {
		t.Fatal("dérivations classique et hybride non séparées")
	}
	// ek and ct are bound: changing either changes the keys
	kfA, _, _, _ := deriveHybrid(s, pub, s[:32], s[:32], []byte{1}, []byte{2})
	kfB, _, _, _ := deriveHybrid(s, pub, s[:32], s[:32], []byte{1}, []byte{3})
	kfC, _, _, _ := deriveHybrid(s, pub, s[:32], s[:32], []byte{4}, []byte{2})
	if bytes.Equal(kfA, kfB) || bytes.Equal(kfA, kfC) {
		t.Fatal("transcription non liée aux clés")
	}
}

// Hybrid CmdExtend / CmdExtended fit the 8192 cell, never the largest ones.
func TestHybridCellSizes(t *testing.T) {
	ext := make([]byte, 1+ed25519.PublicKeySize+HybridMsgLen)
	ext[0] = CmdExtend
	extd := make([]byte, 1+HybridReplyLen)
	extd[0] = CmdExtended
	for _, p := range [][]byte{ext, extd} {
		c, ok := Pad(p)
		if !ok || len(c) != 8192 {
			t.Fatalf("commande de %d octets : cellule %d", len(p), len(c))
		}
		if q, ok := Unpad(c); !ok || !bytes.Equal(q, p) {
			t.Fatal("bourrage non réversible")
		}
	}
	if HybridMsgLen != 1601 || HybridReplyLen != 1633 {
		t.Fatalf("tailles : %d, %d", HybridMsgLen, HybridReplyLen)
	}
}
