# Guide d'installation

> **Type de document :** guide de déploiement de référence. Les chemins,
> domaines et adresses sont génériques ; les valeurs de l'installation de
> référence sont dans [`INSTANCE-NOTES.md`](INSTANCE-NOTES.md). Voir la
> [`politique de documentation`](DOCUMENTATION.md).

Ce guide s'adresse à quelqu'un qui découvre Homelab Guard. Il part d'une
installation locale minimale, puis explique comment ajouter l'authentification,
les agents et les intégrations.

Trois niveaux sont possibles :

| Niveau | Contenu | Pour qui |
|---|---|---|
| **Minimal** | Guard, Docker ou Podman, `MASTER_KEY`, interface locale. | Découvrir et tester sur un réseau de confiance. |
| **Sécurisé** | Minimal + Authentik/OIDC + proxy inverse HTTPS + restrictions réseau. | Instance partagée ou accessible hors du LAN. |
| **Complet** | Sécurisé + agents distants + Proxmox + Cloudflare/WARP + Tailscale + bastion SSH + IA. | Gestion de tout le homelab. |

> [!WARNING]
> Sans OIDC, Guard ne fournit **aucune authentification utilisateur**. Toute
> personne pouvant atteindre l'interface peut administrer l'infrastructure.
> Lisez le [README — Mode sans OIDC](../README.md) avant d'exposer l'instance.

---

## 1. Prérequis

### Matériel

- Hôte Linux **amd64** ou **arm64** (machine physique, VM ou NAS compatible
  Docker/Podman).
- **1 à 2 vCPU**, **2 Go de RAM minimum** (4 Go recommandés avec le worker IA).
- **5 Go d'espace disque** pour l'image et les données, davantage pour les
  sauvegardes et les journaux.
- Accès réseau sortant pour télécharger l'image et joindre les points de terminaison
  optionnels (OIDC, IA, Cloudflare, Tailscale).

### Logiciel

- **Docker Engine récent + Docker Compose v2**  
  ou **Podman 5.x + fournisseur Compose**.
- `git`, `curl` et `openssl`.
- Un navigateur moderne (Firefox, Chrome, Edge ou Safari récent).
- Pour le niveau sécurisé : un fournisseur OIDC (Authentik recommandé) et un
  proxy inverse TLS (Nginx Proxy Manager, Caddy, Traefik…).

Les versions réellement testées sont dans
[`COMPATIBILITY.md`](COMPATIBILITY.md). Docker Desktop, WSL et les hôtes
Windows/macOS ne sont pas testés.

### Réseau

- port **9015** pour l'interface et les agents locaux ;
- port **443** si vous ajoutez un proxy inverse HTTPS ;
- les agents distants initient une connexion **sortante** WSS vers Guard ;
- aucun port entrant n'est nécessaire sur les agents.

---

## 2. Docker ou Podman ?

| | Docker | Podman |
|---|---|---|
| Fichier Compose | `deploy/docker-compose.yml` | `deploy/docker-compose-podman.yml` |
| Socket | `/var/run/docker.sock` | `$XDG_RUNTIME_DIR/podman/podman.sock` |
| Isolation | daemon rootful (par défaut) | rootless recommandé |
| Commande | `docker compose` | `podman compose` |
| Données | `../data` doit appartenir à l'uid **10001** | `../data` doit appartenir à l'utilisateur hôte |

Le socket Docker donne un pouvoir **équivalent root** sur l'hôte. Podman
rootless réduit ce risque, mais les deux modes doivent être protégés par OIDC
et/ou des restrictions réseau.

---

## 3. Installation minimale

### 3.1 Récupérer le dépôt

```bash
git clone https://github.com/overyanosh/homelab-guard.git
cd homelab-guard/deploy
cp .env.example .env
chmod 600 .env
```

### 3.2 Générer `MASTER_KEY`

```bash
openssl rand -hex 32
```

Copier la valeur dans `.env` :

```dotenv
MASTER_KEY=<les 64 caractères générés>
```

Cette clé chiffre les secrets stockés (clés SSH, tokens Proxmox/Cloudflare/
Tailscale, clés IA). **Ne la perdez pas et ne la changez pas après la première
utilisation** : les secrets existants deviendraient illisibles. Sauvegardez-la
séparément de la base (gestionnaire de mots de passe, coffre, sauvegarde
hors ligne).

### 3.3 Préparer le répertoire de données

Depuis `deploy`, le Compose monte `../data` (à la racine du dépôt) :

```bash
mkdir -p ../data

# Docker uniquement : l'image tourne avec l'utilisateur guard (uid 10001)
sudo chown -R 10001:10001 ../data

# Podman rootless : le répertoire doit appartenir à votre utilisateur
# chown -R "$(id -u):$(id -g)" ../data
```

### 3.4 Démarrer

**Docker :**

```bash
docker compose up -d --build
docker compose ps
```

**Podman rootless :**

```bash
systemctl --user enable --now podman.socket
loginctl enable-linger "$USER"

podman compose -f docker-compose-podman.yml up -d --build
```

Si `podman compose` n'est pas disponible, installez le fournisseur Compose ou
utilisez `podman-compose` avec le même fichier.

> Podman : pour une IA locale, adapter `AI_BASE_URL` en
> `http://host.containers.internal:11434/v1` (ou l'IP de l'hôte). Le fichier
> `.env.example` est prévu pour Docker (`host.docker.internal`).

### 3.5 Vérifier

```bash
curl -fsS http://127.0.0.1:9015/api/health
curl -fsS http://127.0.0.1:9015/api/version
```

L'interface locale est accessible sur `http://127.0.0.1:9015`. Pour un accès
LAN ou distant, utiliser le reverse proxy HTTPS, pas le port 9015 directement.

> Une installation minimale est prévue pour un réseau de confiance. Sans OIDC,
> aucune identité n'est demandée. Voir la section **Sécurisé** avant toute
> exposition.

---

## 4. Port et réseau

Le fichier Compose de référence lie le port à **`127.0.0.1` uniquement** :

```yaml
ports:
  - "${GUARD_BIND_ADDR:-127.0.0.1}:9015:9015"
```

- **Accès local** : `http://127.0.0.1:9015` pour le diagnostic.
- **Accès LAN/distant** : ne pas publier 9015. Attacher Guard au réseau Docker
  privé du reverse proxy et proxifier vers `homelab-guard:9015`.
- **Agents** : utiliser l'URL publique HTTPS/WSS (`https://guard.example.com`),
  jamais `http://<ip-lan>:9015`.
- **Accès Internet** : reverse proxy TLS sur 443, avec OIDC, et idéalement
  Cloudflare Access, un VPN ou Tailscale.

`GUARD_BIND_ADDR=0.0.0.0` reste possible pour un laboratoire isolé, mais est
déconseillé : il réexpose le port interne sur le LAN.

Exemple de proxy inverse : upstream `homelab-guard:9015`, WebSockets activés
pour `/ws/` et `/ws/ssh/`, timeouts longs pour les terminaux.

Vérifier que le port n'est pas exposé sur le LAN :

```bash
docker port homelab-guard
ss -ltnp | grep 9015
```

---

## 5. Première connexion

1. Ouvrir `http://127.0.0.1:9015` (ou l'URL HTTPS du proxy inverse).
2. Sans OIDC : l'interface s'ouvre directement — **aucune authentification**, mode lecture seule.
3. Vérifier que le nœud local apparaît et que les conteneurs sont listés.
4. Si la liste est vide ou si Guard ne voit pas Docker/Podman, voir
   [`TROUBLESHOOTING.md`](TROUBLESHOOTING.md).

Le nœud local est enregistré automatiquement. Les agents distants et Proxmox
sont ajoutés ensuite.

---

## 6. Activer OIDC (niveau sécurisé)

OIDC est **fortement recommandé** dès que l'instance est partagée ou accessible
hors du LAN. La procédure complète Authentik est dans [`OIDC.md`](OIDC.md) ;
le script `deploy/setup-authentik.sh` automatise la création des groupes, du
provider et de l'application.

Variables principales dans `.env` :

```dotenv
OIDC_ISSUER=https://sso.example.com/application/o/homelab-guard/
OIDC_CLIENT_ID=homelab-guard
OIDC_CLIENT_SECRET=...
OIDC_REDIRECT_URL=https://guard.example.com/auth/callback
OIDC_SCOPES=openid profile email groups
OIDC_ADMIN_GROUP=homelab_guard_admin
OIDC_USER_GROUP=homelab_guard_user
OIDC_SESSION_SECRET=<32+ caractères aléatoires>
```

Points à vérifier :

- l'URL de callback déclarée dans l'IdP correspond exactement à
  `OIDC_REDIRECT_URL` ;
- le scope `groups` est activé côté IdP ;
- `OIDC_ADMIN_GROUP` contient les administrateurs ;
- l'interface est servie en HTTPS par le proxy inverse ;
- le port 9015 n'est publié ni sur Internet ni sur le LAN ; il reste privé au
  réseau Docker du reverse proxy.

Après modification du `.env` :

```bash
docker compose up -d
# ou
podman compose -f docker-compose-podman.yml up -d
```

Voir aussi le [README — Mode sans OIDC](../README.md) et
[`SECURITY.md`](SECURITY.md).

---

## 7. Enregistrer le premier nœud distant

### Agent Docker/Podman

1. Dans Guard : **Réglages → Docker / Podman / Swarm → Agents enregistrés**.
2. Déployer un nouvel agent et copier le jeton d'enrôlement `hlg_...`.
3. Lancer l'agent sur la machine distante avec ce jeton.
4. L'agent établit une connexion **sortante** WSS vers Guard ; aucun port
   entrant n'est nécessaire.
5. Vérifier la pastille verte dans le sélecteur de nœud.

Procédures détaillées : [`NODES.md`](NODES.md) et
[`REMOTE-DEPLOY.md`](REMOTE-DEPLOY.md).

### Agent Proxmox

Proxmox ne nécessite ni Docker ni Podman : un agent binaire + service systemd
est installé sur le nœud. Suivre [`PROXMOX-AGENT.md`](PROXMOX-AGENT.md), en
particulier la méthode d'installation vérifiée et sans secrets en arguments.

---

## 8. Vérifier le bon fonctionnement

Liste de vérification :

- [ ] `curl -fsS http://127.0.0.1:9015/api/health` répond `200`.
- [ ] `/api/version` renvoie la version attendue.
- [ ] Le nœud local est **en ligne**.
- [ ] Les conteneurs locaux sont listés.
- [ ] Un agent distant (si configuré) est **en ligne**.
- [ ] Un cluster Proxmox (si configuré) répond au bouton **Tester**.
- [ ] OIDC : la connexion SSO fonctionne et les rôles administrateur/utilisateur sont corrects.
- [ ] Sans OIDC : Guard est bien en lecture seule (écritures, compose, exec et SSH refusés).
- [ ] Le proxy inverse HTTPS et les WebSockets fonctionnent.
- [ ] Le worker IA est en ligne (si l'IA est utilisée).

Journaux :

```bash
docker compose logs -f homelab-guard
# ou
podman logs -f homelab-guard
```

---

## 9. Mise à jour

1. **Sauvegarder** `data/` et le `.env` (surtout `MASTER_KEY`) — voir
   [`BACKUP-RESTORE.md`](BACKUP-RESTORE.md).
2. Récupérer la nouvelle version :
   ```bash
   git pull
   ```
3. Reconstruire et redémarrer :
   ```bash
   docker compose up -d --build
   # ou
   podman compose -f docker-compose-podman.yml up -d --build
   ```
4. Vérifier `/api/health`, les nœuds et les agents.

Les canaux d'images (`latest`, `test`) et le versionnement sont décrits dans
[`BRANCHES.md`](BRANCHES.md). Ne changez pas `MASTER_KEY` lors d'une mise à
jour.

---

## 10. Désinstallation

```bash
docker compose down
# ou
podman compose -f docker-compose-podman.yml down
```

Les données restent dans `../data` (montage de type bind). Pour les supprimer
définitivement, sauvegardez-les puis retirez le répertoire manuellement. Le
`down -v` ne supprime pas un montage de type bind.

Pensez aussi à supprimer :

- l'application OIDC côté Authentik ;
- les entrées du proxy inverse et, le cas échéant, le tunnel Cloudflare ;
- les agents distants et les services Proxmox ;
- les routes/appareils Tailscale associés.

---

## 11. Aide

- [`TROUBLESHOOTING.md`](TROUBLESHOOTING.md) — diagnostics centralisés.
- [`COMPATIBILITY.md`](COMPATIBILITY.md) — versions testées et supportées.
- [`REQUIRED-SERVICES.md`](REQUIRED-SERVICES.md) — services optionnels.
- [`SECURITY.md`](SECURITY.md) — durcissement et exposition.
- [`BACKUP-RESTORE.md`](BACKUP-RESTORE.md) — sauvegarde et restauration.
