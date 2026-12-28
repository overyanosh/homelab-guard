# Sécuriser l’infrastructure

Ce guide rassemble les mesures de sécurité recommandées pour une instance
Homelab Guard et l’infrastructure qu’elle administre : hôte Docker, conteneurs,
réseaux, secrets, exposition Internet, mises à jour et réponse à incident.

Il complète :

- [`COMPOSE-FILES.md`](COMPOSE-FILES.md) — lecture des composes/.env et montage
  en lecture seule ;
- [`OIDC.md`](OIDC.md) — authentification et rôles administrateur/utilisateur/spectateur ;
- [`REMOTE-DEPLOY.md`](REMOTE-DEPLOY.md) — agents distants ;
- [`BACKUP-RESTORE.md`](BACKUP-RESTORE.md) — sauvegarde et restauration ;
- [`ARCHITECTURE.md`](ARCHITECTURE.md) — flux réseau et composants.

> **Principe directeur.** Le socket Docker donne un pouvoir équivalent à
> `root` sur l’hôte. Toute personne qui accède à l’interface Guard, à un agent
> ou au socket Docker peut administrer l’infrastructure. La sécurité de Guard
> commence donc par la protection de son accès et de son socket.

---

## 1. Surface d’attaque

| Élément | Risque | Mesure prioritaire |
|---|---|---|
| Interface web Guard (`:9015`) | Prise de contrôle de l’infra | OIDC + admin restreint + pas d’exposition directe |
| Socket Docker monté dans Guard | Root sur l’hôte | Protéger l’accès Guard, idéalement socket proxy |
| Agents distants | Exécution Docker sur les nœuds | Jeton d’enrôlement, réseau privé, TLS |
| Reverse proxy / tunnel | Exposition publique | 443 uniquement, Access/WARP, rate limit |
| `.env` et secrets | Fuite de mots de passe | `chmod 600`, hors Git, coffre |
| `MASTER_KEY` | Déchiffrement des secrets Guard | Sauvegarde séparée, coffre |
| Images non épinglées | Compromission de la chaîne de compilation | Digests, registres de confiance, mises à jour testées |
| Sauvegardes | Perte ou fuite totale | Chiffrement, hors site, test de restauration |

---

## 2. Hôte et système

- Appliquer les mises à jour du système d’exploitation, de Docker et des paquets.
- Comptes :
  - un compte administrateur nominatif, mot de passe long, 2FA si disponible ;
  - pas de compte partagé ; désactiver les comptes inutilisés.
- SSH :
  - clés uniquement (`PasswordAuthentication no`, `PermitRootLogin no`) ;
  - `fail2ban` ou équivalent ;
  - accès SSH restreint au LAN ou au VPN (Tailscale/WARP).
- Pare-feu :
  - n’exposer que **443** vers l’extérieur (et éventuellement 80 pour ACME) ;
  - l’admin NPM (port 81), Guard (9015) et les interfaces d’administration
    restent sur le LAN/VPN ;
  - filtrer par source quand c’est possible.
- Stockage :
  - instantanés BTRFS/ZFS ou sauvegardes régulières avant mise à jour ;
  - surveiller l’espace disque (les volumes Docker grossissent vite).
- Comptes et ACL :
  - les répertoires de données ne doivent pas être accessibles en écriture à des
    utilisateurs non concernés ;
  - ne pas exposer le répertoire Docker ou les `.env` via Samba/NFS.

---

## 3. Docker et les conteneurs

### 3.1 Le socket Docker

Guard a besoin du socket pour administrer les conteneurs. Ce socket est
équivalent à `root`.

- ne jamais publier le socket sur le réseau (`tcp://`) ;
- ne jamais le monter dans un conteneur non fiable ;
- si l’on veut durcir, utiliser un **socket proxy** qui n’expose que les
  points de terminaison nécessaires (attention : Guard utilise de nombreuses routes Docker,
  il faut les autoriser explicitement) ;
- vérifier les permissions : sur certains hôtes, le socket est souvent
  `root:docker (0660)`. Guard peut tourner avec `--group-add <gid docker>` et
  `--user 10001:10001` si le volume `/data` est chowné à `10001:10001`.

> Le déploiement actuel utilise `--user 0:0` pour accéder au socket. C’est
> un compromis : il faut alors protéger l’accès à Guard avec autant de soin
> qu’un accès root.

### 3.2 Durcissement des conteneurs

Pour les services qui n’ont pas besoin de privilèges :

```yaml
    security_opt:
      - no-new-privileges:true
    cap_drop:
      - ALL
```

Ajouter uniquement les capacités nécessaires (`cap_add`). Exemple PostgreSQL :
`CHOWN`, `DAC_OVERRIDE`, `FOWNER`, `SETGID`, `SETUID`.

Autres mesures :

- `read_only: true` + `tmpfs` pour les services sans écriture ;
- éviter `privileged: true` ;
- éviter `network_mode: host` sauf besoin réel ;
- définir `user:` ou `PUID`/`PGID` pour les images qui le supportent ;
- limiter les ports publiés au strict nécessaire, et les binder sur l’IP LAN
  plutôt que `0.0.0.0` quand c’est possible ;
- ne pas monter `/var/run/docker.sock` dans les applications métier.

### 3.3 Réseaux

- un réseau **externe** dédié à l’exposition (`proxy`) ;
- des réseaux **internes** (`internal: true`) pour les bases et les services qui
  ne doivent pas sortir ;
- ne pas attacher les bases de données au réseau `proxy` ;
- un conteneur ne doit exposer que ce qui est nécessaire.

Exemple : la base CISO reste sur `ciso_internal`, seul le frontend rejoint
`proxy`.

---

## 4. Homelab Guard

### 4.1 Authentification

- activer **OIDC** (`OIDC_ISSUER`, `OIDC_CLIENT_ID`) ;
- restreindre le groupe admin (`OIDC_ADMIN_GROUP`) à quelques personnes ;
- exiger la 2FA côté fournisseur d’identité ;
- définir `OIDC_SESSION_SECRET` (32+ caractères aléatoires) ;
- **sans OIDC, aucune authentification utilisateur n’est fournie** : Guard
  applique un rôle **spectateur en lecture seule**. La consultation, les
  journaux et le générateur de compose IA restent disponibles ; les écritures,
  le compose, `exec`, les agents, les tunnels/DNS/ingress et le SSH sont
  refusés. L’approbation des actions IA n’est pas une authentification. Ne pas
  exposer l’interface sur Internet sans OIDC et sans protection réseau ; le
  socket Docker donne un pouvoir équivalent root. Voir le
  [README — Mode sans OIDC](../README.md) et [`OIDC.md`](OIDC.md).

Voir [`OIDC.md`](OIDC.md).

### 4.2 `MASTER_KEY`

`MASTER_KEY` chiffre les secrets stockés par Guard (clés SSH, points de terminaison IA,
jetons Cloudflare/Tailscale, etc.). Elle **n’est pas dans la base**.

- valeur aléatoire longue (32+ octets), générée une fois ;
- stockée dans un gestionnaire de mots de passe ;
- sauvegardée séparément de la base ;
- ne jamais la committer, ni la mettre dans un `.env` versionné ;
- la changer rend les secrets existants indéchiffrables : il faut les ressaisir.

### 4.3 Lecture des composes

- monter le répertoire des composes en **lecture seule** :
  `-v /srv/docker:/host/srv/docker:ro` + `GUARD_HOST_ROOT=/host` ;
- ne jamais monter `/`, le répertoire Docker en entier, ni les répertoires de
  données sensibles (`/srv/media`, bases, uploads) ;
- la lecture des fichiers réels est réservée aux administrateurs OIDC ;
- sans OIDC, le compose est reconstruit et les secrets sont masqués.

Voir [`COMPOSE-FILES.md`](COMPOSE-FILES.md).

### 4.4 Services critiques et mises à jour

- marquer les services vitaux (`guard.critical` ou types critiques) : ils ne
  sont jamais mis à jour automatiquement et demandent une confirmation ;
- utiliser **Test et mise à jour** (bac à sable → test → promotion/retour arrière) plutôt qu’un
  `pull` aveugle ;
- sauvegarder avant toute mise à jour ;
- épingler les images critiques par digest quand c’est possible.

#### Trois niveaux de retour arrière à ne pas confondre

| Niveau | Ce qui est restauré | Ce qui ne l’est pas |
|---|---|---|
| **Retour arrière du conteneur** | L’image et la configuration précédentes ; le bac à sable est supprimé si le test échoue. | Les données, les volumes, le schéma de base et les migrations déjà appliquées. |
| **Retour arrière des données** | Les volumes ou la base applicative restaurés depuis une sauvegarde cohérente. | L’image, le compose et les secrets, qui doivent être cohérents avec ces données. |
| **Restauration complète de la stack** | Compose, `.env`, images, volumes, réseaux et secrets dans un ordre maîtrisé. | Rien n’est garanti sans sauvegarde testée et version d’image identifiée. |

> **Attention.** Un retour arrière de conteneur ne garantit **pas** la
> compatibilité des données avec l’ancienne version de l’application. Une
> migration de schéma ou une écriture déjà effectuée peut rendre l’ancienne image
> inutilisable. Pour les services avec état, sauvegarder les volumes avant la
> mise à jour et documenter la procédure de restauration. Voir
> [`BACKUP-RESTORE.md`](BACKUP-RESTORE.md).

### 4.5 Agents distants

- le jeton d’enrôlement est un secret : ne pas le committer ;
- faire communiquer l’agent en **WSS sortant** vers l’URL HTTPS publique de
  Guard (`https://guard.example.com`), jamais vers `http://<ip-lan>:9015` ;
- ne pas publier le port interne `9015` sur l’hôte : NPM et Guard partagent un
  réseau Docker privé, NPM relaie vers `homelab-guard:9015` ;
- exécuter l’agent avec le minimum de privilèges (utilisateur dédié,
  `cap_drop: ALL` si possible) ;
- distinguer les capacités : un agent Linux natif démarre avec SSH et heartbeat
  minimal ; Docker/Podman, exec et Proxmox sont activés explicitement ;
- restreindre l’accès au socket Docker du nœud. L’appartenance au groupe
  `docker` sur un Docker rootful donne un pouvoir équivalent à root ;
- ne pas ajouter automatiquement l’utilisateur de l’agent au groupe Docker ;
- pour Podman rootless, faire tourner l’agent sous l’utilisateur propriétaire du
  socket et vérifier que ce socket est réellement accessible ; ne pas élargir
  ses permissions à tout le système ;
- en cas de perte d’un nœud, révoquer/renouveler son jeton.

Voir [`REMOTE-DEPLOY.md`](REMOTE-DEPLOY.md).

### 4.6 Identité des agents et secrets SSH

Chaque agent possède une paire **X25519** distincte de son jeton d'enrôlement.
La clé privée est un fichier `0600` sur un volume persistant
(`/var/lib/homelab-guard-agent`, ou `GUARD_AGENT_KEY_FILE`), jamais une variable
d'environnement ou un argument de processus.

- Les clés privées SSH sont chiffrées au repos dans une **enveloppe hybride**
  pour l'agent destinataire : clé symétrique XChaCha20-Poly1305, chiffrée avec
  X25519 + HKDF, avec AAD lié à `agent_id`, `ssh_host_id`, la version et l'usage.
- Guard ne transmet **jamais de PEM** dans le WebSocket ; il transmet l'enveloppe.
  Seul l'agent destinataire la déchiffre, en mémoire, au moment de la session.
- La rotation/révocation de l'identité d'un agent invalide ses enveloppes et
  empêche toute nouvelle session ; les hôtes doivent être réassociés.
- Monter le volume d'identité de l'agent est **obligatoire** : sans lui, une
  recréation de conteneur perd la clé et Guard refuse la nouvelle identité.
- Les capacités autorisées par le serveur sont envoyées à l’agent après
  enrôlement ; l’agent croise ces capacités avec celles réellement disponibles
  sur l’hôte. Un agent sans socket ou sans autorisation ne peut pas exécuter les
  opérations Docker, même si son heartbeat annonce un moteur.

### 4.7 Bastion SSH et vérification TOFU

Le bastion utilise un modèle **Trust On First Use** : à la première connexion,
la clé d’hôte présentée est mémorisée après une authentification réussie. Cette
première connexion est donc **vulnérable à une interception** si un attaquant
est déjà positionné entre l'agent relais et la cible.

- pour un hôte sensible, **pré-épingler** l’empreinte `SHA256:...` attendue dès
  la création de l’hôte ;
- obtenir cette empreinte **hors bande** (console du fournisseur, `ssh-keygen -lf`
  sur la machine, `known_hosts` existant), jamais via la connexion que l’on
  cherche à sécuriser ;
- vérifier l’empreinte **avant** la première connexion ; une fois la clé
  mémorisée, toute différence est refusée (*fail-closed*) ;
- en cas de message `host key mismatch`, ne pas réinitialiser à l’aveugle :
  comparer les deux empreintes, vérifier la cause (réinstallation, rotation,
  changement d’hôte) puis utiliser « Oublier la clé » seulement après
  confirmation.

Voir [`SSH-BASTION.md`](SSH-BASTION.md).

### 4.8 Durcissement WebSocket et SSH

- Les WebSockets navigateur `/ws/exec/...` et `/ws/ssh/{id}` n'acceptent qu'une
  requête **same-origin** : l'en-tête `Origin` doit correspondre à
  `GUARD_PUBLIC_URL`, à `GUARD_ALLOWED_ORIGINS` ou à l'origine reconstruite
  depuis `Host` / `X-Forwarded-*`. Une origine absente ou étrangère est refusée
  avant l'upgrade.
- Renseigner `GUARD_PUBLIC_URL` avec l'URL publique de Guard. Si le reverse proxy
  réécrit `Host` sans transmettre `X-Forwarded-Host`, ajouter l'origine publique
  dans `GUARD_ALLOWED_ORIGINS` (liste séparée par des virgules).
- `/ws/agent` authentifie par jeton Bearer ; l'absence d'`Origin` (client non
  navigateur) est acceptée, mais une origine fournie doit être autorisée.
- Les trames navigateur sont limitées à 1 Mio et les trames agent à 8 Mio ; les
  écritures ont un délai de 10 s. Un agent silencieux pendant 60 s (heartbeat
  toutes les 15 s) est déconnecté.
- Les contrôles d'autorisation (capacité de l'agent, enveloppe SSH présente)
  sont effectués avant l'upgrade ; une erreur est renvoyée en HTTP.
- Les tailles de terminal sont bornées (500 colonnes × 200 lignes maximum) et
  les cibles SSH (hôte, port, utilisateur) sont validées côté serveur et côté
  agent.
- Au premier contact SSH, Guard exige la clé d'hôte rapportée par l'agent, la
  compare à l'empreinte pré-épinglée et à la clé mémorisée, puis ferme la
  session si la mémorisation échoue ou entre en conflit.

> Ces contrôles limitent le détournement cross-site et l'abus de ressources,
> mais ne remplacent pas la protection contre un XSS same-origin dans
> l'interface.

### 4.9 Durcissement HTTP

- **Corps bornés** : 1 Mio pour le JSON standard, 2 Mio pour l'IA, 4 Mio pour
  Compose/stacks, 8 Mio pour l'import/export. Au-delà, la réponse est `413`.
- **Timeouts serveur** : `ReadHeaderTimeout` 10 s, `IdleTimeout` 120 s,
  `MaxHeaderBytes` 1 Mio. Les opérations longues restent détachées en jobs.
- **Limitation de débit** : 30/min par IP pour `/auth/*`, 60/min par IP pour
  `/ws/agent`, 12/min par utilisateur pour l'IA et 60/min pour les vérifications
  d'images. Réponse `429` avec `Retry-After` ; `GUARD_RATE_LIMIT=off` désactive
  le limiteur.
- **Mutations same-origin** : `Origin` et `Sec-Fetch-Site` sont vérifiés, et un
  corps non vide doit être `application/json` (`403`/`415` sinon).
- **En-têtes** : CSP stricte (nonce pour la coquille SPA), `frame-ancestors
  'none'`, `X-Content-Type-Options`, `Referrer-Policy` et HSTS lorsque la
  requête est HTTPS.
- **Journal d’événements** : table locale `events` (30 jours par défaut,
  `GUARD_EVENT_RETENTION_DAYS`), accessible en lecture aux rôles authentifiés.
  Elle contient l’email de l’acteur, les métadonnées des conteneurs et, pour un
  échec de mise à jour, les journaux capturés et le diagnostic IA — comme
  l’endpoint de logs existant. Guard n’y ajoute aucun secret.
- **Audit** : chaque mutation API produit une ligne `audit:` avec rôle,
  utilisateur, route, statut, durée et IP. Les erreurs 5xx renvoient un
  `request_id` et gardent le détail dans le journal serveur.

> Derrière un reverse proxy, celui-ci doit **écraser** `X-Forwarded-For` et
> transmettre `X-Forwarded-Proto` ; sinon la limitation par IP et HSTS voient la
> mauvaise valeur. Renseigner `GUARD_PUBLIC_URL` pour l'origine canonique.

### 4.9 mTLS interne NPM ↔ Guard — durcissement recommandé

**Statut : durcissement recommandé, non bloquant.** Ce n’est pas une correction
manquante prioritaire.

Le déploiement actuel est protégé par le TLS public terminé par NPM, par le
réseau Docker privé `proxy` et par l’absence de publication du port `9015` sur
le LAN. La liaison NPM → Guard reste toutefois en HTTP à l’intérieur de ce
réseau privé.

Le durcissement à planifier consiste à :

- fournir à Guard un certificat serveur et une clé configurables, ou un
  certificat signé par une autorité interne ;
- faire présenter à NPM un certificat client signé par cette autorité ;
- vérifier ce certificat côté Guard avant d’accepter les requêtes et les
  WebSockets ;
- conserver la validation TLS active : ne pas utiliser `InsecureSkipVerify`
  comme solution de fonctionnement normal.

Cette évolution sera traitée plus tard, sans remettre en cause le déploiement
actuel.

---

## 5. Secrets et fichiers sensibles

- `.env` : `chmod 600`, propriétaire dédié, **jamais dans Git** ;
- les **archives d'export Docker** peuvent contenir des `.env` en clair :
  les stocker de façon protégée, les chiffrer si nécessaire et les supprimer
  après usage ; l'export est réservé aux administrateurs OIDC ;
- éviter de mettre les `.env` dans un répertoire monté en lecture seule dans
  Guard si ce n’est pas nécessaire ;
- privilégier Docker secrets, SOPS/age ou un coffre pour les secrets critiques ;
- ne pas laisser de secrets dans l’historique shell, les tickets, les captures ;
- vérifier régulièrement `docker inspect` : les variables d’environnement y sont
  visibles en clair ;
- rotation :
  - mots de passe des bases et services ;
  - jetons Cloudflare/Tailscale ;
  - clés API IA ;
  - tokens d’agents ;
  - secrets OIDC ;
- après rotation, mettre à jour le `.env`/la configuration et redéployer.

---

## 6. Exposition Internet

- passer par **NPM** (ou équivalent) et **Cloudflare Tunnel** ;
- n’exposer que 443 ; le reste passe par le LAN, Tailscale ou WARP ;
- activer Cloudflare Access / WARP pour les interfaces d’administration ;
- limiter l’accès par IP/géo si nécessaire ;
- activer le rate limiting sur les points de terminaison d’authentification ;
- ne pas exposer l’admin NPM (81), Portainer, Proxmox, SSH ou le socket Docker ;
- vérifier les en-têtes (`HSTS`, `X-Content-Type-Options`) et les certificats.

Voir [`CLOUDFLARE.md`](CLOUDFLARE.md) et [`TAILSCALE.md`](TAILSCALE.md).

---

## 7. Images et chaîne d’approvisionnement

- utiliser des registres de confiance (Docker Hub officiel, GHCR, Quay, etc.) ;
- épingler les images critiques par **digest** (`image@sha256:…`) ;
- surveiller les CVE (Dependabot/CodeQL, veille éditeur) ;
- tester les mises à jour dans le bac à sable Guard ;
- sauvegarder avant promotion ;
- ne pas déployer d’image `latest` sur un service critique sans validation.

---

## 8. Journalisation et supervision

- conserver les journaux Docker (`docker logs`, rotation) ;
- conserver les journaux NPM, Authentik, Cloudflare et Tailscale ;
- surveiller :
  - l’état des conteneurs et les contrôles de santé ;
  - l’espace disque ;
  - les échecs d’authentification ;
  - les redémarrages en boucle ;
- envoyer les alertes vers un canal fiable (mail, webhook) ;
- ne pas exposer les journaux publiquement.

---

## 9. Sauvegarde

La base de Guard contient les définitions des stacks gérées : composes, `.env`,
réglages, nœuds, hôtes SSH. Sauvegarder le volume de données (volume nommé
`homelab-guard-data` ou bind mount `../data`) sauvegarde donc la configuration
déployée — mais pas les volumes de données applicatifs ni `MASTER_KEY`.

Une sauvegarde n’est réellement utile que si elle réunit quatre propriétés
distinctes :

| Niveau | Définition | Point de contrôle | Limite |
|---|---|---|---|
| **Cohérente** | Copie obtenue à froid ou via l’API SQLite `.backup`, WAL/SHM inclus. | `pragma integrity_check` → `ok`. | Une copie du seul `.db` pendant l’écriture peut être incomplète. |
| **Chiffrée** | Archive protégée par `age`, `gpg` ou `openssl`, clé conservée séparément. | Déchiffrement testé avec la clé d’archive. | La perte de la clé rend l’archive inutilisable. |
| **Hors site** | Copie sur un autre support et un autre site (règle 3-2-1). | Restauration depuis la copie hors site. | Un instantané local ne protège ni du vol ni de l’incendie. |
| **Restauration testée** | Procédure rejouée sur une VM ou un hôte de secours. | Base, stacks, agents, SSH et application exposée vérifiés. | Une sauvegarde jamais restaurée n’est qu’une hypothèse. |

> **Sauvegarder n’est pas restaurer.** Tant que la restauration n’a pas été
> exécutée sur un environnement de test, la sauvegarde reste non validée.

Procédure complète, commandes, propriétaires de fichiers et ordre de
restauration : [`BACKUP-RESTORE.md`](BACKUP-RESTORE.md).

---

## 10. Réponse à incident

1. **Isoler** : couper l’exposition (NPM/Cloudflare), bloquer l’accès réseau.
2. **Révoquer** : sessions OIDC, tokens d’agents, clés API, jetons Cloudflare/
   Tailscale.
3. **Préserver** : journaux, conteneurs, images, base (copie pour analyse).
4. **Restaurer** depuis une sauvegarde saine (voir `BACKUP-RESTORE.md`).
5. **Tourner** les secrets : `MASTER_KEY`, OIDC, bases, agents.
6. **Vérifier** : comptes, conteneurs inconnus, images, règles réseau.
7. **Documenter** l’incident et corriger la cause.

---

## 11. Liste de vérification rapide

- [ ] OIDC activé, admin restreint, 2FA côté IdP
- [ ] `OIDC_SESSION_SECRET` et `MASTER_KEY` aléatoires et sauvegardés
- [ ] `MASTER_KEY` dans un coffre, hors Git et hors base
- [ ] Guard non exposé directement sur Internet (NPM/Cloudflare/VPN)
- [ ] Répertoire Docker monté en lecture seule uniquement
- [ ] Répertoires de données et médias non montés dans Guard
- [ ] Bases sur réseaux `internal`, seul le frontend sur `proxy`
- [ ] `cap_drop: ALL` + `no-new-privileges` sur les services
- [ ] Services critiques marqués `guard.critical`
- [ ] Images critiques épinglées/testées, sauvegarde avant mise à jour
- [ ] Retour arrière conteneur, données et stack documenté et testé
- [ ] Hôtes SSH sensibles pré-épinglés avec une empreinte vérifiée hors bande
- [ ] `.env` en `0600`, hors Git
- [ ] Agents : tokens protégés, réseau privé, moindre privilège
- [ ] Sauvegarde cohérente, chiffrée et hors site ; restauration testée
- [ ] Journaux et alertes surveillés
- [ ] Procédure d’incident connue
