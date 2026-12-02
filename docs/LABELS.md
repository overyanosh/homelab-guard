# Spécification des étiquettes `guard.*`

| Étiquette | Valeurs / Format | Défaut | Description |
| :--- | :--- | :--- | :--- |
| `guard.enable` | `true` \| `false` | `false` | Active la prise en charge par Homelab Guard. |
| `guard.critical` | `true` \| `false` | `false` | Service critique : confirmation explicite obligatoire avant toute action destructive, jamais de mise à jour automatique. |
| `guard.group` | Chaîne | `default` | Regroupe les services dans l'interface. |
| `guard.update.mode` | `manual` \| `notify` \| `auto` | `notify` | Politique de mise à jour. |
| `guard.update.schedule` | Cron | `0 3 * * *` | Fenêtre temporelle autorisée. |
| `guard.test.strategy` | `healthcheck` \| `http` \| `tcp` \| `exec` | `healthcheck` | Stratégie de validation en bac à sable. |
| `guard.test.endpoint` | URL ou `host:port` | — | Cible HTTP (2xx) ou TCP. |
| `guard.test.cmd` | Commande shell | — | Commande exécutée dans le bac à sable (`exec`). |
| `guard.test.timeout` | Durée (`60s`) | `60s` | Timeout maximum du test. |
| `guard.ai.context` | Texte libre | — | Contexte métier transmis à l'agent IA. |
| `guard.backup.pre-update` | `true` \| `false` | `false` | Déclenche un instantané Proxmox avant mise à jour. |

## `guard.critical` — protéger les services vitaux

Certains services ont un rayon d'impact qui dépasse leur propre conteneur : un
résolveur DNS (AdGuard/Pi-hole), un reverse proxy, un fournisseur d'identité…
Les arrêter coupe potentiellement **toute** l'infrastructure. Le label
`guard.critical` les déclare comme tels :

```yaml
services:
  adguard:
    image: adguard/adguardhome:v0.107.77
    labels:
      guard.enable: "true"
      guard.critical: "true"
```

### Comportement de Homelab Guard

| Opération | Service normal | Service `guard.critical=true` |
| :--- | :--- | :--- |
| Démarrer / reprendre | direct | direct |
| Arrêter / suspendre / redémarrer | confirmation simple | **double confirmation** (UI) + en-tête `X-Guard-Critical-Confirm: true` exigé côté API |
| Supprimer le conteneur | confirmation simple | **saisie du nom exact** + confirmation API |
| Test et mise à jour | direct | **confirmation renforcée** + confirmation API |
| Appliquer un compose / redéployer une stack | confirmation simple | **confirmation renforcée** ; l'API renvoie `409` avec la liste des services critiques |
| Mise à jour automatique (fleet reconcile, cron, mode `auto`) | autorisée | **toujours bloquée** (`critical-hold`) |

Le garde-fou est appliqué **côté serveur et côté agent**, pas seulement dans
l'interface : un appel direct à l'API sans l'en-tête de confirmation est refusé
(`409`, ou erreur explicite pour un agent distant). Les stacks protègent aussi
les conteneurs critiques déployés hors Homelab Guard, via le label compose natif
`com.docker.compose.project`.

> Un service critique peut rester `guard.enable=false` : le label protège alors
> les actions manuelles sans l'inclure dans le cycle de mise à jour.

## Détection automatique par type de service

Plutôt que d'étiqueter chaque compose à la main, déclarez des familles de
services dans **Réglages → Docker / Podman / Swarm → Types de services critiques
automatiques**. Chaque type associe un libellé à des motifs recherchés
(insensible à la casse) dans l'**image**, le **nom du conteneur** et le **nom du
service compose**.

| Type | Motifs par défaut |
| :--- | :--- |
| DNS | `adguard`, `adguardhome`, `pihole`, `pi-hole`, `technitium`, `coredns`, `unbound`, `powerdns`, `dnsmasq`, `bind9`, `knot` |
| Authentification | `authelia`, `authentik`, `goauthentik`, `keycloak`, `lldap`, `kanidm`, `oauth2-proxy`, `zitadel`, `dexidp`, `casdoor` |
| Proxy / reverse proxy | `nginx-proxy-manager`, `nginxproxymanager`, `traefik`, `caddy`, `haproxy`, `envoy`, `swag`, `nginx-proxy`, `squid` |
| Cloudflare Tunnel | `cloudflared`, `cloudflare/cloudflared` |
| Homelab Guard | `homelab-guard` |

Un motif est comparé aux **composants** de l'image et du nom, découpés sur
`/`, `.`, `:`, `_` puis sur les tirets. Il doit correspondre à un composant
complet ou à une suite contiguë de composants :

- `squid` correspond à `sameersbn/squid` et `my-squid-proxy`, mais **pas** à
  `squidfunk` (le wiki `squidfunk/mkdocs-material` n'est donc pas critique) ;
- `swag` correspond à `linuxserver/swag`, mais pas à `swaggerapi/swagger-ui` ;
- `traefik` correspond à `traefik-v3` ;
- `homelab-guard` correspond à `homelab-guard-agent`.

Les motifs contenant `*` restent des globs (`*dns*`, `squid*`), appliqués au
nom complet et à chaque composant.

### Deux effets, activables séparément

1. **Détection automatique** (immédiate) : les conteneurs correspondants sont
   traités comme critiques **même sans label** — badge « Critique », double
   confirmation, `409` sur les actions destructives, blocage des mises à jour
   automatiques. Aucune recréation n'est nécessaire. Les motifs sont aussi
   envoyés aux agents distants pour l'évaluation des stacks.
2. **Déclaration dans les composes** : le label `guard.critical: "true"` est
   ajouté automatiquement aux composes **enregistrés, déployés, appliqués** et
   aux **définitions générées** (onglet Compose, stacks reconstruites). L'ajout
   est textuel : indentation, commentaires et style de labels (map ou liste) sont
   préservés. Les services déjà étiquetés ne sont jamais dupliqués.

Les écritures de réglages sont réservées aux administrateurs OIDC lorsque
l'authentification est active. Le bouton **Défauts** restaure la liste ci-dessus.


