package trust

import (
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"filippo.io/mldsa"
)

// Hybrid post-quantum signatures (Ed25519 + ML-DSA-87, FIPS 204).
//
// A hybrid document carries its usual Ed25519 signature in "sig" and an
// ML-DSA-87 signature of the SAME signed bytes in "sig_pq" (omitempty: old
// applications ignore it and still verify "sig"). A hybrid signature is valid
// only if BOTH parts verify (composite AND, in the spirit of the IETF LAMPS
// composite ML-DSA drafts): breaking one algorithm is not enough to forge.
//
// Staged rollout (see docs/POST-QUANTIQUE.md):
//  1. RootPQPubKeyHex empty: behaviour unchanged, "sig_pq" ignored.
//  2. RootPQPubKeyHex set: a document that carries "sig_pq" MUST verify under
//     it (a bad PQ signature is a rejection, never a fallback to Ed25519 only).
//  3. RequirePQ true: documents without a valid "sig_pq" are rejected.

// RootPQPubKeyHex : ML-DSA-87 public key of the root (hex, 2592 bytes).
// Set at build time: -ldflags "-X t2c/pkg/trust.RootPQPubKeyHex=<hex>".
// Empty = PQ not deployed yet. T2C_ROOT_PQ_PUBKEY is read only by builds that
// embed no Ed25519 root key either (development, tests).
var RootPQPubKeyHex = ""

// RequirePQ : reject root-chain documents that carry no valid ML-DSA-87
// signature. Default false on purpose: while it is false, an attacker who can
// break Ed25519 (a future quantum computer) can strip "sig_pq" and fall back to
// an Ed25519-only document (downgrade). Flipping it closes that downgrade but
// makes every document signed before the PQ ceremony, and every client fed by
// a server that still serves them, fail closed. Only flip it once every
// document served by the network is hybrid-signed. Tickets are never
// hybrid (see NewHybridDelegation) and are not affected.
var RequirePQ = false

// pqContext : ML-DSA context string (FIPS 204 domain separation). The signed
// bytes already start with the document domain ("t2c/catalog/v1\n"…).
const pqContext = "t2c/hybrid/ed25519+mldsa87/v1"

// PQ sizes (hex in the JSON documents).
const (
	PQPublicKeySize = mldsa.MLDSA87PublicKeySize // 2592 bytes
	PQSignatureSize = mldsa.MLDSA87SignatureSize // 4627 bytes
)

var (
	// ErrPQRequired : RequirePQ is set and the document has no PQ signature.
	ErrPQRequired = errors.New("trust: signature post-quantique exigée")
	// ErrBadPQSignature : the ML-DSA-87 part is present but invalid.
	ErrBadPQSignature = errors.New("trust: signature post-quantique invalide")
)

var (
	pqMu     sync.Mutex
	pqHex    string
	pqKey    *mldsa.PublicKey
	pqKeyErr error
)

// RootPQKey : configured ML-DSA-87 root key, or nil (PQ not deployed). A
// malformed configured key is an error: every hybrid check then fails closed.
func RootPQKey() (*mldsa.PublicKey, error) {
	h := strings.TrimSpace(RootPQPubKeyHex)
	if h == "" && strings.TrimSpace(RootPubKeyHex) == "" {
		h = strings.TrimSpace(os.Getenv("T2C_ROOT_PQ_PUBKEY"))
	}
	pqMu.Lock()
	defer pqMu.Unlock()
	if h == "" {
		return nil, nil
	}
	if h != pqHex {
		pqHex = h
		pqKey, pqKeyErr = ParsePQPublicKey(h)
	}
	return pqKey, pqKeyErr
}

// ParsePQPublicKey decodes a hex ML-DSA-87 public key.
func ParsePQPublicKey(h string) (*mldsa.PublicKey, error) {
	b, err := hex.DecodeString(strings.TrimSpace(h))
	if err != nil || len(b) != PQPublicKeySize {
		return nil, errors.New("trust: clé publique post-quantique invalide")
	}
	k, err := mldsa.NewPublicKey(mldsa.MLDSA87(), b)
	if err != nil {
		return nil, errors.New("trust: clé publique post-quantique invalide")
	}
	return k, nil
}

// pqKeyHex : hex encoding of an ML-DSA-87 public key.
func pqKeyHex(k *mldsa.PublicKey) string { return hex.EncodeToString(k.Bytes()) }

// signPQ : ML-DSA-87 signature (hex) of msg, the exact bytes Ed25519 signs.
func signPQ(sk *mldsa.PrivateKey, msg []byte) (string, error) {
	if sk == nil || sk.PublicKey().Parameters() != mldsa.MLDSA87() {
		return "", errors.New("trust: clé privée ML-DSA-87 requise")
	}
	s, err := sk.Sign(nil, msg, &mldsa.Options{Context: pqContext})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(s), nil
}

func verifyPQ(pk *mldsa.PublicKey, msg []byte, sigHex string) error {
	if pk == nil || len(sigHex) != 2*PQSignatureSize {
		return ErrBadPQSignature
	}
	sig, err := hex.DecodeString(sigHex)
	if err != nil || mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: pqContext}) != nil {
		return ErrBadPQSignature
	}
	return nil
}

// signer : keys that must have signed a document. pq is nil when the signer
// has no authenticated ML-DSA key (root without PQ key, classical delegation).
type signer struct {
	ed ed25519.PublicKey
	pq *mldsa.PublicKey
}

// rootSigner : the root itself, with its PQ key if configured.
func rootSigner(root ed25519.PublicKey) (signer, error) {
	pq, err := RootPQKey()
	if err != nil {
		return signer{}, err
	}
	return signer{ed: root, pq: pq}, nil
}

// verifyHybrid applies the staged policy. edMsg is what Ed25519 signs, pqMsg
// what ML-DSA signs (identical for every document except Delegation, whose
// PQ part also covers its PQ public key).
func verifyHybrid(s signer, edMsg, pqMsg []byte, sig, sigPQ string) error {
	b, err := hex.DecodeString(sig)
	if err != nil || len(b) != ed25519.SignatureSize || !ed25519.Verify(s.ed, edMsg, b) {
		return ErrBadSignature
	}
	root, err := RootPQKey()
	if err != nil {
		return err // malformed configured PQ key: fail closed
	}
	if root == nil {
		if RequirePQ {
			return ErrPQRequired // PQ required but not configured: fail closed
		}
		return nil // stage 1: PQ not deployed, sig_pq ignored
	}
	if sigPQ == "" {
		if RequirePQ {
			return ErrPQRequired
		}
		return nil // stage 2: classical document still accepted
	}
	// present PQ signature: must verify, no fallback
	return verifyPQ(s.pq, pqMsg, sigPQ)
}

// hybridVerify : verifyHybrid over the same bytes for both algorithms.
func hybridVerify(s signer, msg []byte, sig, sigPQ string) error {
	return verifyHybrid(s, msg, msg, sig, sigPQ)
}

// signEd : Ed25519 signature (hex) of msg.
func signEd(priv ed25519.PrivateKey, msg []byte) string {
	return hex.EncodeToString(ed25519.Sign(priv, msg))
}

// --- keys ---------------------------------------------------------------

// pqKeyPrefix tags ML-DSA key files: their 32-byte seed must never be
// mistaken for an Ed25519 seed (same length).
const pqKeyPrefix = "mldsa87:"

// GeneratePQKey creates an ML-DSA-87 key pair and writes the private seed
// ("mldsa87:<hex>", 0600) to path. Offline root ceremony only.
func GeneratePQKey(path string) (*mldsa.PublicKey, error) {
	sk, err := mldsa.GenerateKey(mldsa.MLDSA87())
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, fmt.Errorf("trust: %w (refus d'écraser)", err)
	}
	_, err = f.WriteString(pqKeyPrefix + hex.EncodeToString(sk.Bytes()) + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	return sk.PublicKey(), nil
}

// LoadPQPrivateKey reads a key written by GeneratePQKey (must be 0600).
func LoadPQPrivateKey(path string) (*mldsa.PrivateKey, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("trust: %s doit être en 0600 (actuel %o)", path, st.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	h, ok := strings.CutPrefix(strings.TrimSpace(string(data)), pqKeyPrefix)
	seed, err := hex.DecodeString(h)
	if !ok || err != nil || len(seed) != mldsa.PrivateKeySize {
		return nil, fmt.Errorf("trust: clé ML-DSA-87 invalide dans %s", path)
	}
	return mldsa.NewPrivateKey(mldsa.MLDSA87(), seed)
}
