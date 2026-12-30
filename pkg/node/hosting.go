package node

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"t2c/pkg/securerand"
	"time"

	"t2c/pkg/peerclient"
	"t2c/pkg/trust"
)

// Hosting : choix du bénévole, enregistré dans <data>/hosting.json.
// Personne n'héberge sans l'avoir choisi.
type Hosting struct {
	All          bool     `json:"all"`            // tous les sites du catalogue
	Sites        []string `json:"sites"`          // sinon : ces sites (id)
	MaxDiskMB    int64    `json:"max_disk_mb"`    // place maximale des copies
	MaxUploadKBs int64    `json:"max_upload_kbs"` // débit maximal envoyé aux autres pairs

	// Relais caché (milieu des circuits des autres) : activé sauf refus explicite.
	HiddenRelay *bool `json:"hidden_relay,omitempty"`
	RelayKBs    int64 `json:"relay_kbs"` // débit maximal relayé
	// RelayExit : le relais caché accepte aussi d'être sortie de circuit.
	RelayExit *bool `json:"relay_exit,omitempty"`
	// AnonMode : « partage » (défaut) ou « maximal » (entrée et sortie toujours
	// chez l'association).
	AnonMode string `json:"anon_mode,omitempty"`
	// EntryVolunteers : entrer par des relais bénévoles (ils voient alors
	// l'adresse IP du membre). Désactivé par défaut : seul le membre peut
	// l'activer, en mode Partagé (une seule garde, gardée 60 jours, voir
	// pickEntry) ; toujours désactivé en Maximal.
	EntryVolunteers *bool `json:"entry_volunteers,omitempty"`
	// Relais d'ENTRÉE (choix explicite, désactivé par défaut) : le relais caché
	// écoute aussi sur EntryListen et annonce EntryURL (ma propre adresse, ou un
	// VPN avec redirection de port). Les membres qui entrent par lui lui montrent
	// leur adresse IP ; lui-même expose la sienne (ou celle du VPN).
	EntryRelay  bool   `json:"entry_relay,omitempty"`
	EntryListen string `json:"entry_listen,omitempty"` // ex. 0.0.0.0:8443
	EntryURL    string `json:"entry_url,omitempty"`    // ex. wss://mon-hôte:8443/v1/ws
}

const defaultEntryListen = "0.0.0.0:8443"

// entryOn : relais d'entrée demandé avec une adresse publique.
func (h Hosting) entryOn() bool { return h.EntryRelay && h.EntryURL != "" }

func (h Hosting) relayOn() bool { return h.HiddenRelay == nil || *h.HiddenRelay }

// entryVolunteersOn : entrée par une garde bénévole permise (jamais en Maximal).
func (h Hosting) entryVolunteersOn() bool {
	return h.AnonMode != peerclient.ModeMaximal && h.EntryVolunteers != nil && *h.EntryVolunteers
}

// relayExitOn : sortie de circuit activée par défaut, pour que chaque membre
// renforce le réseau. Une sortie voit les demandes (sous un pseudonyme jetable),
// jamais l'adresse du demandeur ; le client refuse tout catalogue tronqué et
// n'utilise une sortie bénévole qu'après MinExitAge (anti-Sybil).
func (h Hosting) relayExitOn() bool { return h.RelayExit == nil || *h.RelayExit }

const (
	defaultDiskMB    = 2048
	defaultUploadKBs = 1024
	hostingEvery     = 3 * time.Minute
	ticketMargin     = 2 * time.Hour // renouveler un ticket avant son expiration
)

func (h Hosting) active() bool         { return h.All || len(h.Sites) > 0 }
func (h Hosting) wants(id string) bool { return h.All || slices.Contains(h.Sites, id) }

func (h *Hosting) normalize() {
	if h.MaxDiskMB <= 0 {
		h.MaxDiskMB = defaultDiskMB
	}
	if h.MaxUploadKBs <= 0 {
		h.MaxUploadKBs = defaultUploadKBs
	}
	if h.RelayKBs <= 0 {
		h.RelayKBs = defaultRelayKBs
	}
	if h.AnonMode != peerclient.ModeMaximal {
		h.AnonMode = peerclient.ModePartage
	}
	h.EntryURL = strings.TrimSpace(h.EntryURL)
	if h.EntryRelay && strings.TrimSpace(h.EntryListen) == "" {
		h.EntryListen = defaultEntryListen
	}
	seen := map[string]bool{}
	var sites []string
	for _, s := range h.Sites {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			sites = append(sites, s)
		}
	}
	sort.Strings(sites)
	h.Sites = sites
}

func (n *Node) hostingPath() string { return filepath.Join(n.cfg.DataDir, "hosting.json") }

func (n *Node) loadHosting() Hosting {
	var h Hosting
	if b, err := os.ReadFile(n.hostingPath()); err == nil && json.Unmarshal(b, &h) == nil {
		h.normalize()
		return h
	}
	if n.cfg.Volunteer {
		h.Sites = n.cfg.HostSites
	}
	h.normalize()
	return h
}

func (n *Node) hostingPrefs() Hosting {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.hosting
}

// SetHosting enregistre le choix du bénévole et l'applique tout de suite.
func (n *Node) SetHosting(h Hosting) error {
	h.normalize()
	b, _ := json.MarshalIndent(h, "", "  ")
	if err := os.WriteFile(n.hostingPath(), b, 0o600); err != nil {
		return err
	}
	n.mu.Lock()
	toMaximal := n.hosting.AnonMode != peerclient.ModeMaximal && h.AnonMode == peerclient.ModeMaximal
	n.hosting = h
	c := n.client
	viaVolunteer, temp := n.entryVol, n.entryTemp
	n.mu.Unlock()
	if c != nil && (viaVolunteer && (h.active() || !h.entryVolunteersOn()) || temp && h.active()) {
		// héberger, mode Maximal ou entrée bénévole refusée : relais officiel,
		// identité permanente (hébergement), reconnexion
		_ = c.Close()
		return nil
	}
	if c != nil {
		if toMaximal {
			// circuit en cours peut-être bâti avec des bénévoles : remplacé
			// tout de suite par un circuit d'officiels
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				_ = c.RenewCircuit(ctx)
			}()
		}
		go n.reconcile(context.Background(), c)
	}
	return nil
}

// loadStore recharge les copies déjà présentes (signature revérifiée).
func (n *Node) loadStore() {
	matches, _ := filepath.Glob(filepath.Join(n.store.Dir, "*.json"))
	for _, m := range matches {
		root := strings.TrimSuffix(filepath.Base(m), ".json")
		if _, err := n.store.Load(root, n.cfg.RootKey); err != nil {
			n.store.Remove(root)
		}
	}
}

// hostingLoop : applique le choix à la connexion puis régulièrement
// (nouvelle version d'un site, ticket à renouveler, choix modifié).
func (n *Node) hostingLoop(ctx context.Context, c *peerclient.Client) {
	t := time.NewTicker(hostingEvery)
	defer t.Stop()
	for {
		n.reconcile(ctx, c)
		select {
		case <-ctx.Done():
			return
		case <-c.Done():
			return
		case <-t.C:
			if _, err := n.refreshCatalog(ctx, c); err != nil {
				n.setErr(err)
			}
		}
	}
}

// reconcile aligne les copies hébergées sur le choix du bénévole et le
// catalogue signé : télécharge ce qui manque (dans la limite de place),
// renouvelle les tickets, et supprime les copies périmées ou non voulues.
func (n *Node) reconcile(ctx context.Context, c *peerclient.Client) {
	n.recMu.Lock()
	defer n.recMu.Unlock()
	cat := n.CachedCatalog()
	if cat == nil {
		return
	}
	h := n.hostingPrefs()
	want := map[string]trust.SiteEntry{}
	for _, e := range cat.Sites {
		if h.wants(e.ID) {
			want[e.Root] = e
		}
	}
	changed := false
	for _, root := range n.store.Roots() {
		if _, ok := want[root]; !ok {
			uctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			_ = c.Unhost(uctx, root)
			cancel()
			n.store.Remove(root)
			changed = true
		}
	}
	valid := map[string]bool{}
	soon := time.Now().Add(ticketMargin)
	for _, t := range c.Tickets() {
		if t.Valid(soon) {
			valid[t.Root] = true
		}
	}
	entries := make([]trust.SiteEntry, 0, len(want))
	for _, e := range want {
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	for _, e := range entries {
		if valid[e.Root] && n.store.Manifest(e.Root) != nil {
			continue
		}
		if n.store.Manifest(e.Root) == nil && n.store.Size()+e.Size > h.MaxDiskMB<<20 {
			n.setErr(fmt.Errorf("bénévolat %s : place insuffisante (limite %d Mo)", e.ID, h.MaxDiskMB))
			continue
		}
		hctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		_, err := c.Host(hctx, e.ID)
		cancel()
		if err != nil {
			n.setErr(fmt.Errorf("bénévolat %s: %w", e.ID, err))
			continue
		}
		changed = true
	}
	if changed {
		n.saveTickets(c.Tickets())
	}
}

// --- relais ---------------------------------------------------------------

func (n *Node) relaysPath() string { return filepath.Join(n.cfg.DataDir, "relays.json") }

// relayCandidates : relais choisi par l'utilisateur, sinon les relais de la
// liste signée dans un ordre aléatoire (les utilisateurs se répartissent entre
// les relais de la fédération), puis les relais par défaut.
func (n *Node) relayCandidates() []string {
	var learned []string
	if b, err := os.ReadFile(n.relaysPath()); err == nil {
		_ = json.Unmarshal(b, &learned)
	}
	securerand.R.Shuffle(len(learned), func(i, j int) { learned[i], learned[j] = learned[j], learned[i] })
	first := []string{}
	if n.cfg.RelayURL != "" && n.cfg.RelayURL != DefaultRelay {
		first = append(first, n.cfg.RelayURL)
	}
	var out []string
	for _, u := range append(append(first, learned...), DefaultRelays...) {
		u, _, _ = strings.Cut(u, "#")
		if validRelay(u) && !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

// relayKeys : relais de la liste signée avec leur clé (pour bâtir des circuits) ;
// avant la première liste reçue : les relais par défaut intégrés à l'app (sauf
// relais choisi explicitement, par exemple un banc de test local).
func (n *Node) relayKeys() []peerclient.RelayKey {
	var learned []string
	if b, err := os.ReadFile(n.relaysPath()); err == nil {
		_ = json.Unmarshal(b, &learned)
	}
	if len(learned) == 0 && (n.cfg.RelayURL == "" || n.cfg.RelayURL == DefaultRelay) {
		learned = DefaultRelays // seulement pour l'app réglée sur les relais par défaut
	}
	var out []peerclient.RelayKey
	for _, e := range learned {
		u, frag, ok := strings.Cut(e, "#")
		if !ok || !strings.HasPrefix(frag, "k=") {
			continue
		}
		k, err := trust.ParsePublicKey(strings.TrimPrefix(frag, "k="))
		if err != nil {
			continue
		}
		out = append(out, peerclient.RelayKey{URL: u, Key: k})
	}
	return out
}

// entryKey : clé du relais d'URL url, si la liste signée la donne.
func entryKey(url string, relays []peerclient.RelayKey) []byte {
	for _, r := range relays {
		if r.URL == url {
			return r.Key
		}
	}
	return nil
}

func validRelay(u string) bool {
	return strings.HasPrefix(u, "wss://") || strings.HasPrefix(u, "ws://127.0.0.1") || strings.HasPrefix(u, "ws://localhost")
}

// learnRelaysRetry : la liste peut être momentanément indisponible (relais qui
// rejoint juste son amont) : on réessaie quelques fois.
func (n *Node) learnRelaysRetry(ctx context.Context, c *peerclient.Client) {
	for i := 0; i < 10; i++ {
		if n.learnRelays(ctx, c) {
			n.upgradeToAnonymous(c)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-c.Done():
			return
		case <-time.After(time.Duration(i+1) * time.Second):
		}
	}
}

// upgradeToAnonymous : si la liste apprise rend l'anonymat possible alors que
// la connexion actuelle ne l'est pas, on se reconnecte (cette fois par un circuit).
func (n *Node) upgradeToAnonymous(c *peerclient.Client) {
	if n.cfg.NoAnonymity || c.Anonymous() {
		return
	}
	n.mu.Lock()
	url := n.relay
	n.mu.Unlock()
	keys := n.relayKeys()
	if peerclient.AnonymityPossible(entryKey(url, keys), keys) {
		_ = c.Close()
	}
}

// keyedRelays : entrées utilisables de la liste racine (« url#k=clé » : la
// clé sert aux circuits anonymes). Toute entrée doit épingler la clé du
// relais : sans elle, elle est ignorée. Relais caché (« hidden:nom#k=clé ») :
// jamais contacté, seulement utilisé dans les circuits.
func keyedRelays(entries []string) []string {
	var urls []string
	for _, u := range entries {
		base, _, _ := strings.Cut(u, "#")
		_, keyed := trust.RelayEntryKey(u)
		usable := keyed && (validRelay(base) || strings.HasPrefix(base, "hidden:"))
		if usable && len(urls) < 16 && !slices.Contains(urls, u) {
			urls = append(urls, u)
		}
	}
	return urls
}

// learnRelays retient les relais officiels : uniquement la liste signée par la
// clé racine (catalogue), jamais celle du serveur (hosts.json). Un serveur
// piraté ne peut donc pas glisser de relais espions dans les circuits.
func (n *Node) learnRelays(ctx context.Context, c *peerclient.Client) bool {
	hctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cat, err := c.Catalog(hctx)
	if err != nil {
		return false
	}
	if cat.Relays != nil { // sans liste dans ce catalogue : on garde la dernière connue
		b, _ := json.Marshal(keyedRelays(cat.Relays.Relays))
		_ = os.WriteFile(n.relaysPath(), b, 0o600)
	}
	n.learnEntries(ctx, c, cat)
	return true
}
