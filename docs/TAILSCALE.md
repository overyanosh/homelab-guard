# Tailscale (VPN de secours)

> **Portée.** Guide produit. Les noms `node-a`/`node-b`, le sous-réseau
> `192.0.2.0/24` et les adresses `192.0.2.x` sont des exemples. Les valeurs de
> l’installation de référence sont dans [`INSTANCE-NOTES.md`](INSTANCE-NOTES.md).
> Voir aussi [`DOCUMENTATION.md`](DOCUMENTATION.md).

Guard intègre Tailscale comme **VPN de secours** de Cloudflare WARP.

## Variables d’exemple

```bash
export TS_HOSTNAME=homelab-guard-node-a
export TS_ROUTES=192.0.2.0/24
export TS_STATE_VOLUME=homelab-guard-tailscale-state
export EXAMPLE_DOMAIN=example.com
```

## Principe de déploiement

Un déploiement typique comporte :

- un conteneur Tailscale sur l’**hôte Guard**, pour joindre le tailnet et
  annoncer éventuellement le LAN ;
- éventuellement un **second routeur de sous-réseau** sur un autre hôte, pour
  garder l’accès LAN si l’hôte principal est indisponible ;
- un volume d’état par conteneur, pour éviter de ré-enrôler à chaque
  redémarrage.

Le mode **userspace** (`TS_USERSPACE=true`) est nécessaire lorsque l’hôte n’a
pas `/dev/net/tun` (certains NAS). Le conteneur utilise alors le réseau hôte.

## Exemple de conteneur

```bash
docker run -d --name homelab-guard-tailscale --restart unless-stopped \
  --network host \
  -e TS_AUTHKEY=tskey-auth-... \
  -e TS_USERSPACE=true \
  -e TS_STATE_DIR=/var/lib/tailscale \
  -e TS_ROUTES="$TS_ROUTES" \
  -e TS_EXTRA_ARGS=--advertise-exit-node \
  -e TS_ACCEPT_DNS=false \
  -e TS_HOSTNAME="$TS_HOSTNAME" \
  -v "$TS_STATE_VOLUME":/var/lib/tailscale \
  tailscale/tailscale:latest
```

Options utiles :

- `TS_ROUTES` : sous-réseau annoncé, à approuver ensuite dans la page Tailscale ;
- `TS_EXTRA_ARGS=--advertise-exit-node` : propose le nœud comme exit node ;
- `TS_ACCEPT_DNS=false` : ne modifie pas le DNS de l’hôte ;
- `TS_HOSTNAME` : nom lisible dans le tailnet ;
- volume d’état : conserve l’enrôlement et les clés.

Après l’enrôlement, recréer le conteneur **sans** `TS_AUTHKEY` : le volume
d’état suffit. Approuver ensuite les routes et l’exit node depuis la page
Tailscale.

## Second routeur de sous-réseau

Pour un accès de secours, un second conteneur peut annoncer le même
`TS_ROUTES` sur un autre hôte :

- pas d’exit node si le nœud sert uniquement de routeur de sous-réseau ;
- volume d’état distinct ;
- hostname distinct (`homelab-guard-node-b`, par exemple) ;
- expiration de clé désactivée pour que le secours reste joignable ;
- mise à jour automatique désactivée pour ce conteneur si l’on veut un secours
  stable.

Deux routeurs peuvent annoncer le même réseau : Tailscale en choisit un et
bascule automatiquement si l’autre disparaît.

## Page Tailscale

- état de **chaque conteneur géré** (démarrer / arrêter / redémarrer) ;
- adresse Tailscale, routes actives, exit node et expiration par nœud ;
- liste des appareils du tailnet, IP, système d’exploitation, état en ligne, dernières routes ;
- approbation des routes annoncées ;
- activation/retrait de l’exit node ;
- autorisation / désautorisation, renommage, suppression d’un appareil ;
- activation / désactivation de l’expiration de la clé d’un appareil ;
- clés d’authentification : création (réutilisable, éphémère, pré-autorisée,
  tags, expiration) et révocation ; la clé n’est affichée qu’une fois ;
- DNS Tailscale : serveurs globaux, domaines de recherche, MagicDNS,
  remplacement du DNS local et DNS sélectif ;
- ACL Tailscale : édition HuJSON avec contrôle de version (`ETag`).

## Réglages → Tailscale

- API Access Token Tailscale (stocké chiffré dans Guard) ;
- tailnet (`-` = tailnet par défaut) ;
- **liste des conteneurs Tailscale gérés** : ajout / suppression, nœud local
  ou agent Docker, nom affiché, nom du conteneur et hostname Tailscale.

Le bouton **Tester** vérifie l’API et l’état de tous les conteneurs.

## Gestion réseau

Les routes et l’exit node se gèrent depuis la page Tailscale, pas depuis le
conteneur : Tailscale les applique via l’API et le nœud les prend en compte
immédiatement.

Pour un accès LAN de secours, le client Tailscale doit utiliser un nœud
**routeur de sous-réseau** (route `$TS_ROUTES`) ou un **exit node** pour le plein
tunnel. Deux routeurs peuvent annoncer le même réseau : Tailscale en choisit un
et bascule automatiquement si l’autre disparaît.

## Ré-enrôlement

L’état du nœud est conservé dans un volume dédié
(`$TS_STATE_VOLUME`). Si un volume est perdu, créer une clé d’authentification
depuis la page Tailscale, puis recréer le conteneur avec `TS_AUTHKEY` comme
ci-dessus.

## DNS interne

Le DNS sélectif est configurable depuis **Réglages → Tailscale**. Un domaine
interne (par exemple `$EXAMPLE_DOMAIN`) peut être envoyé à un résolveur AdGuard
accessible sur le LAN ou via un routeur de sous-réseau, afin de résoudre les noms
internes même hors du LAN.

Le DNS sélectif nécessite que le client Tailscale utilise un nœud routeur de
sous-réseau avec la route `$TS_ROUTES` approuvée.

## Exemple de l’installation de référence

L’installation de référence utilise un conteneur sur l’hôte local et un second
routeur de sous-réseau sur `node-b`. Les noms, volumes et adresses exacts sont
dans [`INSTANCE-NOTES.md`](INSTANCE-NOTES.md).

## Documents liés

- [`DOCUMENTATION.md`](DOCUMENTATION.md) — conventions et variables.
- [`INSTANCE-NOTES.md`](INSTANCE-NOTES.md) — valeurs de l’installation de référence.
- [`CLOUDFLARE.md`](CLOUDFLARE.md) — WARP et exposition.
- [`REQUIRED-SERVICES.md`](REQUIRED-SERVICES.md) — services nécessaires.
