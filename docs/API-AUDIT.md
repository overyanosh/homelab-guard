# Audit API — Homelab Guard

**Audit initial :** 2026-12-27, commit `fa121f0` (0.9.77)
**Remédiation :** 2026-12-28, commit 0.9.79
**Périmètre :** API HTTP, WebSockets navigateur et agent, middlewares d’accès,
validation des entrées, exposition de secrets, résilience et dépendances.
**Statut :** audit statique et outillage ; constats faibles et moyens corrigés
en 0.9.79 (voir §7). Le corps du rapport décrit l’état initial.

## 1. Synthèse

L’API ne présente **aucune vulnérabilité critique non authentifiée** identifiée
pendant cet audit. Les contrôles structurants sont en place : OIDC + PKCE,
RBAC centralisé, jetons d’agent hachés, identité X25519, origines WebSocket,
limites de trames, coffre de secrets et absence d’exécution shell.

Les risques principaux sont :

1. **OIDC fail-open** si les groupes ou allowlists ne sont pas configurés : le
   code n’applique alors aucun filtre et accepte tout compte authentifié de
   l’IdP (rôle utilisateur en lecture).
2. **Absence de limite de taille des corps HTTP** : un utilisateur authentifié
   peut provoquer une consommation mémoire/CPU importante.
3. **RBAC par défaut trop permissif sur les lectures** : une nouvelle route
   `GET /api/...` non classée est automatiquement lisible par les rôles
   utilisateur et spectateur ; les mutations inconnues restent, elles, refusées
   sauf pour l’administrateur.
4. **Absence de timeouts HTTP et de limitation de débit** : exposition à des
   connexions lentes et à des abus de coût (IA, vérifications de registre).

> **Suivi 0.9.79.** Les constats AUD-03 à AUD-13 et AUD-16 sont corrigés ; les
> constats AUD-01 et AUD-02 sont acceptés pour ce déploiement privé (comptes
> créés et vérifiés manuellement, IdP non partagé). Le détail est en §7.

### Tableau des constats

| ID | Constat | Gravité | État 0.9.79 |
|---|---|---|---|
| AUD-01 | OIDC sans groupe/allowlist : tout compte IdP accepté | **Élevé (conditionnel)** | Accepté (déploiement privé) |
| AUD-02 | `email_verified` ignoré dans l’allowlist | Moyen | Accepté (vérification humaine) |
| AUD-03 | Pas de limite de taille des corps HTTP | Moyen | **Corrigé** |
| AUD-04 | Lectures inconnues autorisées par défaut ; couverture RBAC non exhaustive | Moyen | **Corrigé** |
| AUD-05 | Administrateur autorisé sur permission vide (`PermissionDeny`) | Moyen | **Corrigé** |
| AUD-06 | Serveur HTTP sans timeouts | Moyen | **Corrigé** |
| AUD-07 | Absence de limitation de débit (IA, registre, auth, `/ws/agent`) | Moyen | **Corrigé** |
| AUD-08 | Mutations HTTP sans contrôle d’origine/CSRF explicite | Faible | **Corrigé** |
| AUD-09 | Messages d’erreur internes renvoyés au client | Faible | **Corrigé (5xx)** |
| AUD-10 | Pas d’audit structuré des mutations réussies | Faible | **Corrigé** |
| AUD-11 | `Host`/`X-Forwarded-Host` injectés dans `sitemap.xml`/`robots.txt` | Faible | **Corrigé** |
| AUD-12 | `RandomToken` avec repli prédictible si `crypto/rand` échoue | Faible | **Corrigé** |
| AUD-13 | En-têtes de sécurité incomplets au niveau applicatif | Faible | **Corrigé** |
| AUD-14 | `InsecureSkipVerify` Proxmox/agent (option explicite) | Faible | Accepté |
| AUD-15 | Lecture d’un `.env` via label de conteneur (admin) | Faible | Accepté |
| AUD-16 | Journalisation de valeurs dérivées de la requête (log forging) | Faible | **Corrigé** |
| AUD-17 | Avis Dependabot Docker non atteignables dans Guard | Info | Surveillé |

## 2. Périmètre et méthode

### Inclus

- 149 enregistrements de routes dans `backend/cmd/server` (dont un doublon
  conditionnel `/auth/me`, le catch-all SPA `/`, les pages publiques et les
  WebSockets) ;
- chaîne `authMiddleware` → `rbacMiddleware` → `nodeCapabilityMiddleware` ;
- handlers HTTP, validation des corps, erreurs et réponses ;
- WebSockets `/ws/agent`, `/ws/exec/{node}/{id}`, `/ws/ssh/{id}` ;
- lecture des secrets, masquage des réponses et journalisation ;
- dépendances Go et avis de sécurité.

### Hors périmètre

- configuration réelle du reverse proxy, de Cloudflare, de l’IdP et du réseau ;
- test d’intrusion dynamique sur l’instance de production ;
- sécurité physique, système d’exploitation et moteur Docker hôte ;
- interface React au-delà des surfaces d’injection évidentes.

### Outils et commandes

```bash
go vet ./...
go test -count=1 ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
go run github.com/securego/gosec/v2/cmd/gosec@latest -fmt=json ./...
gh api repos/overyanosh/homelab-guard/dependabot/alerts?state=open
```

## 3. Architecture d’accès

```text
Navigateur / agent
        │
        ▼
authMiddleware (OIDC, si activé)
        │
        ▼
rbacMiddleware (rôle → permission)
        │
        ▼
nodeCapabilityMiddleware (capacité docker de l’agent)
        │
        ▼
ServeMux → handler (contrôles défense en profondeur)
```

- **Sans OIDC** : rôle `viewer`, strictement en lecture + générateur de compose
  IA. Aucune écriture, aucun compose, aucun `exec`.
- **OIDC utilisateur** : lecture, compose en lecture, validation de compose,
  générateur IA.
- **OIDC administrateur** : toutes les permissions.

Routes publiques assumées : `/auth/*`, `/api/health`, `/api/version`,
`/install/*`, `/privacy`, `/terms`, `/robots.txt`, `/sitemap.xml`, assets et
coquille SPA. `/ws/agent` est public au niveau HTTP mais exige un jeton
d’enrôlement et une identité X25519.

### Répartition des permissions

| Famille | Exemples | Permission | Rôles |
|---|---|---|---|
| Lecture | conteneurs, logs, images, réseaux, volumes, nœuds, Proxmox, Cloudflare, Tailscale, SSH, jobs, réglages | `read` | viewer, user, admin |
| Compose lecture | compose conteneur/stack | `compose_read` | user, admin |
| Validation Compose | `/api/docker/compose/validate` | `compose_validate` | user, admin |
| IA compose | `/api/ai/generate-compose` | `ai_compose` | viewer, user, admin |
| Console IA | `/api/ai/chat` et réglages IA | `ai_console` | admin |
| Écriture Compose | stacks, apply, deploy | `compose_write` | admin |
| Docker | cycle de vie, prune, upgrade, reconcile | `docker_write` | admin |
| Agents | création, renommage, clés, capacités | `agents_manage` | admin |
| SSH | création, gestion, connexion | `ssh_create` / `ssh_manage` / `ssh_connect` | admin |
| Intégrations | Cloudflare, AdGuard, Tailscale, Proxmox, réglages | `*_write` | admin |
| Terminal | `/ws/exec/...` | `exec` | admin |

## 4. Constats détaillés

### AUD-01 — OIDC fail-open sans groupes ni allowlist — Élevé (conditionnel)

**Preuve.** `backend/internal/oidc/oidc.go` : `AdminGroup` et `UserGroup`
proviennent directement de l’environnement, sans valeur par défaut. `Allowed()`
ne contrôle l’appartenance à un groupe que si l’un des deux est renseigné ; sinon
il retourne `true`. La documentation présentait ces noms comme des groupes par
défaut ; elle a été corrigée pendant l’audit pour distinguer les conventions des
valeurs réellement appliquées.

**Impact.** Si OIDC est activé sans `OIDC_ADMIN_GROUP`, `OIDC_USER_GROUP`,
`OIDC_ALLOWED_EMAILS` ou `OIDC_ALLOWED_DOMAINS`, **tout compte authentifié par
l’IdP** obtient le rôle utilisateur (lecture de l’infrastructure, compose en
lecture, générateur IA). Sur un IdP partagé ou avec inscription ouverte, cela
peut exposer l’inventaire complet.

**Recommandation.**

- appliquer les valeurs par défaut documentées (`homelab_guard_admin` /
  `homelab_guard_user`) ou refuser de démarrer si aucun filtre n’est configuré ;
- consigner la configuration effective au démarrage (sans secret) ;
- test : OIDC activé sans groupe/allowlist → refus de démarrage ou refus de
  connexion.

### AUD-02 — `email_verified` ignoré — Moyen

**Preuve.** `Claims.EmailVerified` est décodé mais jamais utilisé par
`Allowed()`. L’allowlist compare l’email brut.

**Impact.** Si l’IdP autorise des emails non vérifiés, un utilisateur peut
revendiquer une adresse présente dans `OIDC_ALLOWED_EMAILS` ou un domaine
autorisé.

**Recommandation.** Exiger `email_verified=true` lorsque la revendication est
présente (pointeur pour distinguer absent/false), ou documenter et vérifier la
configuration de l’IdP. Ajouter un test.

### AUD-03 — Pas de limite de taille des corps HTTP — Moyen

**Preuve.** Aucun `http.MaxBytesReader` dans `backend/cmd/server` ; 50 appels
`json.NewDecoder(r.Body)` dans 11 fichiers. Les endpoints IA
(`/api/ai/generate-compose`, `/api/ai/chat`) et la validation Compose sont
accessibles à des rôles non administrateurs.

**Impact.** Un utilisateur authentifié (ou un spectateur pour l’IA/la validation)
peut envoyer des corps très volumineux, provoquer des allocations mémoire, du
CPU de parsing YAML ou des coûts IA.

**Recommandation.** Middleware de limite par famille :

| Famille | Limite indicative |
|---|---|
| JSON standard | 1 Mio |
| Compose/YAML | 4 Mio |
| IA (prompt) | 2 Mio |
| Import/export | 8 Mio |

Répondre `413 Request Entity Too Large`, tester les bornes.

### AUD-04 — RBAC par défaut et couverture non exhaustive — Moyen

**Preuve.** `requiredPermission()` retourne `read` pour toute méthode `GET`
non classée. Les lectures sensibles sont explicitement classées
(`cloudflare/config`, `tailscale/config|keys|acl|dns`, `ssh/.../public-key`),
mais une future route `GET /api/...` serait automatiquement lisible par les
rôles viewer/user. `rbac_test.go` couvre des exemples, pas l’inventaire complet
des 149 enregistrements.

**Impact.** Risque de fuite future par oubli de classement ; dérive silencieuse
de la matrice.

**Recommandation.** Ajouter un test d’inventaire (liste des routes enregistrées
→ permission attendue) et rendre explicite toute nouvelle lecture. Envisager un
refus par défaut des lectures non classées, avec une allowlist.

### AUD-05 — Administrateur autorisé sur permission vide — Moyen

**Preuve.** `authorize()` retourne
`role == RoleAdmin || permissionAllowed(...)`. `PermissionDeny` vaut `""` ;
une mutation non déclarée est donc acceptée pour l’administrateur, alors que le
discours du projet est « refus par défaut ». Le test
`TestAuthorizeReturnsPermission` entérine ce comportement.

**Impact.** Pas d’escalade au-delà d’admin, mais l’objectif de contrôle
« aucune mutation non déclarée » n’est pas tenu et les journaux affichent une
permission vide.

**Recommandation.** Introduire `PermissionAdmin` explicite pour les routes
réservées, refuser `PermissionDeny` pour tous les rôles, et mettre à jour les
tests.

### AUD-06 — Serveur HTTP sans timeouts — Moyen

**Preuve.** `http.ListenAndServe(addr, handler)` (`main.go`). Aucun
`ReadHeaderTimeout`, `IdleTimeout` ou `MaxHeaderBytes`. Gosec G114.

**Impact.** Connexions lentes et en-têtes volumineux peuvent immobiliser des
ressources ; les opérations longues justifient de ne pas imposer un
`WriteTimeout` global, mais pas l’absence de protections de lecture.

**Recommandation.**

```go
srv := &http.Server{
    Addr:              ":9015",
    Handler:           handler,
    ReadHeaderTimeout: 10 * time.Second,
    IdleTimeout:       120 * time.Second,
    MaxHeaderBytes:    1 << 20,
}
```

Conserver les contextes par handler et les jobs détachés.

### AUD-07 — Absence de limitation de débit — Moyen

**Preuve.** Aucun limiteur dans le code. Les endpoints suivants sont
accessibles à des rôles non administrateurs et déclenchent des effets externes :

- `POST /api/ai/generate-compose` (viewer/user) : coût et latence IA ;
- `POST /api/docker/images/check-update` (viewer/user) : requêtes vers les
  registres ;
- `/auth/login`, `/auth/callback` : requêtes vers l’IdP ;
- `/ws/agent` : tentatives d’authentification par jeton.

**Impact.** Abus de coût, rate-limit des registres, saturation de l’IdP ou du
serveur. Le reverse proxy peut atténuer, mais l’application ne pose aucune
limite.

**Recommandation.** Limitation par IP pour `/auth/*` et `/ws/agent`, par
utilisateur pour l’IA et les vérifications de registre ; réponse `429` avec
`Retry-After`. Documenter les limites du proxy.

### AUD-08 — Mutations HTTP sans contrôle d’origine/CSRF — Faible

**Preuve.** Les cookies de session sont `SameSite=Lax`, `HttpOnly`, `Secure`
conditionnel. Aucun contrôle `Origin`/`Sec-Fetch-Site` sur les mutations HTTP ;
les handlers JSON n’exigent pas `Content-Type: application/json`. Les WebSockets
navigateur, eux, valident l’origine.

**Impact.** `SameSite=Lax` bloque les POST intersites classiques, mais un
sous-domaine compromis du même site peut soumettre une requête avec cookie.
Risque dépendant du déploiement.

**Recommandation.** Middleware pour les méthodes `POST/PUT/PATCH/DELETE` :
vérifier `Origin` (ou `Sec-Fetch-Site: same-origin`) et exiger
`application/json` pour les corps JSON. Sinon, jeton CSRF.

### AUD-09 — Messages d’erreur internes — Faible

**Preuve.** 144 occurrences de `http.Error(w, err.Error())` (Docker, SQLite,
agents, API externes). Les secrets ne semblent pas concernés, mais des chemins,
noms de sockets, détails d’API et erreurs SQL peuvent fuiter vers un utilisateur
authentifié.

**Impact.** Fuite d’informations internes facilitant le diagnostic offensif.

**Recommandation.** Journaliser le détail côté serveur avec un identifiant de
corrélation ; renvoyer un message générique ou une erreur métier stable au
client.

### AUD-10 — Pas d’audit structuré des mutations — Faible

**Preuve.** Seuls les refus RBAC sont journalisés (`rbac: denied ...`). Les
mutations réussies (upgrade, suppression, changement de réglages, SSH) ne
produisent pas d’événement d’audit corrélé à l’utilisateur, l’action et la cible.

**Impact.** Traçabilité insuffisante pour un outil d’administration.

**Recommandation.** Journal d’audit structuré (utilisateur, rôle, nœud, action,
ressource, résultat, corrélation) ; conservation configurable ; affichage dans
Guard.

### AUD-11 — `Host` injecté dans `sitemap.xml`/`robots.txt` — Faible

**Preuve.** `requestOrigin()` utilise `Host`/`X-Forwarded-Host` ; les pages
publiques HTML échappent l’origine, mais `robots.txt` et `sitemap.xml`
l’insèrent brut.

**Impact.** Empoisonnement de cache/canonicalisation, XML invalide ; pas d’XSS
dans les pages HTML.

**Recommandation.** Valider l’origine contre `GUARD_PUBLIC_URL`/origines
autorisées ; échapper XML.

### AUD-12 — Repli prédictible de `RandomToken` — Faible

**Preuve.** `oidc.RandomToken` retourne `time.Now().UnixNano()` si
`crypto/rand` échoue ; utilisé pour `state`, `nonce` et le vérificateur PKCE.

**Impact.** En cas d’échec de l’entropie, les valeurs de flux OIDC deviennent
prédictibles. L’échec est rare mais doit être traité comme fatal.

**Recommandation.** Retourner une erreur et refuser la connexion ; ne jamais
replier sur l’horloge.

### AUD-13 — En-têtes de sécurité applicatifs incomplets — Faible

**Preuve.** Les pages publiques posent `X-Content-Type-Options: nosniff` ; la
SPA et l’API n’ajoutent ni CSP, ni `X-Frame-Options`/`frame-ancestors`, ni HSTS,
ni `Referrer-Policy`. Le proxy peut les fournir.

**Recommandation.** Middleware d’en-têtes (CSP compatible SPA, `frame-ancestors
'none'`, HSTS si HTTPS, `Referrer-Policy`), ou documenter la responsabilité du
proxy et la vérifier.

### AUD-14 — `InsecureSkipVerify` opt-in — Faible (accepté)

**Preuve.** `proxmox/client.go` et l’agent acceptent `insecure_tls` /
`GUARD_INSECURE_TLS` ; gosec G402. Option explicite, utile pour un homelab avec
certificat auto-signé.

**Recommandation.** Maintenir le défaut `false`, avertir dans l’interface et
documenter le risque MITM. Aucun changement requis pour l’audit.

### AUD-15 — Lecture d’un `.env` via label de conteneur — Faible (accepté)

**Preuve.** `composegen.detectComposeEnv` lit `<com.docker.compose.project.working_dir>/.env`.
Cette lecture n’est exposée que si l’appelant est administrateur OIDC
(`allow_files`) ; l’administrateur possède déjà un pouvoir équivalent root via
Docker.

**Recommandation.** Restreindre aux répertoires de compose déclarés
(`GUARD_HOST_ROOT`) et documenter la limite.

### AUD-16 — Journalisation de valeurs de requête — Faible

**Preuve.** Gosec G706 (15 occurrences) : méthodes/chemins/erreurs issus de la
requête dans `log.Printf`. Risque de forge de lignes de journal (retours à la
ligne, caractères de contrôle).

**Recommandation.** Assainir les valeurs (remplacer les caractères de contrôle)
et privilégier une journalisation structurée.

### AUD-17 — Avis Dependabot Docker — Info

**Preuve.** `govulncheck` : **0 vulnérabilité atteignable** dans le code ; 8
vulnérabilités de modules non appelées. Dependabot signale deux avis ouverts :

- `GHSA-7cfq-22r6-qp73` (élevé) — Docker Engine, repli de registre non sécurisé
  via des réponses DNS malveillantes ;
- `GHSA-6m9p-4h64-m6vh` (moyen) — Moby, injection de trames dans les réseaux
  overlay Swarm chiffrés.

Guard utilise la bibliothèque **cliente** Docker et ne fait pas tourner le
démon. Ces avis concernent le démon et les réseaux Swarm chiffrés, hors du chemin
d’exécution de Guard. Ils doivent néanmoins être suivis et les démons hôtes mis à
jour.

## 5. Contrôles vérifiés

- **OIDC** : flow authorization code + PKCE S256, `state` signé à usage unique,
  cookie de session HMAC-SHA256, `HttpOnly`, `SameSite=Lax`, TTL 12 h, refus des
  emails hors allowlist lorsque celle-ci est configurée.
- **RBAC** : middleware central + contrôles de handler pour `exec`, console IA,
  SSH, réglages, export de configuration et clé publique SSH ; refus par défaut
  des mutations non déclarées pour les rôles non administrateurs.
- **Secrets** : coffre AES-256-GCM, réponses masquées (`has_api_key`,
  `has_api_token`, `has_npm_secret`), clé publique SSH admin-only, export de
  configuration admin-only, aucun secret dans les journaux examinés.
- **Agents** : jeton Bearer haché SHA-256, identité X25519 épinglée, rotation
  explicite, `X-Agent-Public-Key`, refus d’origine étrangère, limite de trame
  8 Mio, délai de lecture 60 s, handshake de protocole versionné.
- **WebSockets** : origines navigateur validées, trames bornées (1 Mio
  navigateur, 8 Mio agent), écritures sérialisées, délais d’écriture.
- **SSH** : cibles validées, clé d’hôte revérifiée côté serveur, TOFU, clés
  privées chiffrées pour l’agent.
- **Injection** : aucune utilisation de `exec.Command`/shell dans le backend ;
  requêtes SQL paramétrées ; proxification Proxmox limitée à `/api2/json/` ;
  registres d’images limités à une allowlist.
- **Dépendances** : `go vet` et tests verts ; `govulncheck` sans vulnérabilité
  atteignable.

## 6. Plan de remédiation

### Priorité 1 — quick wins (1 à 2 jours)

1. OIDC : valeurs de groupe par défaut ou refus de démarrage sans filtre ;
   `email_verified` exigé ; `RandomToken` fail-closed.
2. Limites de corps HTTP par famille + réponses `413`.
3. `http.Server` avec `ReadHeaderTimeout`, `IdleTimeout`, `MaxHeaderBytes`.
4. RBAC : `PermissionAdmin` explicite, refus de `PermissionDeny` pour tous,
   test d’inventaire des routes.
5. `Content-Type: application/json` + contrôle `Origin` sur les mutations.

### Priorité 2 — durcissement (3 à 5 jours)

6. Limitation de débit (auth, IA, registre, `/ws/agent`).
7. Messages d’erreur génériques + identifiant de corrélation.
8. En-têtes de sécurité (CSP, frame-ancestors, HSTS, Referrer-Policy).
9. Validation de l’origine dans `sitemap.xml`/`robots.txt`.
10. Assainissement des journaux.

### Priorité 3 — traçabilité (phase 2)

11. Journal d’audit structuré des mutations réussies.
12. Revue de la visibilité des lectures sensibles pour viewer/user
    (Tailscale status, Cloudflare publications, SSH hosts, AI config, Proxmox).
13. Restriction de la lecture `.env` aux répertoires de compose déclarés.

## 7. Remédiation 0.9.79

Les changements ci-dessous sont livrés sur `main` en 0.9.79. Aucun changement
d’API visible pour les clients légitimes, hormis les erreurs 5xx désormais
génériques et les limites de taille/débit.

### AUD-03 — Limites de corps HTTP

`bodyLimitMiddleware` borne chaque mutation avant tout décodage :

| Famille | Limite |
|---|---|
| JSON standard | 1 Mio |
| Compose / stacks | 4 Mio |
| IA (`/api/ai/*`) | 2 Mio |
| Import/export (`/config/`) | 8 Mio |

Dépassement par `Content-Length` → `413` immédiat. Corps chunked → le décodeur
signale `http.MaxBytesError` et la réponse 400 du handler est convertie en 413.

### AUD-04 / AUD-05 — RBAC fail-closed

- `PermissionDeny` est refusé pour **tous** les rôles, administrateur compris.
- `PermissionAdmin` explicite protège l’export de configuration, les clés
  publiques SSH, les configurations Cloudflare/Tailscale et les résultats de
  jobs (`/api/jobs/{id}`).
- Les lectures passent par une allowlist (`isKnownReadPath`) : une nouvelle
  route `GET /api/...` non classée est refusée au lieu d’être lisible.
- Deux tests d’inventaire verrouillent la matrice : toutes les lectures
  enregistrées et les 90 routes de mutation doivent être classées.

### AUD-06 — Timeouts HTTP

`http.Server` avec `ReadHeaderTimeout: 10s`, `IdleTimeout: 120s`,
`MaxHeaderBytes: 1 Mio`. Aucun `WriteTimeout` global : les opérations longues
sont déjà détachées dans des jobs.

### AUD-07 — Limitation de débit

Compteurs à jetons en mémoire, par identité :

| Endpoint | Clé | Limite |
|---|---|---|
| `/auth/login`, `/auth/callback` | IP | 30/min, burst 10 |
| `/ws/agent` | IP | 60/min, burst 20 |
| `/api/ai/generate-compose`, `/api/ai/chat` | utilisateur | 12/min, burst 6 |
| `/api/docker/images/check-update` | utilisateur | 60/min, burst 15 |

Réponse `429` avec `Retry-After`. `GUARD_RATE_LIMIT=off` désactive le
middleware (utile en test).

### AUD-08 — Origine et type de contenu

Pour toute mutation `/api/*` : `Origin` doit être une origine autorisée
(`GUARD_PUBLIC_URL`, `GUARD_ALLOWED_ORIGINS` ou origine reconstruite),
`Sec-Fetch-Site` doit valoir `same-origin`/`none`, et un corps non vide doit
être `application/json`, sinon `403`/`415`.

### AUD-09 — Erreurs génériques

Les 110 réponses `500`/`502` qui renvoyaient `err.Error()` répondent désormais
`{"error":"internal error"|"upstream request failed","request_id":"..."}`. Le
détail complet reste dans le journal serveur avec l’identifiant de corrélation.
Les messages `400`/`404` de validation sont conservés.

### AUD-10 — Journal d’audit

Une ligne structurée par mutation API :

```text
audit: role=admin user="…" method=POST path="/api/docker/containers/abc/start" status=202 duration=12ms ip=…
```

### AUD-11 — Origine des pages publiques

`requestOrigin` préfère `GUARD_PUBLIC_URL` et valide l’hôte (`scheme://host[:port]`
canonique, labels DNS/IP uniquement). Une valeur `Host`/`X-Forwarded-Host`
injectée est ignorée.

### AUD-12 — `RandomToken`

La fonction retourne `(string, error)`. Un échec de `crypto/rand` interrompt la
connexion avec une erreur 500 ; plus de repli sur l’horloge.

### AUD-13 — En-têtes de sécurité

Middleware global : `X-Content-Type-Options`, `X-Frame-Options: DENY`,
`Referrer-Policy: no-referrer`, CSP stricte, HSTS si HTTPS. La coquille SPA
reçoit une CSP à nonce pour son unique script inline (thème) ; les pages
publiques gardent `style-src 'unsafe-inline'` pour leur feuille intégrée.

### AUD-16 — Journalisation

`sanitizeLogValue` supprime les caractères de contrôle et borne les valeurs
issues de la requête (chemins, emails, noms d’agents/hôtes). Les rares
signalements gosec restants sont annotés lorsqu’ils ne portent que des
compteurs ou des valeurs déjà assainies.

### Constats acceptés

- **AUD-01** : l’instance est privée, les comptes sont créés et vérifiés
  manuellement dans authentik, sans inscription ni fédération partagée. Le
  comportement fail-open du code reste inchangé ; il devra être fermé si l’IdP
  devient partagé ou public.
- **AUD-02** : `email_verified` n’est pas utilisé par Guard ; la vérification
  humaine des adresses rend le constat sans impact pratique ici. À revoir si
  l’accès repose un jour sur une allowlist d’emails alimentée automatiquement.

### Vérifications

```bash
cd backend
go vet ./...
go test -count=1 ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
go run github.com/securego/gosec/v2/cmd/gosec@latest -fmt=json ./...
```

## 8. Annexes

### Reproductibilité

```bash
cd backend
go vet ./...
go test -count=1 ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
go run github.com/securego/gosec/v2/cmd/gosec@latest -fmt=json ./...
```

### Synthèse gosec

38 signalements, dont plusieurs faux positifs après revue :

- `G407` (2) : nonces générés par `crypto/rand` dans les enveloppes ;
- `G101` (2) : noms de clés de réglages, pas des secrets ;
- `G703` (4) : `arch` validé (`amd64`/`arm64`) avant `filepath.Join` ;
- `G402` (1) : `InsecureSkipVerify` opt-in Proxmox ;
- `G124` (4) : cookies avec `Secure` conditionnel selon HTTPS ;
- `G705`/`G203` (3) : HTML échappé ; `sitemap` reste à valider ;
- `G304` (1) : lecture `.env` admin-only via label ;
- `G710` (1) : redirection OIDC vers l’endpoint de découverte ;
- `G114` (1) : absence de timeouts HTTP — retenu ;
- `G706` (15) : journalisation de valeurs de requête — retenu ;
- `G104` (4) : erreurs non vérifiées — faible.

### Avis Dependabot

```text
24 high   GHSA-7cfq-22r6-qp73  github.com/docker/docker
23 medium GHSA-6m9p-4h64-m6vh  github.com/docker/docker
```

Non atteignables dans le code Guard (`govulncheck`) ; concernent le démon Docker
et Swarm. Suivre les mises à jour et patcher les hôtes.

---

**Conclusion.** La posture de l’API est saine pour un outil d’administration
auto-hébergé : pas de faille critique non authentifiée identifiée, secrets
correctement traités et contrôles d’accès structurés. Les constats faibles et
moyens sont corrigés en 0.9.79 (limites de corps, timeouts, RBAC fail-closed,
limitation de débit, CSRF/origine, erreurs génériques, audit, en-têtes de
sécurité). Les deux constats OIDC restants sont acceptés pour ce déploiement
privé et documentés comme tels.
