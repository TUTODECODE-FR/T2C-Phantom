// Package onion : chiffrement en couches des circuits T2C (routage en oignon).
//
// Un client bâtit un circuit à travers plusieurs relais de la fédération. Avec
// chaque relais il négocie des clés propres (échange X25519 authentifié, sur le
// modèle « ntor » de Tor) :
//
//	client : x éphémère, envoie X
//	relais : y éphémère, b = clé statique (dérivée de sa clé Ed25519)
//	secret = X25519(y, X) ‖ X25519(b, X)   (côté client : X25519(x, Y) ‖ X25519(x, B))
//	clés   = HKDF(secret, sel, info = clé du relais ‖ X ‖ Y) → avant, arrière, auth
//	le relais prouve qu'il détient b par un MAC sur Y.
//
// Confidentialité persistante : y et x sont jetés après l'échange ; voler plus
// tard la clé statique d'un relais ne déchiffre pas un circuit passé.
//
// Hybrid post-quantum handshake (version HandshakeHybrid): against "harvest now,
// decrypt later", the client also sends an ephemeral ML-KEM-1024 encapsulation
// key ek; the relay encapsulates to it and returns the ciphertext ct:
//
//	client : X ‖ 0x02 ‖ ek                 (HybridMsgLen = 1601 bytes)
//	relay  : Y ‖ MAC ‖ 0x02 ‖ ct           (HybridReplyLen = 1633 bytes)
//	secret = ss_mlkem ‖ X25519(y, X) ‖ X25519(b, X)
//	keys   = HKDF(secret, salt = domainHybrid,
//	              info = SHA-256(domainHybrid ‖ relay key ‖ X ‖ Y ‖ ek ‖ ct))
//	MAC    = HMAC(kauth, domainHybrid/server ‖ Y ‖ ct)
//
// The circuit keys stay secret as long as EITHER X25519 or ML-KEM holds (X-Wing /
// CatKDF style concatenation, the whole transcript bound into the KDF).
// Authentication is unchanged: the relay's static X25519 key, derived from its
// Ed25519 key. That is enough against recording: only confidentiality needs to
// resist a future quantum computer, authentication only has to hold today.
//
// The classical form (X alone, Y ‖ MAC) stays the implicit version 1: deployed
// relays require a 32-byte message, so the hybrid tail travels next to it (wire
// Header.Onion on TCircCreate/TCircCreated, appended in CmdExtend/CmdExtended).
// An old relay ignores the tail and answers classically; see RequireHybrid for
// the fallback policy.
//
// Chaque cellule est chiffrée une fois par saut (AES-256-GCM, compteur comme nonce,
// une clé par sens) : chaque relais ne retire ou n'ajoute qu'une couche.
package onion

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"math/big"
	"sync"
)

const (
	domain   = "t2c/onion/v1"
	KeyLen   = 32
	ReplyLen = 64 // Y ‖ MAC

	// domainHybrid : distinct KDF salt and MAC label for the hybrid handshake.
	domainHybrid = "t2c/onion/v2/x25519-mlkem1024"
	// HandshakeHybrid : version byte opening the hybrid tail of a handshake
	// message or reply (X25519 + ML-KEM-1024). The classical form has no tail.
	HandshakeHybrid byte = 2
	// MsgLen : classical client message (X), what deployed relays expect.
	MsgLen = 32
	// HybridMsgLen : X ‖ version ‖ ML-KEM-1024 encapsulation key.
	HybridMsgLen = MsgLen + 1 + mlkem.EncapsulationKeySize1024
	// HybridReplyLen : Y ‖ MAC ‖ version ‖ ML-KEM-1024 ciphertext.
	HybridReplyLen = ReplyLen + 1 + mlkem.CiphertextSize1024

	// RequireHybrid : downgrade policy, the single switch for the rollout.
	//
	// false (rollout): a client always offers the hybrid handshake but accepts a
	// classical reply, i.e. a relay that ignored the hybrid tail (deployed
	// relays do; an up-to-date relay never answers a hybrid offer classically),
	// and a relay still serves classical-only clients. Trade-off: an ACTIVE
	// attacker able to strip the tail (TLS terminator of the link, or a
	// malicious previous hop for an extension) can force a classical hop, which
	// a future quantum computer could then decrypt from a recording. A passive
	// recorder cannot: stripping only the reply's tail breaks the MAC, the
	// relay having keyed the hop with the ML-KEM secret.
	//
	// true (once every relay and client is updated): classical messages and
	// replies are refused on both sides.
	RequireHybrid = false
	// Overhead : octets ajoutés par une couche.
	Overhead = 16
)

var ErrHandshake = errors.New("onion: échange de clés refusé")

// --- clés X25519 des relais, dérivées de leur clé Ed25519 ----------------

var p25519 = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 255), big.NewInt(19))

// RelayPublic : clé X25519 d'un relais à partir de sa clé publique Ed25519
// (u = (1+y)/(1−y) mod p). Donnée publique : pas besoin de temps constant.
func RelayPublic(ed ed25519.PublicKey) (*ecdh.PublicKey, error) {
	if len(ed) != ed25519.PublicKeySize {
		return nil, ErrHandshake
	}
	le := make([]byte, 32)
	copy(le, ed)
	le[31] &= 0x7f
	be := make([]byte, 32)
	for i := range le {
		be[31-i] = le[i]
	}
	y := new(big.Int).SetBytes(be)
	if y.Cmp(p25519) >= 0 {
		return nil, ErrHandshake
	}
	one := big.NewInt(1)
	num := new(big.Int).Add(one, y)
	den := new(big.Int).Sub(one, y)
	den.Mod(den, p25519)
	if den.Sign() == 0 {
		return nil, ErrHandshake
	}
	u := num.Mul(num, new(big.Int).ModInverse(den, p25519))
	u.Mod(u, p25519)
	ub := u.FillBytes(make([]byte, 32))
	out := make([]byte, 32)
	for i := range ub {
		out[31-i] = ub[i]
	}
	return ecdh.X25519().NewPublicKey(out)
}

// RelayPrivate : clé X25519 correspondante (scalaire Ed25519 = SHA-512(graine)[:32]).
func RelayPrivate(ed ed25519.PrivateKey) (*ecdh.PrivateKey, error) {
	h := sha512.Sum512(ed.Seed())
	return ecdh.X25519().NewPrivateKey(h[:32])
}

// --- échange de clés -----------------------------------------------------

func derive(shared, relayEd, X, Y []byte) (kf, kb, kauth []byte, err error) {
	info := append(append(append([]byte{}, relayEd...), X...), Y...)
	okm, err := hkdf.Key(sha256.New, shared, []byte(domain), string(info), 3*KeyLen)
	if err != nil {
		return nil, nil, nil, err
	}
	return okm[:KeyLen], okm[KeyLen : 2*KeyLen], okm[2*KeyLen:], nil
}

func mac(kauth, Y []byte) []byte {
	m := hmac.New(sha256.New, kauth)
	m.Write([]byte(domain + "/server"))
	m.Write(Y)
	return m.Sum(nil)
}

// deriveHybrid : keys of a hybrid hop. shared = ss_mlkem ‖ X25519 secrets; the
// transcript (relay key, X, Y, ek, ct) is hashed into the HKDF info.
func deriveHybrid(shared, relayEd, X, Y, ek, ct []byte) (kf, kb, kauth []byte, err error) {
	th := sha256.New()
	for _, p := range [][]byte{[]byte(domainHybrid), relayEd, X, Y, ek, ct} {
		th.Write(p)
	}
	okm, err := hkdf.Key(sha256.New, shared, []byte(domainHybrid), string(th.Sum(nil)), 3*KeyLen)
	if err != nil {
		return nil, nil, nil, err
	}
	return okm[:KeyLen], okm[KeyLen : 2*KeyLen], okm[2*KeyLen:], nil
}

func macHybrid(kauth, Y, ct []byte) []byte {
	m := hmac.New(sha256.New, kauth)
	m.Write([]byte(domainHybrid + "/server"))
	m.Write(Y)
	m.Write(ct)
	return m.Sum(nil)
}

// ClientHandshake : moitié client d'un échange avec un relais donné.
type ClientHandshake struct {
	x       *ecdh.PrivateKey
	dk      *mlkem.DecapsulationKey1024 // nil: classical-only handshake
	relayEd ed25519.PublicKey
	relayX  *ecdh.PublicKey
	// requireHybrid : refuse a classical reply (RequireHybrid; tests override it).
	requireHybrid bool
}

// NewClient prépare l'échange avec le relais relayEd ; Message() est à lui envoyer.
// The handshake offers the hybrid post-quantum form (X25519 + ML-KEM-1024).
func NewClient(relayEd ed25519.PublicKey) (*ClientHandshake, error) {
	c, err := NewClassicClient(relayEd)
	if err != nil {
		return nil, err
	}
	if c.dk, err = mlkem.GenerateKey1024(); err != nil {
		return nil, err
	}
	return c, nil
}

// NewClassicClient : classical-only handshake (X25519), for a hop that can only
// be reached through a relay that does not relay the hybrid form.
func NewClassicClient(relayEd ed25519.PublicKey) (*ClientHandshake, error) {
	rx, err := RelayPublic(relayEd)
	if err != nil {
		return nil, err
	}
	x, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &ClientHandshake{x: x, relayEd: relayEd, relayX: rx, requireHybrid: RequireHybrid}, nil
}

// Message : X (classical) or X ‖ HandshakeHybrid ‖ ek (hybrid). The first
// MsgLen bytes are what a deployed relay reads.
func (c *ClientHandshake) Message() []byte {
	m := c.x.PublicKey().Bytes()
	if c.dk != nil {
		m = append(append(m, HandshakeHybrid), c.dk.EncapsulationKey().Bytes()...)
	}
	return m
}

// Finish vérifie la réponse du relais et renvoie les clés du saut (côté client).
// A hybrid offer answered classically (ReplyLen) is a fallback to a relay
// without hybrid support, accepted unless hybrid is required.
func (c *ClientHandshake) Finish(reply []byte) (*Hop, error) {
	hybrid := c.dk != nil && len(reply) == HybridReplyLen && reply[ReplyLen] == HandshakeHybrid
	if !hybrid && (len(reply) != ReplyLen || c.requireHybrid) {
		return nil, ErrHandshake
	}
	Y, err := ecdh.X25519().NewPublicKey(reply[:32])
	if err != nil {
		return nil, ErrHandshake
	}
	s1, err1 := c.x.ECDH(Y)
	s2, err2 := c.x.ECDH(c.relayX)
	if err1 != nil || err2 != nil {
		return nil, ErrHandshake
	}
	X := c.x.PublicKey().Bytes()
	if !hybrid {
		kf, kb, kauth, err := derive(append(s1, s2...), c.relayEd, X, reply[:32])
		if err != nil || !hmac.Equal(mac(kauth, reply[:32]), reply[32:ReplyLen]) {
			return nil, ErrHandshake
		}
		return newHop(kf, kb)
	}
	ct := reply[ReplyLen+1:]
	ss, err := c.dk.Decapsulate(ct) // implicit rejection: a forged ct only breaks the MAC
	if err != nil {
		return nil, ErrHandshake
	}
	kf, kb, kauth, err := deriveHybrid(append(append(ss, s1...), s2...), c.relayEd, X, reply[:32], c.dk.EncapsulationKey().Bytes(), ct)
	if err != nil || !hmac.Equal(macHybrid(kauth, reply[:32], ct), reply[32:ReplyLen]) {
		return nil, ErrHandshake
	}
	h, err := newHop(kf, kb)
	if err != nil {
		return nil, err
	}
	h.pq = true
	return h, nil
}

// Respond : côté relais. Renvoie la réponse à transmettre et les clés du saut.
// msg is either classical (MsgLen) or hybrid (HybridMsgLen); the reply has the
// same form.
func Respond(relay ed25519.PrivateKey, msg []byte) ([]byte, *Hop, error) {
	return respond(relay, msg, RequireHybrid)
}

func respond(relay ed25519.PrivateKey, msg []byte, requireHybrid bool) ([]byte, *Hop, error) {
	hybrid := len(msg) == HybridMsgLen && msg[MsgLen] == HandshakeHybrid
	if !hybrid && (len(msg) != MsgLen || requireHybrid) {
		return nil, nil, ErrHandshake
	}
	X, err := ecdh.X25519().NewPublicKey(msg[:MsgLen])
	if err != nil {
		return nil, nil, ErrHandshake
	}
	var ek *mlkem.EncapsulationKey1024
	if hybrid {
		if ek, err = mlkem.NewEncapsulationKey1024(msg[MsgLen+1:]); err != nil {
			return nil, nil, ErrHandshake
		}
	}
	b, err := RelayPrivate(relay)
	if err != nil {
		return nil, nil, err
	}
	y, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	s1, err1 := y.ECDH(X)
	s2, err2 := b.ECDH(X)
	if err1 != nil || err2 != nil {
		return nil, nil, ErrHandshake
	}
	Y := y.PublicKey().Bytes()
	relayEd := relay.Public().(ed25519.PublicKey)
	if !hybrid {
		kf, kb, kauth, err := derive(append(s1, s2...), relayEd, msg, Y)
		if err != nil {
			return nil, nil, err
		}
		h, err := newHop(kf, kb)
		if err != nil {
			return nil, nil, err
		}
		return append(Y, mac(kauth, Y)...), h, nil
	}
	ss, ct := ek.Encapsulate()
	kf, kb, kauth, err := deriveHybrid(append(append(ss, s1...), s2...), relayEd, msg[:MsgLen], Y, msg[MsgLen+1:], ct)
	if err != nil {
		return nil, nil, err
	}
	h, err := newHop(kf, kb)
	if err != nil {
		return nil, nil, err
	}
	h.pq = true
	reply := append(append(Y, macHybrid(kauth, Y, ct)...), HandshakeHybrid)
	return append(reply, ct...), h, nil
}

// --- couches --------------------------------------------------------------

// Hop : clés d'un saut. Le client et le relais en détiennent la même copie.
// Sens « avant » = client → sortie ; « arrière » = sortie → client.
type Hop struct {
	mu       sync.Mutex
	fwd, bwd cipher.AEAD
	nf, nb   uint64
	pq       bool // keyed by the hybrid post-quantum handshake
}

// PostQuantum : true if this hop's keys come from the hybrid handshake
// (X25519 + ML-KEM-1024), false for a classical fallback.
func (h *Hop) PostQuantum() bool { return h.pq }

func newHop(kf, kb []byte) (*Hop, error) {
	f, err := gcm(kf)
	if err != nil {
		return nil, err
	}
	b, err := gcm(kb)
	if err != nil {
		return nil, err
	}
	return &Hop{fwd: f, bwd: b}, nil
}

func gcm(k []byte) (cipher.AEAD, error) {
	blk, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(blk)
}

func nonce(n uint64) []byte {
	b := make([]byte, 12)
	binary.BigEndian.PutUint64(b[4:], n)
	return b
}

var ErrCell = errors.New("onion: cellule invalide")

// SealForward (client) ajoute la couche de ce saut dans le sens avant.
func (h *Hop) SealForward(p []byte) []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nf++
	return h.fwd.Seal(nil, nonce(h.nf), p, nil)
}

// OpenForward (relais) retire sa couche dans le sens avant.
func (h *Hop) OpenForward(c []byte) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nf++
	p, err := h.fwd.Open(nil, nonce(h.nf), c, nil)
	if err != nil {
		return nil, ErrCell
	}
	return p, nil
}

// SealBackward (relais) ajoute sa couche dans le sens arrière.
func (h *Hop) SealBackward(p []byte) []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nb++
	return h.bwd.Seal(nil, nonce(h.nb), p, nil)
}

// OpenBackward (client) retire la couche de ce saut dans le sens arrière.
func (h *Hop) OpenBackward(c []byte) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nb++
	p, err := h.bwd.Open(nil, nonce(h.nb), c, nil)
	if err != nil {
		return nil, ErrCell
	}
	return p, nil
}

// --- commandes transportées dans un circuit -------------------------------

const (
	CmdExtend   byte = 1 // client → dernier saut : [clé Ed25519 du suivant 32o][message : X 32o, or hybrid HybridMsgLen]
	CmdExtended byte = 2 // dernier saut → client : [réponse 64o, or hybrid HybridReplyLen]
	CmdBegin    byte = 3 // client → sortie : pseudonyme jetable du circuit
	CmdFrame    byte = 4 // trame wire encodée (requête du client ou réponse de la sortie)
	CmdPadded   byte = 5 // enveloppe de taille fixe : [5][longueur 4o][commande][remplissage]
	CmdDrop     byte = 6 // cellule leurre : ignorée par celui qui la reçoit
)
