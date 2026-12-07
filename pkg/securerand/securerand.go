// Package securerand : générateur math/rand/v2 alimenté par crypto/rand.
// À utiliser pour tout choix lié à l'anonymat (relais d'un circuit, garde
// d'entrée, ordre des relais) : impossible à prédire, même en connaissant
// les choix précédents.
package securerand

import (
	crand "crypto/rand"
	"encoding/binary"
	// nosemgrep: math-random-used -- alimenté par crypto/rand (source ci-dessous)
	mrand "math/rand/v2"
)

type source struct{}

func (source) Uint64() uint64 {
	var b [8]byte
	_, _ = crand.Read(b[:]) // ne renvoie jamais d'erreur (Go ≥ 1.24)
	return binary.LittleEndian.Uint64(b[:])
}

// R : générateur partagé, sûr en concurrence (crypto/rand l'est).
var R = mrand.New(source{})
