# Conception — clé jetable à l'entrée

État : phase 1 codée le 2026-12-16 (node.go, boucle de connexion ; test e2e TestEntreeJetable dans T2C-Phantom-serv), non publiée.

## Objectif

Un membre qui ne fait que naviguer ne présente plus sa clé permanente au relais
d'entrée officiel : une clé neuve à chaque connexion. Le relais d'entrée ne peut
plus relier entre elles les connexions d'un même membre par sa clé (aujourd'hui
il voit, à chaque connexion, la même clé et l'adresse IP de connexion).

## Ce qui existe déjà

| Élément | Où | Constat |
|---|---|---|
| Hello d'entrée | `pkg/peerclient/client.go:218-224` | envoie `Pub`, preuve de travail, clé Noise, signature du défi |
| Identité permanente | `pkg/node/node.go:228` | `id, store := n.id, n.store` pour toute entrée officielle |
| Clé jetable d'entrée | `pkg/node/entry.go:289-294`, `node.go:234-241` | `peerid.New(MintBits)` neuve par connexion, **seulement** pour une garde bénévole |
| Condition « peut entrer sans identité » | `entry.go:135-141` | pas d'hébergement actif, anonymat actif |
| Pseudonyme de sortie | `pkg/peerclient/circuit.go:530-538` | `peerid.New(0)` par circuit, renouvelé toutes les 10 min |
| Sauts du circuit | `pkg/onion/onion.go:1-40` | poignée de main type ntor : clé éphémère X25519 du client, seul le relais est authentifié ; **aucune clé du membre** |
| Relais caché | `pkg/node/hiddenrelay.go:179-197` | clé distincte (`relay-identity.json`) |

La clé permanente n'apparaît donc qu'à **l'entrée** et dans les rôles qui ont besoin
d'une réputation : hébergement (tickets, annonce, audits, score à l'origine,
bannissement dans `hosts.json`) et signalements (désactivés en mode anonyme,
`client.go:559-561`).

## Changement proposé (phase 1)

Dans la boucle de connexion (`node.go:226-250`), pour une entrée **officielle** :
si `!n.cfg.NoAnonymity && !hostingPrefs().active()` et que l'anonymat est possible,
utiliser `n.entryIdentity()` et `store = nil`, exactement comme pour une garde
bénévole. Sinon (le membre héberge, ou anonymat désactivé), rien ne change.

Conséquences à traiter :
- `onConnect` (`node.go:314-323`) appelle `Announce` et `hostingLoop` : avec une
  identité jetable et sans `Store`, l'annonce est vide (chemin déjà emprunté par
  l'entrée bénévole) ; à confirmer par un test.
- Si le membre active l'hébergement pendant une connexion jetable : reconnexion
  avec l'identité permanente (la boucle relit `hostingPrefs` à chaque connexion).
- L'ID permanent reste affiché localement (`node.go:205`, `:560`) : sans effet réseau.

## Qui voit quoi

| Acteur | Avant | Après (membre qui navigue) |
|---|---|---|
| Relais d'entrée officiel | IP + **même clé** à chaque connexion | IP + clé différente à chaque connexion |
| Relais du milieu | rien d'identifiant | inchangé |
| Sortie | pseudonyme jetable | inchangé |
| Origine | rien (navigation) | inchangé |
| Hébergeur | clé permanente + IP vues par le relais | **inchangé en phase 1** |

Limite : sans Cloudflare, le relais d'entrée voit toujours l'adresse IP, qui suffit
souvent à relier des connexions. Le gain est complet une fois l'entrée derrière
Cloudflare (domaine `t2cphantom.eu.org`).

## Abus

- Preuve de travail : chaque identité jetable coûte `DefaultMintBits` = 22 bits
  (`peerid.go:24-25`). Mesuré le 2026-12-16 sur le CT 107 (8 cœurs, un seul utilisé) :
  `peerid.New(22)` ≈ 0,24 s en moyenne sur 10 essais (tirage aléatoire : la durée
  varie d'un essai à l'autre). Les connexions durent longtemps : coût payé rarement
  par un membre honnête, et tout aussi faible pour un attaquant (≈ 4 identités/s/cœur).
- Bannissement : le relais bannit par clé (`broker.go:334-361`, `session.go:37-48`,
  15 min). Contre un simple lecteur, ce bannissement est **déjà** contournable
  aujourd'hui (une nouvelle identité ne coûte qu'une preuve de travail) : la phase 1
  n'affaiblit rien. Ce qui protège réellement : preuve de travail, seaux de débit
  par session, 8 circuits par session, `MaxPeers`, `MaxPending`.
- Hébergeurs : bannissement par clé permanente inchangé (`hosts.json`).

## Jetons anonymes (phase 2) : pas maintenant

Des jetons signés à l'aveugle (type Privacy Pass) permettraient de bannir une clé
permanente sans pouvoir suivre ses connexions. Ils n'ont d'intérêt que si la clé
permanente d'un lecteur a de la valeur (réputation, droits) ; aujourd'hui elle n'en
a pas, donc la phase 2 est reportée.

## Phase 1b (plus tard)

Séparer hébergement et navigation chez un hébergeur : deux connexions, la clé
permanente seulement sur celle d'hébergement. Utile surtout derrière Cloudflare
(sinon la même IP relie les deux).

## Tests prévus

- `pkg/node` : entrée officielle sans hébergement → identité différente à chaque
  connexion, jamais `n.id` ; avec hébergement actif → `n.id` ; anonymat désactivé → `n.id`.
- Banc e2e (`T2C-Phantom-serv/internal/e2e`) : deux connexions d'un lecteur → deux
  ID distincts côté relais ; catalogue et site servis ; un hébergeur garde son ID,
  ses tickets et ses audits ; un hébergeur banni reste refusé.
- Mesure du temps de `peerid.New(22)` sur une machine lente (téléphone, vieux portable).
