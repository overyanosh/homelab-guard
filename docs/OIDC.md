# Authentification OIDC et rôles (administrateur / utilisateur)

> [!WARNING]
> **Sans OIDC, Homelab Guard ne fournit aucune authentification utilisateur.**
> Toute personne pouvant atteindre l'interface peut potentiellement administrer
> l'infrastructure. Voir [Mode sans OIDC](#0-mode-sans-oidc) et
> [README — Mode sans OIDC](../README.md).

L'authentification OIDC est **optionnelle** : elle n'est active que si
`OIDC_ISSUER` et `OIDC_CLIENT_ID` sont fournis dans l'environnement du conteneur.

Elle introduit **deux rôles**, portés par des groupes du fournisseur d'identité :

| Rôle | Groupe (par défaut) | Droits |
|---|---|---|
| **administrateur** | `homelab_guard_admin` | Tout, **y compris la lecture des fichiers `docker-compose.yml` et `.env` sur l'hôte et la configuration des clusters Proxmox VE** |
| **utilisateur** | `homelab_guard_user` | Tout sauf la lecture des fichiers et l'ajout/suppression de clusters Proxmox : compose **reconstruit** depuis les conteneurs |

Hors de ces deux groupes → **connexion refusée (403)**.

> **Sans OIDC, il n'y a pas d'identité utilisateur.** L'accès aux fichiers est
> désactivé, mais cela ne protège pas l'interface : les autres opérations
> restent accessibles sans authentification. Voir
> [Mode sans OIDC](#0-mode-sans-oidc).

> Les secrets stockés par Guard (clés SSH, points de terminaison IA, jetons Cloudflare/
> Tailscale) sont chiffrés avec `MASTER_KEY`. Sauvegardez-la séparément de la
> base et ne la commitez jamais. Voir [`SECURITY.md`](SECURITY.md) et
> [`BACKUP-RESTORE.md`](BACKUP-RESTORE.md).

---

## 0. Mode sans OIDC

OIDC est techniquement optionnel. Sans fournisseur configuré :

- **Authentification absente** : pas de login, pas d'identité, pas de session.
- **RBAC sans effet** : les opérations courantes (Docker/Podman, Proxmox, SSH,
  IA, mises à jour) sont accessibles à toute personne qui atteint l'interface.
  Seules quelques routes explicitement réservées aux admins OIDC restent
  refusées : lecture des fichiers compose/.env, réaffichage de clés publiques et
  reset de clé d'hôte. Ce n'est pas une authentification.
- **Approbation ≠ authentification** : l'approbation des actions IA est un
  garde-fou d'exécution ; elle ne prouve pas l'identité de l'approbateur.
- **Socket Docker = pouvoir élevé** : le montage de `/var/run/docker.sock` donne
  un contrôle équivalent root sur l'hôte.
- **Exposition** : ne pas exposer l'interface sur Internet sans OIDC et sans
  protection réseau supplémentaire (VPN, firewall, Cloudflare Access, reverse
  proxy authentifié). Une protection réseau réduit l'exposition mais ne fournit
  pas l'identité/RBAC dans Guard.

| Couche | Rôle | Sans OIDC |
|---|---|---|
| **Authentification** | Vérifie l'identité | **Absente** |
| **RBAC** | Autorise selon le rôle | **Aucun rôle effectif** ; seules les routes admin OIDC explicites sont refusées |
| **Approbation des opérations** | Valide une action sensible | **Contrôle de flux de travail**, pas d'authentification |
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
| `OIDC_ADMIN_GROUP` | ⬜ | _(vide)_ | Groupe admin → **accès fichiers** |
| `OIDC_USER_GROUP` | ⬜ | _(vide)_ | Groupe user → accès sans fichiers |
| `OIDC_ALLOWED_EMAILS` / `OIDC_ALLOWED_DOMAINS` | ⬜ | — | Allowlist supplémentaire |
| `OIDC_SESSION_SECRET` | ⬜ | `MASTER_KEY` | Signature du cookie de session |

Si **aucun** groupe n'est configuré, aucune restriction de groupe n'est appliquée
(mais l'accès fichiers reste réservé aux admins, donc désactivé).

Le rôle administrateur est stocké dans la session signée (`admin: true`) et exposé par
`GET /auth/me` ; l'interface affiche un badge **administrateur** / **utilisateur**.

---

## 2. Authentik

L'API Authentik possède tout le nécessaire : groupes, scope mapping `groups`,
provider OAuth2/OIDC et application. Un script automatise l'ensemble :

```bash
AUTHENTIK_URL=https://sso.example.com \
AUTHENTIK_TOKEN=<token API admin> \
GUARD_URL=http://192.0.2.10:9015 \
AUTHENTIK_ADMIN_USER=<votre_login> \
EXTRA_REDIRECTS=http://192.0.2.20:9015/auth/callback \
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
   - Redirect URI : `http://<guard>:9015/auth/callback`
   - Scopes : ajouter le mapping `groups` à ceux par défaut (openid, profile, email)
4. **Application** : Applications → Create, slug `homelab-guard`, provider ci-dessus.
   - Issuer : `https://<authentik>/application/o/homelab-guard/`
5. Répartir les utilisateurs dans les groupes.

---

## 3. Comportement côté Homelab Guard

| Situation | `source` du compose | `.env` |
|---|---|---|
| Définition enregistrée dans l'instance | `stored` | ✅ |
| Admin + fichiers montés (`GUARD_HOST_ROOT`) | `filesystem` | ✅ (valeurs réelles) |
| **Utilisateur** ou **sans authentification** | `generated` | ❌ (secrets masqués `***`) |
| Admin mais fichiers non montés | `generated` | ❌ |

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
