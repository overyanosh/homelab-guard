# Catalogue de services

Le catalogue répond à « qu’est-ce qui tourne, où, et de quoi ça dépend ? ».
Décision et compromis : [`ADR-007`](adr/ADR-007-service-catalog.md).

## API

```http
GET /api/catalog
```

Permission `read`. La réponse est calculée à la demande (cache mémoire 10 s) :

```json
{
  "generated_at": "2026-12-28T21:00:00Z",
  "services": [
    {
      "id": "NAS/sonarr",
      "node": "NAS",
      "name": "sonarr",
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
      "managed": true
    }
  ],
  "links": [
    { "source": "NAS/npm", "target": "NAS/sonarr", "kind": "proxy", "label": "sonarr.example.com" },
    { "source": "NAS/sonarr", "target": "NAS/radarr", "kind": "stack" },
    { "source": "NAS/npm", "target": "NAS/sonarr", "kind": "network", "label": "proxy" }
  ],
  "warnings": ["Dockerbay: node is offline"]
}
```

## Sources

| Source | Apport |
|---|---|
| Moteur Docker local | conteneurs, réseaux, ports, labels |
| Agents Docker distants (`list_containers`) | mêmes champs, nœud = nom de l’agent |
| NPM | domaines publics → hôte/port en amont |
| Labels `guard.*` | groupe, critique, avec état, gestion |
| Labels Compose | stack (`guard.stack` ou `com.docker.compose.project`) |

Le nœud local et les agents Proxmox sont exclus de la collecte distante : le
premier est déjà couvert par le moteur local, les seconds n’hébergent pas de
conteneurs.

## Règles d’inférence

- **Stack** : deux services du même nœud avec le même projet Compose.
- **Réseau** : deux services du même nœud partageant un réseau autre que
  `bridge`, `host`, `none` ou `default`. Les réseaux de plus de 40 services sont
  ignorés (graphe illisible).
- **Proxy NPM** : le `forward_host` correspond au nom du conteneur (priorité au
  nœud qui héberge NPM), sinon à une stack à service unique. Les proxy hosts
  désactivés sont ignorés.
- Les liens sont dédupliqués et plafonnés à 2 000 par réponse.

## Interface

Onglet **Catalogue** : compteurs (services, en marche, nœuds, stacks,
dépendances), filtre par nœud, recherche (service, image, stack, URL), tableau
des services et tableau des dépendances.

## Limites

- liens **inférés**, pas une cartographie applicative exacte ;
- pas d’historique : voir [`EVENTS.md`](EVENTS.md) ;
- pas encore de vue graphique interactive ;
- un upstream NPM hors Docker (IP, service externe) n’est pas rattaché.

## Documents liés

- [`ADR-007`](adr/ADR-007-service-catalog.md)
- [`EVENTS.md`](EVENTS.md)
- [`ROADMAP.md`](ROADMAP.md)
