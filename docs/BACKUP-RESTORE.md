# Sauvegarde et restauration

Homelab Guard stocke ses définitions dans une base **SQLite** : stacks,
composes, `.env`, réglages, nœuds, hôtes SSH, clusters Proxmox. Sauvegarder
Guard, c’est donc sauvegarder **la configuration déployée** des stacks gérées
par Guard.

Ce document décrit précisément ce qu’il faut sauvegarder, comment le faire de
façon cohérente, et dans quel ordre restaurer.

> **À retenir.** La base Guard ne contient **pas** les volumes de données des
> applications, ni `MASTER_KEY`, ni les images Docker, ni les configurations
> NPM/Authentik/Cloudflare/Tailscale. Une sauvegarde complète = base Guard +
> données + secrets + configuration des services d’infra.

Voir aussi [`SECURITY.md`](SECURITY.md).

## Conventions de chemins

Les exemples utilisent des variables, à adapter à votre hôte :

```bash
export DOCKER_DATA_DIR=/srv/docker  # composes, appdata, données Docker
export BACKUP_DIR=/srv/backups
export MEDIA_DIR=/srv/media         # si utilisé
```

Les valeurs réelles de l'installation de référence sont centralisées dans
[`INSTANCE-NOTES.md`](INSTANCE-NOTES.md). Elles ne sont pas des prérequis.

---

## 1. Ce que contient la base Guard

Fichier : `/data/homelab-guard.db` dans le conteneur, stocké sur l’hôte dans le
volume `homelab-guard-data` ou le bind mount `../data` selon le déploiement.

| Table | Contenu |
|---|---|
| `stacks` | nom, YAML du compose, `.env` des stacks créées/éditées dans Guard |
| `compose_files` | composes par conteneur |
| `compose_env` | `.env` par conteneur |
| `settings` | réglages, points de terminaison IA, secrets chiffrés |
| `agent_nodes` | nœuds et agents enregistrés |
| `ssh_hosts` | hôtes SSH |
| `proxmox_clusters` | clusters Proxmox |

La base est en mode **WAL** : les écritures récentes peuvent se trouver dans
`homelab-guard.db-wal`. Une copie du seul fichier `.db` pendant que Guard tourne
peut donc être incomplète.

---

## 2. Ce qu’il faut sauvegarder

| Élément | Emplacement typique | Pourquoi |
|---|---|---|
| Base Guard + WAL/SHM | volume `homelab-guard-data` ou bind mount `../data` (ex. `$DOCKER_DATA_DIR/.../volumes/homelab-guard-data/_data`) | Stacks, composes, `.env`, réglages |
| `MASTER_KEY` | variable d’environnement du conteneur Guard | Déchiffre les secrets stockés |
| Env Guard | `MASTER_KEY`, `OIDC_*`, éventuels réglages | Recréer le conteneur à l’identique |
| Volumes de données | `.../volumes/<nom>/_data` (ex. `ciso_db_data`) | Bases, uploads, caches |
| Bind mounts | `$DOCKER_DATA_DIR/...`, `$MEDIA_DIR/...` | Données applicatives et médias |
| NPM | `$DOCKER_DATA_DIR/appdata/npm` | Proxy hosts, certificats, listes d’accès |
| Authentik | volume/données de votre déploiement | Comptes, fournisseur OIDC |
| Cloudflare / Tailscale | configuration + jetons | Tunnel, DNS, VPN |
| Agents distants | env du conteneur agent (`GUARD_SERVER_URL`, `GUARD_ENROLL_TOKEN`) | Reconnexion des nœuds |
| Images | références/digests | Reproductibilité |

### Ce que la base ne remplace pas

- les **volumes de données** des stacks ;
- les **fichiers** d’autres stacks déployées hors Guard (leurs définitions ne
  sont pas dans la base) ;
- `MASTER_KEY` et les secrets d’environnement ;
- les images, certificats et configurations des services d’infra.

---

## 3. Méthodes de sauvegarde

> Les commandes utilisent `docker` et le volume nommé `homelab-guard-data` par
> souci de concision. Avec le compose actuel (bind mount `../data`), remplacer
> `-v homelab-guard-data:/data` par `-v ../data:/data`. En Podman rootless,
> remplacer `docker` par `podman`, `docker compose` par `podman compose` et
> adapter les chemins. Les principes de cohérence restent identiques.

### 3.1 À froid (la plus simple et la plus sûre)

On arrête Guard le temps de copier le volume : aucun risque de copie
incohérente.

```bash
docker stop homelab-guard

docker run --rm \
  -v homelab-guard-data:/data:ro \
  -v "$BACKUP_DIR":/backup \
  alpine tar czf "/backup/homelab-guard-$(date +%F-%H%M).tgz" -C /data .

docker start homelab-guard
```

### 3.2 À chaud avec SQLite `.backup`

Guard peut rester en ligne. La commande utilise l’API de sauvegarde SQLite, qui
produit un fichier cohérent même avec le WAL.

```bash
docker exec homelab-guard python -c \
  "import sqlite3; s=sqlite3.connect('/data/homelab-guard.db'); \
   d=sqlite3.connect('/data/homelab-guard-backup.db'); s.backup(d); d.close()"

docker cp homelab-guard:/data/homelab-guard-backup.db \
  "$BACKUP_DIR/homelab-guard-$(date +%F-%H%M).db"

docker exec homelab-guard rm -f /data/homelab-guard-backup.db
```

Vérifier ensuite l’intégrité :

```bash
docker exec homelab-guard python -c \
  "import sqlite3; print(sqlite3.connect('/data/homelab-guard.db') \
   .execute('pragma integrity_check').fetchone())"
```

### 3.3 Volumes de données

Pour un volume nommé :

```bash
docker stop ciso-assistant-db
docker run --rm \
  -v ciso_db_data:/data:ro \
  -v "$BACKUP_DIR":/backup \
  alpine tar czf "/backup/ciso_db_data-$(date +%F).tgz" -C /data .
docker start ciso-assistant-db
```

Pour un bind mount (`$DOCKER_DATA_DIR/...`, `$MEDIA_DIR/...`), utiliser la
sauvegarde de l’hôte (rsync, instantané, outil NAS) en excluant les caches.

### 3.4 Instantanés

Si le stockage le permet (BTRFS/ZFS, instantané NAS), prendre un instantané avant
chaque mise à jour. Un instantané reste sur le même stockage : il ne remplace pas
une sauvegarde hors site.

### 3.5 Quatre niveaux de sauvegarde

Une sauvegarde « existe » à plusieurs niveaux. Il faut les distinguer pour ne pas
croire protégé ce qui ne l’est pas :

| Niveau | Ce que cela garantit | Comment le vérifier | Ce que cela ne garantit pas |
|---|---|---|---|
| **Cohérente** | La base et les fichiers sont copiés dans un état utilisable (arrêt ou `.backup` SQLite, WAL inclus). | `pragma integrity_check` retourne `ok` ; l’archive s’ouvre. | La validité des données applicatives. |
| **Chiffrée** | L’archive est illisible sans la clé de chiffrement. | Déchiffrement testé avec la clé conservée séparément. | La disponibilité de la clé en cas d’incident. |
| **Hors site** | Une copie existe sur un autre support et un autre site. | Restauration depuis la copie hors site, pas depuis l’original. | La cohérence si la copie a été faite à chaud sans précaution. |
| **Restauration testée** | La procédure complète a déjà fonctionné sur une VM ou un hôte de secours. | Base, stacks, agents, SSH et une application exposée sont vérifiés. | Une restauration sur une version ou un matériel différent. |

Exemples de chiffrement et de copie hors site :

```bash
# Chiffrement avec age (clé publique dans un coffre)
age -r "age1..." -o homelab-guard-2026-12-02.tgz.age homelab-guard-2026-12-02.tgz

# Chiffrement avec gpg
gpg --encrypt --recipient guard-backup@example.com homelab-guard-2026-12-02.tgz

# Copie hors site (exemple avec rclone)
rclone copy homelab-guard-2026-12-02.tgz.age remote:backups/homelab-guard/
```

> Une archive chiffrée dont la clé est perdue est une archive perdue. Conserver
> la clé de chiffrement **séparément** de l’archive et de `MASTER_KEY`.

### 3.6 Règle 3-2-1

- **3** copies des données ;
- **2** supports différents ;
- **1** copie hors site (chiffrée).

Chiffrer les archives contenant des `.env`, des bases ou `MASTER_KEY`
(`age`, `gpg`, `openssl`).

---

## 4. Restauration

### 4.1 Pré-requis

- Docker ou Podman installé ;
- l’image Guard (idéalement la même version que la sauvegarde) ;
- les variables d’environnement d’origine, **notamment `MASTER_KEY`** ;
- les réseaux externes (`proxy`) et volumes externes recréés ;
- le **mode de déploiement** connu : Docker Compose, Docker avec `--user 0:0`
  (mode historique) ou Podman rootless.

### 4.2 Identifier l’utilisateur effectif

Le propriétaire de `/data` doit correspondre à l’utilisateur avec lequel Guard
tourne réellement. Trois modes coexistent :

| Mode | Fichier / commande | Utilisateur effectif | Propriétaire attendu de `/data` |
|---|---|---|---|
| **Docker Compose** (recommandé) | `deploy/docker-compose.yml` | `guard` (uid **10001**), défini par `USER` dans l’image | `10001:10001` |
| **Docker avec `--user 0:0`** (mode historique) | `docker run --user 0:0 …` | `root` | `0:0` |
| **Podman rootless** | `deploy/docker-compose-podman.yml` (`userns_mode: keep-id`) | uid `10001` **mappé sur l’utilisateur hôte** | utilisateur hôte |

Vérifier avant toute manipulation :

```bash
# Utilisateur effectif dans le conteneur
docker exec homelab-guard id
# ou
podman exec homelab-guard id

# Utilisateur déclaré par l'image (vide = utilisateur par défaut, guard/10001)
docker inspect -f '{{.Config.User}}' homelab-guard

# Propriétaire du répertoire de données sur l'hôte
stat -c '%u:%g %n' data
# Podman rootless : voir le montage dans l'espace de noms
podman unshare stat -c '%u:%g %n' data
```

> Ne pas se fier uniquement à `Config.User` : un `--user` passé sur la ligne de
> commande, ou l’option `user:` d’un compose, peut le remplacer.

### 4.3 Ordre recommandé

1. **Préparer l’emplacement des données** selon le mode de déploiement.

   **Bind mount `../data` (Docker Compose et Podman Compose actuels)** :

   ```bash
   mkdir -p ../data
   sudo tar xzf "$BACKUP_DIR/homelab-guard-AAAA-MM-JJ.tgz" -C ../data

   # Docker Compose : uid 10001
   sudo chown -R 10001:10001 ../data
   sudo chmod -R u+rwX,go-rwx ../data

   # Podman rootless : rester propriétaire de l'utilisateur hôte
   # chown -R "$(id -u):$(id -g)" ../data
   ```

   **Volume nommé `homelab-guard-data` (déploiements plus anciens)** :

   ```bash
   docker volume create homelab-guard-data
   docker run --rm \
     -v homelab-guard-data:/data \
     -v "$BACKUP_DIR":/backup:ro \
     alpine sh -c 'tar xzf /backup/homelab-guard-AAAA-MM-JJ.tgz -C /data'

   docker run --rm -v homelab-guard-data:/data \
     alpine sh -c 'chown -R 10001:10001 /data && chmod -R u+rwX,go-rwx /data'
   ```

   > Podman rootless : pour un volume nommé, utiliser
   > `podman unshare chown -R 0:0 "$(podman volume inspect -f '{{.Mountpoint}}' homelab-guard-data)"`.

2. **Vérifier la propriété** avant de démarrer (voir 4.2) :

   ```bash
   stat -c '%u:%g %n' ../data            # bind mount
   docker run --rm -v homelab-guard-data:/data alpine stat -c '%u:%g %n' /data
   ```

3. **Restaurer les volumes de données** et les bind mounts des applications.
4. **Recréer les réseaux externes** (ex. `docker network create proxy`) et les
   volumes externes.
5. **Recréer le conteneur Guard** avec le même environnement et les mêmes
   montages, selon le mode :

   **Docker Compose (recommandé)** — le fichier `deploy/docker-compose.yml`
   utilise l’utilisateur `guard` (uid 10001) de l’image et le bind mount
   `../data` :

   ```bash
   cd deploy
   MASTER_KEY="$(cat /chemin/vers/master.key)" docker compose up -d
   ```

   **Docker avec `--user 0:0` (mode historique uniquement)** — à réserver aux cas où
   le socket Docker exige root ; cela augmente l’impact d’une compromission :

   ```bash
   docker run -d --name homelab-guard --restart unless-stopped \
     --user 0:0 -p 127.0.0.1:9015:9015 --env-file /root/guard.env \
     -v homelab-guard-data:/data \
     -v "$DOCKER_DATA_DIR":/host/srv/docker:ro \
     -v /var/run/docker.sock:/var/run/docker.sock \
     homelab-guard:local
   ```

   **Podman rootless** — conserver le mapping `keep-id` et le bind mount
   `../data` :

   ```bash
   cd deploy
   podman compose -f docker-compose-podman.yml up -d
   ```

   > Ne pas mélanger les modes : un volume restauré pour uid 10001 ne doit pas
   > être relancé avec `--user 0:0` sans corriger les droits, et inversement.

6. **Démarrer** et vérifier :
   - `GET /api/health` → `200` ;
   - connexion OIDC ;
   - liste des stacks et des conteneurs ;
   - nœuds/agents en ligne.
7. **Redéployer les stacks** si nécessaire : la base contient les définitions,
   mais les conteneurs peuvent avoir été perdus.
8. **Faire reconnecter les agents distants** avec leur configuration d’origine.

### 4.4 Retour arrière : conteneur, données et stack

Un « rollback » ne désigne pas la même chose selon ce que l’on restaure :

| Niveau | Action | Ce qui est restauré | Condition |
|---|---|---|---|
| **Conteneur** | Revenir à l’image précédente ou relancer **Test et mise à jour**. | Image et configuration ; les données restent en place. | Ne suffit pas si l’application a migré son schéma ou écrit des données incompatibles. |
| **Données** | Restaurer les volumes ou la base applicative depuis une sauvegarde cohérente. | Données applicatives. | Doit être cohérent avec la version de l’image et le compose ; arrêter le service avant. |
| **Stack complète** | Restaurer compose, `.env`, images, volumes, réseaux et secrets dans l’ordre. | L’ensemble de la stack. | Exige une sauvegarde testée et l’identification précise des versions. |

> **Attention.** Un retour arrière de conteneur ne garantit **pas** la
> compatibilité des données avec l’ancienne version de l’application. Une
> migration de schéma, un format de fichier modifié ou une écriture partielle
> peuvent rendre l’ancienne image inutilisable. Pour les services avec état,
> sauvegarder les volumes **avant** la mise à jour et tester la restauration des
> données séparément.

### 4.5 Cas particuliers

- **`MASTER_KEY` perdue** : les secrets chiffrés (clés SSH, points de terminaison IA, jetons
  Cloudflare/Tailscale) ne sont plus déchiffrables. Il faut les ressaisir.
- **Base restaurée mais conteneurs absents** : Guard les affichera comme
  supprimés ; redéployer depuis l’onglet Stacks.
- **Stacks déployées hors Guard** : leurs définitions ne sont pas dans la base ;
  restaurer leurs fichiers d’origine.
- **Agents distants** : la base connaît les nœuds, mais chaque agent doit être
  recréé avec son jeton et son URL de serveur.

---

## 5. Vérification après restauration

- `pragma integrity_check` sur la base ;
- `GET /api/docker/stacks` : les stacks attendues sont présentes ;
- `GET /api/nodes` : les agents sont en ligne ;
- un `Test et mise à jour` sur un service non critique ;
- une connexion SSH depuis le bastion ;
- un accès à une application exposée via NPM.

---

## 6. Bonnes pratiques

- sauvegarder **avant** chaque mise à jour de Guard ou d’une stack ;
- tester une restauration sur une VM ou un hôte de secours au moins une fois ;
- conserver plusieurs générations (7 jours, 4 semaines, 12 mois) ;
- chiffrer les archives et protéger la clé de chiffrement ;
- séparer la sauvegarde de `MASTER_KEY` de celle de la base ;
- documenter les chemins, les réseaux et volumes externes ;
- vérifier l’espace disque et la rotation des sauvegardes.

---

## 7. Liste de vérification

- [ ] Volume `homelab-guard-data` sauvegardé (à froid ou via `.backup`)
- [ ] `MASTER_KEY` sauvegardée séparément, dans un coffre
- [ ] Env Guard sauvegardé (OIDC, réglages)
- [ ] Volumes de données sauvegardés
- [ ] Bind mounts (`$DOCKER_DATA_DIR`, `$MEDIA_DIR`) sauvegardés
- [ ] NPM/Authentik/Cloudflare/Tailscale sauvegardés
- [ ] Config des agents sauvegardée
- [ ] Cohérence vérifiée (`pragma integrity_check` → `ok`)
- [ ] Archive chiffrée, clé de chiffrement conservée séparément
- [ ] Copie hors site testée depuis son support
- [ ] Restauration complète testée sur une VM ou un hôte de secours
- [ ] Retour arrière conteneur, données et stack documenté
