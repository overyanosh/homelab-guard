# ADR-002 — Bastion SSH web et coffre de clés

| Rubrique | Contenu |
|---|---|
| **Statut** | Accepté (`Accepted`) |
| **Date** | 2026-11-24 |

## Contexte

Homelab Guard doit permettre d'administrer des hôtes Linux depuis un navigateur,
sans imposer l'installation d'un client SSH sur chaque poste et sans faire
transiter de secrets par le navigateur.

Les solutions naïves posent des problèmes de sécurité majeurs :

- un client SSH dans le navigateur (WebSSH) devrait recevoir la clé privée, donc
  l'exposer au JavaScript, aux extensions, au cache et aux éventuelles failles XSS ;
- l'authentification par mot de passe impose de stocker ou ressaisir des secrets,
  souvent réutilisés ;
- exposer un port SSH d'administration sur Internet élargit fortement la surface
  d'attaque ;
- ignorer la clé d'hôte (`InsecureIgnoreHostKey`) rend le bastion vulnérable à
  une interception (MITM).

Le bastion doit également rester cohérent avec le modèle d'authentification de
Guard (OIDC, rôles administrateur/utilisateur) et avec une installation
mono-conteneur.

## Décision

Construire un **bastion SSH web côté serveur**, avec un **coffre de clés chiffré** :

1. **Le serveur termine la session SSH.** Le navigateur ouvre un WebSocket
   (`/ws/ssh/{id}`), le serveur Go établit la connexion TCP/SSH vers la cible et
   relaie les octets du terminal (xterm.js).
2. **Les clés privées ne quittent jamais le serveur.** Chaque hôte enregistré
   reçoit une paire **Ed25519** générée côté serveur. La clé privée est chiffrée
   en base avec **AES-256-GCM** et une clé maître `MASTER_KEY` ; elle n'est jamais
   incluse dans les réponses API ni envoyée au navigateur.
3. **La clé publique est la seule donnée partagée.** Elle est affichée à la
   création pour être ajoutée dans `~/.ssh/authorized_keys`, puis réaffichable
   avec son empreinte `SHA256:...` et exportable en `.pub`, **uniquement pour un
   administrateur OIDC**.
4. **Vérification de la clé d'hôte en TOFU** (*Trust On First Use*) :
   - première connexion : la clé présentée est capturée puis enregistrée **après
     une authentification réussie** ;
   - connexions suivantes : comparaison stricte avec la clé mémorisée, refus en
     cas de différence (*fail-closed*) ;
   - **pré-épinglage optionnel** d'une empreinte SHA-256 attendue, utile pour les
     machines critiques ;
   - **réinitialisation** administrateur (« Oublier la clé ») pour refaire un TOFU.
5. **Aucun port d'administration entrant** n'est nécessaire sur les hôtes cibles :
   c'est Guard qui initie la connexion SSH ; seul le WebSocket de Guard doit être
   joignable par le navigateur.

## Alternatives

| Alternative | Pourquoi elle n'a pas été retenue |
|---|---|
| **WebSSH côté navigateur** (par ex. `ssh2` en JavaScript) | La clé privée serait présente dans le navigateur : incompatible avec l'objectif « zéro clé exposée au client », et difficile à protéger contre XSS. |
| **Authentification par mot de passe** | Impose de stocker ou ressaisir des mots de passe, favorise la réutilisation et complique l'audit. Les clés Ed25519 sont plus sûres et révocables individuellement. |
| **Bastion externe** (Teleport, Apache Guacamole) | Ajoute un service, une base et une configuration supplémentaires pour un besoin déjà couvert par Guard ; alourdit l'installation auto-hébergée. |
| **SSH uniquement depuis le poste admin** | Ne répond pas au besoin d'accès navigateur et ne centralise ni les clés ni la vérification des hôtes. |
| **`ssh.InsecureIgnoreHostKey`** | Simple, mais annule toute protection contre l'interception ; rejeté pour des raisons de sécurité. |
| **Agent SSH sur chaque hôte cible** | Plus intrusif à déployer et à maintenir que le simple dépôt d'une clé publique dans `authorized_keys`. |

## Conséquences positives

- **Aucun secret côté client** : ni mot de passe ni clé privée dans le navigateur,
  le cache ou les journaux.
- **Clés dédiées par hôte** : compromission et révocation isolées ; rotation
  possible sans affecter les autres cibles.
- **Protection contre le MITM** : TOFU strict, empreinte vérifiée et
  pré-épinglage possible.
- **Cohérence avec Guard** : mêmes sessions, mêmes rôles OIDC, mêmes journaux
  d'audit ; le réaffichage des clés est réservé aux administrateurs.
- **Pas de port SSH exposé** : le trafic sortant vient de Guard, ce qui simplifie
  le filtrage réseau et l'exposition Internet.
- **Expérience intégrée** : terminal xterm.js, redimensionnement PTY, copier/
  coller et déconnexion dans la même interface.

## Conséquences négatives

- **Le serveur détient les clés** : la compromission de Guard ou de `MASTER_KEY`
  permet de déchiffrer les clés privées. La protection repose sur le durcissement
  de l'hôte et la sauvegarde sécurisée de `MASTER_KEY`.
- **Surface WebSocket** : une faille XSS dans l'interface pourrait détourner une
  session ouverte ; il faut maintenir une politique CSP stricte et des cookies
  `HttpOnly`.
- **Fenêtre TOFU** : à la toute première connexion, la confiance est accordée à la
  clé présentée. Le pré-épinglage est la parade, mais il doit être configuré.
- **Pas d'enregistrement de session** : le bastion ne fournit ni replay ni
  contrôle de commande ; l'audit reste limité aux métadonnées de connexion.
- **Dépendance réseau** : Guard doit pouvoir joindre le port 22 de la cible ;
  un hôte derrière un NAT non routable reste inaccessible sans VPN.
- **Pas de bastion haute disponibilité** : les sessions WebSocket sont liées à
  l'instance Guard qui les termine.

## Références

- Code : [`backend/internal/ssh/bastion.go`](../../backend/internal/ssh/bastion.go),
  [`backend/internal/store/sqlite.go`](../../backend/internal/store/sqlite.go)
  (table `ssh_hosts`), [`backend/internal/crypto/vault.go`](../../backend/internal/crypto/vault.go),
  [`backend/cmd/server/main.go`](../../backend/cmd/server/main.go).
- Documentation : [`SSH-BASTION.md`](../SSH-BASTION.md), [`SECURITY.md`](../SECURITY.md),
  [`BACKUP-RESTORE.md`](../BACKUP-RESTORE.md).
- Historique : commit initial `1ef4b44` (2026-11-24), versions `0.9.44`
  (clé publique administrateur) et `0.9.64` (vérification TOFU), `CHANGES.md`.
