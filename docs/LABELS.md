# Spécification des étiquettes `guard.*`

| Étiquette | Valeurs / Format | Défaut | Description |
| :--- | :--- | :--- | :--- |
| `guard.enable` | `true` \| `false` | `false` | Active la prise en charge par Homelab Guard. |
| `guard.critical` | `true` \| `false` | `false` | Service critique : confirmation explicite obligatoire avant toute action destructive, jamais de mise à jour automatique. |
| `guard.group` | Chaîne | `default` | Regroupe les services dans l'interface. |
| `guard.depends_on` | Liste séparée par virgules ; suffixe `?` = non bloquante | — | Dépendances déclarées, par nom de conteneur ou de service Compose (ex. `postgres,redis?`). Sans `?`, bloquante par défaut ; priorité haute dans le graphe. |
| `guard.update.mode` | `manual` \| `notify` \| `auto` | `notify` | Politique de mise à jour. |
| `guard.update.schedule` | Cron (5 champs) | `* * * * *` | Restriction horaire supplémentaire, appliquée dans le créneau global. |
| `guard.update.stateful` | `true` \| `false` | détection auto | Service avec état (base de données, courtier). Exclu des mises à jour automatiques par défaut et arrêté plus doucement. |
| `guard.test.strategy` | `healthcheck` \| `http` \| `tcp` \| `exec` | `healthcheck` | Stratégie de validation en bac à sable. |
| `guard.test.endpoint` | URL ou `host:port` | — | Cible HTTP (2xx) ou TCP. |
| `guard.test.cmd` | Commande shell | — | Commande exécutée dans le bac à sable (`exec`). |
| `guard.test.timeout` | Durée (`60s`) | `60s` | Timeout maximum du test. |
| `guard.ai.context` | Texte libre | — | Contexte métier transmis à l'agent IA. |
| `guard.backup.pre-update` | `true` \| `false` | `false` | Déclenche un instantané Proxmox avant mise à jour. |

## Dépendances bloquantes et non bloquantes

`guard.depends_on` accepte une liste séparée par des virgules. Une dépendance
sans suffixe est **bloquante** : si elle est indisponible, le service est marqué
indisponible (rouge) et ses dépendants sont impactés.

Ajoutez `?` après le nom pour une dépendance **non bloquante** (cache, Redis,
service optionnel) :

```yaml
labels:
  guard.depends_on: "postgres,redis?"
```

Si `redis` tombe, le service passe en **dégradé** (orange) mais reste disponible
et ses dépendants ne sont pas impactés. `postgres`, sans `?`, reste bloquant.

Le `?` est transporté tel quel par les agents : aucune mise à jour d’agent n’est
nécessaire. Si un même nom est déclaré à la fois bloquant et non bloquant, le
bloquant gagne.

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

## Mises à jour et services avec état

Une mise à jour ne supprime plus l'ancien conteneur avant d'avoir validé le
nouveau. Le pipeline (`guard.update.mode`) se déroule ainsi :

1. **Pull** de l'image cible.
2. **Bac à sable** : conteneur temporaire, sans ports publiés, avec les volumes
   de configuration en lecture seule. Pour un service avec état, les volumes de
   données sont remplacés par des volumes anonymes vides, afin de ne jamais
   verrouiller les données réelles.
3. **Test** (`guard.test.strategy`) : un échec donne `test-failed` et laisse la
   production intacte.
4. **Bascule** : l'ancien conteneur est renommé et conservé, le nouveau démarre.
   Un échec de création, de démarrage ou de health check donne `rolled-back` :
   l'ancien conteneur est restauré automatiquement.
5. **Nettoyage** : une fois le remplaçant sain, l'ancien conteneur est supprimé.

Le label `guard.update.stateful` (ou la détection automatique de l'image) marque
les bases de données et courtiers. Ces services :

- reçoivent un délai d'arrêt de 60 s par défaut (ou `stop_grace_period`) ;
- sont exclus des mises à jour automatiques, sauf activation explicite ;
- conservent la limite documentée : un rollback ne restaure **ni les données ni
  le schéma** migrés par la nouvelle version. Sauvegardez avant.

Lors d'une recréation de stack, les services sont ordonnés par `depends_on` :
une base de données est mise à jour avant ses applications. Si un service échoue,
les suivants ne sont pas déployés (`skipped`) et l'ancien conteneur est restauré.

## Créneau de mise à jour automatique

**Réglages → Containers → Créneau de mise à jour automatique** définit une
fenêtre globale (jours, heure de début, durée, heure du serveur). Une seule
exécution a lieu par occurrence, même si Guard redémarre pendant la fenêtre.

Sont éligibles les conteneurs qui cumulent :

- `guard.enable: "true"` ;
- `guard.update.mode: "auto"` ;
- `guard.update.schedule` compatible avec l'heure courante (cron, défaut
  `* * * * *`).

Les services critiques sont toujours exclus. Les services avec état ne sont
inclus que si l'option correspondante est cochée. Les agents distants connectés
appliquent le même créneau à leurs propres conteneurs lorsque l'option est
activée.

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


