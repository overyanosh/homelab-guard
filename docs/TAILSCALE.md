# Tailscale (VPN de secours)

Guard intègre Tailscale comme **VPN de secours** de Cloudflare WARP.

## Conteneurs

### NAS

Le conteneur `homelab-guard-tailscale` tourne sur le NAS en mode **userspace**
(le NAS Synology n'a pas `/dev/net/tun`) et en réseau hôte :

- image : `tailscale/tailscale:latest` ;
- état persistant : volume Docker `homelab-guard-tailscale-state` ;
- routes annoncées : `192.168.0.0/24` ;
- exit node annoncé et approuvé ;
- `TS_ACCEPT_DNS=false` pour ne pas modifier le DNS du NAS ;
- hostname : `homelab-guard-nas` ;
- expiration de clé **désactivée** pour que le VPN de secours reste joignable.

### Dockerbay

Le second nœud `homelab-guard-dockerbay` tourne sur Dockerbay
(`192.168.0.224`, Ubuntu Server + Docker) :

- image : `tailscale/tailscale:latest` ;
- état persistant : `homelab-guard-tailscale-dockerbay-state` ;
- mode **userspace** et réseau hôte ;
- `TS_ROUTES=192.168.0.0/24`, route approuvée ;
- **pas d'exit node** : Dockerbay sert uniquement de subnet router de secours ;
- hostname : `homelab-guard-dockerbay` ;
- expiration de clé désactivée ;
- mise à jour Watchtower désactivée pour ce conteneur.

L'état du nœud est persistant : aucun jeton d'authentification n'est conservé
dans les conteneurs après l'enrôlement.

## Page Tailscale

- état de **chaque conteneur géré** (démarrer / arrêter / redémarrer) ;
- adresse Tailscale, routes actives, exit node et expiration par nœud ;
- liste des appareils du tailnet, IP, OS, état en ligne, dernières routes ;
- approbation des routes annoncées ;
- activation/retrait de l'exit node ;
- autorisation / désautorisation, renommage, suppression d'un appareil ;
- activation / désactivation de l'expiration de la clé d'un appareil ;
- clés d'authentification : création (réutilisable, éphémère, pré-autorisée,
  tags, expiration) et révocation ; la clé n'est affichée qu'une fois ;
- DNS Tailscale : serveurs globaux, domaines de recherche, MagicDNS,
  remplacement du DNS local et split DNS ;
- ACL Tailscale : édition HuJSON avec contrôle de version (`ETag`).

## Réglages → Tailscale

- API Access Token Tailscale (stocké chiffré dans Guard) ;
- tailnet (`-` = tailnet par défaut) ;
- **liste des conteneurs Tailscale gérés** : ajout / suppression, nœud local
  ou agent Docker, nom affiché, nom du conteneur et hostname Tailscale.

Le bouton **Tester** vérifie l'API et l'état de tous les conteneurs.

## Gestion réseau

Les routes et l'exit node se gèrent depuis la page Tailscale, pas depuis le
conteneur : Tailscale les applique via l'API et le nœud les prend en compte
immédiatement.

Pour un accès LAN de secours, le client Tailscale doit utiliser un nœud
**subnet router** (route `192.168.0.0/24`) ou un **exit node** pour le plein
tunnel. Deux routeurs peuvent annoncer le même réseau : Tailscale en choisit un
et bascule automatiquement si l'autre disparaît. Dockerbay
(`homelab-guard-dockerbay`) sert de secours quand le NAS est éteint.

## Ré-enrôlement

L'état du nœud est conservé dans un volume dédié :
`homelab-guard-tailscale-state` sur le NAS et
`homelab-guard-tailscale-dockerbay-state` sur Dockerbay.
Si un volume est perdu, créer une clé d'authentification depuis la page
Tailscale, puis recréer le conteneur avec `TS_AUTHKEY` :

```bash
docker run -d --name homelab-guard-tailscale --restart unless-stopped \
  --network host \
  -e TS_AUTHKEY=tskey-auth-... \
  -e TS_USERSPACE=true \
  -e TS_STATE_DIR=/var/lib/tailscale \
  -e TS_ROUTES=192.168.0.0/24 \
  -e TS_EXTRA_ARGS=--advertise-exit-node \
  -e TS_ACCEPT_DNS=false \
  -e TS_HOSTNAME=homelab-guard-nas \
  -v homelab-guard-tailscale-state:/var/lib/tailscale \
  tailscale/tailscale:latest
```

Après l'enrôlement, recréer le conteneur **sans** `TS_AUTHKEY` : l'état du
volume suffit. Approuver ensuite les routes et l'exit node depuis la page
Tailscale.

## DNS interne

Le split DNS est configurable depuis **Réglages → Tailscale**. Le domaine
`lebas.me` est envoyé à AdGuard (`192.168.0.224`, replica toujours allumé) pour
les clients Tailscale, ce qui permet de résoudre les noms internes même hors du
LAN et lorsque le NAS est éteint. Le DNS AdGuard reste la source de vérité pour
les noms internes.

Le split DNS nécessite que le client Tailscale utilise un nœud subnet router
(`homelab-guard-nas` ou `homelab-guard-dockerbay`) avec la route
`192.168.0.0/24` approuvée.
