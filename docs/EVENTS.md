# Journal d’événements

Guard conserve un journal **append-only** des événements de l’infrastructure
dans SQLite (table `events`). Il alimente l’onglet **Historique** et servira de
base aux alertes de la Phase 2. Décision : [`ADR-005`](adr/ADR-005-event-history.md).

## Ce qui est enregistré

| Source | Types | Contenu |
|---|---|---|
| Docker local et agents (`docker events`) | `container.create`, `start`, `stop`, `die`, `destroy`, `pause`, `unpause`, `oom`, `health`, `update`, `rename` | nœud, conteneur, image, code de sortie ou santé |
| Compose | `compose.apply`, `stack.deploy` | conteneur ou stack, statut, message, logs et diagnostic en cas d’échec |
| API Guard | `api.mutation` | rôle, utilisateur, méthode + route, statut HTTP |
| Retours arrière | `container.rollback` | nœud, conteneur, image restaurée, statut `rolled-back`/`rollback-failed`, message |
| Mises à jour (manuelle, flotte, fenêtre, IA) | `container.update` | nœud, conteneur, image, statut (`promoted`, `test-failed`, `rolled-back`, `error`), message et `details` (journaux + diagnostic IA en cas d’échec) |

Les événements Docker proviennent du moteur local de l’hôte Guard **et** des
agents distants (trame `event` du protocole, voir `ADR-006`). Le nœud local est
volontairement ignoré côté agent pour éviter les doublons avec le watcher local.

## Ce qui n’est pas enregistré

- les **jobs asynchrones** eux-mêmes : le résultat de mise à jour est journalisé,
  mais pas chaque étape interne du job ;
- les erreurs de **déploiement Compose** (apply/deploy) : elles restent dans les
  jobs et les logs HTTP ;
- les secrets ajoutés par Guard : le journal ne stocke pas de variables
  d’environnement ni de fichiers, mais `details` peut contenir un extrait des
  journaux du conteneur (déjà accessible par l’endpoint de logs).

## API

```http
GET /api/events?node=node-a&kind=container.start&q=sonarr&before=123&limit=100
```

| Paramètre | Effet |
|---|---|
| `node` | nom exact du nœud |
| `kind` | type exact (`container.start`, …) |
| `container` | nom exact du conteneur |
| `q` | recherche dans conteneur, image, message, acteur |
| `before` | pagination : renvoie les événements d’id inférieur |
| `limit` | 100 par défaut, 500 maximum |

Permission `read` (spectateur, utilisateur et administrateur). Réponse :

```json
{
  "events": [
    {
      "id": 42,
      "created_at": "2026-12-28T17:45:00Z",
      "node": "node-a",
      "kind": "container.start",
      "container": "sonarr",
      "image": "lscr.io/linuxserver/sonarr:latest",
      "source": "docker"
    }
  ],
  "retention_days": 30
}
```

## Rétention

- `GUARD_EVENT_RETENTION_DAYS` : **30** par défaut, `0` pour conserver sans
  limite.
- Purge au démarrage puis toutes les 6 heures ; un index sur `created_at` garde
  la suppression rapide.
- Le journal ne doit pas devenir un entrepôt de métriques : pour les séries
  temporelles, utiliser Prometheus (jalon suivant).

## Interface

L’onglet **Historique** affiche les événements les plus récents, avec filtres
nœud/type, recherche libre, actualisation automatique toutes les 30 secondes et
pagination « Charger plus ». Les couleurs distinguent les cycles de vie
(démarrage, arrêt, suppression, santé, mise à jour).

## Console IA

La console IA dispose de trois outils pour reprendre un échec :

| Outil | Rôle |
|---|---|
| `list_update_events` | lister les échecs récents de mise à jour et de déploiement Compose (`error`, `test-failed`, `rolled-back`, `failed`, `critical-hold`) avec logs et diagnostic |
| `upgrade_container` | relancer une mise à jour (locale ou distante), avec test en bac à sable et rollback automatique ; action soumise à approbation |
| `get_job` | suivre le job asynchrone (`running`, `done`, `error`) et récupérer son résultat |

Le flux typique : lire les échecs, corriger la cause (configuration, image,
volume), relancer `upgrade_container`, puis suivre `get_job`. Les services
`guard.critical` exigent `confirm_critical=true` après revue de l’opérateur.

## Corrélation

- Une action API produit une ligne `api.mutation` (qui a demandé) et, sur le
  moteur local, l’événement Docker correspondant (ce qui s’est passé).
- Une erreur 5xx conserve son `request_id` dans les logs ; le journal garde le
  statut HTTP de la requête.

## Documents liés

- [`ADR-005`](adr/ADR-005-event-history.md) — décision et compromis.
- [`ROADMAP.md`](ROADMAP.md) — Phase 2, visibilité.
- [`SECURITY.md`](SECURITY.md) — conservation et données personnelles.
