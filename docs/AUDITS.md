# Audits de sécurité

*Historique des audits du client T2C Phantom, des failles trouvées et de leur correction. Modèle de menace : [MODELE-MENACE.md](MODELE-MENACE.md).*

Les audits listés ici sont **internes** : réalisés par l'association, avec des outils d'analyse automatisée et d'intelligence artificielle. **Aucun audit externe indépendant n'a encore eu lieu.** Si tu fais une revue du code, tes résultats sont les bienvenus (voir [SECURITY.md](../SECURITY.md)).

| Date | Portée | Méthode | Résultat | Corrigé dans |
|---|---|---|---|---|
| 30/12/2026 | client (circuits, proxy local, confiance, tableau de bord, outils en ligne de commande) | revue assistée par IA, composant par composant, puis tests de bout en bout et pentest local | 24 failles : 1 haute, 11 moyennes, 12 faibles | v2.8.0, détail : [securite/v2.8.0.md](securite/v2.8.0.md) |
| 20/11/2026 | client | revue interne | correctifs appliqués | commit 1c2cf01 |
| 19/07/2026 | client (première version) | revue interne « red team » | correctifs appliqués | commit 3e1fdde |

## Contrôles automatiques à chaque modification

- Tests unitaires, tests de bout en bout (client, relais et serveur réels), détection de concurrence (`-race`).
- Fuzzing des analyseurs (trames, catalogue, signatures).
- Pentest local : faux clients, publications forgées, sondes depuis une page web, attaque du relais.
- Analyse statique et dépendances : CodeQL, semgrep, govulncheck, OSV-Scanner, gitleaks, OpenSSF Scorecard.
