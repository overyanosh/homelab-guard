# Bastion SSH zéro confiance

Le bastion SSH de Homelab Guard permet d'ouvrir un terminal Linux dans le
navigateur, sans exposer de mot de passe ni de clé privée au poste client.

## Architecture

La règle est stricte : **Guard n'initie jamais de connexion TCP vers un serveur
géré**. Il ne conserve que le canal WebSocket sortant déjà ouvert par l'agent.
L'agent devient le relais local vers la cible SSH.

```
Navigateur (poste admin)
   │  WSS  /ws/ssh/{id}   (terminal xterm.js)
   ▼
Homelab Guard
   │  WSS sortant déjà enrôlé  /ws/agent
   ▼
Agent relais (local ou distant)
   │  SSH TCP  (clé Ed25519 du coffre)
   ▼
Hôte cible enregistré (192.0.2.20:22)
```

- Le navigateur ouvre un **WebSocket** vers Guard ; Guard relaie les octets du
  terminal vers l'agent sélectionné. Les endpoints navigateur `/ws/ssh/{id}` et
  `/ws/exec/...` n'acceptent que leur propre origine et bornent les trames
  (voir [`SECURITY.md`](SECURITY.md)).
- **Guard ne joint ni l'agent ni la cible en TCP** : la connexion WebSocket a été
  ouverte par l'agent, et c'est l'agent qui ouvre le SSH vers la cible.
- L'agent relais est choisi à la création de l'hôte (`node_id`). Par défaut, le
  **agent local** est utilisé ; les hôtes existants sans relais explicite sont
  migrés vers l'agent local.
- Chaque agent possède une **identité cryptographique X25519** distincte de son
  jeton d'enrôlement. La clé privée est conservée dans un fichier `0600` sur un
  volume persistant (`GUARD_AGENT_KEY_FILE`, défaut
  `/var/lib/homelab-guard-agent/agent.key`) ; elle n'est jamais placée dans une
  variable d'environnement, un argument de processus ou le protocole.
- La clé privée SSH Ed25519 n'est **jamais stockée en clair ni envoyée en PEM**
  dans le WebSocket. Elle est chiffrée au repos dans une **enveloppe hybride**
  destinée à l'agent : clé symétrique XChaCha20-Poly1305 aléatoire, elle-même
  chiffrée avec X25519 + HKDF pour la clé publique de l'agent. L'AAD lie
  `agent_id`, `ssh_host_id`, la version du format et `purpose=ssh_private_key`.
- Guard ne déchiffre plus la clé SSH au moment de la session : il transmet
  l'enveloppe et l'agent la déchiffre **en mémoire**, uniquement pour ouvrir le
  SSH. Aucun secret n'est journalisé.
- Chaque hôte enregistré reçoit une paire de clés dédiée ; la clé publique doit
  être ajoutée dans `~/.ssh/authorized_keys` de l'utilisateur cible.

## Identité de l'agent et migration

Lors de sa première connexion, l'agent génère sa paire X25519 et publie sa clé
publique dans l'en-tête `X-Agent-Public-Key`. Guard l'enregistre pour ce nœud.
Une clé différente est refusée : une rotation doit être une action administrateur
explicite.

- **Volume obligatoire** : monter `homelab-guard-agent-data` sur
  `/var/lib/homelab-guard-agent` pour conserver l'identité entre les recréations.
- **Migration** : les hôtes SSH historiques encore chiffrés avec `MASTER_KEY`
  sont ré-enveloppés automatiquement à la première connexion de leur agent, puis
  l'ancien chiffrement est effacé. Si l'agent n'a pas encore publié de clé,
  aucune nouvelle session n'est ouverte.
- **Rotation** : le bouton admin **Identité** de la page Agents réinitialise la
  clé de l'agent et invalide ses enveloppes. L'agent doit être recréé avec un
  nouveau fichier d'identité ; les hôtes SSH doivent ensuite être réassociés et
  leur nouvelle clé publique ajoutée sur les cibles.
- **Révocation** : supprimer un agent invalide ses enveloppes et empêche toute
  nouvelle session pour ses hôtes.

## Interface

- Les hôtes disponibles sont regroupés dans un **menu déroulant** ; sélectionner
  un système ouvre (ou réactive) son **onglet** de terminal.
- Plusieurs systèmes peuvent rester ouverts en même temps : changer d’onglet
  **ne ferme pas** la session SSH, la commande en cours continue et l’historique
  xterm est conservé.
- Sélectionner un hôte déjà ouvert réactive son onglet au lieu de créer une
  seconde session.
- La croix d’un onglet ferme uniquement cette session ; le bouton
  **Déconnecter** sous le terminal fait la même chose pour l’onglet actif.
- Quitter l’onglet **Bastion SSH** de Guard ou fermer le navigateur termine les
  sessions : la persistance est portée par le WebSocket navigateur, pas par un
  démon côté serveur.
- Le menu n'affiche que le **nom du système** (par exemple `node-b`), pas
  `utilisateur@hôte`.
- La liste des hôtes indique l'**agent relais** utilisé.
- La création d'un hôte SSH, la connexion et la sélection du relais sont
  **réservées aux administrateurs OIDC**.

## Sessions persistantes et onglets

Chaque système sélectionné crée un onglet et garde son composant terminal
**monté**, même lorsqu'il n'est pas affiché. Le cycle de vie est le suivant :

1. sélection de l'hôte → ouverture de `/ws/ssh/{id}` côté navigateur ;
2. Guard enregistre le flux (`RegisterSSH`) et envoie `ssh_open` à l'agent
   relais ;
3. l'agent ouvre la session SSH, renvoie `ssh_ready` et relaie les octets ;
4. changement d'onglet → le terminal est masqué en CSS, **pas démonté** : le
   WebSocket et la session SSH restent ouverts, la commande continue et la
   sortie s'accumule dans le scrollback xterm (5 000 lignes) ;
5. fermeture de l'onglet ou **Déconnecter** → démontage du terminal, fermeture
   du WebSocket, `ssh_close` vers l'agent et fermeture de la session SSH.

Conséquences :

- plusieurs sessions simultanées sont possibles, une par hôte ouvert ;
- les terminaux masqués ne redimensionnent pas le PTY à 0 : le `ResizeObserver`
  ignore une taille nulle et le terminal se réajuste au retour sur l'onglet ;
- il n'y a **pas de démon de session côté serveur** : quitter l'onglet
  **Bastion SSH** de Guard, recharger la page ou fermer le navigateur termine
  les sessions. Un « attach » après rechargement nécessiterait un stockage de
  sessions et de buffers côté serveur, non implémenté ;
- chaque onglet ouvert consomme une session SSH sur l'agent relais ; fermer les
  onglets inutilisés libère la ressource.

## Console IA et exécution de commandes

La console IA (administrateurs OIDC) peut utiliser les mêmes hôtes que le
bastion via l'outil `ssh_exec` :

- Guard ouvre une session courte par l'agent relais, exécute la commande dans
  `sh -c`, puis ferme la session ;
- l'action est une **écriture soumise à approbation** : la commande exacte est
  affichée avant exécution ;
- la sortie est nettoyée (ANSI retiré), plafonnée à 32 Kio, et le code de retour
  est renvoyé au modèle ;
- timeout 30 s par défaut, 120 s maximum ; les commandes interactives, `sudo`
  avec mot de passe et les éditeurs plein écran ne sont pas adaptés ;
- la clé d'hôte est vérifiée/épinglée comme pour le terminal (TOFU) ;
- aucune nouvelle capacité d'agent n'est nécessaire : l'outil réutilise
  `ssh_open`/`ssh_input`/`ssh_close`. La clé privée SSH reste chiffrée pour
  l'agent et n'est jamais exposée au modèle.

## Accessibilité réseau

Le bastion n'établit **pas** un tunnel depuis le poste client vers l'hôte cible.
Le navigateur joint Guard, puis Guard relaie vers l'agent, puis l'agent joint la
cible. Il faut donc :

1. que le navigateur puisse joindre Homelab Guard (reverse proxy TLS,
   Cloudflare Tunnel, Tailscale/WireGuard…) ;
2. que l'**agent relais** puisse joindre l'hôte cible (même LAN, VPN, ou adresse
   routable). Guard n'a pas besoin de joindre la cible.

Exemple avec nginx-proxy-manager : upstream `homelab-guard:9015`, WebSockets
activés, timeouts suffisamment longs pour les sessions interactives.

### Choisir le relais

- Le relais le plus robuste est l'**agent installé sur la cible elle-même**,
  avec l'hôte SSH réglé sur `127.0.0.1` : la session ne traverse ni le LAN ni un
  VPN, donc elle résiste aux routes asymétriques (Tailscale, sous-réseaux
  multiples).
- Un autre agent peut relayer si la cible est joignable depuis lui, mais il faut
  alors que le port SSH soit réellement accessible sur le réseau utilisé par cet
  agent.
- **Changer de relais génère une nouvelle paire de clés** pour l'hôte. La
  nouvelle clé publique doit être ajoutée dans `~/.ssh/authorized_keys` de
  l'utilisateur cible ; l'ancienne n'est plus utilisée. La prochaine connexion
  ré-épingle aussi la clé d'hôte si elle avait été oubliée.
- Un relais bloqué (agent en `deactivating`, WebSocket figé) ne répond pas aux
  `ssh_open` : voir la section SSH de
  [`TROUBLESHOOTING.md`](TROUBLESHOOTING.md).

## Réafficher une clé publique (administrateur uniquement)

L'interface ne renvoie pas les clés publiques dans la liste générale des hôtes.
Un bouton **« Clé publique »** est disponible sur chaque hôte, uniquement pour un
administrateur OIDC :

- point de terminaison `GET /api/ssh/hosts/{id}/public-key` ;
- réponse : clé complète + empreinte `SHA256:...` ;
- modale avec **Copier** et **Télécharger `<nom>.pub`**.

Sans OIDC, il n'existe pas d'identité admin : le point de terminaison répond `403`
et le bouton n'est pas affiché. Le mode sans OIDC étant en lecture seule, la
création d'un hôte et la connexion SSH sont également refusées en amont.

> Cette restriction administrateur reste une défense en profondeur : elle protège
> le réaffichage et la réinitialisation, indépendamment du rôle de lecture. Voir
> le [README — Mode sans OIDC](../README.md).

## Vérification de la clé d'hôte (TOFU)

Le bastion n'utilise plus `ssh.InsecureIgnoreHostKey`. La clé d'hôte du serveur
SSH cible est vérifiée **par l'agent relais** selon un modèle **Trust On First
Use** :

1. **Première connexion** (aucune clé stockée) : la clé présentée est capturée
   par l'agent, transmise à Guard, puis enregistrée dans `ssh_hosts` **après une
   authentification réussie**. L'empreinte `SHA256:...` et la date de première
   confiance sont affichées dans Réglages → SSH.
2. **Connexions suivantes** : l'agent compare strictement la clé présentée à la
   clé mémorisée transmise par Guard. En cas de différence, la connexion est
   refusée (fail-closed) et le terminal affiche les deux empreintes.
3. **Empreinte attendue** (optionnelle, à la création de l'hôte) : si elle est
   renseignée, la première connexion doit présenter exactement cette empreinte ;
   sinon elle est refusée et aucune clé n'est mémorisée. Cela permet de
   pré-épingler les machines critiques sans dépendre du premier contact.
4. **Réinitialisation** : le bouton **« Oublier la clé »** (admin OIDC) efface la
   clé mémorisée et l'empreinte attendue. La prochaine connexion refait un TOFU.

Guard revérifie aussi côté serveur la clé rapportée par l'agent : au premier
contact, la clé doit être présente et correspondre à l'empreinte pré-épinglée et
à la clé mémorisée. Une clé invalide, un échec d'enregistrement ou un conflit
concurrent ferme la session (*fail-closed*).

Les cibles SSH (hôte, port, utilisateur) sont validées côté serveur à la
création et côté agent avant le `ssh.Dial` ; les tailles de terminal reçues par
WebSocket sont bornées (500 colonnes × 200 lignes maximum).

```
[SSH] host key mismatch for 192.0.2.20:22
expected SHA256:...
got      SHA256:...
```

### Risque du premier contact

Le TOFU ne protège **pas** la toute première connexion : si un attaquant est déjà
positionné entre l'agent relais et la cible (DNS détourné, route compromise,
proxy malveillant), la clé qu'il présente est celle qui sera mémorisée. Toutes
les connexions suivantes seront alors comparées à cette clé usurpée.

Ce risque est acceptable pour un hôte de laboratoire sur un réseau de confiance.
Il ne l'est pas pour un hôte critique, exposé ou administré à distance.

### Conditions d'utilisation de l'empreinte pré-épinglée

Le pré-épinglage consiste à renseigner `expected_host_key_fingerprint` à la
création de l'hôte. Il n'est fiable que si :

1. **l'empreinte est obtenue hors bande** : console du fournisseur, accès
   physique, `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` sur la cible, ou
   `known_hosts` existant et déjà vérifié ;
2. **elle est vérifiée avant la première connexion** depuis l'agent relais,
   jamais recopiée depuis le terminal que l'on cherche à sécuriser ;
3. **elle correspond au bon algorithme et à la bonne machine** : une empreinte
   SHA-256 d'une autre clé (RSA, ECDSA) ou d'un autre hôte provoque un refus ;
4. **l'hôte est identifié de façon stable** : pas de reconstruction automatique
   avec de nouvelles clés à chaque démarrage, sinon le pré-épinglage casse à
   chaque cycle.

Pour un hôte critique, le pré-épinglage est **recommandé** ; pour un hôte de
test, le TOFU simple peut suffire.

### En cas de changement de clé

Un message `host key mismatch` n'est pas une erreur à ignorer :

1. comparer les deux empreintes et identifier la cause (réinstallation,
   rotation de clé, changement d'IP ou d'hôte) ;
2. vérifier la nouvelle empreinte **hors bande** ;
3. seulement après confirmation, utiliser **« Oublier la clé »** (admin OIDC)
   pour effacer la clé mémorisée et l'empreinte attendue ;
4. reconnecter : le prochain contact refait un TOFU, ou applique la nouvelle
   empreinte pré-épinglée.

Ne jamais cliquer « Oublier la clé » pour faire disparaître un avertissement sans
avoir compris pourquoi la clé a changé.

### Stockage et performances

Les colonnes `host_key`, `host_key_fingerprint`, `expected_host_key_fingerprint` et
`host_key_first_seen` sont ajoutées à `ssh_hosts`. La clé d'hôte est lue avec la
ligne de l'hôte déjà chargée à l'ouverture de la session. La vérification est une
comparaison mémoire pendant le handshake SSH de l'agent ; la première confiance
ajoute un seul `UPDATE` après authentification.

## Dépannage

| Symptôme | Cause probable | Résolution |
|---|---|---|
| `agent relais hors ligne pour cet hôte SSH` | L'agent sélectionné n'a pas de WebSocket actif vers Guard | Démarrer ou reconnecter l'agent ; vérifier `GET /api/nodes` |
| `no Docker socket` / agent hors ligne | Agent arrêté ou socket non monté | Voir [`TROUBLESHOOTING.md`](TROUBLESHOOTING.md) §2 |
| `connection refused` vers la cible | La cible n'est pas joignable depuis l'agent relais | Tester depuis l'agent ; changer de relais si nécessaire |
| `host key mismatch` | Clé d'hôte changée ou interception | Vérifier hors bande avant « Oublier la clé » |
| Session coupée à la reconnexion de Guard | Le hub conserve les sessions en mémoire | Relancer la connexion depuis le navigateur |

## Limites

- L'agent relais doit être **en ligne** : sans WebSocket actif, aucune session
  SSH n'est possible.
- La cible doit être **joignable depuis l'agent**, pas depuis Guard.
- L'agent destinataire peut déchiffrer l'enveloppe pendant la session : un agent
  compromis peut lire la clé SSH de ses hôtes. La protection repose sur
  l'identité X25519, le jeton d'enrôlement, TLS/mTLS et le durcissement de
  l'agent.
- Le hub conserve les sessions **en mémoire** : un redémarrage de Guard
  interrompt les sessions en cours, puis les agents se reconnectent.
- Pas d'enregistrement de session, pas de replay et pas de contrôle de commande.
