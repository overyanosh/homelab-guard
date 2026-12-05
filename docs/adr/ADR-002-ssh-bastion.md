# ADR-002 — Bastion SSH web et coffre de clés

| Rubrique | Contenu |
|---|---|
| **Statut** | Accepté (`Accepted`, révisé le 2026-12-03) |
| **Date** | 2026-11-24 (révision : 2026-12-03) |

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

La première implémentation faisait ouvrir la connexion TCP/SSH **par Guard**
vers la cible. Cela contredisait la règle architecturale « Guard ne doit jamais
initier de connexion TCP vers un serveur géré » et recréait une dépendance
réseau entrante/sortante non maîtrisée entre Guard et l'infrastructure.

## Décision

Construire un **bastion SSH web relayé par un agent déjà enrôlé**, avec un
**coffre de clés chiffré** :

1. **Guard ne joint jamais la cible SSH.** Le navigateur ouvre un WebSocket
   (`/ws/ssh/{id}`) vers Guard. Guard utilise uniquement le **WebSocket sortant
   déjà ouvert par l'agent** (`/ws/agent`) et lui transmet les octets du
   terminal (xterm.js), les redimensionnements et la demande d'ouverture.
2. **L'agent ouvre le SSH vers la cible.** C'est l'agent relais qui établit la
   connexion TCP/SSH, avec la clé Ed25519 fournie par Guard pour la session.
   Guard ne fait aucune résolution ni connexion TCP vers l'hôte géré.
3. **Sélection explicite du relais.** Chaque hôte SSH porte un `node_id`
   d'agent relais. À la création, l'administrateur choisit l'agent ; par défaut
   l'agent local est utilisé. Les hôtes existants sans `node_id` sont relayés par
   l'agent local (migration).
4. **Les clés privées ne quittent jamais le contrôle.** Chaque hôte enregistré
   reçoit une paire **Ed25519** générée côté serveur. La clé privée est chiffrée
   en base avec **AES-256-GCM** et une clé maître `MASTER_KEY`. Guard la
   déchiffre uniquement pour la session et la transmet à l'agent relais via le
   canal WSS ; l'agent ne la persiste pas et ne la renvoie jamais au navigateur.
5. **La clé publique est la seule donnée partagée durablement.** Elle est
   affichée à la création pour être ajoutée dans `~/.ssh/authorized_keys`, puis
   réaffichable avec son empreinte `SHA256:...` et exportable en `.pub`,
   **uniquement pour un administrateur OIDC**.
6. **Vérification de la clé d'hôte en TOFU** (*Trust On First Use*), exécutée par
   **l'agent relais** :
   - première connexion : la clé présentée est capturée, transmise à Guard puis
     enregistrée **après une authentification réussie** ;
   - connexions suivantes : comparaison stricte avec la clé mémorisée, refus en
     cas de différence (*fail-closed*) ;
   - **pré-épinglage optionnel** d'une empreinte SHA-256 attendue ;
   - **réinitialisation** administrateur (« Oublier la clé ») pour refaire un TOFU.
7. **Aucun port d'administration entrant** n'est nécessaire sur les cibles : le
   trafic SSH vient de l'agent relais, qui est déjà connecté en sortie à Guard.

## Alternatives

| Alternative | Pourquoi elle n'a pas été retenue |
|---|---|
| **Connexion SSH directe depuis Guard** | Contredit la règle « Guard n'initie jamais de TCP vers un serveur géré » ; exige que Guard puisse joindre chaque cible et crée un chemin réseau supplémentaire à durcir. Rejetée et remplacée par le relais agent. |
| **WebSSH côté navigateur** (par ex. `ssh2` en JavaScript) | La clé privée serait présente dans le navigateur : incompatible avec l'objectif « zéro clé exposée au client », et difficile à protéger contre XSS. |
| **Authentification par mot de passe** | Impose de stocker ou ressaisir des mots de passe, favorise la réutilisation et complique l'audit. Les clés Ed25519 sont plus sûres et révocables individuellement. |
| **Bastion externe** (Teleport, Apache Guacamole) | Ajoute un service, une base et une configuration supplémentaires ; ne réutilise pas le canal agent déjà enrôlé. |
| **SSH uniquement depuis le poste admin** | Ne répond pas au besoin d'accès navigateur et ne centralise ni les clés ni la vérification des hôtes. |
| **`ssh.InsecureIgnoreHostKey`** | Simple, mais annule toute protection contre l'interception ; rejeté pour des raisons de sécurité. |
| **Agent SSH dédié par cible** | Plus intrusif à déployer et à maintenir qu'un relais sur un agent Guard déjà enrôlé ; la cible n'a besoin d'aucun agent. |

## Conséquences positives

- **Respect du modèle de contrôle** : Guard ne joint ni l'agent ni la cible en
  TCP ; il écrit dans le WebSocket sortant déjà établi par l'agent.
- **Aucun secret côté client** : ni mot de passe ni clé privée dans le navigateur,
  le cache ou les journaux.
- **Clés dédiées par hôte** : compromission et révocation isolées ; rotation
  possible sans affecter les autres cibles.
- **Protection contre le MITM** : TOFU strict, empreinte vérifiée par l'agent et
  pré-épinglage possible.
- **Cohérence avec Guard** : mêmes sessions, mêmes rôles OIDC, mêmes journaux
  d'audit ; les actions SSH sont réservées aux administrateurs.
- **Topologie simplifiée** : seule la cible doit être joignable depuis l'agent ;
  Guard n'a pas besoin d'un accès réseau direct aux cibles.
- **Expérience intégrée** : terminal xterm.js, redimensionnement PTY, copier/
  coller et déconnexion dans la même interface.

## Conséquences négatives

- **Le relais doit être en ligne** : sans WebSocket agent actif, aucune session
  SSH n'est possible, même si Guard voit la cible.
- **La cible doit être joignable depuis l'agent** : un hôte accessible seulement
  depuis Guard ne peut plus être joint par le bastion.
- **L'enveloppe est déchiffrable par l'agent destinataire** : un agent compromis
  peut lire les clés SSH de ses hôtes. La protection repose sur l'identité
  X25519, le jeton d'enrôlement, TLS/mTLS et le durcissement de l'agent.
- **Le serveur détient les enveloppes au repos** : la compromission de Guard ne
  suffit pas à déchiffrer les clés SSH ; il faut aussi la clé privée de l'agent.
  Les anciens hôtes migrés peuvent temporairement dépendre de `MASTER_KEY`
  jusqu'à leur ré-enveloppement.
- **Surface WebSocket** : une faille XSS dans l'interface pourrait détourner une
  session ouverte ; maintenir une politique CSP stricte et des cookies `HttpOnly`.
- **Fenêtre TOFU** : à la toute première connexion, l'agent fait confiance à la
  clé présentée ; le pré-épinglage est la parade.
- **Pas d'enregistrement de session** : ni replay ni contrôle de commande ;
  l'audit reste limité aux métadonnées de connexion.
- **Pas de haute disponibilité** : les sessions WebSocket sont liées à l'instance
  Guard et au hub d'agents en mémoire.

## Références

- Code : [`backend/internal/agenthub/hub.go`](../../backend/internal/agenthub/hub.go),
  [`backend/cmd/server/main.go`](../../backend/cmd/server/main.go),
  [`agent/cmd/agent/ssh.go`](../../agent/cmd/agent/ssh.go),
  [`backend/internal/store/sqlite.go`](../../backend/internal/store/sqlite.go)
  (table `ssh_hosts`), [`backend/internal/crypto/vault.go`](../../backend/internal/crypto/vault.go).
- Documentation : [`SSH-BASTION.md`](../SSH-BASTION.md), [`SECURITY.md`](../SECURITY.md),
  [`ARCHITECTURE.md`](../ARCHITECTURE.md), [`BACKUP-RESTORE.md`](../BACKUP-RESTORE.md).
- Historique : commit initial `1ef4b44` (2026-11-24), versions `0.9.44`
  (clé publique administrateur), `0.9.64` (vérification TOFU) et `0.9.66`
  (relais SSH par agent), `CHANGES.md`.
