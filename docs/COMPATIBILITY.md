# Matrice de compatibilité

Cette matrice distingue trois états :

| État | Signification |
|---|---|
| **Testé** | Validé sur une machine ou une CI réelle, avec la version indiquée. |
| **Supporté** | Fait partie du périmètre annoncé, mais pas nécessairement revalidé récemment. |
| **Non testé** | Aucune garantie ; peut fonctionner, mais n'est pas un engagement de support. |

Une compatibilité **supportée** n'est pas une validation. Une version **testée**
n'est pas une garantie pour toutes les configurations.

**Version de Guard déployée :** serveur `0.13.22`, agents `0.13.11` (tous les nœuds)
**Version en préparation (main) :** `0.13.22`
**Version publiée sur Test/latest :** `0.9.70`
**Dernière mise à jour :** `2026-12-31`

## Matrice

| Composant | Version / portée | Statut | Notes |
|---|---|---|---|
| **Homelab Guard** | `0.13.22` | **Déployé (serveur)** | Sélection du proxy NPM réellement configuré : un NPM vide sur un autre nœud ne capte plus les arêtes `ingress`. Serveur uniquement. |
| **Homelab Guard** | `0.13.21` | **Déployé (serveur, historique)** | Réponses Markdown dans la console IA, HTML brut non exécuté, images distantes bloquées. Serveur/UI uniquement. |
| **Homelab Guard** | `0.13.20` | **Déployé (serveur, historique)** | `ssh_exec` : ignore le marqueur échoé, attend le vrai code de sortie. Serveur/UI uniquement. |
| **Homelab Guard** | `0.13.19` | **Déployé (serveur, historique)** | `ssh_exec` : ping de synchronisation du shell avant la commande. Serveur/UI uniquement. |
| **Homelab Guard** | `0.13.18` | **Déployé (serveur, historique)** | Correctif `ssh_exec` : commande sur une ligne et synchronisation après `ssh_ready`. Serveur/UI uniquement. |
| **Homelab Guard** | `0.13.17` | **Déployé (serveur, historique)** | Console IA : historique persistant et outil `ssh_exec` via le bastion avec approbation. Serveur/UI uniquement, agents `0.13.11`. |
| **Homelab Guard** | `0.13.16` | **Déployé (serveur, historique)** | Correctifs Code Scanning : erreurs IA génériques, parsing/plafond des événements, permissions CI minimales. Serveur/UI uniquement, agents `0.13.11`. |
| **Homelab Guard** | `0.13.15` | **Déployé (serveur, historique)** | Onglets SSH persistants : changer de système ne ferme plus la session ni l’historique. Serveur/UI uniquement, agents `0.13.11`. |
| **Homelab Guard** | `0.13.14` | **Déployé (serveur, historique)** | Dépendances non bloquantes, glyphes Nerd Font dans le terminal. Serveur/UI uniquement, agents `0.13.11`. |
| **Homelab Guard** | `0.13.13` | **Déployé (serveur, historique)** | Disponibilité dérivée des dépendances, rafraîchissement 10 s et invalidation sur événements. Serveur/UI uniquement, agents `0.13.11`. |
| **Homelab Guard** | `0.13.12` | **Déployé (serveur, historique)** | Liens raccordés au côté le plus proche, lasso direct, grille et aimant. Serveur/UI uniquement, agents `0.13.11`. |
| **Homelab Guard** | `0.13.11` | **Déployé (serveur + agents, historique)** | Agents alignés sur l’extraction `env` de la 0.13.10 ; serveur réembarquant les binaires amd64/arm64. Protocole `1.0` inchangé. |
| **Homelab Guard** | `0.13.10` | **Déployé (serveur, historique)** | Inférence `env` resserrée, résolution par stack, fusion des arêtes réciproques en double flèche. Serveur/UI uniquement, agents `0.13.4`. |
| **Homelab Guard** | `0.13.9` | **Déployé (serveur, historique)** | Graphe sans conteneurs arrêtés par défaut, case pour les réafficher. |
| **Homelab Guard** | `0.13.8` | **Déployé (serveur, historique)** | Zoom molette corrigé, pan clic milieu, sélection multiple et déplacement groupé. |
| **Homelab Guard** | `0.13.7` | **Déployé (serveur, historique)** | Graphe de dépendances avec zoom, déplacement de la vue et ajustement automatique. Serveur/UI uniquement. |
| **Homelab Guard** | `0.13.6` | **Déployé (serveur, historique)** | URL publique par défaut pour l’installation des agents, avertissement LAN, logs WS, publication GHCR de l’image agent. |
| **Homelab Guard** | `0.13.5` | **Déployé (serveur, historique)** | Correctif approbations IA (`tool_call_id`) et schémas (`required: []`). Serveur/UI uniquement. |
| **Homelab Guard** | `0.13.4` | **Déployé (agents/historique)** | Correctifs sandbox (`rw,ro`), événements par nom, console IA JSON et `force` par défaut. |
| **Homelab Guard** | `0.13.3` | **Déployé (historique)** | Purge des rollbacks en trop, rétention configurable (7 j par défaut), nettoyage manuel, commande agent `cleanup_rollbacks`. |
| **Homelab Guard** | `0.13.2` | **Déployé (serveur, historique)** | Graphe de dépendances déplaçable avec disposition mémorisée. Serveur/UI uniquement. |
| **Homelab Guard** | `0.13.1` | **Déployé (agents)** | Chaîne d’exposition automatique proxy → cloudflared, rôles proxy/tunnel détectés sans label. |
| **Homelab Guard** | `0.13.0` | **Non déployé (historique)** | Dépendances sémantiques dirigées (labels, Compose, env, NPM, manuelles), impact et ordre de redémarrage, graphe interactif. Agents `0.13.0` requis pour `service`/`env_hosts`. |
| **Homelab Guard** | `0.12.1` | **Déployé (historique)** | Compatibilité Podman cgroup v2 pour la recréation/rollback (`MemorySwappiness=0`). |
| **Homelab Guard** | `0.12.0` | **Déployé (historique)** | Mise à jour transactionnelle (validation, reprise après crash, version précédente conservée) et retour arrière manuel depuis l’interface. Agents `0.12.0` requis. |
| **Homelab Guard** | `0.11.0` | **Déployé (serveur, historique)** | Catalogue de services (agrégation local/agents, URLs NPM) et dépendances stacks/réseaux/proxy. Aucun changement d’agent. |
| **Homelab Guard** | `0.10.2` | **Déployé (agents)** | Événements Docker des agents distants (trame `event`), erreurs Compose/stack journalisées, outils IA élargis. Agents `0.10.2` requis pour les événements distants. |
| **Homelab Guard** | `0.10.1` | **Déployé (serveur, historique)** | Échecs de mise à jour journalisés avec logs et diagnostic IA ; outils `list_update_events`, `upgrade_container`, `get_job`. Agents encore en `0.9.79` (protocole `1.0`). |
| **Homelab Guard** | `0.10.0` | **Non déployé** | Journal d’événements local (table `events`, `docker events`, API `/api/events`, onglet Historique). Événements des agents distants non inclus. |
| **Homelab Guard** | `0.9.79` | **Déployé (agents, historique)** | Durcissement HTTP issu de l’audit : limites de corps, timeouts, RBAC fail-closed, limitation de débit, contrôle d’origine/CSRF, erreurs génériques, audit des mutations, en-têtes de sécurité. Agent Proxmox encore en `0.9.75` (protocole `1.0`). |
| **Homelab Guard** | `0.9.78` | **Non déployé** | Audit API : inventaire des 149 routes, revue RBAC, constats et plan de remédiation. Aucun changement d’exécution. |
| **Homelab Guard** | `0.9.77` | **Non déployé** | Gouvernance communautaire : rôles, code de conduite, DCO, modèles d’issue/PR, support et processus de publication. Aucun changement d’exécution. |
| **Homelab Guard** | `0.9.76` | **Testé (CI)** | Tests d’intégration : protocole WebSocket réel, tests agent dans la CI, rollback de pile vérifié sur un moteur Docker/Podman réel. Aucun changement d’exécution. |
| **Homelab Guard** | `0.9.75` | **Testé** | Protocole agent versionné `1.0` : handshake `hello`/`registered`, heartbeat versionné, catalogue et erreurs structurées. |
| **Homelab Guard** | `0.9.74` | **Testé** | Correction d’affichage : colonne image tronquée à 40 caractères, page non élargie, actions visibles. |
| **Homelab Guard** | `0.9.73` | **Testé** | Agents déployés ; fiabilité des mises à jour : rollback automatique, services avec état, créneau de mise à jour automatique. |
| **Homelab Guard** | `0.9.72` | **Testé** | Consolidation RBAC : matrice centralisée, permissions explicites, refus par défaut. |
| **Homelab Guard** | `0.9.71` | **Testé** | Version précédente ; durcissement WebSocket/SSH. |
| **Homelab Guard** | `0.9.70` | **Testé** | Canaux `latest` / `test` : voir [`BRANCHES.md`](BRANCHES.md). |
| **Docker Engine** | `29.6.2` (API 1.55) | **Testé** | Hôte serveur Guard de test. |
| **Docker Engine** | `29.10.1` (API 1.57) | **Testé** | Hôte agent Docker (Ubuntu 24.04.5). |
| **Docker Engine** | versions antérieures | **Non testé** | Aucune garantie sur les anciennes API. |
| **Docker Compose** | `v5.3.1` (plugin v2) | **Testé** | Fichier `deploy/docker-compose.yml`. |
| **Podman** | `5.x` — rootless (sans privilèges root) et rootful (avec privilèges root) | **Supporté** | Compilation de l'image testée avec `5.8.9` ; exécution non revalidée dans ce laboratoire. Guide : [`README-PODMAN`](../deploy/README-PODMAN.md). |
| **Docker Swarm** | Détection et opérations de base | **Supporté** | Aucun Swarm actif dans le laboratoire au moment de la rédaction ; stacks Swarm avancées non testées. |
| **Proxmox VE** | API `8006`, agent `≥ 0.9.51` | **Supporté** | Nœud Proxmox hors ligne au moment de la rédaction ; à revalider. Voir [`PROXMOX-AGENT.md`](PROXMOX-AGENT.md). |
| **Ubuntu** | `24.04.5 LTS` | **Testé** | Hôte agent Docker de test. |
| **Debian** | `12` (base Proxmox) | **Supporté** | Cible de l'agent Proxmox ; non testé dans ce laboratoire (nœud hors ligne). |
| **Architecture** | `amd64` | **Testé** | Serveur et agent. |
| **Architecture** | `arm64` | **Supporté** | Images construites par la CI multi-architecture ; exécution non testée. |
| **Agent Docker** | `0.9.72` (identité X25519) | **Testé** | Déployé sur les agents de référence. |
| **Agent Docker** | `0.9.71` (identité X25519) | **Testé** | Version précédente. |
| **Agent Docker** | `0.9.70` (identité X25519) | **Testé** | Compatibilité des agents plus anciens. |
| **Agent Docker** | protocole `1.0` (agents ≥ 0.9.75) | **Testé** | Handshake et version majeure vérifiés ; les agents antérieurs sont traités comme legacy `1.0`. Voir [`AGENT-PROTOCOL.md`](AGENT-PROTOCOL.md). |
| **Agent Docker** | versions croisées serveur/agent | **Supporté** | Même majeur requis. Un décalage mineur reste accepté ; documenter les écarts de capacités. |
| **Agent Proxmox** | `0.9.72` | **Testé** | Déployé sur un nœud Proxmox de test avec service systemd. |
| **Authentik / OIDC** | `2026.11.1` | **Testé** | SSO et groupes administrateur/utilisateur du laboratoire. Voir [`OIDC.md`](OIDC.md). |
| **Firefox** | `160` | **Testé** | Navigateur du laboratoire. |
| **Chrome / Edge / Safari** | versions récentes | **Supporté** | Non testés dans ce laboratoire. |
| **Navigateurs anciens** | — | **Non testé** | Aucun support annoncé. |

## Explicitement hors périmètre ou non testé

- Docker Desktop (macOS/Windows), WSL2 et hôtes Windows/macOS.
- Docker Engine très anciens et API non compatibles.
- Podman antérieur à la version 5.
- Proxmox VE antérieur à la version 7.
- Exécution `arm64` en production (images construites, exécution non validée).
- Fonctionnalités Swarm avancées (stacks, services distribués).
- Navigateurs anciens ou sans support des WebSockets modernes.

## Mettre à jour cette matrice

À chaque publication ou validation :

1. noter la version exacte de Guard, du moteur, du système d'exploitation et de l'architecture ;
2. joindre la preuve utilisée (CI, hôte du laboratoire, issue/PR) ;
3. passer le statut de **Supporté** à **Testé** uniquement après une validation
   réelle ;
4. ajouter une ligne **Non testé** lorsqu'une version sort du périmètre.

Commandes utiles pour renseigner un rapport :

```bash
docker version --format 'engine={{.Server.Version}} api={{.Server.APIVersion}}'
docker compose version
podman --version
pveversion
uname -srm
cat /etc/os-release
```

Pour un problème, joindre ces informations et suivre
[`TROUBLESHOOTING.md`](TROUBLESHOOTING.md).
