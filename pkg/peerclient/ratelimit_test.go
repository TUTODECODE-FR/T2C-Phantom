package peerclient

import (
	"testing"
	"time"
)

// Plafond d'envoi d'un bénévole : la réserve initiale part tout de suite,
// le dépassement attend à proportion, et 0 veut dire illimité.
func TestRateLimiter(t *testing.T) {
	if newRateLimiter(0) != nil || newRateLimiter(-5) != nil {
		t.Fatal("0 ou négatif doit vouloir dire illimité")
	}
	var aucun *rateLimiter
	aucun.wait(1 << 30) // illimité : ne bloque pas

	l := newRateLimiter(10000)
	t0 := time.Now()
	l.wait(10000) // réserve pleine
	if d := time.Since(t0); d > 50*time.Millisecond {
		t.Fatalf("réserve initiale retenue %v", d)
	}
	t0 = time.Now()
	l.wait(2000) // 2000 octets de dette à 10000 o/s : environ 200 ms
	if d := time.Since(t0); d < 150*time.Millisecond || d > 600*time.Millisecond {
		t.Fatalf("dépassement attendu ~200 ms, attendu %v", d)
	}
}
