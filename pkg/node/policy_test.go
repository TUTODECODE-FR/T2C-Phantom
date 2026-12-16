package node

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
	"time"

	"t2c/pkg/trust"
)

// La dernière consigne valide survit au redémarrage : un relais qui la retire
// du catalogue ne lève ni l'urgence ni les exclusions. Une consigne altérée sur
// disque est ignorée ; celle d'une clé révoquée est oubliée.
func TestPolicyPersists(t *testing.T) {
	rootPub, rootPriv, _ := ed25519.GenerateKey(rand.Reader)
	svcPub, svcPriv, _ := ed25519.GenerateKey(rand.Reader)
	d, err := trust.NewDelegation(rootPriv, svcPub, time.Hour, trust.ScopePolicy)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	p := &trust.NetworkPolicy{Version: 2, Issued: now.Unix(), Expires: now.Add(time.Hour).Unix(), Emergency: true}
	if err := p.SignDelegated(svcPriv, d); err != nil {
		t.Fatal(err)
	}
	cfg := Config{DataDir: t.TempDir(), RootKey: rootPub}

	n := &Node{cfg: cfg}
	n.keepPolicy(&trust.Catalog{Policy: p})
	restarted := &Node{cfg: cfg}
	restarted.loadPolicy()
	restarted.catalog = &trust.Catalog{} // catalogue sans consignes (retirées par un relais)
	if got := restarted.currentPolicy(); got == nil || !got.Emergency {
		t.Fatal("consigne perdue au redémarrage")
	}

	// consigne altérée sur disque (urgence levée) : ignorée
	raw, _ := os.ReadFile(restarted.policyPath())
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	m["emergency"] = false
	raw, _ = json.Marshal(m)
	_ = os.WriteFile(restarted.policyPath(), raw, 0o600)
	forged := &Node{cfg: cfg}
	forged.loadPolicy()
	if forged.policyKeep.Keep(nil) != nil {
		t.Fatal("consigne altérée acceptée")
	}

	// clé de service révoquée par la racine : consigne oubliée, fichier supprimé
	n.keepPolicy(&trust.Catalog{Policy: p})
	n.keepPolicy(&trust.Catalog{Relays: &trust.RelayList{Revoked: []string{hex.EncodeToString(svcPub)}}})
	if n.policyKeep.Keep(nil) != nil {
		t.Fatal("consigne d'une clé révoquée gardée")
	}
	if _, err := os.Stat(n.policyPath()); !os.IsNotExist(err) {
		t.Fatal("consigne d'une clé révoquée encore enregistrée")
	}
}
