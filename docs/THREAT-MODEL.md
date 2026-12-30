# T2C Phantom threat model

*Version française : [MODELE-MENACE.md](MODELE-MENACE.md).*

This document states against whom T2C Phantom protects you, against whom it does not protect you, and what each link in the network can see. It describes the current code, not goals. If you find a discrepancy between this document and the code, that is a vulnerability: report it (see [SECURITY.md](../SECURITY.md)).

**In one sentence:** T2C Phantom hides from a site, your access provider, and the local network what you browse on the `.t2c` network, and ensures that the received content is indeed signed by its author. It **does not protect** against an adversary capable of observing both the entry and exit of your circuits simultaneously, which remains within reach of a State or the association itself as long as the network has few relays.

## 1. What T2C Phantom Protects

| Protected Asset | How |
|---|---|
| **Link between your IP address and what you browse** | Onion routing circuit with at least 3 relays: the entry sees your IP but not the request, the exit sees the request but not your IP. X25519 key exchange per hop, combined with ML-KEM-1024 (post-quantum) when supported by the relay. |
| **Integrity of sites, courses and updates** | Everything is signed: the catalog by the root key (Ed25519; the double post-quantum signature ML-DSA-87 is implemented but not yet activated in published versions, see [POST-QUANTIQUE.md](POST-QUANTIQUE.md)), sites by a dedicated key per site, delegated from the root. Modified content is rejected. |
| **Confidentiality of exchanges between members** | End-to-end Noise IK (X25519, ChaCha20-Poly1305, BLAKE2s). Relays only forward encrypted messages. |
| **Rollback protection** | The client remembers the last seen version of the catalog, network directives and site heads, and rejects older versions. |
| **Your presence vis-à-vis websites** | Requests from another site to the local proxy, PAC file, dashboard or `.t2c` sites are cut without response: a webpage cannot know if you use T2C Phantom. |

## 2. Adversaries

| Adversary | What it can do | What it cannot do |
|---|---|---|
| **Website you visit** (classic Internet) | Nothing specific to T2C Phantom. | Detect T2C Phantom, read its counters or control the dashboard (per-launch secret token, Host/Origin control). |
| **Access provider, public Wi-Fi, school network** | See that you connect to a T2C relay (HTTPS on port 443); cut the connection. | See `.t2c` sites requested or content; modify anything (everything is encrypted and signed). |
| **Malicious entry relay** | See your IP address and volume of traffic; cut or slow down. | Know what you request; choose the middle or exit of your circuit (the volunteer directory comes from the official exit, signed by a different official than the entry). |
| **Malicious exit relay** | See requests made on the `.t2c` network, associated with a disposable pseudonym renewed regularly. | Know your IP or permanent identity; serve false content (signatures). |
| **Volunteer hosting sites** | Send false chunks, immediately rejected (they are then excluded). | Modify a site; know who requested it. |
| **Origin server** (private, managed by the association) | Stop serving; negatively rate volunteers. | Sign a site, course or list of relays (it does not have the root key); see your IP or what you browse. |
| **Another account on the same computer** | See that T2C Phantom is running. | Use the dashboard API without the launch token. |

## 3. What T2C Phantom Does NOT Protect

These limitations are known and accepted. They are not bugs.

1. **Entry/exit correlation.** An adversary observing both the entry relay and exit relay of a single circuit can link your IP to your requests by traffic analysis (moments, volumes). Today, the network has only 2 official relays, plus volunteers. **The association, a host shared by official relays or a State may therefore be in a position to do so.** Tor has the same fundamental issue, but with around 7,000 relays operated by independent operators.
2. **Small user base.** With few users, each is easier to distinguish. Anonymity strengthens with network size.
3. **Centralized trust.** A single root key, held by the association, signs the catalog and delegates all other keys. If stolen, it can sign a false catalog or update. It is kept offline. It cannot be revoked without publishing new applications. Site, service and relay keys, however, are revocable.
4. **Compromised machine.** Malware installed on your computer sees everything you see. No network tool protects against this.
5. **Classic Internet.** T2C Phantom only protects the `.t2c` network. Regular sites go through your normal connection, without anonymity.
6. **First launch.** A fresh installation does not yet know a revocation list: the first catalog received is not compared to a previous list (it remains verified by the root signature).
7. **Availability.** Any relay can cut or slow down the service. The origin server and official relays remain single points of failure for catalog updates.

## 4. Who Sees What (Anonymous mode, default)

| | Your IP address | What you browse | Content between members |
|---|---|---|---|
| Entry relay | **yes** | no | no |
| Middle relay | no | no | no |
| Exit relay | no | **yes**, under a disposable pseudonym | no |
| Volunteer hosts | no | only the chunks they provide | — |
| Origin server | no | no | — |

## 5. Network Size and Failure Handling

What the network is **today**, without rounding:

| | T2C Phantom (30/12/2026) | Tor, for comparison |
|---|---|---|
| Official relays (entry, exit, directory) | **2**, managed by the association | around 7,000 relays, independent operators |
| Hidden relays of applications | variable, not published (at most 8 per network) | — |
| Authorities signing the directory | **1** root key | 9 authorities, majority required |
| Public network counter | not yet | metrics.torproject.org |

What happens when a link fails:

| Failure | Effect |
|---|---|
| One official relay | The application uses the other one. Entry and exit then depend on the same operator: anonymity against it is weaker while the failure lasts. |
| Both official relays | No new circuits or catalog updates. |
| Origin server | Sites already hosted by volunteers continue to be served; new content no longer arrives. |
| A hidden relay or a volunteer | No visible effect: another one is chosen, a lying volunteer is excluded. |

## 6. Assumptions

- The root key is not compromised.
- The cryptographic primitives used (Ed25519, X25519, ML-KEM-1024, ML-DSA-87, ChaCha20-Poly1305, AES-GCM, BLAKE2s, SHA-256) are secure. They come from the Go standard library, `golang.org/x/crypto`, `flynn/noise` and `filippo.io/mldsa`: no homegrown primitives.
- Your operating system and browser are not compromised.

## 7. Verify for Yourself

- **Client and relay code**: public, AGPL-3.0 license. The origin server is private; the table above does not depend on its honesty, as the client encrypts and verifies everything itself, which can be verified in the public code.
- **Binaries**: `sha256sum -c SHA256SUMS.txt`, then `gh attestation verify <file> -R TUTODECODE-FR/T2C-Phantom`. The attestation proves that the file was produced by the public workflow of this repository, from this commit.
- **Audits**: see [AUDITS.md](AUDITS.md).
