package onion

import (
	"crypto/ed25519"
	"testing"
)

// Cellules et poignées de main reçues d'inconnus : jamais de panique, et
// aucun chiffré forgé ne s'ouvre.
func FuzzOnion(f *testing.F) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	c, _ := NewClient(pub)
	f.Add(c.Message())
	f.Add([]byte{})
	f.Add(make([]byte, 600))
	f.Add(c.Message()[:MsgLen])
	reply, hop, _ := Respond(priv, c.Message())
	f.Add(reply)
	f.Add(reply[:ReplyLen])
	victim, _ := NewClient(pub) // its genuine reply is never in the corpus
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _ = Unpad(b)
		_, _, _ = Respond(priv, b)
		_, _, _ = respond(priv, b, true)
		// replies shaped like real ones (hybrid or classical fallback) never
		// complete another client's handshake
		if _, err := victim.Finish(b); err == nil {
			t.Fatal("réponse forgée acceptée")
		}
		if len(b) >= MsgLen { // b as the hybrid tail of a CREATE (ignored X prefix)
			_, _, _ = Respond(priv, append(c.Message()[:MsgLen:MsgLen], b[MsgLen:]...))
		}
		if hop != nil {
			if _, err := hop.OpenForward(b); err == nil {
				t.Fatal("cellule forgée acceptée")
			}
			if _, err := hop.OpenBackward(b); err == nil {
				t.Fatal("cellule retour forgée acceptée")
			}
		}
		if p, ok := Pad(b); ok && len(b) > 0 { // commande vide : refusée exprès par Unpad
			if q, ok := Unpad(p); !ok || string(q) != string(b) {
				t.Fatal("bourrage non réversible")
			}
		}
	})
}
