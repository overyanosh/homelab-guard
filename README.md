# 🛡️ Homelab Guard

**The open-source control plane for your homelab.**

*Administrer · Superviser · Sécuriser · Automatiser*

**License:** Apache 2.0 | **Docker:** Multi-Arch (`amd64` / `arm64`) | **Security:** AES-256-GCM & mTLS

**Homelab Guard** is a unified, self-hosted control plane designed to manage your entire infrastructure from a single web interface—combining Docker/Swarm orchestration, Proxmox VE hypervisor control, a zero-trust Web SSH bastion, and an autonomous AI operations agent.

## ⚠️ Mode sans OIDC

> [!WARNING]
> **Sans OIDC, Homelab Guard ne fournit aucune authentification utilisateur.**
>
> - Toute personne pouvant atteindre l'interface peut potentiellement
>   administrer l'infrastructure (Docker/Podman, Proxmox, SSH, IA).
> - Le contrôle d'approbation des actions IA est un garde-fou d'exécution,
>   **pas** un mécanisme d'authentification.
> - L'exposition directe sur Internet sans protection supplémentaire est
>   **fortement déconseillée** (VPN, firewall, Cloudflare Access, reverse proxy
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
| **Authentification** | Vérifie l'identité | **Absente** : aucun login, aucune identité utilisateur. |
| **RBAC** | Autorise selon le rôle | **Aucun rôle utilisateur effectif** ; seules quelques routes explicitement admin OIDC (fichiers compose/.env, réaffichage de clés, reset de clé d'hôte) sont refusées — ce n'est pas une authentification. |
| **Approbation des opérations** | Valide une action sensible (IA, mise à jour, suppression) | **Contrôle de workflow** ; ne prouve pas l'identité de l'approbateur. |
| **Exposition réseau** | Limite qui peut joindre l'interface | **À assurer hors Guard** (VPN, firewall, proxy authentifié). Une protection réseau ne remplace pas l'OIDC pour l'identité et le RBAC. |

## ✨ Core Features

* **🐳 Containers (Docker / Podman / Swarm)**: Multi-host container lifecycle, stacks/compose editor, live logs, **interactive `exec` terminal** (local and remote agents), network/volume inspection, instant container search, and label-driven automated image updates.
* **🖥️ Multi-node fleet view**: Aggregate containers from the local engine and every registered agent in one sortable table, with actions routed to the right node. Rename agents and see their connection state at a glance.
* **🖥️ Proxmox VE Integration**: Cluster-wide resource monitoring (CPU, RAM, ZFS/LVM storage), VM & LXC lifecycle management (start, stop, reboot, snapshots, Cloud-Init cloning) via scoped API tokens.
* **🔐 WebUI SSH Bastion & Key Vault**: Browser-based terminal (`xterm.js`) backed by an encrypted Ed25519 key vault—zero passwords, zero private keys exposed to the client browser. TOFU host-key verification with optional SHA256 pre-pinning and admin reset. Admin-only public-key re-display with SHA256 fingerprint and `.pub` export.
* **🛡 Critical Service Guard**: User-defined critical types (DNS, auth, proxy, tunnel…) detected by image/name. Protected containers require explicit confirmation and never update automatically; `guard.critical` labels are injected into composes.
* **🌍 Bilingual UI (FR / EN)**: Built-in language switcher, browser-language detection, and persisted preference.
* **🌗 Day / Night / System themes**: Sidebar and login-page switcher, persisted preference, system mode follows the OS.
* **🤖 Autonomous AI Ops Agent**: Multi-endpoint OpenAI-compatible console and Compose generator (local **Ollama / LiteLLM**, OpenRouter, Open WebUI, OpenAI), with Guard management tools, mandatory approval for write actions, model discovery, searchable/sorted model picker, and isolated non-regression tests before promoting container updates.

## 📚 Documentation

| Sujet | Fichier |
|---|---|
| **Services requis** : Docker, Authentik, NPM, Cloudflare/WARP, AdGuard, Tailscale, Proxmox, SSH, IA | [`docs/REQUIRED-SERVICES.md`](docs/REQUIRED-SERVICES.md) |
| **Installation** : prérequis, Docker/Podman, minimal/sécurisé/complet, premier nœud | [`docs/INSTALLATION.md`](docs/INSTALLATION.md) |
| **Dépannage** : symptômes, diagnostics, causes et résolutions | [`docs/TROUBLESHOOTING.md`](docs/TROUBLESHOOTING.md) |
| **Compatibilité** : versions testées/supportées, architectures, agents, navigateurs | [`docs/COMPATIBILITY.md`](docs/COMPATIBILITY.md) |
| **Agent IA Ops** : console Guard, outils, approbations, endpoints OpenAI-compatibles et modèles | [`docs/AI.md`](docs/AI.md) |
| **Compose, `.env` et données** : ordre de résolution, note de sécurité, bonnes pratiques | [`docs/COMPOSE-FILES.md`](docs/COMPOSE-FILES.md) |
| **OIDC et rôles** : groupes admin/user, configuration Authentik, **mode sans OIDC** | [`docs/OIDC.md`](docs/OIDC.md) |
| **Bastion SSH** : architecture, accès hors LAN, clé publique admin | [`docs/SSH-BASTION.md`](docs/SSH-BASTION.md) |
| **Nœuds et agents** : vue consolidée, pastilles, renommage, bascule en agent | [`docs/NODES.md`](docs/NODES.md) |
| **Proxmox via agent** : binaire + service systemd, installation vérifiée et secrets hors argv | [`docs/PROXMOX-AGENT.md`](docs/PROXMOX-AGENT.md) |
| **Cloudflare / WARP** : publications NPM → tunnel, access lists et profils WARP | [`docs/CLOUDFLARE.md`](docs/CLOUDFLARE.md) |
| **Tailscale** : VPN de secours multi-nœuds (NAS + node-b), appareils, routes et clés | [`docs/TAILSCALE.md`](docs/TAILSCALE.md) |
| **Mises à jour d’images** : vérification quotidienne, tags, digests et colonne Mise à jour | [`docs/IMAGE-UPDATES.md`](docs/IMAGE-UPDATES.md) |
| **Pages publiques** : accueil, confidentialité et conditions pour la publication | [`docs/PUBLICATION.md`](docs/PUBLICATION.md) |
| **Sécurité** : durcissement hôte/Docker, OIDC, secrets, exposition, réponse à incident | [`docs/SECURITY.md`](docs/SECURITY.md) |
| **Sauvegarde / restauration** : base Guard, volumes, `MASTER_KEY`, procédure complète | [`docs/BACKUP-RESTORE.md`](docs/BACKUP-RESTORE.md) |
| Branches, versionnement et publication (`main` / `Test` / `latest`) | [`docs/BRANCHES.md`](docs/BRANCHES.md) |
| **Roadmap** : phases, versions cibles et objectifs (décembre 2026 → décembre 2027) | [`docs/ROADMAP.md`](docs/ROADMAP.md) |
| **Stratégie Open Source** : principes, piliers, architecture technique, protocole agent, politiques et gouvernance | [`docs/STRATEGY.md`](docs/STRATEGY.md) |
| Déploiement distant (SSH + Docker), agents | [`docs/REMOTE-DEPLOY.md`](docs/REMOTE-DEPLOY.md) |
| Labels `guard.*` | [`docs/LABELS.md`](docs/LABELS.md) |
| Design system (Industrial Vigilance) et thèmes jour/nuit/système | [`docs/DESIGN-SYSTEM.md`](docs/DESIGN-SYSTEM.md) |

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

## 🚀 Quickstart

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

Ouvrir ensuite `http://<hôte>:9015`. **Sans OIDC, aucune authentification
utilisateur n'est fournie** : voir la section **Mode sans OIDC** ci-dessus avant
toute exposition.
