# Modèle de menace de T2C Phantom

*English version: [THREAT-MODEL.md](THREAT-MODEL.md).*

Ce document dit contre qui T2C Phantom te protège, contre qui il ne te protège pas, et ce que chaque maillon du réseau peut voir. Il décrit le code actuel, pas des objectifs. Si tu trouves un écart entre ce document et le code, c'est une faille : signale-la (voir [SECURITY.md](../SECURITY.md)).

**En une phrase :** T2C Phantom cache à un site, à ton fournisseur d'accès et au réseau local ce que tu consultes sur le réseau `.t2c`, et garantit que le contenu reçu est bien celui signé par son auteur. Il **ne protège pas** contre un adversaire capable d'observer en même temps l'entrée et la sortie de tes circuits, ce qui reste à la portée d'un État ou de l'association elle-même tant que le réseau compte peu de relais.

## 1. Ce que T2C Phantom protège

| Bien protégé | Comment |
|---|---|
| **Lien entre ton adresse IP et ce que tu consultes** | Circuit en oignon de 3 relais minimum : l'entrée voit ton IP mais pas la demande, la sortie voit la demande mais pas ton IP. Échange de clés X25519 par saut, complété par ML-KEM-1024 (post-quantique) quand le relais le prend en charge. |
| **Intégrité des sites, des cours et des mises à jour** | Tout est signé : le catalogue par la clé racine (Ed25519 ; la double signature post-quantique ML-DSA-87 est implémentée mais pas encore activée dans les versions publiées, voir [POST-QUANTIQUE.md](POST-QUANTIQUE.md)), les sites par une clé propre à chaque site, déléguée par la racine. Un contenu modifié est rejeté. |
| **Confidentialité des échanges entre membres** | Noise IK (X25519, ChaCha20-Poly1305, BLAKE2s) de bout en bout. Les relais ne transmettent que des messages chiffrés. |
| **Retour arrière** | Le client mémorise la dernière version vue du catalogue, des consignes et des têtes de site, et refuse toute version plus ancienne. |
| **Ta présence vis-à-vis des sites web** | Les requêtes venant d'un autre site vers le proxy local, le fichier PAC, le tableau de bord ou les sites `.t2c` sont coupées sans réponse : une page web ne peut pas savoir si tu utilises T2C Phantom. |

## 2. Adversaires

| Adversaire | Ce qu'il peut faire | Ce qu'il ne peut pas faire |
|---|---|---|
| **Site web que tu visites** (Internet classique) | Rien de spécifique à T2C Phantom. | Détecter T2C Phantom, lire ses compteurs ou piloter le tableau de bord (jeton secret par lancement, contrôle Host/Origin). |
| **Fournisseur d'accès, Wi-Fi public, réseau de l'école** | Voir que tu te connectes à un relais T2C (en HTTPS, sur le port 443) ; couper la connexion. | Voir les sites `.t2c` demandés ou le contenu ; modifier quoi que ce soit (tout est chiffré et signé). |
| **Un relais d'entrée malveillant** | Voir ton adresse IP et le volume de ton trafic ; couper ou ralentir. | Savoir ce que tu demandes ; choisir le milieu ou la sortie de ton circuit (l'annuaire des bénévoles vient de la sortie officielle, signé par un officiel différent de l'entrée). |
| **Un relais de sortie malveillant** | Voir les demandes faites sur le réseau `.t2c`, associées à un pseudonyme jetable renouvelé régulièrement. | Connaître ton IP ou ton identité permanente ; servir un faux contenu (signatures). |
| **Un bénévole qui héberge des sites** | Envoyer de faux morceaux, aussitôt rejetés (il est alors exclu). | Modifier un site ; savoir qui le demande. |
| **Le serveur d'origine** (privé, géré par l'association) | Cesser de servir ; mal noter des bénévoles. | Signer un site, un cours ou une liste de relais (il n'a pas la clé racine) ; voir ton IP ou ce que tu consultes. |
| **Un autre compte sur le même ordinateur** | Voir que T2C Phantom tourne. | Utiliser l'API du tableau de bord sans le jeton du lancement. |

## 3. Ce que T2C Phantom ne protège PAS

Ces limites sont connues et assumées. Elles ne sont pas des bugs.

1. **Corrélation entrée/sortie.** Un adversaire qui observe à la fois le relais d'entrée et le relais de sortie d'un même circuit peut relier ton IP à tes demandes par analyse du trafic (moments, volumes). Aujourd'hui, le réseau ne compte que 2 relais officiels, plus des bénévoles. **L'association, un hébergeur commun aux relais officiels ou un État peut donc être en position de le faire.** Tor a le même problème de fond, mais avec environ 7 000 relais tenus par des opérateurs indépendants.
2. **Petite foule.** Avec peu d'utilisateurs, chaque utilisateur est plus facile à distinguer. L'anonymat se renforce avec la taille du réseau.
3. **Confiance centralisée.** Une seule clé racine, détenue par l'association, signe le catalogue et délègue toutes les autres clés. Qui la vole peut signer un faux catalogue ou une fausse mise à jour. Elle est conservée hors ligne. Elle ne peut pas être révoquée sans publier de nouvelles applications. Les clés de site, de service et de relais, elles, sont révocables.
4. **Poste compromis.** Un logiciel malveillant installé sur ton ordinateur voit tout ce que tu vois. Aucun outil réseau ne protège contre ça.
5. **Internet classique.** T2C Phantom ne protège que le réseau `.t2c`. Les sites ordinaires passent par ta connexion normale, sans anonymat.
6. **Premier lancement.** Une installation neuve ne connaît pas encore de liste de révocation : le tout premier catalogue reçu n'est pas comparé à une liste précédente (il reste vérifié par la signature racine).
7. **Disponibilité.** Tout relais peut couper ou ralentir le service. Le serveur d'origine et les relais officiels restent des points uniques de panne pour les mises à jour du catalogue.

## 4. Qui voit quoi (mode anonyme, par défaut)

| | Ton adresse IP | Ce que tu consultes | Contenu entre membres |
|---|---|---|---|
| Relais d'entrée | **oui** | non | non |
| Relais du milieu | non | non | non |
| Relais de sortie | non | **oui**, sous un pseudonyme jetable | non |
| Bénévoles hébergeurs | non | seulement les morceaux qu'ils fournissent | — |
| Serveur d'origine | non | non | — |

## 5. Taille du réseau et tenue en cas de panne

Ce que le réseau est **aujourd'hui**, sans arrondi :

| | T2C Phantom (30/12/2026) | Tor, pour comparer |
|---|---|---|
| Relais officiels (entrée, sortie, annuaire) | **2**, gérés par l'association | environ 7 000 relais, opérateurs indépendants |
| Relais cachés des applications | variable, non publié (au plus 8 par réseau) | — |
| Autorités qui signent l'annuaire | **1** clé racine | 9 autorités, majorité requise |
| Compteur public du réseau | pas encore | metrics.torproject.org |

Ce qui se passe quand un maillon tombe :

| Panne | Effet |
|---|---|
| Un relais officiel | L'application passe par l'autre. Entrée et sortie dépendent alors du même opérateur : l'anonymat face à lui est plus faible tant que la panne dure. |
| Les deux relais officiels | Plus de nouveaux circuits ni de mises à jour du catalogue. |
| Le serveur d'origine | Les sites déjà hébergés par des bénévoles restent servis ; les nouveautés n'arrivent plus. |
| Un relais caché ou un bénévole | Aucun effet visible : un autre est choisi, un bénévole qui ment est exclu. |

## 6. Hypothèses

- La clé racine n'est pas compromise.
- Les primitives cryptographiques utilisées (Ed25519, X25519, ML-KEM-1024, ML-DSA-87, ChaCha20-Poly1305, AES-GCM, BLAKE2s, SHA-256) sont sûres. Elles viennent de la bibliothèque standard de Go, de `golang.org/x/crypto`, de `flynn/noise` et de `filippo.io/mldsa` : aucune primitive maison.
- Ton système d'exploitation et ton navigateur ne sont pas compromis.

## 7. Vérifier par toi-même

- **Code du client et du relais** : public, licence AGPL-3.0. Le serveur d'origine est privé ; le tableau ci-dessus ne dépend pas de son honnêteté, car le client chiffre et vérifie tout lui-même, ce qui se vérifie dans le code public.
- **Binaires** : `sha256sum -c SHA256SUMS.txt`, puis `gh attestation verify <fichier> -R TUTODECODE-FR/T2C-Phantom`. L'attestation prouve que le fichier a été produit par le workflow public de ce dépôt, à partir de ce commit.
- **Audits** : voir [AUDITS.md](AUDITS.md).
