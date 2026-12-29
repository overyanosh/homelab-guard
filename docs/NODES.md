# Nœuds, agents et vue consolidée

Homelab Guard affiche et pilote les conteneurs de plusieurs machines depuis une
seule interface.

## Types de nœuds

| Type | Description |
|---|---|
| **Hôte local** | Le serveur Homelab Guard lui-même (Podman ou Docker local). Toujours en ligne. |
| **Agent conteneurisé** | Conteneur Docker/Podman déployé sur une autre machine, connecté en sortie au serveur. |
| **Agent Linux natif** | Binaire et service systemd, sans Docker/Podman obligatoire. Relais SSH de base ; capacités Docker/Podman optionnelles. |
| **Agent Proxmox** | Agent Linux natif doté de la capacité Proxmox : il joint l'API Proxmox et reste visible dans la page Agents. |

Le sélecteur de nœud affiche une pastille de connexion :

- **🟢 vert** : nœud joignable ;
- **🟠 orange** : agent hors ligne.

## Page Agents

La page **Agents** regroupe le déploiement et la gestion des agents, indépendamment
des conteneurs. Elle affiche pour chaque agent :

- son nom, son état en ligne/hors ligne et son dernier heartbeat ;
- son **mode d'installation** (conteneur ou Linux natif) ;
- le **moteur détecté** (`docker`, `podman` ou `linux`) ;
- sa version et ses capacités réellement actives (`docker`, `exec`, `ssh`,
  `proxmox`) ;
- les commandes de déploiement adaptées au mode choisi, avec un jeton
  d'enrôlement affiché une seule fois.

Le mode d'installation et les capacités sont distincts. Un agent Linux natif
démarre avec le relais SSH et un heartbeat minimal, même sans Docker/Podman ni
Proxmox. L'accès à un moteur de conteneurs est une capacité optionnelle,
accordée explicitement côté Guard et côté système. La création, le renommage, la
suppression et l'activation des capacités sont réservés aux administrateurs
OIDC ; la page reste consultable en lecture seule pour les autres rôles.

Les agents Proxmox restent configurables depuis l'onglet **Proxmox VE**, mais
apparaissent aussi dans la page **Agents** comme agents Linux natifs dotés de la
capacité Proxmox.

## Agent Linux natif

L'installateur natif est disponible à l'adresse
`https://guard.example.com/install/linux-agent.sh`. Il installe le binaire et le
service systemd, vérifie le SHA-256 et crée l'utilisateur système
`homelab-guard`.

```bash
curl -fsSL 'https://guard.example.com/install/linux-agent.sh' | sh -s -- \
  --server 'https://guard.example.com' \
  --enroll-token 'hlg_...'
```

Le mode de base fournit le relais SSH. Pour une capacité Docker/Podman, il faut
aussi autoriser l'utilisateur de l'agent à accéder au socket, puis activer la
capacité dans Guard. L'option `--docker-group` de l'installateur est explicite :

```bash
# Docker rootful : avertissement, accès équivalent à root
... --docker-group docker
```

Si l'agent a déjà été installé **sans** `--docker-group`, Docker reste
inaccessible et l'agent journalise :

```text
permission denied while trying to connect to the Docker daemon socket at unix:///var/run/docker.sock
```

Ajouter le compte de service au groupe du socket, puis redémarrer :

```bash
sudo usermod -aG docker homelab-guard
sudo systemctl restart homelab-guard-agent
```

Vérifier :

```bash
id homelab-guard                 # doit contenir (docker)
sudo journalctl -u homelab-guard-agent -n 20 | grep -i docker
# attendu : Docker API reachable (unix:///var/run/docker.sock)
```

Le message `--group-add` / `--user 0:0` affiché par l'agent concerne les
**agents conteneurisés**, pas le service natif. Si le groupe du socket n'est pas
`docker`, utiliser son nom ou son GID :

```bash
getent group "$(stat -c '%G' /var/run/docker.sock)"
sudo usermod -aG <groupe> homelab-guard
```

La capacité `docker` doit aussi être autorisée pour le nœud dans Guard
(Agents → capacités). Le groupe `docker` est équivalent à root sur l'hôte :
l'accorder explicitement.

Pour Podman rootless, l'installateur peut vérifier l'utilisateur et son socket
avant de démarrer l'agent :

```bash
... --podman-user '<utilisateur>'
```

Il vérifie que l'utilisateur existe, que le socket
`/run/user/<uid>/podman/podman.sock` est présent et lisible par cet utilisateur,
puis fait tourner le service sous ce compte avec `XDG_RUNTIME_DIR` et
`DOCKER_HOST` adaptés. Un chemin explicite peut être fourni avec
`--podman-socket`. Pour un socket non standard, utiliser `--docker-host` et les
permissions correspondantes. Aucun socket proxy n'est ajouté.

La capacité Proxmox peut être installée directement sur le même agent avec les
options `--proxmox-url`, `--proxmox-token-id` et `--proxmox-token-secret`.

### Service utilisateur sans root

Sur un poste où l’on ne veut pas créer de service système, l’agent peut tourner
comme service `systemd --user` sous l’utilisateur propriétaire du Podman
rootless. Cette variante est adaptée à un poste de travail Linux : binaire dans
`~/.local/bin/homelab-guard-agent`, configuration `0600` dans
`~/.config/homelab-guard/agent.env`, identité dans
`~/.local/state/homelab-guard-agent/agent.key` via `GUARD_AGENT_KEY_FILE`.

Le service utilisateur doit définir `DOCKER_HOST` vers
`unix:///run/user/<uid>/podman/podman.sock` et `XDG_RUNTIME_DIR` vers
`/run/user/<uid>`. Le linger doit être activé pour que le service survive à la
fermeture de session. Le socket reste vérifié par `--podman-user` lors de
l’installation système ; en mode utilisateur, l’agent tourne déjà sous le bon
compte.

## Vue « Tous les nœuds »

L’option **🌐 Tous les nœuds** agrège dans un seul tableau les conteneurs de l’hôte local
et de tous les agents enregistrés.

- un champ de recherche, à droite des onglets Conteneurs, filtre les lignes de
  **tous les onglets** : conteneurs, stacks, réseaux, images et volumes. Pour les
  conteneurs, il couvre le nom, l’image, l’état, le moteur, les réseaux, les
  ports, le nœud, la stack et les labels Guard ;
- une colonne **Nœud** apparaît et peut être utilisée pour trier ;
- chaque action est routée vers le bon nœud : démarrer/arrêter, journaux, compose,
  Test et mise à jour, suppression ;
- les IDs de conteneurs identiques entre deux hôtes sont gérés sans collision ;
- les opérations qui nécessitent un nœud précis — création de conteneur,
  stacks, réseaux, images, volumes — sont désactivées dans cette vue. Sélectionnez
  un nœud pour les réactiver.

Les agents hors ligne ne contribuent pas à la liste tant qu’ils ne sont pas
reconnectés ; leur pastille reste orange dans le sélecteur.

### Agent hors ligne : vérifier l’accès HTTPS public

Si l’agent tourne mais apparaît hors ligne :

1. vérifier que le conteneur agent est `Up` :
   `docker ps --filter name=homelab-guard-agent` ;
2. lire ses journaux :
   `docker logs --tail 50 homelab-guard-agent` ;
3. l’agent doit afficher une connexion vers le point d’entrée public, par
   exemple `Connected to control plane: wss://guard.example.com` ;
4. depuis la machine de l’agent, tester le health check public :
   `curl -s https://guard.example.com/api/health`.

L’URL d’agent doit être le **point d’entrée HTTPS/WSS du reverse proxy**, pas
l’adresse LAN du serveur ni le port 9015. Le port interne reste privé au réseau
Docker partagé avec NPM (`homelab-guard:9015`).

Si l’agent utilise encore `http://<ip-lan>:9015`, le remplacer par
`https://guard.example.com` puis recréer le conteneur en conservant le volume
d’identité :

```bash
docker stop homelab-guard-agent && docker rm homelab-guard-agent
docker run -d --name homelab-guard-agent --restart unless-stopped \
  --group-add "$(stat -c %g /var/run/docker.sock)" \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v homelab-guard-agent-data:/var/lib/homelab-guard-agent \
  -e GUARD_SERVER_URL=https://guard.example.com \
  -e GUARD_ENROLL_TOKEN=<jeton de l'agent> \
  ghcr.io/overyanosh/homelab-guard-agent:latest
```

Vérifier côté serveur que le port interne n’est plus publié :

```bash
docker port homelab-guard          # ne doit rien afficher pour 9015
curl -s --max-time 3 http://<ip-lan>:9015/api/health   # doit échouer
```

## Renommer un agent

Dans **Réglages → Docker / Podman / Swarm → Agents enregistrés** :

1. cliquez sur **Renommer** sur la ligne concernée ;
2. saisissez le nouveau nom ;
3. validez avec **Entrée** ou le bouton ✓, annulez avec **Échap**.

Le nom est unique (80 caractères maximum) et repris immédiatement dans le
sélecteur. Le statut « local » est stocké indépendamment du nom : renommer
l’agent local ne le rend ni supprimable ni hors ligne.

## Passer une instance complète en agent

Une machine qui exécutait une instance complète peut devenir un simple agent
d’un serveur existant :

1. créer un jeton d’enrôlement sur le serveur cible ;
2. arrêter l’ancien conteneur serveur (conserver son répertoire `data/`) ;
3. lancer l’agent avec le socket Docker/Podman et le jeton :

```bash
podman run -d --name homelab-guard-agent --restart unless-stopped \
  --user 0:0 --security-opt label=disable \
  -v /var/run/docker.sock:/var/run/docker.sock \
  -v homelab-guard-agent-data:/var/lib/homelab-guard-agent \
  -e GUARD_SERVER_URL=https://guard.example.com \
  -e GUARD_ENROLL_TOKEN=hlg_xxx \
  ghcr.io/overyanosh/homelab-guard-agent:latest
```

L’ancienne instance n’écoute alors plus sur le port 9015 ; elle apparaît comme
agent dans le serveur cible. Ses données restent dans `data/` pour un retour
arrière éventuel.
