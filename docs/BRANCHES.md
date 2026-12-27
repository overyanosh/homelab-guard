# Branches, versionnement et publication

> Processus détaillé, checklist et retour arrière :
> [`RELEASE-PROCESS.md`](RELEASE-PROCESS.md).

Trois branches, **un seul flux de travail par branche** (ou aucun) — fini les exécutions CI
déclenchées à chaque envoi sur `main`.

| Branche  | Rôle                                   | Versionnement   | Flux de travail                | Images publiées |
|----------|----------------------------------------|-----------------|-------------------------|-----------------|
| `main`   | développement / compilation **locale** | `vX.Y.Z`        | ❌ aucun                | —               |
| `Test`   | tests / préversion                    | `vX.1.<build>`  | `publish-test.yml`      | `:test` |
| `latest` | dernière version **stable** diffusée   | `v1.<build>`    | `publish-latest.yml`    | `:latest` |

## `main` — compilation locale, aucun flux de travail

Aucun flux de travail ne cible `main` : un envoi sur `main` ne consomme **aucune minute
CI**. Le versionnement local suit `vX.Y.Z` (version applicative réelle, par
exemple `0.9.70`) :

```bash
# compilation et image locales
podman build -t localhost/homelab-guard:0.9.70 .
podman run -d --name homelab-guard --restart=unless-stopped \
  --userns=keep-id:uid=10001,gid=10001 --security-opt label=disable \
  -p 127.0.0.1:9015:9015 \
  -v "$PWD/data:/data" \
  -v /run/user/1000/podman/podman.sock:/var/run/docker.sock \
  -e DOCKER_HOST=unix:///var/run/docker.sock \
  -e MASTER_KEY="$MASTER_KEY" \
  localhost/homelab-guard:0.9.70
```

## `Test` — préversion (`vX.1`)

Chaque envoi sur `Test` déclenche `publish-test.yml` :

1. `go vet ./...` + `go test ./...`
2. compilation multi-architecture (amd64/arm64) des images **serveur** et **agent**
3. publication sur GHCR avec l'étiquette **`test`** (la version reste dans l'étiquette
   OCI `org.opencontainers.image.version`)

Récupération de l'image :

```bash
podman pull ghcr.io/overyanosh/homelab-guard:test
```

## `latest` — version stable (`v1`)

Chaque envoi sur `latest` déclenche `publish-latest.yml` :

1. `go vet ./...` + `go test ./...`
2. compilation multi-architecture (amd64/arm64) des images **serveur** et **agent**
3. publication sur GHCR avec l'étiquette **`latest`** (la version reste dans l'étiquette
   OCI `org.opencontainers.image.version`)

Récupération de l'image :

```bash
podman pull ghcr.io/overyanosh/homelab-guard:latest
```

## Flux de travail

```
main (dev, local)
  └── fusion → Test   → publication :test / 0.1.<build>
        └── fusion → latest → publication :latest / 1.<build>
```

Les deux flux de travail peuvent aussi être lancés manuellement *Actions → Exécuter le flux de travail* (`workflow_dispatch`), toujours depuis leur branche respective.

## Notes

- Aucun déclenchement sur les étiquettes ni sur les demandes de tirage : deux flux de travail,
  deux branches, zéro bruit.
- Le **CodeQL « configuration par défaut »** de GitHub (flux de travail dynamique, non présent dans
  le dépôt) a été **désactivé** : il relançait une analyse à chaque envoi sur
  `main`.
- `concurrency` annule une exécution en cours lorsqu'un nouvel envoi arrive sur la même
  branche.
- Les caches de compilation sont séparés par branche (`scope=server-latest`,
  `scope=server-test`, …) pour éviter les collisions de couches.

## Authentification OIDC (optionnelle)

> [!WARNING]
> Sans OIDC, aucune authentification utilisateur n'est fournie : toute personne
> pouvant atteindre l'interface peut administrer l'infrastructure. Voir le
> [README — Mode sans OIDC](../README.md) et [`OIDC.md`](OIDC.md).

Activée **uniquement** si `OIDC_ISSUER` et `OIDC_CLIENT_ID` sont fournis dans
l'environnement du conteneur (compose). Sinon, aucune page de connexion n'est
affichée et l'accès reste libre.

| Variable | Requis | Description |
|---|---|---|
| `OIDC_ISSUER` | ✅ | URL de l'émetteur (ex. `https://auth.example.com/realms/homelab`) |
| `OIDC_CLIENT_ID` | ✅ | Client ID enregistré chez l'IdP |
| `OIDC_CLIENT_SECRET` | ⬜ | Secret client (recommandé, flow confidentiel) |
| `OIDC_REDIRECT_URL` | ⬜ | Callback (défaut : `<scheme>://<host>/auth/callback`) |
| `OIDC_SCOPES` | ⬜ | Défaut `openid profile email` |
| `OIDC_ALLOWED_EMAILS` | ⬜ | Liste d'emails autorisés (séparés par virgules) |
| `OIDC_ALLOWED_DOMAINS` | ⬜ | Liste de domaines autorisés |
| `OIDC_SESSION_SECRET` | ⬜ | Secret de signature du cookie (défaut : `MASTER_KEY`) |

Sécurité : flow **authorization code + PKCE (S256)**, `state` et `nonce`
aléatoires stockés dans un cookie signé à usage unique, session **HMAC-SHA256**
expirant après 12 h, cookies `HttpOnly` / `SameSite=Lax` (`Secure` derrière TLS).

Points de terminaison : `GET /auth/config`, `GET /auth/login`, `GET /auth/callback`,
`GET /auth/me`, `POST /auth/logout`.

Restent publics : `/auth/*`, `/api/health`, `/api/version`, les assets statiques
et `/ws/agent` (authentification par jeton d'agent).
