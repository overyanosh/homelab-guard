# Déploiement sur un appareil distant (SSH + Docker)

Script : [`deploy/remote-deploy.sh`](../deploy/remote-deploy.sh)

## Principe

L'image est construite **localement**, puis transférée par
`podman save | ssh 'docker load'` : **aucun registry, aucun login GHCR** n'est
nécessaire sur la machine distante.

## Deux modes

### `agent` — recommandé

Déploie uniquement l'agent, qui s'enregistre auprès de cette instance et
remonte ses conteneurs (socket Docker monté).

```bash
# 1. Créer le jeton dans l'UI : Containers -> ⚙ -> "Déployer un nouvel agent"
# 2. Déployer
GUARD_ENROLL_TOKEN=hlg_xxx \
SSH_KEY=~/.ssh/id_ed25519 \
./deploy/remote-deploy.sh agent user@host
```

### `full` — instance complète et indépendante

Déploie un second Homelab Guard (port 9015, sa propre base SQLite). Il ne voit
que les conteneurs de la machine distante.

```bash
MASTER_KEY=$(openssl rand -hex 32) \
SSH_KEY=~/.ssh/id_ed25519 \
./deploy/remote-deploy.sh full user@host
```

> Conservez la `MASTER_KEY` : sans elle, les secrets stockés dans la base
> distante (agents, SSH, Proxmox) sont définitivement illisibles.

## Exemple (NAS distant)

```bash
MASTER_KEY=$(grep MASTER_KEY ~/.config/homelab-guard/remote-node.env | cut -d= -f2) \
SSH_KEY=~/.ssh/id_ed25519 \
./deploy/remote-deploy.sh full admin@192.0.2.10
```

Résultat :

- `http://192.0.2.10:9015` → UI, version affichée en bas de la barre latérale
- moteur détecté : **`docker`** (via `/version`), plusieurs conteneurs listés
- réseaux multiples correctement détectés
- « Local Host » enregistré et en ligne

## URL du serveur (piège classique)

`GUARD_SERVER_URL` accepte indifféremment :

| Forme | Exemple |
|---|---|
| http(s) (converti automatiquement en ws(s)) | `http://192.0.2.10:9015` |
| websocket explicite | `ws://192.0.2.10:9015` |
| hôte nu (ws par défaut) | `192.0.2.10:9015` |

Si l'agent tourne **sur la même machine** que le serveur (conteneurs séparés),
utilisez la passerelle de l'hôte :

```bash
docker run ... --add-host host.containers.internal:host-gateway \
  -e GUARD_SERVER_URL=http://host.containers.internal:9015 ...
```

### Vérifier qu'un agent se connecte

```bash
docker logs homelab-guard-agent          # doit afficher "Connected to control plane"
curl -s http://<serveur>:9015/api/nodes  # le nœud doit être online:true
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

Le serveur Guard doit être joignable depuis chaque agent sur l'**adresse IP de
l'hôte**, et pas seulement depuis `127.0.0.1` :

```text
http://192.0.2.10:9015
```

L'installation par défaut utilise simplement le port publié :

```bash
docker run -d --name homelab-guard --restart unless-stopped   -p 9015:9015   ...
```

Aucun réseau Docker supplémentaire n'est requis. Le réseau `proxy` n'existe que
sur les installations qui hébergent NPM/cloudflared : il ne faut pas le
considérer comme obligatoire dans les scripts ou la documentation.

Pour un reverse proxy sur le même hôte, deux approches sont valables :

| Approche | Exemple |
|---|---|
| **Adresse IP de l'hôte** (par défaut, sans réseau partagé) | `http://192.0.2.10:9015` |
| Réseau Docker partagé avec NPM/cloudflared | `http://homelab-guard:9015` |

Si Guard est attaché à un réseau Docker **après** sa création :

```bash
docker network connect proxy homelab-guard
```

il faut redémarrer Guard pour que Docker recrée correctement le proxy de port :

```bash
docker restart homelab-guard
```

Symptôme sans ce redémarrage : `127.0.0.1:9015` répond, mais
`<ip-hôte>:9015` renvoie `connection refused` et les agents restent hors ligne.

### Vérification

Depuis la machine qui héberge l'agent :

```bash
curl -s http://<ip-hôte>:9015/api/health
```

Depuis le serveur, sur son **IP LAN** et non `127.0.0.1` :

```bash
curl -s http://<ip-hôte>:9015/api/health
docker port homelab-guard
```

## L'agent se connecte mais l'UI affiche « Cannot connect to the Docker daemon »

L'agent joint bien le serveur (`Connected to control plane`) mais **ne voit pas le
socket Docker** de sa machine : le conteneur agent a été lancé **sans le montage**.

```bash
docker run -d --name homelab-guard-agent --restart unless-stopped \
  -v /var/run/docker.sock:/var/run/docker.sock \   # ← indispensable
  -v homelab-guard-agent-data:/var/lib/homelab-guard-agent \
  -e GUARD_SERVER_URL=http://192.0.2.10:9015 \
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
  -e GUARD_SERVER_URL=http://192.0.2.10:9015 \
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

- Le conteneur tourne avec `--user 0:0` : le socket Docker du NAS est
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
