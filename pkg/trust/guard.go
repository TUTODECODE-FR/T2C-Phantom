package trust

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// VersionGuard refuse les retours en arrière : un attaquant (ou un pair) qui
// rejoue un vieux catalogue signé — valide mais périmé — est rejeté.
// Persisté sur disque pour survivre aux redémarrages.
type VersionGuard struct {
	mu   sync.Mutex
	path string
	seen map[string]uint64
}

// NewMemVersionGuard : garde sans persistance (mémoire seule).
func NewMemVersionGuard() *VersionGuard {
	return &VersionGuard{seen: map[string]uint64{}}
}

// NewVersionGuard charge la garde persistée dans path. Fichier absent : garde
// vide. Fichier illisible ou corrompu : erreur (échec fermé), car repartir de
// zéro permettrait de rejouer un ancien catalogue signé.
func NewVersionGuard(path string) (*VersionGuard, error) {
	g := &VersionGuard{path: path, seen: map[string]uint64{}}
	if path == "" {
		return g, nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return g, nil
	}
	if err != nil {
		return nil, fmt.Errorf("trust: lecture de %s: %w", path, err)
	}
	if err := json.Unmarshal(b, &g.seen); err != nil {
		return nil, fmt.Errorf("trust: %s corrompu: %w", path, err)
	}
	if g.seen == nil {
		g.seen = map[string]uint64{}
	}
	return g, nil
}

// Last : dernière version acceptée pour ce type (0 si jamais vue).
func (g *VersionGuard) Last(kind string) uint64 {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.seen[kind]
}

// Accept : ok si version ≥ dernière vue pour ce type ; mémorise la nouvelle.
func (g *VersionGuard) Accept(kind string, version uint64) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if last := g.seen[kind]; version < last {
		return fmt.Errorf("trust: %s v%d plus ancien que v%d (rollback refusé)", kind, version, last)
	}
	if version == g.seen[kind] {
		return nil
	}
	prev, had := g.seen[kind]
	g.seen[kind] = version
	if err := g.save(); err != nil {
		// non persistée : l'état mémoire ne doit pas avancer seul
		if had {
			g.seen[kind] = prev
		} else {
			delete(g.seen, kind)
		}
		return fmt.Errorf("trust: écriture de %s: %w", g.path, err)
	}
	return nil
}

func (g *VersionGuard) save() error {
	if g.path == "" {
		return nil
	}
	b, err := json.Marshal(g.seen)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(g.path), 0o700); err != nil {
		return err
	}
	tmp := g.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, g.path)
}
