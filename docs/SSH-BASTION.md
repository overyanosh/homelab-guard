# Bastion SSH Zero-Trust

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
- Le menu n'affiche que le **nom du système** (par exemple `dockerbay`), pas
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

## Réafficher une clé publique (admin uniquement)

L'interface ne renvoie plus les clés publiques dans la liste générale des hôtes.
Un bouton **« Clé publique »** est disponible sur chaque hôte, uniquement pour un
administrateur OIDC :

- endpoint `GET /api/ssh/hosts/{id}/public-key` ;
- réponse : clé complète + empreinte `SHA256:...` ;
- modale avec **Copier** et **Télécharger `<nom>.pub`**.

Sans OIDC, il n'existe pas d'identité admin : l'endpoint répond `403` et le
bouton n'est pas affiché.

## Vérification de la clé d'hôte

À ce jour, le client SSH utilise `InsecureIgnoreHostKey` : le canal est chiffré,
mais l'identité du serveur SSH cible n'est pas vérifiée. Pour un déploiement très
exposé, prévoir un mode TOFU (empreinte mémorisée au premier contact) ou un champ
« empreinte attendue » par hôte.

## Bonnes pratiques

- Utiliser un compte SSH dédié, sans privilèges inutiles.
- Restreindre `authorized_keys` par adresse source lorsque c'est possible.
- Placer l'interface derrière TLS et activer OIDC.
- Ne jamais monter de répertoire de données dans le conteneur du bastion.
- Révoquer la clé publique côté cible avant de supprimer un hôte dans l'UI.
