# Catalogue de services

Le catalogue répond à « qu’est-ce qui tourne, où, et de quoi ça dépend ? ».
Décisions et compromis : [`ADR-007`](adr/ADR-007-service-catalog.md) et
[`ADR-009`](adr/ADR-009-semantic-dependencies.md).

## API

```http
GET /api/catalog
```

Permission `read`. La réponse est calculée à la demande (cache mémoire 10 s,
invalidé dès qu’un conteneur change via les événements Docker locaux et agents) :

```json
{
  "generated_at": "2026-12-28T21:00:00Z",
  "services": [
    {
      "id": "node-a/sonarr",
      "node": "node-a",
      "name": "sonarr",
      "service": "sonarr",
      "stack": "media",
      "group": "media",
      "image": "lscr.io/linuxserver/sonarr:latest",
      "state": "running",
      "status": "Up 3 days",
      "runtime": "docker",
      "networks": ["media", "proxy"],
      "ports": ["8989:8989/tcp"],
      "urls": ["https://sonarr.example.com"],
      "critical": false,
      "stateful": true,
      "managed": true,
      "availability": "available"
    }
  ],
  "dependencies": [
    { "source": "node-a/sonarr", "target": "node-a/postgres", "origin": "label", "confidence": "high" },
    { "source": "node-a/sonarr", "target": "node-a/redis", "origin": "label", "confidence": "high", "optional": true },
    { "source": "node-a/sonarr", "target": "node-a/npm", "origin": "ingress", "confidence": "high", "note": "sonarr.example.com" },
    { "source": "node-a/grafana", "target": "node-a/prometheus", "origin": "compose", "confidence": "high", "bidirectional": true }
  ],
  "warnings": ["node-b: node is offline"]
}
```

## Sources

| Source | Apport |
|---|---|
| Moteur Docker local | conteneurs, réseaux, ports, labels |
| Agents Docker distants (`list_containers`) | mêmes champs, nœud = nom de l’agent ; `service` et `env_hosts` (hôtes seulement) |
| NPM | domaines publics → hôte/port en amont |
| Labels `guard.*` | groupe, critique, avec état, gestion, `guard.depends_on` |
| Labels Compose | stack et nom de service (`com.docker.compose.*`) |
| Corrections manuelles | arêtes déclarées dans l’interface, persistées en base |

Le nœud local et les agents Proxmox sont exclus de la collecte distante : le
premier est déjà couvert par le moteur local, les seconds n’hébergent pas de
conteneurs.

## Règles d’inférence

Une arête `source → target` signifie **source dépend de target**. Chaque arête a
une origine et une confiance :

| Origine | Confiance | Règle |
|---|---|---|
| `manual` | haute | arête ajoutée dans l’interface (table `service_dependencies`) |
| `label` | haute | `guard.depends_on=postgres,redis?` (`?` = non bloquante) |
| `compose` | haute | `depends_on`, `links`, `network_mode: service:…` des composes stockés |
| `ingress` | haute | service publié → NPM (disponibilité externe) |
| `ingress-path` | haute | proxy → cloudflared (chaîne d’exposition détectée) |
| `env` | moyenne | hôte extrait de `DATABASE_URL`, `REDIS_HOST`, `*_URL`, etc. |

Règles :

- **aucun lien réseau** : un réseau partagé (surtout `proxy`) n’est pas une
  dépendance ;
- une stack est un regroupement, pas une arête ;
- les indices d’environnement sont résolus **d’abord dans la stack du service
  source**, puis, sur le même nœud, par **nom de conteneur exact** ; un nom de
  service Compose (`db`, `postgres`) n’est jamais rapproché d’une autre stack ;
- seules les variables qui désignent une adresse servent d’indice : `*_HOST`,
  `*_URL`, `*_SERVER`, `*_ENDPOINT`, `*_ADDR` ou toute valeur avec un schéma
  `://`. Les valeurs de réglage (`DB_ENGINE`, `POSTGRES_DB`, `POSTGRES_USER`,
  `*_PASSWORD`, `*_PORT`) sont ignorées ;
- priorité : `manual > label > compose > ingress > ingress-path > env` ;
- une paire réciproque `A → B` et `B → A` est fusionnée en **une arête
  canonique** (`bidirectional: true`, source = plus petit identifiant) : le
  graphe affiche une double pointe et le tableau un marqueur `↔`. L’origine la
  plus forte est conservée ; un cycle réel reste signalé dans l’ordre de
  redémarrage ;
- le proxy d’entrée (NPM, Traefik, Caddy, HAProxy, Envoy) et `cloudflared`
  sont détectés **par image/nom**, sans label ; les services publiés dépendent
  du proxy, le proxy dépend du tunnel ;
- plusieurs proxys peuvent être détectés, mais le catalogue n’en modélise
  qu’**un** : celui de l’intégration NPM. La sélection retient d’abord le
  conteneur dont le nom ou le service correspond à l’hôte de `NPM_URL` ou de
  `NPM_SERVICE`, puis celui dont les upstreams désignent le plus de conteneurs
  de son nœud, et enfin le nœud local. Un NPM sans proxy host ne capte donc plus
  les arêtes `ingress` ;
- le tunnel `ingress-path` est choisi sur le nœud du proxy retenu, avec repli
  sur tous les tunnels détectés si aucun n’y est présent ;
- une dépendance manuelle peut corriger toute inférence ;
- les proxy hosts désactivés sont ignorés.

## Disponibilité

Chaque service expose `availability`, `availability_cause` et
`availability_blocked_by` (identifiants des services bloquants) :

| Valeur | Signification |
|---|---|
| `available` | conteneur en marche et sain, toutes les dépendances fonctionnelles disponibles |
| `degraded` | service fonctionnel mais non joignable de l’extérieur (proxy/tunnel indisponible), dépendance non bloquante indisponible, ou démarrage en cours |
| `down` | conteneur arrêté/unhealthy, ou dépendance fonctionnelle indisponible (la panne se propage aux dépendants) |
| `unknown` | état non communiqué |

Règles :

- les arêtes `ingress` et `ingress-path` ne comptent pas comme dépendances
  fonctionnelles : un NPM ou un `cloudflared` arrêté **dégrade** l’exposition
  des services publiés sans les rendre indisponibles en interne ;
- toutes les autres arêtes sont bloquantes par défaut : une base de données
  arrêtée rend le service indisponible, puis ses propres dépendants ;
- une dépendance marquée `?` dans `guard.depends_on` (`redis?`) est **non
  bloquante** : si elle est indisponible, le service est seulement dégradé
  (cause `optional`) et ses dépendants restent disponibles ;
- un service dépendant d’un service seulement dégradé à l’extérieur reste
  disponible (il continue de le joindre sur le réseau interne) ;
- `availability_cause` vaut `stopped`, `unhealthy`, `state`, `starting`,
  `dependency`, `optional` ou `ingress` ;
- les cycles sont stables : un cycle de services en marche reste disponible ;
  un service arrêté dans le cycle rend le cycle indisponible.

## API manuelle

```http
POST   /api/catalog/dependencies        {"source":"node-a/nextcloud","target":"node-a/postgres","note":"db"}
DELETE /api/catalog/dependencies/{id}
```

Réservé aux administrateurs (permission `settings_write`). Le cache du catalogue
est invalidé immédiatement.

## Interface

Onglet **Catalogue** :

- graphe orienté (flèche = « dépend de »), vue complète ou voisinage du service
  sélectionné, zoom molette/boutons, déplacement du fond et bouton d’ajustement ;
  les liens se raccordent au côté le plus proche des deux cartouches (gauche/droite
  ou haut/bas), même après un déplacement manuel ;
  sélection au lasso en glissant le fond (Ctrl/Cmd/Maj pour ajouter), clic
  milieu pour déplacer la vue ; grille avec aimant pour aligner les cartouches ;
  pastille de disponibilité sur chaque cartouche (vert, orange, rouge, gris),
  légende et infobulle explicative ; rafraîchissement toutes les 10 s quand
  l’onglet est visible, et au retour de focus/visibilité ;
  les conteneurs arrêtés (`exited`/`dead`/`created`) sont masqués par défaut ;
- compteurs et avertissements ;
- tableau des services avec pastille de disponibilité, nombre de dépendances
  directes et impact ;
- détail d’un service : disponibilité et cause, dépendances directes/transitives,
  services impactés en cas de panne, position dans l’ordre de redémarrage, cycles ;
- tableau des dépendances (origine, confiance, note) et ajout/suppression
  manuelle pour les administrateurs.

## Limites

- une dépendance non déclarée et absente de l’environnement/Compose reste
  invisible ;
- les heuristiques d’environnement sont à confiance moyenne (faux positifs
  possibles, corrigeables manuellement) ;
- les agents antérieurs à `0.13.11` envoient encore l’ancienne liste
  `env_hosts` (valeurs de réglage incluses) : mettez-les à jour pour obtenir la
  même précision sur les nœuds distants ; tous les nœuds de l’instance de
  référence sont en `0.13.11` ;
- pas d’inférence inter-nœuds depuis l’environnement ;
- seuls les composes stockés par Guard sont analysés ;
- pas d’historique du graphe : voir [`EVENTS.md`](EVENTS.md) ;
- un upstream NPM hors Docker (IP, service externe) n’est pas rattaché ;
- plusieurs proxys détectés ne sont pas tous représentés : le graphe ne
  modélise que le proxy de l’intégration NPM ;
- plusieurs tunnels détectés sur des nœuds différents sont tous reliés au proxy
  (impact conservateur, faute de connaître le routage exact) ;
- les cycles sont signalés, pas corrigés.

## Documents liés

- [`ADR-007`](adr/ADR-007-service-catalog.md)
- [`EVENTS.md`](EVENTS.md)
- [`ROADMAP.md`](ROADMAP.md)
