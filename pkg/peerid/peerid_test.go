package peerid

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const bitsTest = 8 // PoW rapide pour les tests

func TestIDFromPub(t *testing.T) {
	a, _ := New(bitsTest)
	b, _ := New(bitsTest)
	id := IDFromPub(a.Pub)
	if len(id) != 32 || strings.Trim(id, "abcdefghijklmnopqrstuvwxyz234567") != "" {
		t.Fatalf("ID mal formé : %q", id)
	}
	if IDFromPub(a.Pub) != id || a.ID() != id {
		t.Fatal("ID non déterministe")
	}
	if IDFromPub(b.Pub) == id {
		t.Fatal("deux clés, même ID")
	}
}

func TestLeadingZeroBits(t *testing.T) {
	cas := []struct {
		b    []byte
		want int
	}{
		{[]byte{0x80}, 0}, {[]byte{0x01}, 7}, {[]byte{0x00, 0x40}, 9},
		{[]byte{0x00, 0x00}, 16}, {[]byte{}, 0}, {[]byte{0x0f, 0x00}, 4},
	}
	for _, c := range cas {
		if got := leadingZeroBits(c.b); got != c.want {
			t.Errorf("leadingZeroBits(%x) = %d, attendu %d", c.b, got, c.want)
		}
	}
}

// La preuve de travail est liée à la clé : volée pour une autre clé, elle ne vaut rien.
func TestMint(t *testing.T) {
	id, err := New(12)
	if err != nil {
		t.Fatal(err)
	}
	if !CheckMint(id.Pub, id.MintNonce, 12) {
		t.Fatal("PoW produite refusée")
	}
	h := mintHash(id.Pub, id.MintNonce)
	if CheckMint(id.Pub, id.MintNonce, leadingZeroBits(h[:])+1) {
		t.Fatal("difficulté supérieure acceptée")
	}
	autre, _ := New(bitsTest)
	refus := 0
	for n := uint64(0); n < 64; n++ {
		if !CheckMint(autre.Pub, id.MintNonce+n, 12) {
			refus++
		}
	}
	if refus < 60 { // ~1/4096 de chance par essai d'être valide par hasard
		t.Fatalf("PoW réutilisable sur une autre clé (%d refus sur 64)", refus)
	}
}

// La clé de chiffrement n'est crue que signée par l'identité, avec le domaine t2c.
func TestVerifyNoise(t *testing.T) {
	id, _ := New(bitsTest)
	np := id.Noise.PublicKey().Bytes()
	if !VerifyNoise(id.Pub, np, id.NoiseSig) {
		t.Fatal("signature valide refusée")
	}
	autre, _ := New(bitsTest)
	falsifiee := bytes.Clone(np)
	falsifiee[0] ^= 1
	brute := ed25519.Sign(id.Priv, np) // même clé, sans séparation de domaine
	for nom, ok := range map[string]bool{
		"clé modifiée":           VerifyNoise(id.Pub, falsifiee, id.NoiseSig),
		"autre identité":         VerifyNoise(autre.Pub, np, id.NoiseSig),
		"signature sans domaine": VerifyNoise(id.Pub, np, brute),
		"clé trop courte":        VerifyNoise(id.Pub, np[:31], id.NoiseSig),
		"signature vide":         VerifyNoise(id.Pub, np, nil),
	} {
		if ok {
			t.Errorf("%s : acceptée", nom)
		}
	}
}

func TestLoadOrCreate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sous", "id.json")
	a, err := LoadOrCreate(p, bitsTest)
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(p); err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("droits du fichier d'identité : %v", st.Mode().Perm())
	}
	b, err := LoadOrCreate(p, bitsTest+4) // relu : la difficulté demandée ne recrée pas l'identité
	if err != nil {
		t.Fatal(err)
	}
	if a.ID() != b.ID() || !bytes.Equal(a.Noise.Bytes(), b.Noise.Bytes()) || a.MintNonce != b.MintNonce {
		t.Fatal("identité différente après relecture")
	}
	if !VerifyNoise(b.Pub, b.Noise.PublicKey().Bytes(), b.NoiseSig) {
		t.Fatal("signature Noise invalide après relecture")
	}
}

func TestLoadOrCreateRefuse(t *testing.T) {
	d := t.TempDir()
	bon := fileFormat{Seed: strings.Repeat("00", 32), MintBits: 0, Noise: strings.Repeat("11", 32)}
	cas := map[string]func(f *fileFormat) []byte{
		"JSON illisible":     func(*fileFormat) []byte { return []byte("{") },
		"graine courte":      func(f *fileFormat) []byte { f.Seed = "abcd"; return nil },
		"graine non hexa":    func(f *fileFormat) []byte { f.Seed = strings.Repeat("zz", 32); return nil },
		"PoW invalide":       func(f *fileFormat) []byte { f.MintBits = 64; return nil },
		"clé Noise invalide": func(f *fileFormat) []byte { f.Noise = "xyz"; return nil },
	}
	for nom, modif := range cas {
		f := bon
		b := modif(&f)
		if b == nil {
			b, _ = json.Marshal(f)
		}
		p := filepath.Join(d, strings.ReplaceAll(nom, " ", "-")+".json")
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadOrCreate(p, bitsTest); err == nil {
			t.Errorf("%s : accepté", nom)
		}
		if got, _ := os.ReadFile(p); !bytes.Equal(got, b) {
			t.Errorf("%s : fichier d'identité écrasé", nom)
		}
	}
}

// Une erreur de lecture autre que « absent » ne doit pas régénérer l'identité.
func TestLoadOrCreateErreurLecture(t *testing.T) {
	p := filepath.Join(t.TempDir(), "id.json")
	if err := os.Mkdir(p, 0o700); err != nil { // ReadFile échoue (EISDIR), le fichier « existe »
		t.Fatal(err)
	}
	if _, err := LoadOrCreate(p, bitsTest); err == nil {
		t.Fatal("erreur de lecture avalée : identité régénérée")
	}
	if st, err := os.Stat(p); err != nil || !st.IsDir() {
		t.Fatal("l'existant a été écrasé")
	}
}
