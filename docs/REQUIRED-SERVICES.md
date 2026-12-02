# Services requis pour toutes les fonctionnalités

Homelab Guard fonctionne seul avec un moteur de conteneurs, mais plusieurs
services externes sont nécessaires pour activer l'ensemble des fonctions :
identité, publication HTTPS, DNS interne, VPN de secours, bastion SSH,
hyperviseur et agent IA.

Les exemples utilisent des valeurs de documentation (`example.com`,
`192.0.2.0/24`). Les valeurs réelles se configurent dans Guard.

> Pour un parcours guidé, voir [`INSTALLATION.md`](INSTALLATION.md). Pour les
> pannes, voir [`TROUBLESHOOTING.md`](TROUBLESHOOTING.md). Pour les versions
> validées, voir [`COMPATIBILITY.md`](COMPATIBILITY.md).

## Vue d'ensemble

| Service | Fonctionnalités Guard | Obligatoire |
|---|---|---|
| **Docker / Podman / Swarm** | Containers, stacks, réseaux, volumes, images, logs, exec | Oui (local) |
| **Agent Homelab Guard** | Gestion des conteneurs d'un autre hôte | Optionnel |
| **Proxmox VE + agent** | VMs/LXC, snapshots, clone Cloud-Init, métriques | Optionnel |
| **Authentik / OIDC** | Connexion SSO, rôles admin/user, panneaux sensibles | Recommandé |
| **Nginx Proxy Manager** | Publications HTTPS, access lists, certificats | Recommandé |
| **Cloudflare** | Tunnel, DNS public, WARP, Gateway, Access | Recommandé |
| **AdGuard Home main + replica** | DNS interne, rewrites, split DNS, fallback WARP | Recommandé |
| **Tailscale** | VPN de secours, subnet routers, appareils, routes | Optionnel |
| **Hôtes SSH** | Bastion SSH navigateur, coffre Ed25519 | Optionnel |
| **Worker IA + endpoint OpenAI-compatible** | Génération de stacks, diagnostic de régression | Optionnel |

## 1. Moteur de conteneurs

### Hôte local

Guard pilote le moteur local via son socket :

- **Docker** : `/var/run/docker.sock` ;
- **Podman** : socket rootless ou `/run/podman/podman.sock` ;
- **Swarm** : le nœud local doit être manager pour les opérations Swarm.

Le socket est monté dans le conteneur Guard. Sans lui, l'onglet Containers ne
peut pas fonctionner.

### Agents distants

Un agent léger permet de gérer une autre machine :

- connexion **sortante** en WSS vers Guard ;
- jeton d'enrôlement `hlg_...` créé dans Guard ;
- socket Docker/Podman monté dans l'agent ;
- accès optionnel en lecture seule au répertoire des composes.

L'agent doit pouvoir joindre l'URL Guard en HTTPS/WSS. Aucun port entrant n'est
nécessaire sur la machine distante.

## 2. Proxmox VE

Guard ne contacte pas Proxmox directement : un **agent dédié** est installé sur
le nœud Proxmox et joint l'API Proxmox en local.

Prérequis :

- Proxmox VE avec API sur le port **8006** ;
- token API Proxmox avec les droits de lecture et d'action sur les VMs/LXC ;
- agent `homelab-guard-agent` en binaire + service systemd ;
- URL Guard accessible depuis l'agent ;
- QEMU Guest Agent ou interfaces LXC pour remonter les IP.

Aucun Docker/Podman n'est requis sur Proxmox. Le secret Proxmox reste sur le
nœud Proxmox et n'est pas stocké par Guard.

## 3. Authentik / OIDC

Authentik fournit :

- la connexion SSO à Guard ;
- les groupes `homelab_guard_admin` et `homelab_guard_user` ;
- l'IdP OIDC utilisé par Cloudflare Access pour le **SSO WARP**.

Configuration Guard :

```text
OIDC_ISSUER=https://sso.example.com/application/o/homelab-guard/
OIDC_CLIENT_ID=homelab-guard
OIDC_CLIENT_SECRET=...
OIDC_SCOPES=openid profile email groups
OIDC_ADMIN_GROUP=homelab_guard_admin
OIDC_USER_GROUP=homelab_guard_user
```

L'application OIDC doit autoriser le callback :

```text
http(s)://<guard>:9015/auth/callback
```

Les panneaux sensibles (SSH, Cloudflare, Tailscale, Proxmox, fichiers compose)
sont réservés aux administrateurs OIDC lorsque l'authentification est active.

Sans OIDC, Guard reste accessible sans identité et les fonctions réservées aux
admins sont désactivées ou limitées.

Cela ne constitue pas une authentification : toute personne atteignant
l'interface peut administrer les opérations courantes. Voir le
[README — Mode sans OIDC](../README.md) et [`OIDC.md`](OIDC.md).

## 4. Nginx Proxy Manager

NPM assure les entrées HTTPS et les access lists locales.

Prérequis :

- API NPM accessible depuis Guard, par exemple `http://192.0.2.10:81` ;
- utilisateur NPM dédié avec droits admin ;
- proxy hosts créés dans NPM ;
- access lists pour les services LAN/WARP ;
- certificats Let's Encrypt, idéalement avec challenge DNS ;
- WebSockets activés pour Guard, SSH, Nextcloud, etc.

Guard utilise l'upstream interne :

```text
https://nginx-proxy-manager
```

Les réseaux Docker de `cloudflared` et de NPM doivent être autorisés dans les
access lists pour que les clients WARP puissent joindre les services internes.

## 5. Cloudflare

### Token API

Le token Cloudflare doit avoir :

- **Cloudflare Tunnel : Edit** ;
- **Zone : Read** ;
- **DNS : Edit** sur la zone ;
- **Zero Trust : Write** pour les profils WARP, l'IdP Access et les règles
  Gateway.

### Tunnel

Guard gère un tunnel **remote-managed** :

- `CLOUDFLARE_ACCOUNT_ID` ;
- `CLOUDFLARE_ZONE_ID` / `CLOUDFLARE_ZONE_NAME` ;
- `CLOUDFLARE_TUNNEL_ID`.

Le tunnel doit pouvoir joindre NPM, et le connecteur `cloudflared` doit être sur
le même réseau Docker que NPM ou pouvoir le joindre.

### WARP / Zero Trust

Pour le confort complet :

- un profil WARP actif ;
- split tunnel `include` **ou** `exclude`, jamais les deux ;
- fallback DNS interne, par exemple `example.com=192.0.2.20` ;
- règle Gateway **Do Not Inspect** pour le domaine interne, afin de conserver le
  certificat Let's Encrypt de NPM ;
- IdP Cloudflare Access **Authentik** ;
- Warp Login App forcée sur Authentik si le SSO WARP est souhaité.

Cloudflare applique les listes `include`/`exclude` de façon asynchrone : Guard
conserve les valeurs enregistrées et les affiche sans les vider immédiatement.

## 6. AdGuard Home

AdGuard fournit le DNS interne et les rewrites par service.

Prérequis :

- **AdGuard main** avec API HTTP activée, par exemple
  `http://192.0.2.10:3000` ;
- utilisateur/mot de passe API ;
- réponse de rewrite interne, par exemple `192.0.2.10` ;
- **replica AdGuard** pour la haute disponibilité ;
- **AdGuardHome-sync** pour propager les rewrites du main vers le replica ;
- port **53** accessible depuis les clients et les subnet routers.

Guard ne modifie que le main. Le replica est synchronisé par AdGuardHome-sync.

Le DNS interne est utilisé par :

- les clients LAN ;
- le split DNS Tailscale ;
- le fallback DNS WARP ;
- les résolutions `*.example.com` lorsque le NAS est éteint.

## 7. Tailscale

Tailscale sert de VPN de secours.

Prérequis :

- compte Tailscale et **API access token** ;
- clé d'authentification pour les conteneurs ;
- un conteneur Tailscale sur le NAS ;
- un second conteneur sur un hôte toujours allumé, par exemple `node-b` ;
- route `192.0.2.0/24` annoncée et approuvée sur les deux nœuds ;
- `TS_USERSPACE=true` si `/dev/net/tun` n'est pas disponible ;
- `TS_ACCEPT_DNS=false` pour ne pas modifier le DNS de l'hôte ;
- expiration de clé désactivée pour les nœuds de secours.

Les routes, l'exit node, les clés, le DNS et l'ACL se gèrent depuis Guard.

## 8. Bastion SSH

Pour chaque hôte cible :

- SSH accessible depuis Guard sur le port configuré (22 par défaut) ;
- utilisateur cible ;
- clé publique Guard ajoutée dans `~/.ssh/authorized_keys` ;
- nom d'hôte et empreinte de clé vérifiés.

Le navigateur doit pouvoir joindre Guard en WebSocket. Si Guard est derrière NPM
ou Cloudflare Tunnel, activez les WebSockets et des timeouts adaptés aux
sessions interactives.

## 9. Worker IA

Le worker est inclus dans l'image Guard et expose une API interne sur `8001`.
Les endpoints **OpenAI-compatibles** se configurent dans
**Réglages → Agent IA & Ops** :

- LiteLLM ;
- OpenRouter ;
- Open WebUI ;
- Ollama ;
- OpenAI ou tout endpoint compatible.

Chaque endpoint a son URL de base, son chemin de modèles, sa clé API chiffrée et
son modèle par défaut. Guard peut récupérer la liste des modèles et gérer
plusieurs endpoints.

Les variables `AI_BASE_URL`, `AI_API_KEY` et `AI_MODEL` ne servent qu'au premier
démarrage pour créer un endpoint initial. Voir [`AI.md`](AI.md).

Le conteneur Guard doit pouvoir joindre chaque endpoint. Sans endpoint, Guard
reste utilisable mais les fonctions IA sont indisponibles.

## 10. Ports et flux

| Flux | Port | Sens |
|---|---|---|
| Guard UI/API | `9015/tcp` | Navigateur → Guard |
| Worker IA | `8001/tcp` | Interne au conteneur Guard |
| NPM | `80/443/tcp`, `81/tcp` | Guard → NPM, clients → NPM |
| AdGuard API | `3000/tcp` | Guard → AdGuard |
| DNS AdGuard | `53/tcp+udp` | Clients LAN/VPN → AdGuard |
| SSH bastion | `22/tcp` (ou custom) | Guard → hôtes cibles |
| Proxmox API | `8006/tcp` | Agent → Proxmox |
| Tailscale | `41641/udp` | Nœuds Tailscale |
| Cloudflare Tunnel | sortant | `cloudflared` → Cloudflare |

## 11. Secrets et stockage

- `MASTER_KEY` : clé de chiffrement AES-256-GCM de la base Guard. Elle doit
  rester **stable** ; la changer rend les secrets existants illisibles.
- Les tokens Cloudflare, Tailscale, NPM, AdGuard et les clés SSH sont stockés
  chiffrés dans la base.
- Les fichiers `.env` et `docker-compose.yml` d'origine sont lus uniquement si
  le répertoire est monté en lecture seule et si la session est admin.
- Le répertoire `data/` ne doit jamais être monté dans un conteneur géré.

## 12. Checklist

### Minimum

- Docker/Podman + socket ;
- Guard + `MASTER_KEY`.

### Recommandé

- Authentik/OIDC ;
- NPM + certificats ;
- Cloudflare Tunnel + WARP ;
- AdGuard main + replica + sync.

### Complet

- agents distants ;
- Proxmox VE + agent ;
- Tailscale multi-nœuds ;
- bastion SSH ;
- worker IA et endpoint OpenAI-compatible.
