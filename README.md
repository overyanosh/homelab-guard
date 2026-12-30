# 🛡️ Homelab Guard

**Le plan de contrôle pour votre homelab, en logiciel libre.**

*Administrer · Superviser · Sécuriser · Automatiser*

**Licence :** Apache 2.0 | **Docker :** multi-architecture (`amd64` / `arm64`) | **Sécurité :** AES-256-GCM & mTLS

**Homelab Guard** est un plan de contrôle unifié et auto-hébergé, conçu pour gérer toute votre infrastructure depuis une interface web unique — combinant l'orchestration Docker/Swarm, le contrôle de l'hyperviseur Proxmox VE, un bastion SSH web zéro confiance et un agent autonome d'opérations IA.

> **Langue de référence :** français. Conventions, chemins et traductions :
> [`docs/DOCUMENTATION.md`](docs/DOCUMENTATION.md).

## ⚠️ Mode sans OIDC

> [!WARNING]
> **Sans OIDC, Homelab Guard fonctionne en lecture seule.**
>
> - La consultation, les journaux, les configurations et le **générateur de
>   compose IA** restent disponibles.
> - **Aucune écriture ni action destructive** : pas de cycle de vie des
>   conteneurs, pas de compose (même recomposé), pas de `docker exec`, pas de
>   changement de configuration.
> - Pas d'ajout ni de déploiement d'agent, pas de publication de tunnel, de
>   réécriture DNS ni de règle ingress, pas de nouvel hôte de bastion ni de
>   connexion SSH.
> - Le contrôle d'approbation des actions IA est un garde-fou d'exécution,
>   **pas** un mécanisme d'authentification.
> - L'exposition directe sur Internet sans protection supplémentaire est
>   **fortement déconseillée** (VPN, pare-feu, Cloudflare Access, proxy inverse
>   authentifié).
> - Le socket Docker (`/var/run/docker.sock`) donne un pouvoir **équivalent
>   root** sur l'hôte : ne l'exposez jamais à une interface non authentifiée.
>
> OIDC est techniquement optionnel, mais **fortement recommandé** dès que
> l'instance est partagée ou accessible hors d'un réseau de confiance. Voir
> [`docs/OIDC.md`](docs/OIDC.md) et [`docs/SECURITY.md`](docs/SECURITY.md).

### Authentification, RBAC et approbation

| Couche | Rôle | Sans OIDC |
|---|---|---|
| **Authentification** | Vérifie l'identité | **Absente** : aucune connexion, aucune identité utilisateur. |
| **RBAC** | Autorise selon le rôle | **Rôle spectateur** : lecture des configurations et journaux, générateur de compose IA. Toutes les écritures, le compose, `exec`, les agents, les tunnels/DNS/ingress et le SSH sont refusés. |
| **Approbation des opérations** | Valide une action sensible | **Sans objet** : la console IA (actions) est désactivée ; seul le générateur de compose reste accessible. |
| **Exposition réseau** | Limite qui peut joindre l'interface | **À assurer hors Guard** (VPN, pare-feu, proxy authentifié). Une protection réseau ne remplace pas l'OIDC pour l'identité et le RBAC. |

## ✨ Fonctionnalités principales

* **🐳 Conteneurs (Docker / Podman / Swarm)** : cycle de vie multi-hôte des conteneurs, éditeur de stacks/compose, journaux en direct, **terminal `exec` interactif** (local et agents distants), inspection des réseaux et volumes, recherche instantanée de conteneurs et mises à jour automatiques d'images pilotées par labels.
* **🖥️ Page Agents** : page dédiée au déploiement et à la gestion des agents, séparée des conteneurs. L'agent détecte automatiquement Docker ou Podman, expose son moteur, sa version et ses capacités, et sert de relais local pour SSH, `exec` et les futurs services.
* **🖥️ Vue de flotte multi-nœuds** : agrège les conteneurs du moteur local et de chaque agent dans un tableau triable, avec actions routées vers le bon nœud. Renommez les agents et consultez leur état de connexion d'un coup d'œil.
* **🖥️ Intégration Proxmox VE** : supervision des ressources du cluster (CPU, RAM, stockage ZFS/LVM), gestion du cycle de vie des VM et LXC (démarrage, arrêt, redémarrage, instantanés, clonage Cloud-Init) via des jetons API à portée limitée.
* **🔐 Bastion SSH web et coffre de clés** : terminal dans le navigateur (`xterm.js`) relayé par l'agent enrôlé et adossé à un coffre de clés Ed25519 chiffré — Guard ne joint jamais la cible, aucun mot de passe ni clé privée n'est exposé au navigateur. Identité X25519 par agent et enveloppes chiffrées : aucune clé privée SSH n'est transmise en PEM. Vérification TOFU des clés d'hôte, avec pré-épinglage SHA-256 optionnel et réinitialisation par un administrateur. Réaffichage des clés publiques réservé aux administrateurs, avec empreinte SHA-256 et export `.pub`.
* **🛡 Protection des services critiques** : types critiques définis par l'utilisateur (DNS, authentification, proxy, tunnel…) détectés par image/nom. Les conteneurs protégés nécessitent une confirmation explicite et ne se mettent jamais à jour automatiquement ; les labels `guard.critical` sont injectés dans les composes.
* **🌍 Interface bilingue (FR / EN)** : sélecteur de langue, détection de la langue du navigateur et préférence persistante.
* **🌗 Thèmes jour / nuit / système** : sélecteur dans la barre latérale et la page de connexion, préférence persistante, mode système synchronisé avec le système d'exploitation.
* **🤖 Agent autonome d'opérations IA** : console multi-points de terminaison compatible OpenAI et générateur de Compose (Ollama / LiteLLM local, OpenRouter, Open WebUI, OpenAI), avec outils de gestion Guard, **exécution de commandes SSH via le bastion après approbation**, historique de conversation persistant, réponses Markdown avec blocs de code copiables, approbation obligatoire des actions d'écriture, découverte des modèles, sélecteur de modèles filtrable et trié, et tests de non-régression isolés avant la promotion des mises à jour de conteneurs.

## 📚 Documentation

| Sujet | Fichier |
|---|---|
| **Services requis** : Docker, Authentik, NPM, Cloudflare/WARP, AdGuard, Tailscale, Proxmox, SSH, IA | [`docs/REQUIRED-SERVICES.md`](docs/REQUIRED-SERVICES.md) |
| **Installation** : prérequis, Docker/Podman, minimal/sécurisé/complet, premier nœud | [`docs/INSTALLATION.md`](docs/INSTALLATION.md) |
| **Dépannage** : symptômes, diagnostics, causes et résolutions | [`docs/TROUBLESHOOTING.md`](docs/TROUBLESHOOTING.md) |
| **Compatibilité** : versions testées/supportées, architectures, agents, navigateurs | [`docs/COMPATIBILITY.md`](docs/COMPATIBILITY.md) |
| **Agent IA d'opérations** : console Guard, outils, approbations, points de terminaison compatibles OpenAI et modèles | [`docs/AI.md`](docs/AI.md) |
| **Compose, `.env` et données** : ordre de résolution, note de sécurité, bonnes pratiques | [`docs/COMPOSE-FILES.md`](docs/COMPOSE-FILES.md) |
| **OIDC et rôles** : groupes administrateur/utilisateur, configuration Authentik, **mode sans OIDC** | [`docs/OIDC.md`](docs/OIDC.md) |
| **Bastion SSH** : architecture, accès hors LAN, clé publique administrateur | [`docs/SSH-BASTION.md`](docs/SSH-BASTION.md) |
| **Nœuds et agents** : vue consolidée, pastilles, renommage, bascule en agent | [`docs/NODES.md`](docs/NODES.md) |
| **Protocole agent** : transport, handshake versionné, commandes, flux `exec`/SSH et compatibilité | [`docs/AGENT-PROTOCOL.md`](docs/AGENT-PROTOCOL.md) |
| **Tests** : unitaires, protocole, agent et intégration Docker, exécution locale et CI | [`docs/TESTING.md`](docs/TESTING.md) |
| **Proxmox via agent** : binaire + service systemd, installation vérifiée et secrets hors argv | [`docs/PROXMOX-AGENT.md`](docs/PROXMOX-AGENT.md) |
| **Cloudflare / WARP** : publications NPM → tunnel, listes d'accès et profils WARP | [`docs/CLOUDFLARE.md`](docs/CLOUDFLARE.md) |
| **Tailscale** : VPN de secours multi-nœuds, appareils, routes et clés | [`docs/TAILSCALE.md`](docs/TAILSCALE.md) |
| **Mises à jour d’images** : vérification quotidienne, tags, digests et colonne Mise à jour | [`docs/IMAGE-UPDATES.md`](docs/IMAGE-UPDATES.md) |
| **Pages publiques** : accueil, confidentialité et conditions pour la publication | [`docs/PUBLICATION.md`](docs/PUBLICATION.md) |
| **Sécurité** : durcissement hôte/Docker, OIDC, secrets, exposition, réponse à incident | [`docs/SECURITY.md`](docs/SECURITY.md) |
| **Audit API** : inventaire des routes, RBAC, constats, gravités et plan de remédiation | [`docs/API-AUDIT.md`](docs/API-AUDIT.md) |
| **Journal d’événements** : sources, API, rétention et onglet Historique | [`docs/EVENTS.md`](docs/EVENTS.md) |
| **Catalogue de services** : agrégation multi-nœuds, URLs NPM et dépendances | [`docs/CATALOG.md`](docs/CATALOG.md) |
| **Sauvegarde / restauration** : base Guard, volumes, `MASTER_KEY`, procédure complète | [`docs/BACKUP-RESTORE.md`](docs/BACKUP-RESTORE.md) |
| Branches, versionnement et publication (`main` / `Test` / `latest`) | [`docs/BRANCHES.md`](docs/BRANCHES.md) |
| **Feuille de route** : phases, versions cibles et objectifs (décembre 2026 → décembre 2027) | [`docs/ROADMAP.md`](docs/ROADMAP.md) |
| **Architecture** : actuelle vs cible, diagrammes des flux réseau, des agents et des mises à jour | [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) |
| **Stratégie du logiciel libre** : principes, piliers, architecture technique, protocole agent, politiques et gouvernance | [`docs/STRATEGY.md`](docs/STRATEGY.md) |
| **Décisions d'architecture (ADR)** : contexte, choix, alternatives et compromis des décisions structurantes | [`docs/ADR.md`](docs/ADR.md) |
| Déploiement distant (SSH + Docker), agents | [`docs/REMOTE-DEPLOY.md`](docs/REMOTE-DEPLOY.md) |
| Étiquettes `guard.*` | [`docs/LABELS.md`](docs/LABELS.md) |
| Système de design (Vigilance industrielle) et thèmes jour/nuit/système | [`docs/DESIGN-SYSTEM.md`](docs/DESIGN-SYSTEM.md) |
| **Politique de documentation** : langue, chemins, domaines, versions et liens | [`docs/DOCUMENTATION.md`](docs/DOCUMENTATION.md) |
| **Notes d'instance** : exemple générique, sans valeur d'infrastructure réelle | [`docs/INSTANCE-NOTES.md`](docs/INSTANCE-NOTES.md) |
| **Résumés utilisateur** : ce qui change concrètement à chaque version | [`docs/RELEASES.md`](docs/RELEASES.md) |
| **Gouvernance** : rôles, décisions, RFC et continuité | [`GOVERNANCE.md`](GOVERNANCE.md) |
| **Mainteneurs** : responsabilités et domaines | [`MAINTAINERS.md`](MAINTAINERS.md) |
| **Code de conduite** : règles communautaires et signalement | [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md) |
| **Support** : où demander de l'aide et quelles informations fournir | [`SUPPORT.md`](SUPPORT.md) |
| **Processus de publication** : checklist, versions, sécurité et rollback | [`docs/RELEASE-PROCESS.md`](docs/RELEASE-PROCESS.md) |

### 🔐 Lecture des fichiers compose et sécurité

Homelab Guard lit le `docker-compose.yml` et le `.env` d'origine **uniquement si
le répertoire des composes est monté en lecture seule** :

```bash
-v /srv/stacks:/host/srv/stacks:ro
-e GUARD_HOST_ROOT=/host
```

La lecture des fichiers est en plus **réservée aux administrateurs OIDC**
(groupe `homelab_guard_admin`) ; un utilisateur simple (`homelab_guard_user`) ou
une instance **sans authentification** obtient un compose **reconstruit** depuis
les conteneurs (secrets masqués, `.env` indisponible). Un `.env` contient des
secrets en clair : activez **OIDC** si l'instance est accessible hors de votre
réseau de confiance, et ne montez **jamais** le répertoire des données.
Détails : [`docs/COMPOSE-FILES.md`](docs/COMPOSE-FILES.md) et
[`docs/OIDC.md`](docs/OIDC.md).

Pour le durcissement complet (hôte, Docker, OIDC, secrets, exposition,
réponse à incident) et la sauvegarde/restauration de la configuration déployée,
voir [`docs/SECURITY.md`](docs/SECURITY.md) et
[`docs/BACKUP-RESTORE.md`](docs/BACKUP-RESTORE.md).

## 🚀 Démarrage rapide

Guide complet : [`docs/INSTALLATION.md`](docs/INSTALLATION.md) —
prérequis, Docker/Podman, niveaux minimal/sécurisé/complet, premier nœud.
Dépannage : [`docs/TROUBLESHOOTING.md`](docs/TROUBLESHOOTING.md).
Compatibilité : [`docs/COMPATIBILITY.md`](docs/COMPATIBILITY.md).

```bash
git clone https://github.com/overyanosh/homelab-guard.git
cd homelab-guard/deploy
cp .env.example .env
chmod 600 .env
# Générer MASTER_KEY avec : openssl rand -hex 32
# puis renseigner MASTER_KEY=... dans .env
mkdir -p ../data
sudo chown -R 10001:10001 ../data   # Docker uniquement
docker compose up -d --build
```

Podman rootless :

```bash
systemctl --user enable --now podman.socket
loginctl enable-linger "$USER"
podman compose -f docker-compose-podman.yml up -d --build
```

Ouvrir ensuite `http://127.0.0.1:9015` en local, ou l'URL HTTPS du reverse
proxy. **Sans OIDC, Guard est en lecture seule** (voir la section **Mode sans
OIDC** ci-dessus) : l'authentification et les écritures nécessitent OIDC. Le
port 9015 ne doit pas être publié sur le LAN ; les agents passent par le point
d'entrée HTTPS/WSS du proxy.

## 🤝 Communauté et gouvernance

- **Contribuer** : [`CONTRIBUTING.md`](CONTRIBUTING.md) — parcours, tests,
  commits, DCO et revue.
- **Règles communautaires** : [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md).
- **Gouvernance** : [`GOVERNANCE.md`](GOVERNANCE.md) — rôles, consensus, RFC et
  continuité.
- **Mainteneurs** : [`MAINTAINERS.md`](MAINTAINERS.md).
- **Support** : [`SUPPORT.md`](SUPPORT.md).
- **Sécurité** : [`SECURITY.md`](SECURITY.md) — signalement privé uniquement.
- **Publication** : [`docs/RELEASE-PROCESS.md`](docs/RELEASE-PROCESS.md).
- **DCO** : [`DCO`](DCO) — signature requise (`git commit -s`).

Les idées et questions générales se discutent dans les Discussions GitHub ;
les bugs et propositions passent par les modèles d'issue.
