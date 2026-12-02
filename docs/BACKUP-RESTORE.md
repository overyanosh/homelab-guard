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

---

## 1. Ce que contient la base Guard

Fichier : `/data/homelab-guard.db` dans le conteneur, stocké sur l’hôte dans le
volume `homelab-guard-data`.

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
| Base Guard + WAL/SHM | volume `homelab-guard-data` → `/volume1/.@plugins/AppCentral/docker-ce/docker_lib/volumes/homelab-guard-data/_data` | Stacks, composes, `.env`, réglages |
| `MASTER_KEY` | variable d’environnement du conteneur Guard | Déchiffre les secrets stockés |
| Env Guard | `MASTER_KEY`, `OIDC_*`, éventuels réglages | Recréer le conteneur à l’identique |
| Volumes de données | `.../volumes/<nom>/_data` (ex. `ciso_db_data`) | Bases, uploads, caches |
| Bind mounts | `/volume1/Docker/...`, `/volume4/Media/...` | Données applicatives et médias |
| NPM | `/volume1/Docker/appdata/npm` | Proxy hosts, certificats, listes d’accès |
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

### 3.1 À froid (la plus simple et la plus sûre)

On arrête Guard le temps de copier le volume : aucun risque de copie
incohérente.

```bash
docker stop homelab-guard

docker run --rm \
  -v homelab-guard-data:/data:ro \
  -v /volume1/Docker/backups:/backup \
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
  "/volume1/Docker/backups/homelab-guard-$(date +%F-%H%M).db"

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
  -v /volume1/Docker/backups:/backup \
  alpine tar czf "/backup/ciso_db_data-$(date +%F).tgz" -C /data .
docker start ciso-assistant-db
```

Pour un bind mount (`/volume1/Docker/...`, `/volume4/Media/...`), utiliser la
sauvegarde de l’hôte (rsync, instantané, outil NAS) en excluant les caches.

### 3.4 Instantanés (instantanés)

Si le stockage le permet (BTRFS/ZFS, instantané NAS), prendre un instantané avant
chaque mise à jour. Un instantané reste sur le même stockage : il ne remplace pas
une sauvegarde hors site.

### 3.5 Règle 3-2-1

- **3** copies des données ;
- **2** supports différents ;
- **1** copie hors site (chiffrée).

Chiffrer les archives contenant des `.env`, des bases ou `MASTER_KEY`
(`age`, `gpg`, `openssl`).

---

## 4. Restauration

### 4.1 Pré-requis

- Docker installé ;
- l’image Guard (idéalement la même version que la sauvegarde) ;
- les variables d’environnement d’origine, **notamment `MASTER_KEY`** ;
- les réseaux externes (`proxy`) et volumes externes recréés.

### 4.2 Ordre recommandé

1. **Recréer le volume Guard** :
   ```bash
   docker volume create homelab-guard-data
   ```
2. **Extraire la sauvegarde** dans le volume :
   ```bash
   docker run --rm \
     -v homelab-guard-data:/data \
     -v /volume1/Docker/backups:/backup:ro \
     alpine sh -c 'tar xzf /backup/homelab-guard-AAAA-MM-JJ.tgz -C /data'
   ```
3. **Restaurer les volumes de données** et les bind mounts.
4. **Recréer les réseaux externes** (ex. `docker network create proxy`) et les
   volumes externes.
   > Si Guard tourne avec `--user 10001:10001`, corriger la propriété du volume
   > après extraction :
   > `docker run --rm -v homelab-guard-data:/data alpine chown -R 10001:10001 /data`.

5. **Recréer le conteneur Guard** avec le même environnement et les mêmes
   montages :
   ```bash
   docker run -d --name homelab-guard --restart unless-stopped \
     --user 0:0 -p 9015:9015 --env-file /root/guard.env \
     -v homelab-guard-data:/data \
     -v /volume1/Docker:/host/volume1/Docker:ro \
     -v /var/run/docker.sock:/var/run/docker.sock \
     homelab-guard:local
   ```
6. **Démarrer** et vérifier :
   - `GET /api/health` → `200` ;
   - connexion OIDC ;
   - liste des stacks et des conteneurs ;
   - nœuds/agents en ligne.
7. **Redéployer les stacks** si nécessaire : la base contient les définitions,
   mais les conteneurs peuvent avoir été perdus.
8. **Faire reconnecter les agents distants** avec leur configuration d’origine.

### 4.3 Cas particuliers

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
- [ ] Bind mounts (`/volume1/Docker`, `/volume4/Media`) sauvegardés
- [ ] NPM/Authentik/Cloudflare/Tailscale sauvegardés
- [ ] Config des agents sauvegardée
- [ ] Archive chiffrée et copiée hors site
- [ ] Restauration testée
- [ ] `pragma integrity_check` OK après restauration
