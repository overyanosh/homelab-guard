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
- hostname : `homelab-guard-nas` ;
- expiration de clé **désactivée** pour que le VPN de secours reste joignable.

L'état du nœud est persistant : aucun jeton d'authentification n'est conservé
dans le conteneur après l'enrôlement.

## Page Tailscale

- état du conteneur (démarrer / arrêter / redémarrer) ;
- adresse Tailscale du NAS, routes actives, exit node ;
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

Le split DNS est configurable depuis **Réglages → Tailscale**. Le domaine
`lebas.me` est envoyé à AdGuard (`192.168.0.6`) pour les clients Tailscale, ce
qui permet de résoudre les noms internes même hors du LAN. Le DNS AdGuard reste
la source de vérité pour les noms internes.

Le split DNS nécessite que le client Tailscale utilise le nœud
`homelab-guard-nas` comme subnet router (route `192.168.0.0/24` approuvée).
