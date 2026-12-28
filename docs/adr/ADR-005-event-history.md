# ADR-005 — Journal d’événements de l’infrastructure

| Rubrique | Contenu |
|---|---|
| **Statut** | Accepté |
| **Date** | 2026-12-28 |

## Contexte

Guard journalise déjà les mutations API dans les logs du conteneur (`audit:`),
les erreurs 5xx avec un `request_id`, et le dernier run de la fenêtre de mise à
jour dans `settings`. Ces traces ne répondent pas aux besoins de la Phase 2 :

- elles ne sont pas consultables dans l’interface et disparaissent avec le
  conteneur ou la rotation Docker ;
- elles ne couvrent que les actions passées par Guard : un redémarrage par
  `restart: unless-stopped`, un `OOMKilled`, un conteneur `unhealthy`, ou une
  action Watchtower/Portainer/`docker compose` ne laisse aucune trace ;
- elles ne portent pas de champs structurés (nœud, conteneur, image, statut,
  acteur, source) exploitables par les alertes et la supervision.

La Phase 2 (« Visibilité ») a besoin d’un historique commun, sans dépendre d’un
service externe, et compatible avec l’architecture mono-conteneur.

## Décision

Ajouter un **journal d’événements append-only** dans SQLite, table `events` :

| Champ | Rôle |
|---|---|
| `created_at` | horodatage UTC (millisecondes) |
| `node` | nœud Guard concerné (nom de l’agent ou hôte local) |
| `kind` | `container.create`, `container.start`, `container.die`, `container.destroy`, `container.health`, `container.update`, `api.mutation`, … |
| `container`, `image`, `image_to` | cible et images avant/après |
| `status`, `message` | résultat et détail court |
| `actor`, `source` | utilisateur/role et origine (`api`, `docker`, `auto`, `agent`) |
| `request_id` | corrélation avec une erreur 5xx |

Sources de la première version :

1. **Événements Docker du moteur local** (`docker events`) : cycle de vie des
   conteneurs de l’hôte qui exécute Guard, y compris les actions hors Guard ;
2. **Mutations API** : une ligne par requête `POST/PUT/PATCH/DELETE` avec rôle,
   utilisateur, route et statut ;
3. **Résultats de mise à jour** (manuelle, flotte, fenêtre automatique, console
   IA) : un événement par conteneur traité, avec le statut (`promoted`,
   `test-failed`, `rolled-back`, `error`) et, en cas d’échec, les journaux du
   conteneur et le diagnostic IA dans un champ `details`.

Les événements sont exposés par `GET /api/events` (permission `read`) avec
filtres `node`, `kind`, `container`, `q`, pagination `before`/`limit`, et affichés
dans un nouvel onglet **Historique** de l’interface.

Rétention : **30 jours par défaut**, configurable par
`GUARD_EVENT_RETENTION_DAYS` (`0` = conservation illimitée), purge au démarrage
puis toutes les 6 heures.

## Alternatives

| Alternative | Pourquoi elle n’a pas été retenue |
|---|---|
| **Rester sur les logs Docker** | Dépend du driver et de la rotation, non structuré, invisible dans l’UI, impossible à corréler avec un service. |
| **Prometheus/Grafana comme source d’historique** | Utile pour les métriques, mais inadapté aux événements discrets (création, suppression, acteur) et impose un service externe. |
| **Bus d’événements externe** (NATS, Kafka) | Complexité opérationnelle disproportionnée pour un homelab mono-conteneur. |
| **Audit uniquement en mémoire** | Perdu au redémarrage et sans valeur pour les alertes. |

## Conséquences positives

- Historique consultable et filtrable dans Guard, sans service supplémentaire.
- Les changements faits hors Guard sur l’hôte local deviennent visibles.
- Une base directe pour les alertes (crash loop, `unhealthy`, échec de rollback)
  et pour le futur catalogue de services.
- Corrélation possible entre une action API, l’événement Docker correspondant et
  une erreur via `request_id`.

## Conséquences négatives

- Nouvelle table qui grossit : la purge et les index sont indispensables.
- Les événements Docker des **agents distants** ne sont pas encore collectés :
  la première version couvre le moteur local (l’hôte du serveur). Le protocole
  agent devra exposer un flux d’événements dans un lot ultérieur.
- Les événements Docker ne portent pas l’acteur : l’identité provient de la
  mutation API correspondante, pas du démon.
- Les **résultats** de mise à jour sont journalisés, mais pas le détail d’un job
  asynchrone réussi au-delà de son effet Docker. Les erreurs de mise à jour sont
  conservées avec logs et diagnostic pour être reprises par la console IA.
- Les erreurs de déploiement Compose ne sont pas encore journalisées ; elles
  restent dans les jobs et les logs HTTP.

## Références

- [`ROADMAP.md`](../ROADMAP.md) — Phase 2, « Historique des événements ».
- [`ARCHITECTURE.md`](../ARCHITECTURE.md) — supervision actuelle et cible.
- [`API-AUDIT.md`](../API-AUDIT.md) — AUD-10, journal d’audit des mutations.
- Code : `backend/internal/store/events.go`,
  `backend/cmd/server/events.go`, `frontend/src/components/EventsPanel.tsx`.
