# Signatures post-quantiques (hybrides)

Un ordinateur quantique suffisamment puissant pourrait un jour forger des
signatures Ed25519. T2C Phantom prépare cette transition en **signant les
documents de confiance deux fois** : Ed25519 (comme aujourd'hui) **et**
ML-DSA-87 (FIPS 204, standard post-quantique du NIST). Une signature hybride
n'est valable que si **les deux** sont valables : casser un seul des deux
algorithmes ne suffit pas.

## Ce qui est hybride

Côté vérification (applications et relais), dans `pkg/trust` :

| Document | Champ ajouté | Signé par |
|---|---|---|
| Catalogue, liste des relais, avis de version | `sig_pq` | racine |
| Consignes réseau, release du relais, manifestes, `hosts.json` | `sig_pq` | racine ou clé déléguée |
| Têtes de site | `sig_pq` | clé déléguée `site:<id>` |
| Délégations | `pq_key` (clé ML-DSA du service) + `sig_pq` | racine |

- Les deux signatures portent sur **les mêmes octets** (contexte ML-DSA
  `t2c/hybrid/ed25519+mldsa87/v1`). Seule exception : la signature ML-DSA d'une
  délégation couvre aussi `pq_key`.
- Les nouveaux champs sont optionnels : **les anciennes applications les
  ignorent** et continuent de vérifier la signature Ed25519, qui ne change pas.
- **Les tickets restent Ed25519 seul** : ils voyagent dans l'en-tête des trames
  (16 Kio au plus), où plusieurs tickets hybrides ne tiendraient pas. Une
  délégation hybride ne peut donc pas porter la portée `ticket` : séparer la
  délégation du serveur en deux (`hosts` hybride, `ticket` classique).
- Taille : environ 9,3 Ko de plus par document signé par la racine, environ
  24 Ko par document délégué avec clé ML-DSA de service. Un catalogue complet
  (40 sites, 4 têtes de site, relais, consignes, versions, release) fait environ
  190 Ko, sous la limite d'une trame (`wire.MaxPayload`, 260 Kio). **Au-delà
  d'environ 7 têtes de site déléguées hybrides, le catalogue ne tient plus** :
  à surveiller avant d'ajouter des têtes.

## Déploiement progressif

1. **Aujourd'hui** (`RootPQPubKeyHex` vide) : comportement inchangé, `sig_pq`
   est ignoré.
2. **Clé ML-DSA racine intégrée** (`RootPQPubKeyHex` renseigné) : un document
   qui porte `sig_pq` **doit** la voir vérifiée (une mauvaise signature ML-DSA
   = document refusé, aucun repli sur Ed25519 seul). Un document encore
   classique reste accepté.
3. **`RequirePQ = true`** (plus tard) : tout document sans signature ML-DSA
   valable est refusé.

Tant que `RequirePQ` est faux, quelqu'un capable de forger Ed25519 pourrait
retirer `sig_pq` et présenter un document classique (attaque par
déclassement). C'est le prix d'une transition sans coupure ; l'étape 3 ferme
cette porte une fois tout le réseau re-signé.

## Ce que l'association doit faire

1. **Générer la clé ML-DSA racine hors ligne**, sur le poste de cérémonie de
   la racine (jamais sur un serveur) :

   ```bash
   go run ./scripts/pqkeygen -out racine-pq.key
   ```

   La clé privée est écrite en 0600 ; seule la clé publique (5184 caractères
   hex) est affichée. Garder une copie de sauvegarde chiffrée de la clé privée.
2. **Re-signer les documents avec `t2c-serv`** : après la signature Ed25519
   habituelle, appeler `SignPQ(cléML-DSA)` sur chaque document (catalogue,
   relais, versions, consignes, release, manifestes, `hosts.json`, têtes de
   site), et créer les délégations avec `trust.NewHybridDelegation`
   (avec la clé ML-DSA du service si celui-ci doit signer en hybride).
   `trust.LoadPQPrivateKey` relit la clé générée à l'étape 1.
3. **Intégrer la clé publique aux releases** (applications et relais) :
   `-ldflags "-X t2c/pkg/trust.RootPQPubKeyHex=<hex>"` (par exemple une variable
   `T2C_ROOT_PQ_PUBKEY` du dépôt, à côté de `T2C_ROOT_PUBKEY`, dans
   `.github/workflows/release.yml`). Ne le faire qu'**après** l'étape 2 : une
   signature ML-DSA présente mais fausse serait refusée.
4. **Plus tard, passer `RequirePQ` à vrai**, quand tous les documents servis
   sont hybrides et que les anciennes versions ne sont plus acceptées.

## Ce qui n'a pas besoin de changer

- **AES-256** (chiffrement) : l'algorithme de Grover ne fait que diviser la
  sécurité par deux ; 256 bits en laissent 128, ce qui reste hors de portée.
- **SHA-256** (empreintes des morceaux, manifestes) : même raisonnement, la
  résistance aux préimages reste suffisante.

Seules les signatures (et les échanges de clés, traités séparément) reposent
sur des problèmes que l'algorithme de Shor casse.
