package peerclient

import (
	"testing"

	"t2c/pkg/trust"
)

// Liste de relais retirée du catalogue : une tête signée par une clé déjà
// révoquée (dernière liste vue) est refusée.
func TestRevokedInCatalog(t *testing.T) {
	rl := &trust.RelayList{Revoked: []string{"aa"}}
	cat := &trust.Catalog{Heads: []trust.SiteHead{{Site: "repo", Deleg: &trust.Delegation{Key: "aa"}}}}
	if revokedInCatalog(cat, rl) == nil {
		t.Fatal("tête d'une clé révoquée acceptée")
	}
	cat.Heads[0].Deleg.Key = "bb"
	if err := revokedInCatalog(cat, rl); err != nil {
		t.Fatal(err)
	}
	if revokedInCatalog(cat, nil) != nil {
		t.Fatal("sans liste connue : rien à refuser")
	}
}
