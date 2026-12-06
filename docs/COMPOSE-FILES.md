# Fichiers compose, `.env` et données : résolution et bonnes pratiques

Homelab Guard lit-il le `docker-compose.yml` et le `.env` d'un projet déployé sur
l'hôte ? **Cela dépend de ce que le conteneur peut voir.**

Par défaut, le conteneur Homelab Guard ne dispose que du **socket Docker**
(`/var/run/docker.sock`). Docker n'expose aucune API pour lire des fichiers : un
chemin comme `/srv/docker/hermes/docker-compose.yml` **n'existe pas** dans le
conteneur. Un pont est donc nécessaire — et il est **optionnel**.

---

## 1. Ordre de résolution

Lorsqu'on ouvre le compose d'un conteneur (ou d'une stack), Homelab Guard essaie
successivement :

| # | Source | Condition | Résultat |
|---|--------|-----------|----------|
| 1 | **Définition enregistrée** | Le compose a été créé/édité depuis Homelab Guard (table SQLite) | `source: stored` — fichier + `.env` exacts |
| 2 | **Fichiers d'origine** | Étiquettes `com.docker.compose.project.*`, chemin lisible (montage `GUARD_HOST_ROOT`) **et session OIDC admin** | `source: filesystem` — `docker-compose.yml` + `.env` réels |
| 3 | **Reconstruction** | Aucune des deux sources précédentes | `source: generated` — compose reconstruit depuis les conteneurs |

> **Accès conditionné au rôle.** La source 2 n'est utilisée que pour un
> **administrateur OIDC** (groupe `homelab_guard_admin`). Un utilisateur
> `homelab_guard_user`, ou une instance **sans OIDC**, obtient la source 3. Voir
> [`OIDC.md`](OIDC.md).
>
> **Point clé : il y a toujours une résolution.** Sans montage (ni définition
> enregistrée), le compose est **reconstruit** depuis les conteneurs en cours :
> `image`, `container_name`, `restart`, `ports` (dédupliqués), `environment`,
> `labels` (dont `guard.*`), `command`, `entrypoint`, `volumes`.
>
> Cette reconstruction est **dégradée** : les **secrets sont masqués** (`***`) et
> le **`.env` d'origine n'est pas disponible** (les conteneurs ne contiennent que
> les valeurs déjà résolues). Ne redéployez pas un compose reconstruit sans
> ressaisir les secrets.

L'interface indique la source dans la modale :

- 🟢 *« Définition lue depuis les fichiers d'origine »* (`filesystem`)
- 🟠 *« Compose reconstruit depuis les conteneurs ; le .env d'origine n'est pas
  disponible »* (`generated`)
- aucune bannière : définition enregistrée (`stored`)

Vérifiable par API :

```bash
curl -s https://guard.example.com/api/docker/stacks/<stack> | jq '{source, env_exists}'
curl -s https://guard.example.com/api/docker/containers/<id>/compose | jq '{service, source}'
```

### Commandes et entrypoints : scalaire ou liste

Guard interprète `command` et `entrypoint` comme Docker Compose :

- **liste YAML** : les arguments sont figés tels quels ;
- **chaîne scalaire** : découpage shell-like (espaces, guillemets simples/doubles,
  échappements), sans exécuter de shell.

Les opérateurs shell (`;`, `&&`, `|`, `>`, `$`…) ne sont **pas** interprétés : ils
restent des arguments littéraux. Pour utiliser un shell, l’écrire explicitement :

```yaml
command: ["sh", "-c", "echo one && echo two"]
```

La validation signale les formes scalaires contenant plusieurs mots et les
opérateurs shell. Une liste YAML est recommandée pour éviter toute ambiguïté :

```yaml
# ✅ arguments figés
command:
  - valkey-server
  - --save
  - "30"
  - "1"
  - --loglevel
  - warning

# ⚠️ découpage shell-like, avec avertissement de validation
command: valkey-server --save 30 1 --loglevel warning
```

### Exporter les configurations Docker (ZIP)

Dans **Réglages → Docker**, la section **Exporter les configurations Docker**
permet de télécharger une archive ZIP pour l'hôte local ou pour un agent
enregistré :

- **exportation totale** : toutes les stacks et tous les conteneurs hors stack
  de l'environnement choisi ;
- **exportation partielle** : stacks et/ou conteneurs sélectionnés.

Le sélecteur **Environnement** propose l'hôte local et les agents Docker/Podman
en ligne ou hors ligne. Pour un agent, Guard utilise ses commandes existantes
(`stacks_list`, `stack_compose`, `list_containers`, `compose_get`) ; aucune
nouvelle version d'agent n'est requise.

L’archive contient, pour chaque élément :

```text
stacks/<nom>/docker-compose.yml
stacks/<nom>/.env          # si disponible
containers/<nom>/docker-compose.yml
containers/<nom>/.env      # si disponible
manifest.json              # source, fichiers inclus, avertissements
README.txt                 # rappel de restauration et de sécurité
```

L’export est **réservé aux administrateurs OIDC**. Les fichiers `.env` peuvent
contenir des secrets : l’archive doit être conservée de façon protégée et ne
jamais être commitée. Une configuration dont la source est `generated` est
reconstruite depuis les conteneurs ; elle doit être vérifiée avant réutilisation.

### Activer la lecture des fichiers d'origine

Montez **uniquement** le répertoire des composes, en lecture seule, et indiquez
le point de montage :

```bash
# hôte : /srv/stacks/<projet>/{docker-compose.yml,.env}
-v /srv/stacks:/host/srv/stacks:ro
-e GUARD_HOST_ROOT=/host
```

Les chemins des labels (`/srv/stacks/hermes/docker-compose.yml`) sont traduits en
`/host/srv/stacks/hermes/docker-compose.yml`.

Avec le script de déploiement :

```bash
COMPOSE_DIR=/srv/stacks SSH_KEY=... ./deploy/remote-deploy.sh full user@host
COMPOSE_DIR=/docker     SSH_KEY=... ./deploy/remote-deploy.sh agent user@host
```

L'agent distant suit exactement la même logique (`compose_get`, `stack_compose`),
avec son propre `GUARD_HOST_ROOT`.

---

## 2. Note de sécurité

Monter un répertoire de composes expose **de fait** son contenu à la console.

### Ce que cela implique

- Les fichiers `.env` contiennent souvent des **secrets en clair** (mots de passe,
  clés API, secrets OIDC). Une fois le montage actif, ces valeurs sont **affichées
  dans l'interface** aux utilisateurs authentifiés.
- Le montage doit être **`ro`** (lecture seule) : Homelab Guard n'écrit jamais
  dans ces fichiers.
- Homelab Guard lit les fichiers **avec les droits du conteneur** : ne montez pas
  de chemins contenant des données que la console ne doit pas voir.

### Mesures à prendre

1. **Protéger l'accès à la console.** Si l'instance est joignable au-delà de votre
   réseau de confiance, activez **OIDC** (`OIDC_ISSUER`, `OIDC_CLIENT_ID`,
   `OIDC_CLIENT_SECRET`, éventuellement `OIDC_ALLOWED_DOMAINS`). Sans
   authentification, toute personne atteignant l'interface Guard peut lire les `.env`.
2. **Restreindre le montage au strict nécessaire.** Un répertoire de composes,
   pas `/` :

   ```bash
   # ✅ bien
   -v /srv/stacks:/host/srv/stacks:ro
   # ❌ à éviter (tout le système de fichiers)
   -v /:/host:ro
   ```

3. **Séparer composes et données** (voir §3) : les données métier n'ont aucune
   raison d'être lisibles par la console.
4. **Ne pas committer les `.env`.** Gardez-les en `chmod 600`, hors dépôt Git.
5. **Restreindre l'accès fichiers aux admins** (`OIDC_ADMIN_GROUP`) : un compte
   `user` ne peut pas lire les `.env`, même si le répertoire est monté.
6. Rappel : monter `/var/run/docker.sock` donne déjà un pouvoir **équivalent root**
   sur l'hôte. Le montage `ro` des composes n'ajoute qu'un accès en lecture, mais
   il révèle des secrets : traitez l'instance comme un **coffre-fort**.

---

## 3. Bonnes pratiques : composes d'un côté, données de l'autre

### Arborescence recommandée

```
/srv/
├── stacks/                     ← MONTER dans Homelab Guard (ro)
│   ├── hermes/
│   │   ├── docker-compose.yml
│   │   └── .env                ← secrets, chmod 600
│   ├── arr/
│   │   ├── docker-compose.yml
│   │   └── .env
│   └── ...
└── data/                       ← NE PAS monter dans Homelab Guard
    ├── hermes/                 (base, uploads, cache…)
    ├── arr/
    └── ...
```

Deux répertoires **distincts**, avec des rôles différents :

| Répertoire | Contenu | Monté dans Homelab Guard ? | Pourquoi |
|---|---|---|---|
| `/srv/stacks` | `docker-compose.yml`, `.env` | ✅ `ro` | Permet l'édition du compose et la lecture du vrai `.env` |
| `/srv/data` | bases, fichiers utilisateurs, médias | ❌ jamais | Aucune raison d'être parcourable ; volume potentiellement énorme et sensible |

### Exemple de projet

`/srv/stacks/hermes/docker-compose.yml` :

```yaml
services:
  hermes:
    image: nousresearch/hermes-agent:v0.23.5
    container_name: hermes
    restart: unless-stopped
    ports:
      - "9119:9119"
    environment:
      - HERMES_DASHBOARD_BASIC_AUTH_PASSWORD=${HERMES_DASHBOARD_PASSWORD}
    volumes:
      - /srv/data/hermes:/opt/data    # données hors du montage de la console
    labels:
      guard.enable: "true"
      guard.stack: "hermes"
      guard.update.mode: "notify"
```

`/srv/stacks/hermes/.env` (`chmod 600`, jamais commité) :

```bash
HERMES_DASHBOARD_PASSWORD=change-me
```

### Variante recommandée : volumes nommés

Pour les données, préférez un **volume Docker nommé** plutôt qu'un chemin hôte :
il n'est ni visible ni montable dans Homelab Guard, et il est sauvegardable
indépendamment.

```yaml
services:
  app:
    image: example/app:1
    volumes:
      - app-data:/var/lib/app

volumes:
  app-data:
```

### Ce qu'il faut éviter

- Monter `/` (ou `/srv`) en entier « pour que ça marche ».
- Mettre les `.env` **dans** `/srv/data` : ils seraient alors hors de portée de la
  console (pas de lecture du vrai `.env`).
- Donner au conteneur un accès `rw` aux composes : aucune écriture n'est
  nécessaire.
- Exposer l'instance sur Internet sans OIDC alors qu'un répertoire de composes
  est monté.

> Sans OIDC, l'interface n'est pas authentifiée : la lecture des fichiers est
> désactivée, mais les autres opérations restent accessibles. Voir le
> [README — Mode sans OIDC](../README.md) et [`OIDC.md`](OIDC.md).

> Les composes et `.env` des stacks gérées par Guard sont stockés dans sa base
> SQLite. Pour les sauvegarder et les restaurer, voir
> [`BACKUP-RESTORE.md`](BACKUP-RESTORE.md). Pour le durcissement général, voir
> [`SECURITY.md`](SECURITY.md).

---

## 4. Résumé décisionnel

| Situation | Comportement | Qualité |
|---|---|---|
| Compose créé/édité depuis Homelab Guard | `stored` | ⭐⭐⭐ exact, `.env` inclus |
| Projet `docker compose` + montage `ro` de `/srv/stacks` | `filesystem` | ⭐⭐⭐ exact, `.env` inclus |
| Projet `docker compose` sans montage | `generated` | ⭐ dégradé (secrets `***`, pas de `.env`) |
| Conteneur lancé à la main (`docker run`) | `generated` | ⭐ dégradé (rien d'autre à lire) |
