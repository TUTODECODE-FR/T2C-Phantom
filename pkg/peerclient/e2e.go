package peerclient

import (
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/mlkem"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"

	"github.com/flynn/noise"
	"golang.org/x/crypto/chacha20poly1305"

	"t2c/pkg/peerid"
)

// Chiffrement de bout en bout entre deux pairs (Noise IK, X25519/ChaChaPoly/BLAKE2s).
// Le VPS relaie ces messages sans pouvoir les lire ni les modifier.
//
// Session hybride post-quantique (E2EHybrid), sur le modèle de pkg/onion :
// contre « enregistrer aujourd'hui, déchiffrer plus tard », l'initiateur offre
// une clé ML-KEM-1024 éphémère dans la charge Noise, et n'envoie sa demande
// qu'une fois que le répondeur a encapsulé vers elle, sous des clés qui
// exigent de casser X25519 ET ML-KEM :
//
//	1. I → R  Noise IK msg1, charge {"pq": 0x02 ‖ ek}           (pas encore de demande)
//	2. R → I  Noise IK msg2, charge 0x02 ‖ ct                   (1569 octets)
//	   secret = ss_mlkem ‖ k1 ‖ k2   (k1, k2 : clés Noise issues de ee/es/se/ss)
//	   clés   = HKDF-SHA256(secret, sel = domainE2EHybrid,
//	              info = SHA-256(domainE2EHybrid ‖ s_i ‖ s_r ‖ e_i ‖ e_r ‖ ek ‖ ct ‖ h))
//	            (h : empreinte de la poignée de main Noise, prologue et ID compris)
//	3. I → R  ChaCha20-Poly1305(k_i→r, demande)
//	4. R → I  ChaCha20-Poly1305(k_r→i, parties de la réponse)
//
// L'authentification reste celle de Noise (clés statiques X25519 signées en
// Ed25519) : seule la confidentialité doit résister à un futur ordinateur
// quantique. ek et ct voyagent dans les charges Noise (chiffrées et
// authentifiées), pas dans un en-tête wire : les relais reconstruisent l'en-tête
// de chaque TFwd relayé (From/To/SID seulement), seule la charge arrive au pair.
//
// Compatibilité : un pair déployé (v2.6.x/v2.7.0) ignore le champ JSON « pq »
// inconnu et répond classiquement à la demande vide (« non hébergé ») ;
// l'initiateur recommence alors sous la forme classique (demande dans msg1),
// sauf si RequireHybridE2E ou si ce pair a déjà été vu en hybride dans ce
// processus (tentative de repli).

var suite = noise.NewCipherSuite(noise.DH25519, noise.CipherChaChaPoly, noise.HashBLAKE2s)

const partSize = 60000 // < 65535 (taille max d'un message Noise)

const (
	// domainE2EHybrid : sel du KDF et étiquette de transcription de la session hybride.
	domainE2EHybrid = "t2c/e2e/v2/x25519-mlkem1024"
	// E2EHybrid : octet de version en tête de l'offre (ek) et de la réponse (ct).
	E2EHybrid byte = 2
	// HybridOfferLen : version ‖ clé d'encapsulation ML-KEM-1024 (1569 octets).
	HybridOfferLen = 1 + mlkem.EncapsulationKeySize1024
	// HybridAcceptLen : version ‖ chiffré ML-KEM-1024 (1569 octets).
	HybridAcceptLen = 1 + mlkem.CiphertextSize1024

	// RequireHybridE2E : politique de repli du lien entre pairs, l'unique
	// interrupteur du déploiement (même rôle qu'onion.RequireHybrid).
	//
	// false (déploiement) : un pair offre toujours la session hybride mais
	// accepte une réponse classique d'un pair jamais vu en hybride (pairs
	// déployés), et sert encore les demandes classiques. Un attaquant ne peut
	// pas retirer l'offre (elle est dans la charge Noise, authentifiée par la
	// clé statique du pair) ; forger une réponse classique exige de casser
	// X25519 en temps réel, et reste refusé d'un pair déjà vu en hybride.
	//
	// true (une fois tous les pairs à jour) : demandes et réponses classiques
	// refusées des deux côtés.
	RequireHybridE2E = false
)

var (
	errE2EHandshake = errors.New("pair: échange hybride refusé")
	// errLegacyPeer : réponse classique à l'offre hybride (pair déployé).
	errLegacyPeer = errors.New("pair: pas d'échange hybride")
	// errE2EDowngrade : réponse ou demande classique alors que l'hybride est
	// exigé (politique, ou pair déjà vu en hybride).
	errE2EDowngrade = errors.New("pair: repli classique refusé")
)

// chunkReq : demande d'un morceau. PQ (offre : E2EHybrid ‖ ek) est ignoré des
// pairs déployés ; une offre hybride ne porte pas de Root (la demande suit,
// sous les clés hybrides).
type chunkReq struct {
	Root  string `json:"root"`
	Index int    `json:"index"`
	PQ    []byte `json:"pq,omitempty"`
}

func prologue(initiator, responder string) []byte {
	return []byte("t2c/e2e/v1\n" + initiator + "\n" + responder)
}

func dhKey(k *ecdh.PrivateKey) noise.DHKey {
	return noise.DHKey{Private: k.Bytes(), Public: k.PublicKey().Bytes()}
}

func newInitiator(id *peerid.Identity, responderID string, responderNoise []byte) (*noise.HandshakeState, error) {
	return noise.NewHandshakeState(noise.Config{
		CipherSuite:   suite,
		Pattern:       noise.HandshakeIK,
		Initiator:     true,
		StaticKeypair: dhKey(id.Noise),
		PeerStatic:    responderNoise,
		Prologue:      prologue(id.ID(), responderID),
	})
}

func newResponder(id *peerid.Identity, initiatorID string) (*noise.HandshakeState, error) {
	return noise.NewHandshakeState(noise.Config{
		CipherSuite:   suite,
		Pattern:       noise.HandshakeIK,
		Initiator:     false,
		StaticKeypair: dhKey(id.Noise),
		Prologue:      prologue(initiatorID, id.ID()),
	})
}

// --- session hybride --------------------------------------------------------

// e2eTranscript : ce que les deux pairs lient aux clés hybrides.
type e2eTranscript struct {
	si, sr, ei, er []byte // clés statiques et éphémères X25519 (initiateur, répondeur)
	ek, ct         []byte // clé d'encapsulation et chiffré ML-KEM-1024
	h              []byte // empreinte de la poignée de main Noise
}

func (t *e2eTranscript) hash() []byte {
	th := sha256.New()
	for _, p := range [][]byte{[]byte(domainE2EHybrid), t.si, t.sr, t.ei, t.er, t.ek, t.ct, t.h} {
		var l [4]byte
		binary.BigEndian.PutUint32(l[:], uint32(len(p)))
		th.Write(l[:])
		th.Write(p)
	}
	return th.Sum(nil)
}

// deriveE2E : clés (initiateur → répondeur, répondeur → initiateur) de la
// session hybride. secret = ss_mlkem ‖ clés Noise (X25519) ; la transcription
// entière est hachée dans l'info HKDF.
func deriveE2E(ss []byte, k1, k2 [32]byte, t *e2eTranscript) (i2r, r2i []byte, err error) {
	secret := make([]byte, 0, len(ss)+64)
	secret = append(append(append(secret, ss...), k1[:]...), k2[:]...)
	okm, err := hkdf.Key(sha256.New, secret, []byte(domainE2EHybrid), string(t.hash()), 2*chacha20poly1305.KeySize)
	if err != nil {
		return nil, nil, err
	}
	return okm[:chacha20poly1305.KeySize], okm[chacha20poly1305.KeySize:], nil
}

// e2eSession : AEAD par sens, compteur comme nonce (messages relayés dans l'ordre).
type e2eSession struct {
	send, recv cipher.AEAD
	ns, nr     uint64
}

// newE2ESession : session hybride après la poignée de main Noise (cs1, cs2 :
// états Noise finaux, own : notre clé statique publique).
func newE2ESession(initiator bool, hs *noise.HandshakeState, cs1, cs2 *noise.CipherState, own, ss, ek, ct []byte) (*e2eSession, error) {
	if cs1 == nil || cs2 == nil {
		return nil, errE2EHandshake
	}
	t := &e2eTranscript{si: own, sr: hs.PeerStatic(), ei: hs.LocalEphemeral().Public, er: hs.PeerEphemeral(),
		ek: ek, ct: ct, h: hs.ChannelBinding()}
	if !initiator {
		t.si, t.sr, t.ei, t.er = t.sr, t.si, t.er, t.ei
	}
	i2r, r2i, err := deriveE2E(ss, cs1.UnsafeKey(), cs2.UnsafeKey(), t)
	if err != nil {
		return nil, err
	}
	if !initiator {
		i2r, r2i = r2i, i2r
	}
	s := &e2eSession{}
	if s.send, err = chacha20poly1305.New(i2r); err != nil {
		return nil, err
	}
	if s.recv, err = chacha20poly1305.New(r2i); err != nil {
		return nil, err
	}
	return s, nil
}

func e2eNonce(n uint64) []byte {
	b := make([]byte, chacha20poly1305.NonceSize)
	binary.BigEndian.PutUint64(b[4:], n)
	return b
}

func (s *e2eSession) seal(p []byte) []byte {
	c := s.send.Seal(nil, e2eNonce(s.ns), p, nil)
	s.ns++
	return c
}

func (s *e2eSession) open(c []byte) ([]byte, error) {
	p, err := s.recv.Open(nil, e2eNonce(s.nr), c, nil)
	if err != nil {
		return nil, errE2EHandshake
	}
	s.nr++
	return p, nil
}

// parseOffer : charge de msg1 côté répondeur. Classique : la demande (nil si
// illisible). Hybride : la clé ML-KEM offerte (la demande viendra dans msg3).
func parseOffer(payload []byte, requireHybrid bool) (*chunkReq, *mlkem.EncapsulationKey1024, error) {
	var q chunkReq
	bad := json.Unmarshal(payload, &q) != nil
	if bad || len(q.PQ) == 0 {
		if requireHybrid {
			return nil, nil, errE2EDowngrade
		}
		if bad {
			return nil, nil, nil
		}
		return &q, nil, nil
	}
	if len(q.PQ) != HybridOfferLen || q.PQ[0] != E2EHybrid || q.Root != "" {
		return nil, nil, errE2EHandshake
	}
	ek, err := mlkem.NewEncapsulationKey1024(q.PQ[1:])
	if err != nil {
		return nil, nil, errE2EHandshake
	}
	return nil, ek, nil
}

// classifyAnswer : charge de msg2 en réponse à une offre hybride. hybrid :
// E2EHybrid ‖ ct ; sinon une réponse classique ([statut][longueur]…) d'un pair
// déployé. Toute autre forme (version inconnue, longueur fausse) est refusée.
func classifyAnswer(p []byte) (hybrid bool, err error) {
	if len(p) > 0 && p[0] == E2EHybrid {
		if len(p) != HybridAcceptLen {
			return false, errE2EHandshake
		}
		return true, nil
	}
	if len(p) < 5 || p[0] != stOK && p[0] != stErr {
		return false, errE2EHandshake
	}
	return false, nil
}

// --- initiateur ---------------------------------------------------------------

// e2eInitiator : côté demandeur d'une session (classique ou hybride).
type e2eInitiator struct {
	hs   *noise.HandshakeState
	own  []byte                      // notre clé statique X25519 publique
	dk   *mlkem.DecapsulationKey1024 // nil : offre classique
	req  []byte                      // demande, envoyée après l'acceptation hybride
	sess *e2eSession                 // session hybride établie
	cs   *noise.CipherState          // session classique : réception
	// requireHybrid : une réponse classique est un repli refusé (politique, ou
	// pair déjà vu en hybride).
	requireHybrid bool
}

// newE2EInitiator : msg1 à envoyer. hybrid : offre ML-KEM sans demande ;
// sinon la demande voyage dans msg1 (forme des versions déployées).
func newE2EInitiator(me *peerid.Identity, peer string, peerNoise []byte, req chunkReq, hybrid, requireHybrid bool) (*e2eInitiator, []byte, error) {
	hs, err := newInitiator(me, peer, peerNoise)
	if err != nil {
		return nil, nil, err
	}
	e := &e2eInitiator{hs: hs, own: me.Noise.PublicKey().Bytes(), requireHybrid: requireHybrid}
	req.PQ = nil
	if e.req, err = json.Marshal(req); err != nil {
		return nil, nil, err
	}
	payload := e.req
	if hybrid {
		if e.dk, err = mlkem.GenerateKey1024(); err != nil {
			return nil, nil, err
		}
		if payload, err = json.Marshal(chunkReq{PQ: append([]byte{E2EHybrid}, e.dk.EncapsulationKey().Bytes()...)}); err != nil {
			return nil, nil, err
		}
	} else if requireHybrid {
		return nil, nil, errE2EDowngrade
	}
	msg1, _, _, err := hs.WriteMessage(nil, payload)
	if err != nil {
		return nil, nil, err
	}
	return e, msg1, nil
}

// read : un message du répondeur. Renvoie une partie de la réponse en clair,
// ou msg3 (la demande chiffrée) à envoyer quand la session hybride s'établit.
// errLegacyPeer : pair déployé, à recontacter sous la forme classique.
func (e *e2eInitiator) read(data []byte) (plain, msg3 []byte, err error) {
	switch {
	case e.sess != nil:
		plain, err = e.sess.open(data)
		return plain, nil, err
	case e.cs != nil:
		plain, err = e.cs.Decrypt(nil, nil, data)
		return plain, nil, err
	}
	p, cs1, cs2, err := e.hs.ReadMessage(nil, data)
	if err != nil {
		return nil, nil, err
	}
	if cs1 == nil || cs2 == nil {
		return nil, nil, errE2EHandshake
	}
	if e.dk == nil {
		e.cs = cs2
		return p, nil, nil
	}
	hybrid, err := classifyAnswer(p)
	if err != nil {
		return nil, nil, err
	}
	if !hybrid {
		if e.requireHybrid {
			return nil, nil, errE2EDowngrade
		}
		return nil, nil, errLegacyPeer
	}
	ct := p[1:]
	ss, err := e.dk.Decapsulate(ct) // rejet implicite : un ct forgé ne donne que de mauvaises clés
	if err != nil {
		return nil, nil, errE2EHandshake
	}
	if e.sess, err = newE2ESession(true, e.hs, cs1, cs2, e.own, ss, e.dk.EncapsulationKey().Bytes(), ct); err != nil {
		return nil, nil, err
	}
	e.dk = nil
	return nil, e.sess.seal(e.req), nil
}

// postQuantum : vrai si la session est hybride (X25519 + ML-KEM-1024).
func (e *e2eInitiator) postQuantum() bool { return e.sess != nil }

// --- répondeur ----------------------------------------------------------------

// e2eResponder : côté bénévole d'une session.
type e2eResponder struct {
	hs   *noise.HandshakeState
	sess *e2eSession // nil : session classique
}

// e2eAccept : msg1 reçu de from. Classique : la demande (nil si illisible),
// msg2 nil. Hybride : msg2 (le chiffré ML-KEM) à renvoyer, la demande suivra.
func e2eAccept(id *peerid.Identity, from string, msg1 []byte, requireHybrid bool) (r *e2eResponder, req *chunkReq, msg2 []byte, err error) {
	hs, err := newResponder(id, from)
	if err != nil {
		return nil, nil, nil, err
	}
	payload, _, _, err := hs.ReadMessage(nil, msg1)
	if err != nil {
		return nil, nil, nil, err
	}
	req, ek, err := parseOffer(payload, requireHybrid)
	if err != nil {
		return nil, nil, nil, err
	}
	r = &e2eResponder{hs: hs}
	if ek == nil {
		return r, req, nil, nil
	}
	ss, ct := ek.Encapsulate()
	msg2, cs1, cs2, err := hs.WriteMessage(nil, append([]byte{E2EHybrid}, ct...))
	if err != nil {
		return nil, nil, nil, err
	}
	if r.sess, err = newE2ESession(false, hs, cs1, cs2, id.Noise.PublicKey().Bytes(), ss, ek.Bytes(), ct); err != nil {
		return nil, nil, nil, err
	}
	return r, nil, msg2, nil
}

// readRequest : msg3 d'une session hybride. Demande nil si illisible (réponse
// « requête invalide »), erreur si le message n'est pas authentique.
func (r *e2eResponder) readRequest(msg3 []byte) (*chunkReq, error) {
	if r.sess == nil {
		return nil, errE2EHandshake
	}
	p, err := r.sess.open(msg3)
	if err != nil {
		return nil, err
	}
	var q chunkReq
	if json.Unmarshal(p, &q) != nil || len(q.PQ) != 0 {
		return nil, nil
	}
	return &q, nil
}

// seal : la réponse découpée en messages chiffrés. Classique : la première
// partie dans msg2 (Noise), la suite sous la clé Noise ; hybride : toutes les
// parties sous la clé hybride.
func (r *e2eResponder) seal(resp []byte) ([][]byte, error) {
	var out [][]byte
	off := 0
	var cs *noise.CipherState
	if r.sess == nil {
		first := resp[:min(partSize, len(resp))]
		msg2, _, cs2, err := r.hs.WriteMessage(nil, first)
		if err != nil {
			return nil, err
		}
		if cs2 == nil {
			return nil, errE2EHandshake
		}
		out, off, cs = append(out, msg2), len(first), cs2
	}
	for ; off < len(resp); off += partSize {
		part := resp[off:min(off+partSize, len(resp))]
		if r.sess != nil {
			out = append(out, r.sess.seal(part))
			continue
		}
		ct, err := cs.Encrypt(nil, nil, part)
		if err != nil {
			return nil, err
		}
		out = append(out, ct)
	}
	return out, nil
}

// Réponse en clair : [statut 1o][longueur 4o][données], découpée en parties.
const (
	stOK  byte = 0
	stErr byte = 1
)

func encodeResponse(status byte, data []byte) []byte {
	out := make([]byte, 5+len(data))
	out[0] = status
	binary.BigEndian.PutUint32(out[1:5], uint32(len(data)))
	copy(out[5:], data)
	return out
}

// responseAssembler reconstitue la réponse à partir des parties déchiffrées.
type responseAssembler struct {
	buf  []byte
	want int
}

func (r *responseAssembler) add(p []byte, max int) (done bool, err error) {
	r.buf = append(r.buf, p...)
	if r.want == 0 && len(r.buf) >= 5 {
		r.want = 5 + int(binary.BigEndian.Uint32(r.buf[1:5]))
		if r.want-5 > max {
			return false, errors.New("réponse trop grande")
		}
	}
	if r.want > 0 && len(r.buf) > r.want {
		return false, errors.New("réponse trop longue")
	}
	return r.want > 0 && len(r.buf) == r.want, nil
}

func (r *responseAssembler) result() (byte, []byte) { return r.buf[0], r.buf[5:] }
