package node

import (
	"context"
	"crypto/ed25519"
	"net"
	"testing"
	"time"

	"t2c/pkg/peerclient"
	"t2c/pkg/peerid"
)

func TestHealthyFirst(t *testing.T) {
	n := &Node{}
	relays := []string{"a", "b", "c"}
	now := time.Now()
	if got := n.healthyFirst(relays, now); !equal(got, relays) {
		t.Fatalf("aucune panne : %v", got)
	}
	n.markRelayDown("a")
	if got := n.healthyFirst(relays, now); !equal(got, []string{"b", "c", "a"}) {
		t.Fatalf("relais tombé pas en dernier : %v", got)
	}
	// passé le délai, il reprend sa place et l'entrée est oubliée
	if got := n.healthyFirst(relays, now.Add(relayDownFor+time.Second)); !equal(got, relays) {
		t.Fatalf("relais rétabli : %v", got)
	}
	if len(n.relayDown) != 0 {
		t.Fatalf("entrée non oubliée : %v", n.relayDown)
	}
	// tous tombés : tous restent essayés
	for _, u := range relays {
		n.markRelayDown(u)
	}
	if got := n.healthyFirst(relays, now); len(got) != 3 {
		t.Fatalf("liste vide : %v", got)
	}
}

// Un relais qui accepte TCP mais ne répond jamais ne bloque pas 30 s.
func TestDialSilentRelayTimesOut(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close() // muet : ne lit ni n'écrit
		}
	}()
	old := peerclient.ConnectTimeout
	peerclient.ConnectTimeout = 300 * time.Millisecond
	defer func() { peerclient.ConnectTimeout = old }()
	id, err := peerid.New(0)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	start := time.Now()
	if _, err := peerclient.Dial(ctx, "ws://"+ln.Addr().String()+"/v1/ws", id, peerclient.Options{RootKey: rootKey(t)}); err == nil {
		t.Fatal("connexion acceptée par un relais muet")
	}
	if d := time.Since(start); d < peerclient.ConnectTimeout/2 || d > 3*time.Second {
		t.Fatalf("relais muet : %v d'attente", d)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func rootKey(t *testing.T) ed25519.PublicKey {
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return pub
}
