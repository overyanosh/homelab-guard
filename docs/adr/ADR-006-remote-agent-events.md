# ADR-006 — Événements Docker des agents distants

| Rubrique | Contenu |
|---|---|
| **Statut** | Accepté |
| **Date** | 2026-12-28 |

## Contexte

L’[ADR-005](ADR-005-event-history.md) a introduit un journal d’événements local.
Le moteur Docker de l’hôte Guard est couvert, mais les conteneurs des agents
distants (Dockerbay, PC-IA, etc.) restent invisibles : leurs créations,
redémarrages, `OOMKilled` et changements de santé n’entrent pas dans
l’historique, donc ni l’interface ni la console IA ne peuvent les exploiter.

Le protocole agent (`1.0`) ne transporte aujourd’hui que des commandes, leurs
réponses, le heartbeat et les flux `exec`/SSH. Toute trame de type inconnu doit
déjà être ignorée, ce qui autorise une extension compatible.

## Décision

Ajouter une trame **non sollicitée** `event` (agent → Guard) sur le WebSocket de
contrôle existant :

```json
{
  "type": "event",
  "payload": {
    "Type": "container",
    "Action": "die",
    "Actor": { "ID": "…", "Attributes": { "name": "/sonarr", "image": "…", "exitCode": "137" } },
    "timeNano": 1766841600000000000
  }
}
```

- L’agent filtre les actions utiles (`create`, `start`, `die`, `stop`, `kill`,
  `destroy`, `pause`, `unpause`, `oom`, `update`, `rename`, `health_status`) et
  ignore `exec_*`, réseau et images.
- Guard réutilise le mapping du journal local (`dockerEventToStore`) et écrit les
  événements avec le nom du nœud agent.
- Le nœud **local** est ignoré côté serveur : son moteur est déjà observé par le
  watcher local, et l’agent conteneurisé du même hôte produirait des doublons.
- Une file bornée (256 trames) absorbe les rafales ; au-delà, les trames sont
  journalisées et abandonnées plutôt que de bloquer le canal de contrôle.
- Les anciens agents n’envoient rien ; les anciens serveurs ignorent la trame.

## Alternatives

| Alternative | Pourquoi elle n’a pas été retenue |
|---|---|
| **Sondage périodique des agents** | Latence, charge sur chaque démon et perte des transitions courtes (crash loop). |
| **Un second WebSocket par agent** | Double connexion, authentification et supervision supplémentaires pour un bénéfice limité. |
| **Événements dans le heartbeat** | Heartbeat toutes les 15 s, donc perte et regroupement ; le heartbeat doit rester un état, pas un journal. |
| **Agent → serveur en HTTP** | Nouvelle route authentifiée, nouvelle gestion de retry ; le canal WebSocket existe déjà. |

## Conséquences positives

- Les changements hors Guard sur **tous** les nœuds Docker/Podman entrent dans
  l’historique et deviennent visibles dans l’UI.
- Les alertes futures (crash loop, `unhealthy`, `OOMKilled`) disposent d’une
  source temps réel unique.
- Aucun nouveau port, secret ou service : le canal de contrôle est réutilisé.

## Conséquences négatives

- Livraison **au mieux** : une déconnexion peut perdre des événements ; le
  journal n’est pas un WAL Docker.
- Les agents doivent être mis à jour pour remonter leurs événements ; les
  anciens continuent de fonctionner sans cette visibilité.
- Volume accru sur le WebSocket ; le filtre d’actions et la file bornée le
  contiennent, mais un démon très actif peut encore générer du trafic.
- Les événements Docker ne portent pas l’acteur : l’identité vient de la
  mutation API correspondante, quand elle existe.

## Références

- [`ADR-005`](ADR-005-event-history.md) — journal d’événements.
- [`AGENT-PROTOCOL.md`](../AGENT-PROTOCOL.md) — trame `event`.
- [`EVENTS.md`](../EVENTS.md) — sources et API.
- Code : `backend/internal/agentproto`, `backend/internal/agenthub`,
  `agent/cmd/agent/main.go`, `backend/cmd/server/events.go`.
