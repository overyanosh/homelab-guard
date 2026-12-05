# Nœuds, agents et vue consolidée

Homelab Guard affiche et pilote les conteneurs de plusieurs machines depuis une
seule interface.

## Types de nœuds

| Type | Description |
|---|---|
| **Hôte local** | Le serveur Homelab Guard lui-même (Podman ou Docker local). Toujours en ligne. |
| **Agent distant** | Conteneur léger déployé sur une autre machine, connecté en sortie au serveur. |
| **Agent Proxmox** | Agent dédié créé depuis l'onglet Proxmox VE : il joint l'API Proxmox et n'apparaît pas dans les sélecteurs Docker. |

Le sélecteur de nœud affiche une pastille de connexion :

- **🟢 vert** : nœud joignable ;
- **🟠 orange** : agent hors ligne.

## Page Agents

La page **Agents** regroupe le déploiement et la gestion des agents, indépendamment
des conteneurs. Elle affiche pour chaque agent :

- son nom, son état en ligne/hors ligne et son dernier heartbeat ;
- le **moteur détecté** (`docker` ou `podman`) ;
- sa version et ses capacités (`docker`, `exec`, `ssh`, `proxmox`) ;
- les commandes de déploiement Docker et Podman rootless générées avec un jeton
  d'enrôlement affiché une seule fois.

L'agent est **agnostique du moteur** : aucun choix de runtime n'est demandé dans
Guard, il détecte le socket Docker ou Podman au démarrage. La création, le
renommage et la suppression sont réservés aux administrateurs OIDC ; la page
reste consultable en lecture seule pour les autres rôles.

Les agents Proxmox restent gérés depuis l'onglet **Proxmox VE**.

## Vue « Tous les nœuds »

L’option **🌐 Tous les nœuds** agrège dans un seul tableau les conteneurs du NAS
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
