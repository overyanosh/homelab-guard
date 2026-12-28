# Authentification OIDC et rôles (administrateur / utilisateur)

> [!WARNING]
> **Sans OIDC, Homelab Guard fonctionne en lecture seule (rôle spectateur).**
> La consultation, les journaux et le générateur de compose IA restent
> disponibles ; les écritures, le compose, `exec`, les agents, les tunnels/DNS/
> ingress et le SSH sont refusés. Voir [Mode sans OIDC](#0-mode-sans-oidc) et
> [README — Mode sans OIDC](../README.md).

L'authentification OIDC est **optionnelle** : elle n'est active que si
`OIDC_ISSUER` et `OIDC_CLIENT_ID` sont fournis dans l'environnement du conteneur.

Elle introduit **deux rôles OIDC**, portés par des groupes du fournisseur
d'identité, auxquels s'ajoute le rôle **spectateur** lorsque OIDC est absent :

| Rôle | Groupe (conventionnel) | Droits |
|---|---|---|
| **administrateur** | `homelab_guard_admin` | Tout, y compris les écritures, `exec`, les compose, les agents, les tunnels/DNS/ingress et les réglages. |
| **utilisateur** | `homelab_guard_user` | Lecture des configurations et journaux, compose **en lecture seule**, validation de compose et générateur de compose IA. Aucune écriture, aucun `exec`, aucun agent, aucun SSH, aucune publication tunnel/DNS/ingress, aucun réglage. |
| **spectateur** (sans OIDC) | — | Lecture des configurations et journaux, générateur de compose IA. Aucun compose, aucun `exec`, aucun agent, aucun SSH, aucune écriture. |

> [!WARNING]
> Ces noms de groupes sont **conventionnels** : ils doivent être renseignés dans
> `OIDC_ADMIN_GROUP` et `OIDC_USER_GROUP`. Si aucun groupe ni aucune allowlist
> (`OIDC_ALLOWED_EMAILS` / `OIDC_ALLOWED_DOMAINS`) n’est configuré, **tout compte
> authentifié par l’IdP est accepté** avec le rôle utilisateur. Voir le constat
> AUD-01 de [`API-AUDIT.md`](API-AUDIT.md). L’IdP doit également vérifier les
> adresses email ; Guard ne contrôle pas encore `email_verified`.

Hors des groupes administrateur et utilisateur → **connexion refusée (403)**.

> **Sans OIDC, il n'y a pas d'identité utilisateur.** Guard applique alors un
> rôle spectateur strictement en lecture seule : aucune écriture, aucun compose,
> aucun `exec`, aucun agent ni SSH. Voir [Mode sans OIDC](#0-mode-sans-oidc).

> Les secrets stockés par Guard (clés SSH, points de terminaison IA, jetons Cloudflare/
> Tailscale) sont chiffrés avec `MASTER_KEY`. Sauvegardez-la séparément de la
> base et ne la commitez jamais. Voir [`SECURITY.md`](SECURITY.md) et
> [`BACKUP-RESTORE.md`](BACKUP-RESTORE.md).

---

## 0. Mode sans OIDC

OIDC est techniquement optionnel. Sans fournisseur configuré, Guard applique un
rôle **spectateur** :

- **Authentification absente** : pas de login, pas d'identité, pas de session.
- **Lecture seule** : consultation des conteneurs, images, volumes, réseaux,
  stacks (liste), journaux, Proxmox, Cloudflare, Tailscale, hôtes SSH et
  réglages en lecture.
- **Compose refusé** : aucun accès aux définitions compose, même reconstruites.
- **Aucune écriture** : pas de cycle de vie, pas de suppression, pas de `exec`,
  pas de changement de configuration.
- **Agents et SSH refusés** : pas d'ajout ni de déploiement d'agent, pas de
  nouvel hôte de bastion, pas de connexion SSH.
- **Réseau refusé** : pas de publication de tunnel, de réécriture DNS ni de
  règle ingress.
- **IA** : seul le **générateur de compose** est accessible ; la console d'actions
  (`/api/ai/chat`) est réservée aux administrateurs.
- **Socket Docker = pouvoir élevé** : le montage de `/var/run/docker.sock` donne
  un contrôle équivalent root sur l'hôte.
- **Exposition** : ne pas exposer l'interface sur Internet sans OIDC et sans
  protection réseau supplémentaire (VPN, pare-feu, Cloudflare Access, proxy
  inverse authentifié). Une protection réseau réduit l'exposition mais ne fournit
  pas l'identité/RBAC dans Guard.

| Couche | Rôle | Sans OIDC |
|---|---|---|
| **Authentification** | Vérifie l'identité | **Absente** |
| **RBAC** | Autorise selon le rôle | **Spectateur** : lecture seule + générateur de compose IA |
| **Approbation des opérations** | Valide une action sensible | **Sans objet** : console IA désactivée |
| **Exposition réseau** | Limite qui peut joindre l'interface | **À assurer hors Guard** |

**Recommandation :** activer OIDC dès que l'instance est partagée ou accessible
hors d'un réseau de confiance.

---

## 1. Variables d'environnement

| Variable | Requis | Défaut | Rôle |
|---|---|---|---|
| `OIDC_ISSUER` | ✅ | — | URL de l'émetteur (ex. `https://sso.example.com/application/o/homelab-guard/`) |
| `OIDC_CLIENT_ID` | ✅ | — | Client ID |
| `OIDC_CLIENT_SECRET` | ⬜ | — | Secret client (flow confidentiel) |
| `OIDC_REDIRECT_URL` | ⬜ | `<scheme>://<host>/auth/callback` | Callback |
| `OIDC_SCOPES` | ⬜ | `openid profile email` | Ajouter `groups` pour les rôles |
| `OIDC_ADMIN_GROUP` | ⬜ | _(vide)_ | Groupe admin → **accès complet** |
| `OIDC_USER_GROUP` | ⬜ | _(vide)_ | Groupe utilisateur → accès limité (agents, SSH, compose lecture seule) |
| `OIDC_ALLOWED_EMAILS` / `OIDC_ALLOWED_DOMAINS` | ⬜ | — | Allowlist supplémentaire |
| `GUARD_RATE_LIMIT` | ⬜ | _(actif)_ | `off` pour désactiver la limitation de débit |
| `OIDC_SESSION_SECRET` | ⬜ | `MASTER_KEY` | Signature du cookie de session |

Si **aucun** groupe n'est configuré, aucune restriction de groupe n'est appliquée :
tout compte OIDC autorisé obtient le rôle **utilisateur** (jamais administrateur).

Le rôle est stocké dans la session signée (`admin: true` pour l'administrateur) et
exposé par `GET /auth/me` avec le champ `role` (`admin`, `user`, `viewer`) et les
`permissions` associées. L'interface s'appuie sur ces capacités pour masquer ou
désactiver les contrôles.

---

## 2. Authentik

L'API Authentik possède tout le nécessaire : groupes, scope mapping `groups`,
provider OAuth2/OIDC et application. Un script automatise l'ensemble :

```bash
AUTHENTIK_URL=https://sso.example.com \
AUTHENTIK_TOKEN=<token API admin> \
GUARD_URL=https://guard.example.com \
AUTHENTIK_ADMIN_USER=<votre_login> \
EXTRA_REDIRECTS=https://guard2.example.com/auth/callback \
./deploy/setup-authentik.sh
```

Le script :

1. crée les groupes `homelab_guard_admin` et `homelab_guard_user` ;
2. crée un **scope mapping `groups`** (`return {"groups": [group.name for group in user.ak_groups.all()]}`) ;
3. crée/met à jour le **provider OIDC** (confidentiel) avec les redirect URIs ;
4. crée/met à jour l'**application** `homelab-guard` ;
5. ajoute éventuellement `AUTHENTIK_ADMIN_USER` au groupe admin ;
6. affiche le bloc `OIDC_*` à coller dans `deploy/.env`.

### Configuration manuelle (équivalent)

1. **Groupes** : `homelab_guard_admin`, `homelab_guard_user` (Directory → Groups).
2. **Scope mapping** : Customization → Property Mappings → *Scope* → Create
   - Scope name : `groups`
   - Expression : `return {"groups": [group.name for group in user.ak_groups.all()]}`
3. **Provider** : Applications → Providers → Create → OAuth2/OpenID
   - Client type : *Confidential*
   - **Grant types** : cocher **Authorization Code** (et Refresh Token) — sans
     cela Authentik répond `invalid_request` (« Invalid grant_type for
     provider ») au clic sur « Se connecter »
   - Redirect URI : `https://guard.example.com/auth/callback`
   - Scopes : ajouter le mapping `groups` à ceux par défaut (openid, profile, email)
4. **Application** : Applications → Create, slug `homelab-guard`, provider ci-dessus.
   - Issuer : `https://<authentik>/application/o/homelab-guard/`
5. Répartir les utilisateurs dans les groupes.

---

## 3. Comportement côté Homelab Guard

| Situation | `source` du compose | `.env` |
|---|---|---|
| Admin + définition enregistrée | `stored` | ✅ |
| Admin + fichiers montés (`GUARD_HOST_ROOT`) | `filesystem` | ✅ (valeurs réelles) |
| Admin mais fichiers non montés | `generated` | ❌ |
| **Utilisateur** | `generated` ou `stored` en lecture seule | ❌ (secrets masqués `***`) |
| **Sans OIDC (spectateur)** | **aucun accès compose (403)** | — |

L'API renvoie `files_allowed: true|false` ; l'éditeur affiche un bandeau adapté
(vert « fichiers d'origine », orange « reconstruit — accès réservé aux
administrateurs »).

Les commandes agent (`compose_get`, `stack_compose`) reçoivent un champ
`allow_files` calculé **côté serveur** : un agent ne peut donc pas lire les
fichiers si la session n'est pas admin, même si le répertoire est monté.

---

## 4. Sécurité

- La lecture des `.env` expose des **secrets en clair** : elle est **réservée aux
  admins** et affichée uniquement dans l'interface authentifiée.
- Le montage reste **lecture seule** et limité au répertoire des composes
  (voir [`COMPOSE-FILES.md`](COMPOSE-FILES.md)).
- Les données applicatives restent dans un répertoire **non monté**
  (`/srv/data`, volumes nommés).
- Recommandé : `OIDC_ALLOWED_DOMAINS` en plus des groupes, si l'IdP est partagé.

---

## 5. Matrice des capacités RBAC

Le serveur applique cette matrice dans `rbacMiddleware` et expose les mêmes
capacités dans `GET /auth/me` (`permissions`). L'interface les utilise pour
masquer ou désactiver les contrôles ; l'API reste la source d'autorité.

| Capacité | Administrateur | Utilisateur | Spectateur (sans OIDC) |
|---|---|---|---|
| Lecture des configurations, conteneurs, journaux, métriques | ✅ | ✅ | ✅ |
| Compose en lecture | ✅ | ✅ | ❌ |
| Compose : validation (`compose_validate`) | ✅ | ✅ | ❌ |
| Compose : enregistrer / appliquer | ✅ | ❌ | ❌ |
| Cycle de vie, suppression, mise à jour des conteneurs | ✅ | ❌ | ❌ |
| `docker exec` / terminal conteneur | ✅ | ❌ | ❌ |
| Réseaux, images, volumes (création, suppression, élagage) | ✅ | ❌ | ❌ |
| Agents : ajouter, renommer, supprimer, déployer (Docker/Podman/Proxmox) | ✅ | ❌ | ❌ |
| SSH : créer un hôte, ouvrir une session | ✅ | ❌ | ❌ |
| SSH : réafficher la clé publique, oublier la clé d'hôte, supprimer un hôte | ✅ | ❌ | ❌ |
| Cloudflare : publier/dépublier, NPM, WARP | ✅ | ❌ | ❌ |
| AdGuard : réécritures DNS | ✅ | ❌ | ❌ |
| Tailscale : DNS, ACL, appareils, clés, conteneurs | ✅ | ❌ | ❌ |
| Proxmox : actions VM/LXC, instantanés, suppression de cluster | ✅ | ❌ | ❌ |
| Réglages, types critiques, endpoints IA | ✅ | ❌ | ❌ |
| Générateur de compose IA | ✅ | ✅ | ✅ |
| Console IA avec outils et approbations | ✅ | ❌ | ❌ |

> Un retour `403` est renvoyé pour toute capacité absente, même si un contrôle
> est encore visible dans une ancienne version de l'interface.
