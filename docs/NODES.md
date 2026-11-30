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

## Vue « Tous les nœuds »

L’option **🌐 Tous les nœuds** agrège dans un seul tableau les conteneurs du NAS
et de tous les agents enregistrés.

- un champ de recherche, à droite des onglets Containers, filtre les lignes sur
  le nom, l’image, l’état, le moteur, les réseaux, les ports, le nœud et les
  labels Guard ;
- une colonne **Nœud** apparaît et peut être utilisée pour trier ;
- chaque action est routée vers le bon nœud : démarrer/arrêter, logs, compose,
  Test & Update, suppression ;
- les IDs de conteneurs identiques entre deux hôtes sont gérés sans collision ;
- les opérations qui nécessitent un nœud précis — création de conteneur,
  stacks, réseaux, images, volumes — sont désactivées dans cette vue. Sélectionnez
  un nœud pour les réactiver.

Les agents hors ligne ne contribuent pas à la liste tant qu’ils ne sont pas
reconnectés ; leur pastille reste orange dans le sélecteur.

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
  -e GUARD_SERVER_URL=https://guard.example.com \
  -e GUARD_ENROLL_TOKEN=hlg_xxx \
  ghcr.io/overyanosh/homelab-guard-agent:latest
```

L’ancienne instance n’écoute alors plus sur le port 9015 ; elle apparaît comme
agent dans le serveur cible. Ses données restent dans `data/` pour un retour
arrière éventuel.
