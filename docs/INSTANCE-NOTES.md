# Notes d'instance — exemple générique

> **Statut : exemple, non obligatoire.** Ce document montre comment décrire une
> installation de référence sans publier de valeurs propres à une infrastructure
> réelle. Aucune de ces valeurs n'est requise pour installer ou utiliser Homelab
> Guard. La documentation produit utilise des variables génériques ; voir
> [`DOCUMENTATION.md`](DOCUMENTATION.md).

## 1. Rôle de ce document

Les guides `CLOUDFLARE.md`, `TAILSCALE.md` et `PUBLICATION.md` décrivent le
produit. Ce document illustre **un exemple** d'installation de référence, utile
pour :

- reproduire une topologie de test ;
- comprendre les exemples de la documentation ;
- vérifier qu'aucune valeur personnelle n'a été publiée par erreur.

Il ne doit pas être lu comme une architecture recommandée.

## 2. Valeurs d'exemple

| Élément | Valeur d'exemple | Remarque |
|---|---|---|
| URL publique | `https://guard.example.com` | Derrière NPM + tunnel |
| Domaine | `example.com` | Domaine générique de documentation |
| Sous-réseau LAN | `192.0.2.0/24` | Valeur anonymisée RFC 5737 |
| Hôte principal | `node-a` | Hôte Linux compatible Docker/Podman |
| Hôte secondaire | `node-b` (`192.0.2.20`) | Ubuntu Server + Docker |
| Routeur NPM | `192.0.2.10:81` | Nginx Proxy Manager |
| AdGuard principal | `192.0.2.10:3000` | API AdGuard Home |
| AdGuard réplique | `192.0.2.20` | Réplica DNS, maintenu par AdGuardHome-sync |
| Hostname Tailscale principal | `guard-node-a` | Mode userspace |
| Hostname Tailscale secondaire | `guard-node-b` | Mode userspace, routeur de sous-réseau |
| Volume Tailscale principal | `guard-tailscale-state` | État persistant |
| Volume Tailscale secondaire | `guard-tailscale-node-b-state` | État persistant |
| Données Guard | `../data` (bind mount) ou `homelab-guard-data` | Selon le déploiement |
| Répertoire Docker | `/srv/docker` | Composes, appdata, sauvegardes |
| Répertoire des sauvegardes | `/srv/backups` | Archives et exports SQLite |
| Répertoire médias | `/srv/media` | Non monté dans Guard |

## 3. Versions de référence

| Composant | Version constatée | Document |
|---|---|---|
| Homelab Guard | `0.9.70` | [`COMPATIBILITY.md`](COMPATIBILITY.md) |
| Docker Engine | `29.6.2` (API 1.55) | [`COMPATIBILITY.md`](COMPATIBILITY.md) |
| Podman | `5.8.9` | [`COMPATIBILITY.md`](COMPATIBILITY.md) |
| Authentik | `2026.11.1` | [`COMPATIBILITY.md`](COMPATIBILITY.md) |

Ces versions servent de base aux tests de l'exemple. Elles ne constituent pas un
minimum supporté : voir la matrice de compatibilité.

## 4. Écarts assumés avec la documentation générique

| Sujet | Documentation générique | Exemple d'installation |
|---|---|---|
| Chemins | `$DOCKER_DATA_DIR`, `$BACKUP_DIR` | `/srv/docker`, `/srv/backups` |
| Domaine | `example.com`, `guard.example.com` | `example.com`, `guard.example.com` |
| Nœuds | `node-a`, `node-b` | `node-a`, `node-b` |
| DNS interne | `$EXAMPLE_DOMAIN` → AdGuard | `example.com` → `192.0.2.20` |
| Tailscale | Hôte principal + routeur secondaire | Bascule de secours vers `node-b` |

## 5. Précautions

- Ne jamais recopier de valeur réelle d'infrastructure dans ce document.
- Ne pas publier d'IP publique, de jeton, de clé privée, de nom d'hôte interne
  ou de chemin propre à une installation.
- Utiliser les domaines `example.com` et les plages RFC 5737.
- En cas de doute, la documentation produit et le code font foi.

## Documents liés

- [`DOCUMENTATION.md`](DOCUMENTATION.md) — conventions et variables.
- [`CLOUDFLARE.md`](CLOUDFLARE.md) — guide générique Cloudflare/NPM/WARP.
- [`TAILSCALE.md`](TAILSCALE.md) — guide générique Tailscale.
- [`PUBLICATION.md`](PUBLICATION.md) — pages publiques.
- [`COMPATIBILITY.md`](COMPATIBILITY.md) — versions testées.
