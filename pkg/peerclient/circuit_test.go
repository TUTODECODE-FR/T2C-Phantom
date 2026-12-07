package peerclient

import (
	"crypto/ed25519"
	"errors"
	"testing"

	"t2c/pkg/onion"
	"t2c/pkg/wire"
)

// Échec fermé : en mode anonyme sans circuit, rien ne part (ni demande ni échange).
func TestAnonymousFailsClosed(t *testing.T) {
	c := &Client{opt: Options{Anonymous: true}, building: map[uint64]*circuit{}}
	if err := c.sendData(&wire.Frame{T: wire.TGet}); !errors.Is(err, ErrNoCircuit) {
		t.Fatalf("demande envoyée sans circuit: %v", err)
	}
	if _, err := c.e2eIdentity(); !errors.Is(err, ErrNoCircuit) {
		t.Fatal("identité réelle présentée sans circuit")
	}
	dead := &circuit{dead: make(chan struct{})}
	dead.kill()
	c.circ = dead
	if err := c.sendData(&wire.Frame{T: wire.TFwd}); !errors.Is(err, ErrNoCircuit) {
		t.Fatal("échange envoyé par un circuit mort")
	}
	if c.Anonymous() {
		t.Fatal("anonymat annoncé sans circuit actif")
	}
}

// A relay seen answering the hybrid handshake may not fall back to classical
// later (downgrade attempt); unknown relays may (deployed, not yet updated).
func TestCircuitDowngradeRefused(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	hop := func(hybrid bool) *onion.Hop {
		hs, _ := onion.NewClient(pub)
		msg := hs.Message()
		if !hybrid {
			msg = msg[:onion.MsgLen] // what a deployed relay reads
		}
		reply, _, err := onion.Respond(priv, msg)
		if err != nil {
			t.Fatal(err)
		}
		h, err := hs.Finish(reply)
		if err != nil || h.PostQuantum() != hybrid {
			t.Fatalf("échange (hybride=%v) : %v", hybrid, err)
		}
		return h
	}
	c := &Client{}
	if !c.checkDowngrade(pub, hop(false)) {
		t.Fatal("repli refusé pour un relais jamais vu en hybride")
	}
	if !c.checkDowngrade(pub, hop(true)) {
		t.Fatal("saut hybride refusé")
	}
	if c.checkDowngrade(pub, hop(false)) {
		t.Fatal("repli classique accepté d'un relais déjà vu en hybride")
	}
}
