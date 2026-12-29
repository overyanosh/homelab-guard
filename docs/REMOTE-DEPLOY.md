# Déploiement sur un appareil distant (SSH + Docker)

Script : [`deploy/remote-deploy.sh`](../deploy/remote-deploy.sh)

## Principe

L'image est construite **localement**, puis transférée par
`podman save | ssh 'docker load'` : **aucun registry, aucun login GHCR** n'est
nécessaire sur la machine distante.

## Deux modes

### `agent` — conteneur Docker/Podman

Déploie uniquement l'agent conteneurisé, qui s'enregistre auprès de cette
instance et remonte ses conteneurs (socket Docker monté). Pour un hôte Linux
sans Docker/Podman, utiliser l'installateur natif décrit dans
[`NODES.md`](NODES.md#agent-linux-natif).

```bash
# 1. Créer le jeton dans l'UI : Containers -> ⚙ -> "Déployer un nouvel agent"
# 2. Déployer
GUARD_ENROLL_TOKEN=hlg_xxx \
SSH_KEY=~/.ssh/id_ed25519 \
./deploy/remote-deploy.sh agent user@host
```

### `full` — instance complète et indépendante

Déploie un second Homelab Guard (port interne 9015 lié à `127.0.0.1` par
défaut, sa propre base SQLite). Il ne voit que les conteneurs de la machine
distante.

```bash
MASTER_KEY=$(openssl rand -hex 32) \
SSH_KEY=~/.ssh/id_ed25519 \
./deploy/remote-deploy.sh full user@host
```

> Conservez la `MASTER_KEY` : sans elle, les secrets stockés dans la base
> distante (agents, SSH, Proxmox) sont définitivement illisibles.

## Exemple (hôte distant)

```bash
MASTER_KEY=$(grep MASTER_KEY ~/.config/homelab-guard/remote-node.env | cut -d= -f2) \
SSH_KEY=~/.ssh/id_ed25519 \
./deploy/remote-deploy.sh full admin@192.0.2.10
```

Résultat :

- `http://127.0.0.1:9015` sur l'hôte distant (ou l'URL HTTPS du reverse proxy)
  → UI, version affichée en bas de la barre latérale
- moteur détecté : **`docker`** (via `/version`), plusieurs conteneurs listés
- réseaux multiples correctement détectés
- « Local Host » enregistré et en ligne

## URL du serveur (HTTPS public obligatoire pour les agents)

Les agents initient une connexion **sortante** vers le point d'entrée public de
Guard, de préférence via le reverse proxy TLS :

```text
https://guard.example.com   →   wss://guard.example.com/ws/agent
```

`GUARD_SERVER_URL` accepte les formes suivantes :

| Forme | Usage |
|---|---|
| `https://guard.example.com` | **recommandé** : TLS public terminé par NPM |
| `wss://guard.example.com` | websocket explicite |
| `http://192.0.2.10:9015` | diagnostic local uniquement ; jamais pour un agent distant |

Le port `9015` n'est **pas exposé sur le LAN** dans le déploiement de référence.
Il reste accessible uniquement depuis le réseau Docker privé partagé avec NPM
(`homelab-guard:9015`). Un agent ne doit donc plus utiliser l'adresse LAN de l’hôte
et le port 9015.

### Vérifier qu'un agent se connecte

```bash
docker logs homelab-guard-agent          # doit afficher "Connected to control plane" et wss://
curl -s https://guard.example.com/api/nodes  # le nœud doit être online:true
```

Le **jeton d'enrôlement doit être créé sur l'instance cible** (celle qui doit
recevoir l'agent) : un jeton généré sur une autre instance est refusé
(`401 unauthorized agent token`).

## Identité cryptographique de l'agent

L'agent génère une paire X25519 à son premier démarrage. La clé privée est
stockée dans un fichier `0600` sur un volume persistant :

```bash
-v homelab-guard-agent-data:/var/lib/homelab-guard-agent
```

Variables :

| Variable | Défaut | Rôle |
|---|---|---|
| `GUARD_AGENT_KEY_FILE` | `/var/lib/homelab-guard-agent/agent.key` | Fichier d'identité X25519 de l'agent |
| `GUARD_SERVER_URL` | — | URL du serveur Guard |
| `GUARD_ENROLL_TOKEN` | — | Jeton d'enrôlement (distinct de l'identité) |

Ne jamais placer la clé privée dans une variable d'environnement, un argument de
processus, un log ou une réponse API. Sans volume persistant, une recréation du
conteneur perd l'identité et Guard refuse la nouvelle clé sans rotation admin.

## Connectivité réseau de Guard vers les agents

Le flux est toujours initié par l'agent :

```text
agent → WSS sortant → NPM (443) → réseau Docker privé → Guard:9015
```

Guard **ne joint jamais** l'agent ni les cibles SSH en TCP. Le port `9015` ne
doit pas être publié sur l'hôte : NPM et Guard partagent un réseau Docker privé
et NPM relaie vers `http://homelab-guard:9015` (WebSockets activés).

Pour un déploiement de référence derrière NPM :

```bash
docker network connect proxy homelab-guard
```

Puis, dans NPM, utiliser l'upstream `homelab-guard:9015` avec TLS public sur
`443`. Ne pas utiliser `http://<ip-lan>:9015` comme URL d'agent.

### Vérification

Depuis un poste ou un agent :

```bash
curl -s https://guard.example.com/api/health
```

Le port interne ne doit plus répondre depuis le LAN :

```bash
curl -s --max-time 3 http://<ip-hôte>:9015/api/health   # doit échouer
docker port homelab-guard                               # ne doit rien publier sur 9015
```

## L'agent se connecte mais l'UI affiche « Cannot connect to the Docker daemon »

L'agent joint bien le serveur (`Connected to control plane`) mais **ne voit pas le
socket Docker** de sa machine : le conteneur agent a été lancé **sans le montage**.

```bash
docker run -d --name homelab-guard-agent --restart unless-stopped \
  -v /var/run/docker.sock:/var/run/docker.sock \   # ← indispensable
  -v homelab-guard-agent-data:/var/lib/homelab-guard-agent \
  -e GUARD_SERVER_URL=https://guard.example.com \
  -e GUARD_ENROLL_TOKEN=<jeton de l'instance> \
  ghcr.io/overyanosh/homelab-guard-agent:latest
```

L'agent actuel :

- **détecte automatiquement** le socket (`/var/run/docker.sock`, socket rootless
  `/run/user/<uid>/docker.sock`, socket Podman…) sauf si `DOCKER_HOST` est défini ;
- journalise `Docker endpoint: …` et, si aucun socket n'est trouvé, la liste des
  chemins testés ;
- renvoie à l'UI un message **actionnable** (monter le socket / définir
  `DOCKER_HOST` / ajouter le groupe docker) au lieu du message brut.

Cas particuliers :

| Situation | Solution |
|---|---|
| Docker **rootless** | `-e DOCKER_HOST=unix:///run/user/<uid>/docker.sock` |
| Podman | `-v /run/user/<uid>/podman/podman.sock:/var/run/docker.sock` |
| `permission denied` sur le socket | `--group-add $(stat -c %g /var/run/docker.sock)` ou `--user 0:0` |

Exemple concret (socket `root:docker`, gid **`<gid>`**) :

```bash
sudo docker run -d --name homelab-guard-agent --restart unless-stopped \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v homelab-guard-agent-data:/var/lib/homelab-guard-agent \
  --group-add <gid> \
  -e GUARD_SERVER_URL=https://guard.example.com \
  -e GUARD_ENROLL_TOKEN=<jeton de l'instance> \
  ghcr.io/overyanosh/homelab-guard-agent:latest
```

L'agent doit journaliser `Docker API reachable (unix:///var/run/docker.sock)`
dans les versions récentes. Sinon il indique précisément s'il manque le montage ou les
droits.

## Ce qu'un agent distant permet de faire

| Action | Disponible |
|---|---|
| Lister les conteneurs (exécution, réseaux, ports) | ✅ |
| Démarrer / arrêter / redémarrer / suspendre / reprendre | ✅ |
| Voir les journaux | ✅ |
| Supprimer un conteneur | ✅ |
| Test et mise à jour (pipeline en bac à sable) | ✅ |
| Éditer / redéployer une stack | ✅ |
| Éditer le compose | ✅ (local et distant) |

Les stacks distantes sont reconnues via les labels `guard.stack` / `guard.service`
ou, à défaut, via les labels compose natifs
`com.docker.compose.project` / `com.docker.compose.service` (projets déployés
hors Homelab Guard).

L'agent refuse toute action sur **son propre conteneur** pour éviter de se couper
en pleine requête. L'image de l'agent doit être à jour (`:latest`) et compatible avec la version du serveur.

## Lire les fichiers compose/.env d'origine

> Détails complets (ordre de résolution, note de sécurité, arborescence
> recommandée) : [`COMPOSE-FILES.md`](COMPOSE-FILES.md).

Par défaut, le conteneur ne voit que le **socket Docker**, pas le système de
fichiers de l'hôte : le compose et le `.env` d'un projet déployé par
`docker compose` sont donc reconstruits depuis les conteneurs.

Pour lire les **fichiers d'origine**, montez le répertoire des projets en
lecture seule et indiquez le point de montage via `GUARD_HOST_ROOT` :

```bash
docker run ... \
  -v /srv/stacks:/host/srv/stacks:ro \
  -e GUARD_HOST_ROOT=/host \
  ...
```

Les chemins des labels `com.docker.compose.project.*` (`/srv/stacks/hermes/…`)
sont alors traduits en `/host/srv/stacks/hermes/…`. La modale affiche
« Définition lue depuis les fichiers d'origine » au lieu de reconstruire.

Agent distant : ajoutez les mêmes options au conteneur agent.

## Sauvegarde des agents

Le jeton d'enrôlement et l'URL du serveur sont des secrets d'exploitation.
Sauvegardez l'environnement du conteneur agent (`GUARD_SERVER_URL`,
`GUARD_ENROLL_TOKEN`, montages) et la base Guard, qui connaît les nœuds
enregistrés. La procédure complète est décrite dans
[`BACKUP-RESTORE.md`](BACKUP-RESTORE.md).

## Notes d'exploitation

- Le conteneur tourne avec `--user 0:0` : le socket Docker de l’hôte est
  `root:docker (0660)` et le volume nommé `/data` appartient à root. Pour
  durcir : `--group-add <gid du groupe docker>` + `chown 10001:10001` sur le
  volume.
- Mise à jour : relancer la même commande (le conteneur est recréé).
- Suppression :
  ```bash
  ssh user@host 'docker rm -f homelab-guard && docker volume rm homelab-guard-data'
  ```
- L'instance distante est **indépendante** : pour une supervision croisée,
  préférez le mode `agent`.
