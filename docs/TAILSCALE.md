# Tailscale (VPN de secours)

Guard intègre Tailscale comme **VPN de secours** de Cloudflare WARP.

## Conteneur sur le NAS

Le conteneur `homelab-guard-tailscale` tourne sur le NAS en mode **userspace**
(le NAS Synology n'a pas `/dev/net/tun`) et en réseau hôte :

- image : `tailscale/tailscale:latest` ;
- état persistant : volume Docker `homelab-guard-tailscale-state` ;
- routes annoncées : `192.168.0.0/24` ;
- exit node annoncé et approuvé ;
- `TS_ACCEPT_DNS=false` pour ne pas modifier le DNS du NAS ;
- hostname : `homelab-guard-nas`.

L'état du nœud est persistant : aucun jeton d'authentification n'est conservé
dans le conteneur après l'enrôlement.

## Page Tailscale

- état du conteneur (démarrer / arrêter / redémarrer) ;
- adresse Tailscale du NAS, routes actives, exit node ;
- liste des appareils du tailnet, IP, OS, état en ligne, dernières routes ;
- approbation des routes annoncées ;
- activation/retrait de l'exit node ;
- clés d'authentification : création (réutilisable, éphémère, pré-autorisée,
  tags, expiration) et révocation ; la clé n'est affichée qu'une fois ;
- DNS Tailscale en lecture seule ;
- ACL Tailscale en lecture seule.

## Réglages → Tailscale

- API Access Token Tailscale (stocké chiffré dans Guard) ;
- tailnet (`-` = tailnet par défaut) ;
- nom du conteneur.

Le bouton **Tester** vérifie l'API et l'état du conteneur.

## Gestion réseau

Les routes et l'exit node se gèrent depuis la page Tailscale, pas depuis le
conteneur : Tailscale les applique via l'API et le nœud les prend en compte
immédiatement.

Pour un accès LAN de secours, le client Tailscale doit utiliser le nœud
`homelab-guard-nas` comme **subnet router** (route `192.168.0.0/24`) ou comme
**exit node** pour le plein tunnel.

## DNS interne

Le DNS Tailscale est affiché en lecture seule. Pour résoudre `*.lebas.me` via
AdGuard, ajouter un split DNS dans la console Tailscale (ou via l'API DNS
lorsque le endpoint sera ajouté). Le DNS AdGuard reste la source de vérité pour
les noms internes.
