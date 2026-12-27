# Politique de sécurité

## Architecture de sécurité

- **Coffre de secrets chiffré (`AES-256-GCM`)** : les clés SSH et les jetons Proxmox sont chiffrés au repos dans SQLite avec `MASTER_KEY`.
- **Bastion SSH web zéro confiance** : les clés privées SSH sont déchiffrées strictement en mémoire côté serveur et ne sont jamais envoyées au navigateur.
- **Connexion sortante des agents (`mTLS` / `WSS`)** : les agents Docker/Swarm distants se connectent en sortie avec des jetons d’enrôlement hachés (`SHA-256`) et des certificats clients optionnels.
- **Tests de régression en bac à sable** : les tests automatisés des conteneurs montent les volumes en mode `:ro`.

## Audit API

Le rapport [`docs/API-AUDIT.md`](docs/API-AUDIT.md) recense les routes, les
contrôles d’accès, les constats et le plan de remédiation.

## Signaler une vulnérabilité

Utilisez de préférence **GitHub Private Vulnerability Reporting**, dans **Security → Advisories**, plutôt que d’ouvrir une issue publique.

## Avis de dépendances

Homelab Guard importe la bibliothèque **cliente** Docker (`github.com/docker/docker`), mais n’exécute jamais de démon Docker. Les avis Dependabot qui ne concernent que les points de terminaison du démon — gestion des archives `docker cp`, validation des privilèges des anciens plugins — ne sont donc pas exploitables dans cette application. Ils sont écartés avec la justification « non utilisé » et la dépendance sera mise à jour dès qu’une version corrigée du module Go sera publiée.
