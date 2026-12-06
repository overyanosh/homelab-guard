# Notes d'instance — installation de référence

> **Statut : exemple, non obligatoire.** Ce document consigne les valeurs de
> l'installation qui sert de référence aux tests et aux captures. Aucune de ces
> valeurs n'est requise pour installer ou utiliser Homelab Guard. La
> documentation produit utilise des variables génériques ; voir
> [`DOCUMENTATION.md`](DOCUMENTATION.md).

## 1. Rôle de ce document

Les guides `CLOUDFLARE.md`, `TAILSCALE.md` et `PUBLICATION.md` décrivent le
produit. Ce document décrit **une** implémentation concrète, utile pour :

- reproduire l'installation de référence ;
- comprendre les exemples de topologie ;
- diagnostiquer un écart entre la documentation et une instance réelle.

Il ne doit pas être lu comme une architecture recommandée.

## 2. Valeurs de l'installation

| Élément | Valeur de référence | Remarque |
|---|---|---|
| URL publique | `https://guard.lebas.me` | Derrière NPM + Cloudflare Tunnel |
| Domaine | `lebas.me` | Domaine de l'installation de référence |
| Sous-réseau LAN | `192.0.2.0/24` | Valeur anonymisée RFC 5737 dans la documentation |
| Hôte principal | NAS Synology (ADM/DSM) | Héberge Guard et plusieurs services |
| Hôte secondaire | `node-b` (`192.0.2.20`) | Ubuntu Server + Docker |
| Routeur NPM | `192.0.2.10:81` | Nginx Proxy Manager |
| AdGuard principal | `192.0.2.10:3000` | API AdGuard Home |
| AdGuard réplique | `192.0.2.20` | Réplica DNS, maintenu par AdGuardHome-sync |
| Hostname Tailscale principal | `homelab-guard-node-a` | Mode userspace |
| Hostname Tailscale secondaire | `homelab-guard-node-b` | Mode userspace, routeur de sous-réseau |
| Volume Tailscale principal | `homelab-guard-tailscale-state` | État persistant |
| Volume Tailscale secondaire | `homelab-guard-tailscale-node-b-state` | État persistant |
| Données Guard | `../data` (bind mount) ou `homelab-guard-data` | Selon le déploiement |
| Répertoire Docker | `/volume1/Docker` | Composes, appdata, sauvegardes |
| Répertoire des sauvegardes | `/volume1/Docker/backups` | Archives et exports SQLite |
| Répertoire médias | `/volume4/Media` | Non monté dans Guard |

## 3. Versions de référence

| Composant | Version constatée | Document |
|---|---|---|
| Homelab Guard | `0.9.70` | [`COMPATIBILITY.md`](COMPATIBILITY.md) |
| Docker Engine | `29.6.2` (API 1.55) | [`COMPATIBILITY.md`](COMPATIBILITY.md) |
| Podman | `5.8.9` | [`COMPATIBILITY.md`](COMPATIBILITY.md) |
| Authentik | `2026.11.0` | [`COMPATIBILITY.md`](COMPATIBILITY.md) |

Ces versions servent de base aux tests de l'installation de référence. Elles ne
constituent pas un minimum supporté : voir la matrice de compatibilité.

## 4. Écarts assumés avec la documentation générique

| Sujet | Documentation générique | Installation de référence |
|---|---|---|
| Chemins | `$DOCKER_DATA_DIR`, `$BACKUP_DIR` | `/volume1/Docker`, `/volume1/Docker/backups` |
| Domaine | `example.com`, `guard.example.com` | `lebas.me`, `guard.lebas.me` |
| Nœuds | `node-a`, `node-b` | NAS + `node-b` |
| DNS interne | `$EXAMPLE_DOMAIN` → AdGuard | `example.com` → `192.0.2.20` |
| Tailscale | Hôte principal + routeur secondaire | NAS éteint → `node-b` prend le relais |

## 5. Précautions

- Ne pas recopier ces valeurs dans un guide produit : elles sont propres à cette
  installation.
- Ne pas publier d'IP publique, de jeton ou de clé privée dans ce document.
- Mettre à jour les valeurs lorsqu'elles changent, sans les propager aux guides
  génériques.
- En cas de doute, la documentation produit et le code font foi.

## Documents liés

- [`DOCUMENTATION.md`](DOCUMENTATION.md) — conventions et variables.
- [`CLOUDFLARE.md`](CLOUDFLARE.md) — guide générique Cloudflare/NPM/WARP.
- [`TAILSCALE.md`](TAILSCALE.md) — guide générique Tailscale.
- [`PUBLICATION.md`](PUBLICATION.md) — pages publiques.
- [`COMPATIBILITY.md`](COMPATIBILITY.md) — versions testées.
