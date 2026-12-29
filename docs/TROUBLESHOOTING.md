# Dépannage

Ce document centralise les symptômes les plus fréquents. Chaque section renvoie
au document détaillé pour éviter de chercher dans dix fichiers.

## Diagnostic rapide

Depuis le répertoire `deploy` :

```bash
docker compose ps
docker compose logs --tail 200 homelab-guard
curl -fsS http://127.0.0.1:9015/api/health
docker inspect homelab-guard --format '{{json .Mounts}}'
```

Podman :

```bash
podman compose -f docker-compose-podman.yml ps
podman logs --tail 200 homelab-guard
curl -fsS http://127.0.0.1:9015/api/health
```

## Tableau de synthèse

| Symptôme | Diagnostic | Cause probable | Résolution |
|---|---|---|---|
| Interface inaccessible | `docker compose ps`, journaux, `curl /api/health` | conteneur arrêté, port occupé, Compose incorrect | [§1](#1-interface-inaccessible) |
| Docker/Podman inaccessible | montage du socket, `docker info` | socket non monté, mauvais fichier Compose, permissions | [§2](#2-dockerpodman-inaccessible) |
| Compose incomplet | source `generated` | `GUARD_HOST_ROOT` absent, montage non ro, non-admin OIDC | [§3](#3-compose-incomplet-ou-source-generated) |
| Agent hors ligne | journaux agent, WSS, URL/jeton | URL Guard, jeton, réseau, agent arrêté | [§4](#4-agent-hors-ligne) |
| Proxmox indisponible | état agent, API PVE, jeton | WSS, URL/jeton PVE, TLS, permissions | [§5](#5-proxmox-indisponible) |
| SSH refusé | empreinte de clé, `authorized_keys` | changement de clé hôte, clé absente, réseau | [§6](#6-ssh-refusé) |
| OIDC/SSO en échec | journaux, callback, issuer | redirect URI, secret, scope `groups`, grant types | [§7](#7-oidcsso-en-échec) |
| HTTPS/Cloudflare en échec | tunnel, DNS, NPM, WebSocket | ingress, DNS, timeouts, Access | [§8](#8-httpscloudflarewebsocket) |
| IA indisponible | worker, `/models`, clé API | point de terminaison, clé, réseau, modèle | [§9](#9-ia-indisponible) |
| `MASTER_KEY` ou données | journaux, `.env`, `../data` | clé perdue/changée, permissions, disque | [§10](#10-master_key-données-et-sqlite) |

---

## 1. Interface inaccessible

**Symptômes :** connexion refusée, 502/504 via le reverse proxy, page blanche.

**Diagnostic :**

```bash
docker compose ps
docker compose logs --tail 200 homelab-guard
curl -v http://127.0.0.1:9015/api/health
ss -ltnp | grep 9015
```

**Causes probables :**

- conteneur arrêté ou en boucle de redémarrage ;
- `MASTER_KEY` absent ou invalide ;
- port 9015 déjà utilisé ;
- mauvais fichier Compose (Docker vs Podman) ;
- répertoire `../data` non accessible en écriture ;
- reverse proxy qui ne joint pas `homelab-guard:9015` ou WebSocket désactivé.

**Résolution :** corriger la cause dans les journaux, puis
`docker compose up -d` (ou `podman compose -f docker-compose-podman.yml up -d`).
Voir [`INSTALLATION.md`](INSTALLATION.md).

---

## 2. Docker/Podman inaccessible

**Symptômes :** Guard démarre mais aucun conteneur local n'apparaît ;
« Cannot connect to the Docker daemon » ; erreur de socket.

**Diagnostic :**

```bash
docker compose exec homelab-guard ls -l /var/run/docker.sock
docker compose exec homelab-guard sh -c \
  'curl -s --unix-socket /var/run/docker.sock http://d/v1.41/containers/json | head'
```

Podman rootless :

```bash
podman exec homelab-guard ls -l /var/run/docker.sock
curl -s --unix-socket "$XDG_RUNTIME_DIR/podman/podman.sock" \
  http://d/v1.41/containers/json | head
```

**Causes probables :**

- socket non monté (mauvais fichier Compose) ;
- Docker : `docker-compose-podman.yml` utilisé par erreur ;
- Podman : `podman.socket` inactif, `XDG_RUNTIME_DIR` différent, permissions ;
- GID du socket Docker non accessible à l'utilisateur du conteneur ;
- `DOCKER_HOST` incorrect.

**Résolution :** utiliser le bon fichier Compose, activer le socket Podman,
vérifier les permissions du socket et le montage. Voir
[`REMOTE-DEPLOY.md`](REMOTE-DEPLOY.md) et
[`REQUIRED-SERVICES.md`](REQUIRED-SERVICES.md).

### Agent Linux natif — « permission denied » sur le socket Docker

**Symptôme :** l'agent natif journalise :

```text
permission denied while trying to connect to the Docker daemon socket at
unix:///var/run/docker.sock ... droits insuffisants sur le socket :
ajoutez le groupe docker (--group-add <gid du socket>) ou exécutez avec --user 0:0.
```

Le conseil `--group-add` / `--user 0:0` ne s'applique qu'aux **agents
conteneurisés**. Pour un agent **natif**, le service tourne sous l'utilisateur
`homelab-guard`, qui n'est pas dans le groupe `docker`.

**Résolution :**

```bash
sudo usermod -aG docker homelab-guard
sudo systemctl restart homelab-guard-agent
```

Vérifier :

```bash
id homelab-guard
# uid=... groups=...,993(docker)

sudo journalctl -u homelab-guard-agent -n 20 | grep -i docker
# Docker API reachable (unix:///var/run/docker.sock)

# côté Guard, le nœud doit autoriser la capacité docker
```

Si le socket appartient à un autre groupe :

```bash
stat -c '%G %g %a' /var/run/docker.sock
sudo usermod -aG <groupe> homelab-guard
```

Réinstaller avec l'option explicite est équivalent :

```bash
curl -fsSL https://guard.example.com/install/linux-agent.sh | sudo sh -s -- \
  --server https://guard.example.com --enroll-token hlg_... --docker-group docker
```

Voir [`NODES.md`](NODES.md#agent-linux-natif).

### Agent sur un nouveau PC — « Cannot connect to the Docker daemon »

**Symptôme :** l'agent démarre mais affiche ou journalise :

```
Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?
```

Deux causes possibles, à vérifier dans cet ordre :

1. **Le socket n'est pas monté** dans le conteneur de l'agent.
2. **L'utilisateur de l'agent n'a pas les droits sur le socket** : sur l'hôte, il
   appartient souvent à `root:docker` en mode `660`.

**Diagnostic :**

```bash
# Le montage est-il présent ?
docker inspect homelab-guard-agent --format '{{json .Mounts}}'

# Propriétaire et GID du socket sur l'hôte
ls -l /var/run/docker.sock
stat -c '%u:%g' /var/run/docker.sock

# Journaux de l'agent (distroless : pas de shell dans le conteneur)
docker logs --tail 100 homelab-guard-agent
```

Le montage doit contenir explicitement :

```bash
-v /var/run/docker.sock:/var/run/docker.sock
```

**Résolution :**

- **Droits du socket** : relancer l'agent avec le GID du socket, sans donner
  root au conteneur :

  ```bash
  docker run -d --name homelab-guard-agent --restart unless-stopped \
    --group-add "$(stat -c '%g' /var/run/docker.sock)" \
    -v /var/run/docker.sock:/var/run/docker.sock \
    -v homelab-guard-agent-data:/var/lib/homelab-guard-agent \
    ... ghcr.io/overyanosh/homelab-guard-agent:latest
  ```

  Podman rootless : `--group-add keep-groups` permet de conserver les groupes
  supplémentaires de l'utilisateur hôte ; sinon, mapper le socket de l'hôte
  comme dans [`REMOTE-DEPLOY.md`](REMOTE-DEPLOY.md).

- **Solution de dernier recours** : `--user 0:0`. Cela donne root dans le
  conteneur et, via le socket Docker, un pouvoir équivalent root sur l'hôte.
  À éviter hors dépannage, et à remplacer par `--group-add` ou un socket proxy.

Après correction, l'agent doit journaliser :

```
Docker API reachable (unix:///var/run/docker.sock)
```

Puis forcer un contrôle dans l'interface et vérifier que les conteneurs du
nœud remontent. Voir [`REMOTE-DEPLOY.md`](REMOTE-DEPLOY.md).

---

## 3. Compose incomplet ou source `generated`

**Symptômes :** l'éditeur affiche « compose reconstruit », les secrets sont
masqués, le `.env` réel n'est pas visible.

**Diagnostic :**

- vérifier `GUARD_HOST_ROOT` et le montage du répertoire des composes :
  ```bash
  docker inspect homelab-guard --format '{{json .Mounts}}'
  ```
- vérifier que le montage est bien `:ro` et pointe vers le bon chemin ;
- vérifier que la session est **admin OIDC** (`files_allowed: true`).

**Causes probables :**

- répertoire des composes non monté ;
- `GUARD_HOST_ROOT` absent ou incorrect ;
- montage en écriture au lieu de lecture seule ;
- utilisateur non admin OIDC, ou instance sans OIDC.

**Résolution :** corriger le montage ou se connecter en admin. Voir
[`COMPOSE-FILES.md`](COMPOSE-FILES.md) et [`OIDC.md`](OIDC.md).

---

## 4. Agent hors ligne

**Symptômes :** pastille orange, agent absent du sélecteur, `online: false`.

**Diagnostic :**

- Docker agent : `docker ps --filter name=homelab-guard-agent` et
  `docker logs --tail 100 homelab-guard-agent`.
- Agent Proxmox : `systemctl status homelab-guard-agent` et
  `journalctl -u homelab-guard-agent -f`.
- Depuis la machine de l'agent :
  ```bash
  curl -fsS https://guard.example.com/api/health
  ```
- Vérifier l'URL Guard HTTPS/WSS, le jeton `hlg_...`, le pare-feu et le WSS.
  L'URL ne doit pas être `http://<ip-lan>:9015`.

**Causes probables :** URL Guard incorrecte, jeton expiré/révoqué, agent arrêté,
port interne 9015 non joignable depuis NPM, proxy qui ne laisse pas passer le WSS.

**Résolution :** recréer la connexion/le jeton si nécessaire, corriger le réseau,
redémarrer l'agent. Voir [`NODES.md`](NODES.md) et
[`REMOTE-DEPLOY.md`](REMOTE-DEPLOY.md).

---

## 5. Proxmox indisponible

**Symptômes :** le cluster est listé mais le bouton **Tester** échoue ; VM/LXC
non remontés.

**Diagnostic :**

```bash
systemctl status homelab-guard-agent
journalctl -u homelab-guard-agent -f
pveversion
curl -k https://<pve>:8006/api2/json/version
```

Vérifier le Token ID, les permissions du token, l'URL `GUARD_PROXMOX_URL`, le
TLS (`GUARD_PROXMOX_INSECURE_TLS`) et l'état de l'agent dans Guard.

**Causes probables :** agent hors ligne, URL/port 8006 incorrects, jeton sans
droits, certificat auto-signé sans option TLS, WSS bloqué.

**Résolution :** corriger l'agent, le jeton ou le TLS. Voir
[`PROXMOX-AGENT.md`](PROXMOX-AGENT.md).

---

## 6. SSH refusé

**Symptômes :** `[SSH error]`, `host key mismatch`, `unable to authenticate`.

**Diagnostic :**

- lire le message du terminal : l'empreinte attendue et l'empreinte reçue y
  figurent ;
- vérifier la clé publique du bastion dans `~/.ssh/authorized_keys` de
  l'utilisateur cible ;
- tester le port 22 depuis Guard : `nc -vz <hôte> 22` ;
- vérifier que l'hôte n'a pas été réinstallé ou que sa clé d'hôte n'a pas
  changé.

**Causes probables :** clé d'hôte changée, clé publique absente, mauvais
utilisateur/port, réseau, ou hôte réinstallé.

**Résolution :** vérifier l'empreinte hors bande, puis **Réglages → SSH →
Oublier la clé** si le changement est légitime ; sinon ne pas faire confiance.
Voir [`SSH-BASTION.md`](SSH-BASTION.md).

### « aucun agent compatible avec le relais SSH (agent trop ancien ?) »

Ce message apparaît après **15 s sans `ssh_ready` ni `ssh_exit`** : l'agent
relais est connu du hub mais n'a pas traité la demande.

- vérifier l'état de l'agent : `systemctl --user status homelab-guard-agent`
  (ou `sudo systemctl status homelab-guard-agent` en mode système) ;
- un agent bloqué en `deactivating`/`stop-sigterm` ne répond plus : le
  redémarrer, ou le tuer puis vérifier qu'il se réenregistre avec la capacité
  `ssh` ;
- vérifier que le relais sélectionné est bien l'agent voulu et qu'il est en
  ligne ;
- après un **changement de relais**, Guard génère une **nouvelle paire de clés**
  pour l'hôte : l'ancienne clé publique ne suffit plus. Ajouter la nouvelle dans
  `~/.ssh/authorized_keys` de l'utilisateur cible, puis reconnecter.

### Le port 22 répond en local mais pas depuis le relais

Si `ss -ltn` montre `:22` et qu'un SSH local fonctionne, mais que le relais part
en timeout, vérifier le routage du poste cible (surtout avec Tailscale) :

```bash
ip route show table 52 | grep 'dev tailscale0'
ip route get <ip-du-client>
```

Une route `dev tailscale0` pour le **sous-réseau LAN** sur un hôte qui est déjà
dans ce LAN crée un routage asymétrique : le SYN arrive par le LAN, mais la
réponse repart par le tunnel Tailscale, donc le client ne voit jamais le
SYN-ACK.

Correction au choix :

- désactiver l'acceptation des routes sur cet hôte :
  `sudo tailscale set --accept-routes=false` (ou dans le conteneur Tailscale) ;
- ou utiliser l'**agent local de la cible** comme relais avec `127.0.0.1`, ce
  qui évite complètement le chemin réseau du LAN.

### Le terminal web n'affiche pas les symboles du prompt

Les glyphes starship/Powerline/oh-my-zsh viennent d'une **Nerd Font**
installée sur le poste qui affiche le navigateur, pas sur le serveur Guard. Le
terminal web essaie dans l'ordre `JetBrainsMono Nerd Font`, `JetBrainsMono NF`,
`JetBrainsMono Nerd Font Mono`, `JetBrainsMonoNL Nerd Font`, puis les polices
classiques.

- vérifier la police disponible : `fc-match 'JetBrainsMono Nerd Font'` ;
- installer une Nerd Font sur le poste client si nécessaire ;
- recharger l'interface avec `Ctrl+F5` après le déploiement de Guard.

Si le poste n'a aucune Nerd Font, les symboles restent des carrés vides ; le
reste du terminal fonctionne normalement.

---

## 7. OIDC/SSO en échec

**Symptômes :** boucle de connexion, `redirect_uri` invalide, 403, `invalid
grant_type`, retour à la page de connexion.

**Diagnostic :**

- journaux Guard : `docker compose logs -f homelab-guard` ;
- vérifier `OIDC_ISSUER`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET` ;
- vérifier que `OIDC_REDIRECT_URL` correspond exactement au callback déclaré
  dans l'IdP ;
- vérifier le scope `groups` et les groupes `homelab_guard_admin` /
  `homelab_guard_user` ;
- vérifier les **grant types** Authorization Code (+ Refresh Token) ;
- vérifier l'heure/TLS et l'accessibilité de l'issuer depuis Guard.

**Résolution :** corriger la configuration OIDC puis redémarrer le conteneur.
Voir [`OIDC.md`](OIDC.md).

---

## 8. HTTPS/Cloudflare/WebSocket

**Symptômes :** 502/504, page qui charge, terminal qui se déconnecte, tunnel
Cloudflare qui ne répond pas.

**Diagnostic :**

- tester l'upstream NPM `homelab-guard:9015` depuis le réseau Docker privé ;
- vérifier l'ingress du tunnel Cloudflare et le DNS ;
- une erreur **Cloudflare 1033** signifie que `cloudflared` n'est pas connecté à
  l'edge : vérifier `docker ps --filter name=cloudflared` sur l'hôte du tunnel,
  redémarrer le conteneur s'il est arrêté, puis vérifier les logs
  (`Registered tunnel connection`). Le catalogue Guard affiche alors les
  services publiés en **dégradé** tant que le tunnel est absent ;
- vérifier que les WebSockets `/ws/` et `/ws/ssh/` sont autorisés et que les
  timeouts sont assez longs ;
- si l'upgrade WebSocket navigateur renvoie `403`, vérifier que `Origin`
  correspond à l'URL publique et renseigner `GUARD_PUBLIC_URL` (ou
  `GUARD_ALLOWED_ORIGINS` si le proxy réécrit `Host`) ;
- tester le point d'entrée public, puis le health check interne via
  `docker exec` si nécessaire.

**Résolution :** corriger le tunnel, le DNS, le proxy ou les WebSockets. Voir
[`CLOUDFLARE.md`](CLOUDFLARE.md) et [`SECURITY.md`](SECURITY.md).

---

## 9. IA indisponible

**Symptômes :** worker hors ligne, « models point de terminaison returned HTTP … », aucun
modèle dans les réglages, génération en échec.

**Diagnostic :**

- vérifier l'état du worker dans **Réglages → IA** ;
- tester le point de terminaison depuis Guard :
  ```bash
  curl -fsS http://<endpoint>/models
  ```
- vérifier la clé API, l'URL de base, le chemin `/models` et le modèle ;
- pour Ollama/LiteLLM local, vérifier l'adresse vue depuis le conteneur
  (`host.docker.internal` pour Docker, `host.containers.internal` pour Podman) ;
- vérifier que le modèle sélectionné existe dans la liste.

**Résolution :** corriger le point de terminaison ou la clé, puis **Récupérer les modèles**
et sélectionner le modèle avec le filtre. Voir [`AI.md`](AI.md).

---

## 10. `MASTER_KEY`, données et SQLite

**Symptômes :** secrets illisibles, `database is locked`, erreurs d'écriture,
restauration incomplète.

**Diagnostic :**

- vérifier que `MASTER_KEY` est présent dans `.env` et n'a pas changé ;
- vérifier les permissions de `../data` :
  ```bash
  ls -ln ../data
  docker compose exec homelab-guard id
  ```
- vérifier l'espace disque : `df -h` ;
- consulter les journaux et les fichiers `*.db-wal` / `*.db-shm`.

**Causes probables :** clé perdue/changée, répertoire non inscriptible (uid
10001 pour Docker), disque plein, sauvegarde restaurée sans la bonne clé.

**Résolution :** restaurer la sauvegarde et la `MASTER_KEY` d'origine ; corriger
les permissions ; libérer de l'espace. Voir
[`BACKUP-RESTORE.md`](BACKUP-RESTORE.md) et [`SECURITY.md`](SECURITY.md).

---

## Signaler un problème

Pour un rapport utile, joindre :

- version de Guard (`/api/version`), mode d'installation (Docker/Podman) ;
- versions `docker version` ou `podman version`, système d'exploitation et architecture ;
- journaux Guard et, le cas échéant, journaux de l'agent ;
- symptôme, heure et étapes de reproduction ;
- résultat de [`COMPATIBILITY.md`](COMPATIBILITY.md) pour votre environnement.
