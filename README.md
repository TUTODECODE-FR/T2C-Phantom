<div align="center">

<a href="https://tutodecode.org"><img src="assets/phantom_logo.png" width="112" height="112" alt="T2C Phantom"></a>

<h1>TUTODECODE / T2C Phantom</h1>

<p><strong>Apprendre. Construire. Comprendre.</strong></p>

<p>Client du réseau de pairs pseudonymes de TUTODECODE : sites signés, bénévoles audités. Réseau en test (préversions publiques).</p>

<p>
<a href="https://github.com/TUTODECODE-FR/T2C-Phantom/releases"><img src="https://img.shields.io/github/v/release/TUTODECODE-FR/T2C-Phantom?include_prereleases&style=flat-square&labelColor=000000&color=F5EBDA" alt="Version"></a>
<a href="LICENSE"><img src="https://img.shields.io/badge/licence-AGPL--3.0--or--later-F5EBDA?style=flat-square&labelColor=000000" alt="Licence"></a>
<a href="https://github.com/TUTODECODE-FR/T2C-Phantom/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/TUTODECODE-FR/T2C-Phantom/ci.yml?style=flat-square&labelColor=000000&color=F5EBDA&label=CI" alt="CI"></a>
</p>

<p>
<a href="https://tutodecode.org">tutodecode.org</a> ·
<a href="https://tutodecode.org/projets/t2c-phantom/">Page du projet</a> ·
<a href="https://github.com/TUTODECODE-FR/T2C-Phantom/releases">Téléchargements</a> ·
<a href="SECURITY.md">Sécurité</a>
</p>

</div>

> **État du projet : en test.** Le réseau T2C Phantom est en cours de validation et n'est pas encore ouvert au public.
> Les versions publiées ici servent aux testeurs. La première version publique sera annoncée sur
> [tutodecode.org](https://tutodecode.org/projets/#t2c-phantom) et sur [Mastodon](https://mastodon.social/@TUTODECODE).

<img src="https://raw.githubusercontent.com/TUTODECODE-FR/T2DECODE/main/assets/separator.svg" width="100%" height="4">

## Présentation

T2C Phantom te permet d'ouvrir les sites **`.t2c`** de TUTODECODE (par exemple `https://tutodecode.t2c`) dans ton navigateur habituel. Ces sites ne sont pas servis par un seul serveur : ils sont **copiés et redistribués par des bénévoles**, comme toi, pendant que l'application tourne.

- **Pseudonyme** — tu n'es qu'une clé générée au hasard sur ta machine. Pas de compte, pas d'email.
- **Ton IP mieux protégée** — seul le relais d'entrée (et son hébergeur ou tunnel) la voit ; le serveur, les sorties et les autres pairs ne voient qu'une clé. Voir [qui voit quoi](#qui-voit-quoi).
- **Sites authentiques** — chaque site est signé par TUTODECODE et vérifié morceau par morceau : personne ne peut en modifier un octet en route.
- **Mode anonyme** — dès que le réseau compte plusieurs relais, tes demandes traversent un circuit chiffré en couches : aucun relais ne voit à lui seul ton IP et ce que tu consultes. Cellules de taille fixe, trafic leurre et délais aléatoires rendent l'analyse du trafic plus difficile, sans la rendre impossible.
- **Bénévole en option** — tu choisis les sites que tu acceptes d'héberger ; tes copies sont chiffrées sur ton disque et contrôlées régulièrement.
- **Sites officiels** — `tutodecode.t2c` (portail de tous les sites), `cours.t2c` (cours de TUTODECODE, fichier unique `cours.tdc` signé) et `repo.t2c` (code source, clonable avec `git` sans GitHub).

Voir aussi : **[Vue d'ensemble](docs/VUE-ENSEMBLE.md)** (document de référence) · [Guide complet](docs/GUIDE.md) · [Glossaire](docs/GUIDE.md#16-glossaire) · [Comment ça marche](docs/FONCTIONNEMENT.md) · [Guide d'utilisation](docs/UTILISATION.md) · [Sécurité](SECURITY.md) · [Code signing policy](docs/CODE-SIGNING-POLICY.md)

<img src="https://raw.githubusercontent.com/TUTODECODE-FR/T2DECODE/main/assets/separator.svg" width="100%" height="4">

## Écosystème T2C Phantom

T2C Phantom se compose de **trois dépôts** complémentaires. Ils partagent la même structure de README, pour se repérer d'un dépôt à l'autre sans tout relire.

| Dépôt | Rôle | Visibilité |
|---|---|---|
| **[T2C-Phantom](https://github.com/TUTODECODE-FR/T2C-Phantom)** | Le **client** : application de bureau, proxy local `.t2c`, circuits en oignon | public |
| **[T2C-Phantom-relay](https://github.com/TUTODECODE-FR/T2C-Phantom-relay)** | Le **relais** : entrée dans le réseau, transport des circuits chiffrés, annuaire des bénévoles | public |
| **T2C-Phantom-serv** | L'**origine** : catalogue signé, publication des sites, pilote automatique | privé |

> Le **protocole** est défini dans le dépôt du **client**. Le relais et l'origine se clonent à côté de lui pour compiler.

<img src="https://raw.githubusercontent.com/TUTODECODE-FR/T2DECODE/main/assets/separator.svg" width="100%" height="4">

## Installation

Télécharge la dernière version dans les **[Releases](https://github.com/TUTODECODE-FR/T2C-Phantom/releases)** (aussi publiées sur [GitLab](https://gitlab.com/tutodecode-org/T2C-Phantom/-/releases)) :

| Système | Fichier | Remarque |
|---|---|---|
| macOS (Intel et Apple Silicon) | `T2C-Phantom-macOS-universal.zip` | 1er lancement : clic droit → **Ouvrir** (app pas encore signée par Apple) |
| Windows 10 / 11 | `T2C-Phantom-Windows-amd64.zip` | « Informations complémentaires » → **Exécuter quand même** si SmartScreen s'affiche |
| Linux | `T2C-Phantom-Linux-amd64.tar.gz` | nécessite `libwebkit2gtk-4.1-0` ; `libnss3-tools` pour la configuration automatique |
| Ligne de commande | `t2c-cli-<version>-<système>-<architecture>` (`darwin-arm64`, `darwin-amd64`, `linux-amd64`, `linux-arm64`, `windows-amd64`) | serveurs, scripts, sans interface ([mode d'emploi](docs/GUIDE.md#10-ligne-de-commande)) |

Vérifie le fichier téléchargé avec `SHA256SUMS.txt`, publié avec chaque release, dans le dossier où se trouvent les deux fichiers :

```bash
shasum -a 256 -c SHA256SUMS.txt --ignore-missing     # macOS
sha256sum -c SHA256SUMS.txt --ignore-missing         # Linux
```

```powershell
# Windows (PowerShell) : affiche la ligne correspondante si le fichier est intact
Select-String -Path SHA256SUMS.txt -Pattern (Get-FileHash T2C-Phantom-Windows-amd64.zip -Algorithm SHA256).Hash.ToLower()
```

Le fichier doit être marqué `OK` (ou, sous Windows, la ligne doit s'afficher). Sinon, **ne l'ouvre pas** : retélécharge-le, un téléchargement interrompu suffit à fausser la somme.

### Reconstruire un binaire soi-même (build reproductible)

Les binaires en ligne de commande (`t2c`, `t2c-peer`) sont reproductibles : à partir du même code, n'importe qui obtient exactement les mêmes octets que la release. La CI le vérifie à chaque modification ([reproductible.yml](.github/workflows/reproductible.yml)). Avec la version de Go indiquée dans `go.mod`, dans deux dossiers voisins, sans aucune modification locale :

```bash
TAG=v1.2.3   # la release à vérifier
git clone -b "$TAG" https://github.com/TUTODECODE-FR/T2C-Phantom
git clone https://github.com/TUTODECODE-FR/T2C-Phantom-relay   # commit de main au moment de la release
ROOT=$(grep -m1 'EXPECTED_ROOT:' T2C-Phantom/.github/workflows/release.yml | awk '{print $2}')
cd T2C-Phantom
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
  -ldflags "-s -w -X t2c/pkg/buildinfo.Version=${TAG} -X t2c/pkg/trust.RootPubKeyHex=${ROOT}" \
  -o t2c ./cmd/t2c
```

Compare ensuite avec le binaire publié. `SHA256SUMS.txt` porte sur les archives : vérifie d'abord l'archive (ci-dessus), extrais-la, puis compare les sommes des binaires :

```bash
sha256sum -c SHA256SUMS.txt --ignore-missing          # l'archive est bien celle publiée
tar xzf "t2c-cli-${TAG}-linux-amd64.tar.gz"
sha256sum t2c "t2c-cli-${TAG}-linux-amd64/t2c"        # les deux sommes doivent être identiques
```

À savoir : les binaires macOS et Windows peuvent être signés après la construction (Apple, Azure) et la signature modifie leurs octets ; la comparaison directe vaut pour les binaires Linux (`amd64`, `arm64`). Un dossier modifié (`git status` non vide) ou une autre version de Go donne une somme différente.

## Démarrage

1. **Ouvre T2C Phantom.** Un assistant te guide une seule fois : certificat limité aux `.t2c`, choix du navigateur (Firefox conseillé), proxy, puis connexion au réseau pair à pair.
2. **Ouvre un site du carnet** d'un clic, ou tape son adresse `.t2c`.
3. **Deviens bénévole si tu veux** : choisis les sites que tu acceptes d'héberger ; tes copies sont chiffrées sur ton disque.

> **Le premier chargement d'une page peut prendre quelques secondes : c'est normal.** Les morceaux du site traversent deux relais chiffrés et viennent de bénévoles. Seule la page ouverte est téléchargée, puis gardée en cache ; un gros fichier affiche sa progression dans le navigateur.

Tout le reste de ta navigation ne change pas. À la fermeture de l'application, tes réglages d'origine sont remis. Tout savoir (utilisation, bénévolat, fonctionnement, sécurité, dépannage) : **[Guide complet](docs/GUIDE.md)**.

## Trajet d'une requête

```
Mode normal (un seul relais joignable)
  Navigateur ──PAC (.t2c seulement)──▶ proxy local 127.0.0.1 + certificat local .t2c
      ──TLS──▶ relais (voit : IP, clé, site demandé)
      ──chiffré de bout en bout (Noise)──▶ bénévole (voit : clé)
      └─ repli : serveur d'origine, joint uniquement par le relais (réseau privé)

Mode anonyme (au moins deux relais)
  Navigateur ──▶ proxy local ──TLS──▶ relais d'entrée : officiel, ou ta garde bénévole
      en mode Partagé (voit : IP ; pas le site, cellules chiffrées)
      ──▶ [relais du milieu] ──▶ relais de sortie (voit : site ; pas l'IP, pseudonyme jetable)
      ──chiffré de bout en bout──▶ bénévole (voit : pseudonyme jetable)
  Dans le circuit : cellules de 4 tailles fixes seulement, cellules leurres en continu,
  délai aléatoire à la sortie → ni la taille ni le rythme ne trahissent l'activité.

À chaque étape : chaque morceau reçu est vérifié contre l'empreinte signée par TUTODECODE.
```

<img src="https://raw.githubusercontent.com/TUTODECODE-FR/T2DECODE/main/assets/separator.svg" width="100%" height="4">

## Licence
T2C Phantom (application, daemon et protocole) est un **logiciel libre** sous licence
**GNU Affero General Public License v3 ou ultérieure** (AGPL-3.0-or-later) : voir [`LICENSE`](LICENSE) et [`NOTICE`](NOTICE).
Tu peux l'utiliser, l'étudier, le modifier et le redistribuer ; si tu fais tourner une version modifiée
en service pour d'autres, tu dois publier tes modifications. Les versions jusqu'à la v2.5.0 restent sous leur licence d'origine.

Le relais (`T2C-Phantom-relay`) est sous la même licence. Le serveur origine de l'association reste privé.

**Libre, mais pas usurpable** : la sécurité ne repose sur aucun secret du code. Les sites, la liste des relais officiels,
les consignes du réseau et les mises à jour sont signés par la clé racine de l'association, qui n'est pas distribuée.
Une version modifiée ne peut ni se faire passer pour le réseau officiel, ni signer à sa place.
Le nom et le logo TUTODECODE ne sont pas couverts par la licence.

<img src="https://raw.githubusercontent.com/TUTODECODE-FR/T2DECODE/main/assets/separator.svg" width="100%" height="4">

## Démarrage rapide (développeurs)

Prérequis : [Go](https://go.dev/dl/) 1.26.11 ou plus récent (version exigée par `go.mod`) ; pour l'application, Wails v2 (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`) et, sous Linux, `sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev`.

```bash
git clone https://github.com/TUTODECODE-FR/T2C-Phantom.git && cd T2C-Phantom
go test ./...                                   # tests du client (protocole, signatures, circuits, stockage)

KEY=985c6d08ed885e08d69611f861595b7d4d6ae7a11a0cfc4c6a7f8267fa2d984f   # clé publique racine de TUTODECODE
go build -ldflags "-X t2c/pkg/trust.RootPubKeyHex=$KEY" -o t2c ./cmd/t2c
go build -ldflags "-X t2c/pkg/trust.RootPubKeyHex=$KEY" -o t2c-peer ./cmd/t2c-peer

export T2C_NO_BROWSER_SETUP=1 T2C_DATA_DIR=./donnees-test   # isole tout dans ./donnees-test
./t2c doctor                                    # diagnostic (relais joignables, port, dossier)
./t2c-peer list                                 # catalogue signé et bénévoles en ligne
./t2c start -proxy 18080 -no-volunteer          # client + proxy local ; laisse-le tourner (Ctrl+C pour arrêter)
```

Dans un **second terminal**, depuis le même dossier :

```bash
curl -x http://127.0.0.1:18080 http://tutodecode.t2c/                                              # HTTP
curl --cacert ./donnees-test/asso-ca/asso-ca.crt -x http://127.0.0.1:18080 https://tutodecode.t2c/  # HTTPS, certificat local
```

Application de bureau :

```bash
cd desktop && wails dev                                            # mode développement
wails build -ldflags "-X t2c/pkg/trust.RootPubKeyHex=$KEY"         # résultat dans desktop/build/bin/ (« T2C Phantom.app », T2C-Phantom.exe ou T2C-Phantom)
```

`T2C_NO_BROWSER_SETUP=1` empêche toute modification des réglages de ton système et de tes navigateurs ; `T2C_DATA_DIR` isole l'identité et les données de test. Organisation du code : [ARCHITECTURE.md](ARCHITECTURE.md). Les releases sont construites par GitHub Actions ([release.yml](.github/workflows/release.yml)) puis recopiées sur GitLab, fichiers et sommes de contrôle vérifiés avant la copie.

<img src="https://raw.githubusercontent.com/TUTODECODE-FR/T2DECODE/main/assets/separator.svg" width="100%" height="4">

## FAQ

**Est-ce un VPN ou Tor ?** Non. T2C Phantom ne touche qu'aux sites `.t2c`. Pour le reste de ta navigation, rien ne change.

<a id="qui-voit-quoi"></a>**Qui voit quoi ?** En résumé (tableau complet par acteur : [SECURITY.md](SECURITY.md#qui-voit-quoi-état-actuel-du-réseau)) :

| Acteur | Ton IP | Tes demandes |
|---|---|---|
| Relais d'entrée officiel (VPS chez Aquilenet, relais maison via Tailscale Funnel) et leur hébergeur / tunnel | oui | non en mode anonyme ; oui hors mode anonyme |
| Garde d'entrée bénévole (mode Partagé, activée par défaut, désactivable ; jamais en Maximal) | oui | non |
| Relais bénévole du milieu | non | non |
| Sortie (bénévole en Partagé, association en Maximal) | non | oui, sous un pseudonyme jetable |
| Hébergeurs, serveur d'origine | non | non (seulement les morceaux fournis, à un pseudonyme) |
| sslip.io (DNS du nom du VPS) | l'adresse de ton résolveur DNS | non |
| Cloudflare | prévu devant le VPS, **pas encore en place** | — |

Un adversaire qui observe à la fois l'entrée et la sortie d'un circuit peut relier les deux par le moment et le volume du trafic ; en Maximal, l'association tient les deux bouts. Le contenu échangé entre pairs est chiffré de bout en bout. Détails : [Guide complet](docs/GUIDE.md#8-qui-voit-quoi).

**Et Cloudflare ?** Il est prévu devant le relais principal (le VPS ne verrait plus les adresses IP), mais **n'est pas encore en place** : aujourd'hui, le VPS et son hébergeur voient l'adresse de ceux qui entrent par lui. Une fois en place, Cloudflare verra ton IP et, en mode anonyme, seulement des cellules chiffrées (taille et rythme). Si personne d'autre que toi ne doit connaître ton IP, passe par un VPN ou Tor avant T2C Phantom.

**Un observateur peut-il deviner mon activité en regardant le trafic ?** C'est plus difficile en mode anonyme : toutes les cellules ont l'une de 4 tailles fixes (remplissage aléatoire), des cellules leurres circulent, et le relais de sortie ajoute un délai aléatoire. Pour chaque page, l'application arrondit aussi le nombre de morceaux demandés à 1, 2, 4, 8… en ajoutant de faux morceaux du même site, mélangés aux vrais : le relais d'entrée ne voit qu'une tranche de taille, pas le nombre exact (au plus deux fois plus de données, au premier chargement seulement). Mais un adversaire qui observe à la fois l'entrée et la sortie d'un circuit garde des moyens de corrélation : la diversité des opérateurs de relais reste la meilleure protection.

T2C Phantom ne promet pas un anonymat absolu : son objectif est de **protéger ton adresse IP** et de **garantir l'authenticité des sites**, avec un mode anonyme qui sépare ton adresse (vue à l'entrée) de ce que tu consultes (vu à la sortie). Limites connues (WebRTC, liens vers le web ouvert…) : [SECURITY.md](SECURITY.md).

<a id="ce-que-phantom-ne-protege-pas"></a>**Ce que T2C Phantom ne protège pas :**
- **Le fait que tu utilises T2C Phantom.** Ton fournisseur d'accès voit que tu te connectes à un relais T2C, même s'il ne voit pas ce que tu consultes.
- **Un adversaire qui voit les deux bouts.** Un acteur capable d'observer à la fois l'entrée et la sortie d'un circuit, ou qui contrôle plusieurs relais, peut relier ton IP à tes demandes par le moment et le volume du trafic. Le relais d'entrée peut aussi estimer la taille de ce que tu télécharges, et donc parfois deviner un site connu.
- **Hors mode anonyme**, le relais d'entrée voit ton IP **et** tes demandes. En mode Maximal, l'association tient l'entrée et la sortie.
- **Ton navigateur et ton comportement** : WebRTC, liens et ressources vers le web ouvert, cookies, empreinte du navigateur, identifiants que tu tapes sur un site, fichiers que tu ouvres hors du navigateur.
- **Un ordinateur déjà compromis** (logiciel espion, extension malveillante) : il voit tout avant le chiffrement.
- **L'avenir quantique** : les échanges de clés actuels (X25519) pourraient être déchiffrés plus tard par un ordinateur quantique à partir d'un trafic enregistré aujourd'hui. La migration vers des algorithmes hybrides post-quantiques (ML-KEM, ML-DSA) est en cours.
- **Ce que publie un site** : T2C Phantom garantit qu'un site vient bien de son auteur, pas que son contenu est vrai ou sans danger.

Si ta sécurité physique dépend de ton anonymat, combine T2C Phantom avec Tor ou un système comme Tails, et n'utilise jamais ton identité réelle sur un site `.t2c`.

**Un bénévole peut-il me servir un site piégé ?** Non : chaque morceau est comparé à l'empreinte signée par TUTODECODE ; un morceau modifié est rejeté, le bénévole est banni et signalé.

**Le certificat installé est-il dangereux ?** Il est généré sur ta machine et limité, par des contraintes inscrites dans le certificat, aux noms `.t2c` (ni autre nom, ni adresse IP, ni signature de programme). Un navigateur à jour refuse tout certificat qu'il signerait pour un autre site, même si sa clé était volée ; un logiciel très ancien qui ignore ces contraintes ne serait pas protégé. Sa clé n'est lisible que par ton compte. Pour le retirer : voir le [Guide](docs/GUIDE.md#13-désinstaller).

**C'est lent ?** Un peu, au premier passage, et c'est le prix de l'anonymat : chaque demande traverse deux relais, avec des cellules de taille fixe et de petits délais aléatoires. Depuis la v2.5, l'application ne télécharge que la page ouverte (pas le site entier), garde ce qu'elle a reçu en cache, et envoie les gros fichiers au fil de l'eau. Plus il y a de bénévoles et de relais, plus c'est rapide.

**Hors ligne ?** Les sites déjà ouverts restent consultables depuis le cache ; pour en récupérer de nouveaux, il faut joindre le relais.

<img src="https://raw.githubusercontent.com/TUTODECODE-FR/T2DECODE/main/assets/separator.svg" width="100%" height="4">

## Roadmap

- **v2.0** — pairs pseudonymes, bénévoles audités, sites signés, application multi-OS, configuration automatique des navigateurs.
- **v2.1** — zéro confiance : clé racine hors ligne, serveur sans clé de publication, relais sans secret.
- **v2.2** — assistant de premier lancement, carnet de sites, bénévolat choisi site par site avec copies chiffrées, liste de relais signée.
- **v2.3** — fédération de relais : plusieurs points d'entrée reliés entre eux.
- **v2.4** — mode anonyme : routage en oignon à travers les relais, pseudonyme jetable, échec fermé ; relais cachés (aucune écoute sur Internet) ; protection contre l'analyse de trafic (cellules de taille fixe, trafic leurre, délais aléatoires) ; correctifs issus d'un pentest.
- **v2.5** — sites chargés à la demande (seulement la page ouverte, gros fichiers au fil de l'eau) ; liste des relais signée par la clé racine (un serveur piraté ne peut plus ajouter de relais espion) ; clé racine chiffrée par phrase de passe ; sites officiels `tutodecode.t2c`, `cours.t2c` (`cours.tdc` signé, vérifié aussi par T2DECODE) et `repo.t2c` ; vérification avant envoi (CI locale et pentest sur le poste du développeur).
- **Plus tard** — applications signées (Apple / Windows), mises à jour automatiques.

### Idées pour la suite

- **Relais bénévoles derrière Cloudflare** : un bénévole fait tourner un relais avec un tunnel Cloudflare fourni par l'association (jeton révocable). Son adresse IP n'est jamais publiée, et l'association reste seule à décider qui devient relais (liste signée).
- **Cloudflare devant le relais principal** : le VPS ne voit plus les adresses IP des utilisateurs.
- **Releases signées** par la clé racine, vérifiables depuis `tutodecode.t2c`.
- **Mode « relais bénévole » dans l'application**, activable en un clic.
- **Mises à jour de sites par différence** : ne renvoyer aux bénévoles que les morceaux qui ont changé.
- **Recherche dans les sites** et **favoris hors ligne** dans le carnet.

<img src="https://raw.githubusercontent.com/TUTODECODE-FR/T2DECODE/main/assets/separator.svg" width="100%" height="4">

## Soutenir le projet

### La meilleure aide : activer le bénévolat

Si tu le souhaites, active **Bénévolat** dans l'application (interrupteur de la section du même nom). C'est la façon la plus utile de soutenir T2C Phantom : chaque bénévole rend le réseau plus rapide, plus résistant aux pannes et plus difficile à censurer. Avec seulement les relais de l'association, la panne d'un serveur peut suffire à bloquer tout le monde ; avec des centaines de bénévoles, les sites restent disponibles.

**Ce que ça te coûte : rien en argent.** Concrètement :

| Ressource | Par défaut | Réglable |
|---|---|---|
| Espace disque (copies chiffrées des sites que tu acceptes) | 2 Go au plus | oui |
| Envoi vers les autres membres | 1 Mo/s au plus | oui |
| Relais caché (cellules chiffrées des autres) | 128 Ko/s au plus | oui, ou désactivable |
| Électricité, batterie | un peu, seulement quand l'application est ouverte | — |

**Ce que tu ne risques pas** : tu ne sers que du contenu **signé par TUTODECODE**, jamais du web ouvert ; une copie modifiée n'est jamais servie ; les autres membres ne voient qu'une clé pseudonyme. Les relais officiels de l'association, eux, voient ton adresse IP, comme pour toute connexion. Si tu deviens aussi sortie de circuit, tu transmets des demandes de pages `.t2c` sous un pseudonyme jetable, sans jamais connaître l'adresse de celui qui demande.

**Ce que ça apporte** : tu permets à quelqu'un, peut-être dans une école sans moyens ou dans un pays où l'accès au savoir est surveillé, d'apprendre l'informatique sans être pisté. C'est l'esprit du projet : un réseau qui tient grâce à ceux qui l'utilisent, pas grâce au portefeuille d'un seul.

Tu peux l'arrêter à tout moment : tes copies sont alors supprimées.

### Soutenir l'association

T2C-Phantom et T2DECODE sont développés de manière indépendante et à but non lucratif. Si vous appréciez notre démarche d'éducation souveraine et sans traçage, vous pouvez soutenir notre association loi 1901 :

[![Soutenir TUTODECODE sur Liberapay](https://liberapay.com/assets/widgets/donate.svg)](https://liberapay.com/tutodecode/donate)

### Indicateurs de l'Association sur LiberaPay

<div align="center">
  <a href="https://liberapay.com/tutodecode/donate">
    <img alt="Reçoit sur Liberapay" src="https://img.shields.io/liberapay/receives/tutodecode.svg?logo=liberapay">
  </a>
  <a href="https://liberapay.com/tutodecode/donate">
    <img alt="Patrons sur Liberapay" src="https://img.shields.io/liberapay/patrons/tutodecode.svg?logo=liberapay">
  </a>
  <a href="https://liberapay.com/tutodecode/donate">
    <img alt="Objectif sur Liberapay" src="https://img.shields.io/liberapay/goal/tutodecode.svg?logo=liberapay">
  </a>
</div>

### Liens Liberapay
*   [Profil Principal](https://liberapay.com/tutodecode/)
*   [Faire un don direct](https://liberapay.com/tutodecode/donate)
*   [Widget d'encaissements](https://liberapay.com/tutodecode/receiving)
*   [Widget de dons](https://liberapay.com/tutodecode/giving)

<img src="https://raw.githubusercontent.com/TUTODECODE-FR/T2DECODE/main/assets/separator.svg" width="100%" height="4">

## Association TUTODECODE — mentions légales

Le projet T2DECODE est développé et soutenu par l'**Association TUTODECODE**, structure relevant de l'Économie Sociale et Solidaire (ESS).  
Notre mission est de démocratiser la maîtrise des infrastructures informatiques et de la cybersécurité en fournissant des outils souverains et respectueux de la vie privée.

- **Éditeur** : Association Loi 1901 TUTO DECODE
- **Directeur de Publication** : Maxime MARTIN CIVET
- **SIREN** : 102 763 133
- **Site Web Officiel** : [https://tutodecode.org](https://tutodecode.org)
- **Preuve Légale** : [Annonce de création parue au JOAFE](https://www.journal-officiel.gouv.fr/pages/associations-detail-annonce/?q.id=id:202600110336)
- **Engagement de Confidentialité** : [Consulter notre Politique RGPD](RGPD.md)

---

<div align="center">
<sub>
© 2026 Association TUTODECODE · loi 1901 · SIREN 102 763 133 · RNA W134011896 · Saint-Victoret (13)<br>
Fondée et présidée par Maxime MARTIN CIVET · <a href="https://tutodecode.org">tutodecode.org</a> · <a href="https://github.com/TUTODECODE-FR">GitHub</a><br>
<strong>Apprendre. Construire. Comprendre.</strong>
</sub>
</div>
