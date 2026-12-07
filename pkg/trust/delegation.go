package trust

import (
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	"filippo.io/mldsa"
)

// Délégation : la clé racine reste hors ligne (poste de l'éditeur). Elle signe
// une délégation courte qui autorise une clé de service (sur le serveur) à
// signer UNIQUEMENT ce que ses portées nomment : liste des bénévoles, tickets,
// ou un site précis (« site:<id> », voir SiteHead). Le catalogue exige
// toujours la clé racine : une clé déléguée ne peut ni créer de site ni
// toucher à un site qui ne lui est pas confié.
const domDelegation = "t2c/delegation/v1"

const (
	ScopeHosts  = "hosts"
	ScopeTicket = "ticket"
)

// MaxDelegation : durée maximale acceptée d'une délégation.
const MaxDelegation = 180 * 24 * time.Hour

type Delegation struct {
	Key     string   `json:"key"` // clé publique de service (hex)
	Scopes  []string `json:"scopes"`
	Issued  int64    `json:"issued"`
	Expires int64    `json:"expires"`
	Sig     string   `json:"sig"`
	// PQKey : ML-DSA-87 public key of the service (hex), optional. Covered by
	// SigPQ only: Ed25519 signs the delegation without it, so that old
	// applications (which drop unknown fields before verifying) still verify.
	PQKey string `json:"pq_key,omitempty"`
	// SigPQ : root ML-DSA-87 signature (see pq.go).
	SigPQ string `json:"sig_pq,omitempty"`
}

var ErrDelegation = errors.New("trust: délégation invalide ou expirée")

// NewDelegation prépare une délégation signée par la clé racine.
func NewDelegation(root ed25519.PrivateKey, service ed25519.PublicKey, ttl time.Duration, scopes ...string) (*Delegation, error) {
	if ttl <= 0 || ttl > MaxDelegation {
		return nil, errors.New("trust: durée de délégation hors limites")
	}
	now := time.Now()
	d := &Delegation{Key: hex.EncodeToString(service), Scopes: scopes, Issued: now.Unix(), Expires: now.Add(ttl).Unix()}
	msg, err := d.edBytes()
	if err != nil {
		return nil, err
	}
	d.Sig = signEd(root, msg)
	return d, nil
}

// NewHybridDelegation : NewDelegation signed by the root under Ed25519 AND
// ML-DSA-87. servicePQ (optional) lets the service key sign hybrid documents.
// The ticket scope is refused: tickets travel in wire frame headers
// (wire.MaxHeader, 16 KiB, shared by every client and relay) and several of
// them per header would no longer fit with ~9-24 KB of PQ material each.
func NewHybridDelegation(root ed25519.PrivateKey, rootPQ *mldsa.PrivateKey, service ed25519.PublicKey, servicePQ *mldsa.PublicKey, ttl time.Duration, scopes ...string) (*Delegation, error) {
	if slices.Contains(scopes, ScopeTicket) {
		return nil, errors.New("trust: portée « ticket » non hybride (taille des en-têtes)")
	}
	d, err := NewDelegation(root, service, ttl, scopes...)
	if err != nil {
		return nil, err
	}
	if servicePQ != nil {
		d.PQKey = pqKeyHex(servicePQ)
	}
	msg, err := d.pqBytes()
	if err != nil {
		return nil, err
	}
	if d.SigPQ, err = signPQ(rootPQ, msg); err != nil {
		return nil, err
	}
	return d, nil
}

// edBytes : bytes signed by Ed25519 (no PQ material, as old applications see it).
func (d *Delegation) edBytes() ([]byte, error) {
	u := *d
	u.Sig, u.PQKey, u.SigPQ = "", "", ""
	return payload(domDelegation, u)
}

// pqBytes : bytes signed by ML-DSA (also covers PQKey).
func (d *Delegation) pqBytes() ([]byte, error) {
	u := *d
	u.Sig, u.SigPQ = "", ""
	return payload(domDelegation, u)
}

// legacy : copy without PQ material, as embedded in the bytes signed by the
// documents that carry it (old applications drop the unknown fields).
func (d *Delegation) legacy() *Delegation {
	if d == nil {
		return nil
	}
	c := *d
	c.PQKey, c.SigPQ = "", ""
	return &c
}

// ServiceKey vérifie la délégation (signée par root, portée, validité) et
// renvoie la clé de service autorisée. Ed25519 only (tickets, see
// NewHybridDelegation); hybrid documents use serviceSigner.
func (d *Delegation) ServiceKey(root ed25519.PublicKey, scope string, now time.Time) (ed25519.PublicKey, error) {
	if !d.usable(scope, now) {
		return nil, ErrDelegation
	}
	msg, err := d.edBytes()
	if err != nil {
		return nil, ErrDelegation
	}
	if b, err := hex.DecodeString(d.Sig); err != nil || len(b) != ed25519.SignatureSize || !ed25519.Verify(root, msg, b) {
		return nil, ErrDelegation
	}
	k, err := ParsePublicKey(d.Key)
	if err != nil {
		return nil, ErrDelegation
	}
	return k, nil
}

func (d *Delegation) usable(scope string, now time.Time) bool {
	return d != nil && slices.Contains(d.Scopes, scope) && now.Unix() < d.Expires &&
		d.Expires-d.Issued <= int64(MaxDelegation/time.Second)
}

// serviceSigner : ServiceKey under the hybrid policy (pq.go). The service PQ
// key is used only if the root PQ signature covering it verified.
func (d *Delegation) serviceSigner(root ed25519.PublicKey, scope string, now time.Time) (signer, error) {
	if !d.usable(scope, now) {
		return signer{}, ErrDelegation
	}
	rs, err := rootSigner(root)
	if err != nil {
		return signer{}, err
	}
	edMsg, err := d.edBytes()
	if err != nil {
		return signer{}, ErrDelegation
	}
	pqMsg, err := d.pqBytes()
	if err != nil {
		return signer{}, ErrDelegation
	}
	if err := verifyHybrid(rs, edMsg, pqMsg, d.Sig, d.SigPQ); err != nil {
		if errors.Is(err, ErrPQRequired) {
			return signer{}, err
		}
		return signer{}, ErrDelegation
	}
	k, err := ParsePublicKey(d.Key)
	if err != nil {
		return signer{}, ErrDelegation
	}
	s := signer{ed: k}
	if rs.pq != nil && d.SigPQ != "" && d.PQKey != "" { // PQ part verified above
		if s.pq, err = ParsePQPublicKey(d.PQKey); err != nil {
			return signer{}, ErrDelegation
		}
	}
	return s, nil
}

// hybridSignerKey : signerKey for hybrid documents.
func hybridSignerKey(root ed25519.PublicKey, d *Delegation, scope string, now time.Time) (signer, error) {
	if d == nil {
		return rootSigner(root)
	}
	return d.serviceSigner(root, scope, now)
}

// signerKey : clé qui doit avoir signé un document de portée scope.
// Sans délégation : la racine elle-même.
func signerKey(root ed25519.PublicKey, d *Delegation, scope string) (ed25519.PublicKey, error) {
	if d == nil {
		return root, nil
	}
	return d.ServiceKey(root, scope, time.Now())
}
