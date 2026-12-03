# Bastion SSH zéro confiance

Le bastion SSH de Homelab Guard permet d'ouvrir un terminal Linux dans le
navigateur, sans exposer de mot de passe ni de clé privée au poste client.

## Architecture

```
Navigateur (poste admin)
   │  WSS  /ws/ssh/{id}   (terminal xterm.js)
   ▼
Homelab Guard
   │  SSH TCP direct  (clé Ed25519 du coffre)
   ▼
Hôte cible enregistré (192.0.2.20:22)
```

- Le navigateur ouvre un **WebSocket** vers Homelab Guard ; le serveur termine
  la session SSH et relaie les octets du terminal.
- La clé privée Ed25519 reste **chiffrée dans la base** (AES-256-GCM avec
  `MASTER_KEY`). Elle n'est jamais envoyée au navigateur.
- Chaque hôte enregistré reçoit une paire de clés dédiée ; la clé publique doit
  être ajoutée dans `~/.ssh/authorized_keys` de l'utilisateur cible.

## Interface

- Les hôtes disponibles sont regroupés dans un **menu déroulant** ; la
  connexion démarre dès qu'un système est sélectionné.
- Le menu n'affiche que le **nom du système** (par exemple `node-b`), pas
  `utilisateur@hôte`.
- Un bouton **Déconnecter** est placé sous la fenêtre de terminal, à droite :
  il ferme la session SSH courante et revient à la sélection de l'hôte.

## Accès hors du réseau local

Le bastion n'établit **pas** un tunnel depuis le poste client vers l'hôte cible :
c'est Homelab Guard qui se connecte au SSH de la cible. Il faut donc :

1. que le navigateur puisse joindre Homelab Guard (reverse proxy TLS,
   Cloudflare Tunnel, Tailscale/WireGuard…) ;
2. que Homelab Guard puisse joindre l'hôte cible (même LAN, VPN, ou adresse
   routable).

Exemple avec nginx-proxy-manager : upstream `homelab-guard:9015`, WebSockets
activés, timeouts suffisamment longs pour les sessions interactives.

## Réafficher une clé publique (administrateur uniquement)

L'interface ne renvoie plus les clés publiques dans la liste générale des hôtes.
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
SSH cible est vérifiée selon un modèle **Trust On First Use** :

1. **Première connexion** (aucune clé stockée) : la clé présentée est capturée,
   puis enregistrée dans `ssh_hosts` **après une authentification réussie**.
   L'empreinte `SHA256:...` et la date de première confiance sont affichées dans
   Réglages → SSH.
2. **Connexions suivantes** : la clé présentée est comparée strictement à la clé
   mémorisée. En cas de différence, la connexion est refusée (fail-closed) et le
   terminal affiche les deux empreintes.
3. **Empreinte attendue** (optionnelle, à la création de l'hôte) : si elle est
   renseignée, la première connexion doit présenter exactement cette empreinte ;
   sinon elle est refusée et aucune clé n'est mémorisée. Cela permet de
   pré-épingler les machines critiques sans dépendre du premier contact.
4. **Réinitialisation** : le bouton **« Oublier la clé »** (admin OIDC) efface la
   clé mémorisée et l'empreinte attendue. La prochaine connexion refait un TOFU.

### Stockage et performances

Les colonnes `host_key`, `host_key_fingerprint`, `expected_host_key_fingerprint` et
`host_key_first_seen` sont ajoutées à `ssh_hosts`. La clé d'hôte est donc lue avec
la ligne de l'hôte déjà chargée à l'ouverture de la session : **aucune requête
supplémentaire** et aucune lecture de `known_hosts` par connexion. La vérification
est une comparaison mémoire pendant le handshake SSH ; la première confiance
ajoute un seul `UPDATE` après authentification.

### Risque du premier contact

Le TOFU ne protège **pas** la toute première connexion : si un attaquant est déjà
positionné entre Guard et la cible (DNS détourné, route compromise, proxy
malveillant), la clé qu'il présente est celle qui sera mémorisée. Toutes les
connexions suivantes seront alors comparées à cette clé usurpée.

Ce risque est acceptable pour un hôte de laboratoire sur un réseau de confiance.
Il ne l'est pas pour un hôte critique, exposé ou administré à distance.

### Conditions d'utilisation de l'empreinte pré-épinglée

Le pré-épinglage consiste à renseigner `expected_host_key_fingerprint` à la
création de l'hôte. Il n'est fiable que si :

1. **l'empreinte est obtenue hors bande** : console du fournisseur, accès
   physique, `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` sur la cible, ou
   `known_hosts` existant et déjà vérifié ;
2. **elle est vérifiée avant la première connexion** depuis Guard, jamais
   recopiée depuis le terminal que l'on cherche à sécuriser ;
3. **elle correspond au bon algorithme et à la bonne machine** : une empreinte
   SHA-256 d'une autre clé (RSA, ECDSA) ou d'un autre hôte provoque un refus ;
4. **l'hôte est identifié de façon stable** : pas de reconstruction automatique
   avec de nouvelles clés à chaque démarrage, sinon le pré-épinglage casse à
   chaque cycle.

Pour un hôte critique, le pré-épinglage est **recommandé** ; pour un hôte de
test, le TOFU simple peut suffire.

### En cas de changement de clé

Un message `host key mismatch` n'est pas une erreur à ignorer :

```
[SSH] host key mismatch for 192.0.2.20:22
expected SHA256:...
got      SHA256:...
```

1. comparer les deux empreintes et identifier la cause (réinstallation,
   rotation de clé, changement d'IP ou d'hôte) ;
2. vérifier la nouvelle empreinte **hors bande** ;
3. seulement après confirmation, utiliser **« Oublier la clé »** (admin OIDC)
   pour effacer la clé mémorisée et l'empreinte attendue ;
4. reconnecter : le prochain contact refait un TOFU, ou applique la nouvelle
   empreinte pré-épinglée.

Ne jamais cliquer « Oublier la clé » pour faire disparaître un avertissement sans
avoir compris pourquoi la clé a changé.

### API

- `GET /api/ssh/hosts` : expose `host_key_fingerprint`, `expected_host_key_fingerprint`
  et `host_key_first_seen` (clé publique, pas de secret).
- `DELETE /api/ssh/hosts/{id}/host-key` : oublie la clé d'hôte (admin OIDC).

## Bonnes pratiques

- Utiliser un compte SSH dédié, sans privilèges inutiles.
- Restreindre `authorized_keys` par adresse source lorsque c'est possible.
- Placer l'interface derrière TLS et activer OIDC.
- Ne jamais monter de répertoire de données dans le conteneur du bastion.
- Révoquer la clé publique côté cible avant de supprimer un hôte dans l'UI.
