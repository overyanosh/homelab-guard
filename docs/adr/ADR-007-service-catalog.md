# ADR-007 — Catalogue de services calculé à la demande

| Rubrique | Contenu |
|---|---|
| **Statut** | Accepté |
| **Date** | 2026-12-28 |

## Contexte

La Phase 2 doit donner une vue compréhensible de l’infrastructure. Les données
sont déjà dispersées mais accessibles :

- Docker local (serveur) et agents distants via `list_containers` ;
- labels `guard.*` (groupe, criticité, état) et labels Compose (stack) ;
- réseaux et ports exposés par les inspectons ;
- upstreams NPM (domaines publics → conteneur cible).

Il n’existe pas de table d’inventaire : les conteneurs changent en permanence et
une copie persistée deviendrait vite obsolète. La première version doit rester
simple, sans nouveau service ni migration lourde.

## Décision

Exposer `GET /api/catalog` qui **calcule à la demande** une photographie :

1. conteneurs du moteur local et de chaque agent Docker (les agents Proxmox et
   le nœud local sont exclus pour éviter les doublons) ;
2. métadonnées : nœud, nom, stack, groupe, image, état, réseaux, ports, flags
   critique/avec état, URLs NPM ;
3. liens déduits :
   - `stack` : services partageant le même projet Compose sur un nœud ;
   - `network` : services partageant un réseau Docker **non standard**
     (`bridge`, `host`, `none`, `default` exclus), par nœud ;
   - `proxy` : upstream NPM du service NPM vers la cible.
4. cache mémoire de **10 secondes** pour absorber les rafraîchissements ;
5. permission `read` (spectateur, utilisateur, administrateur) ;
6. l’absence ou l’échec de NPM/agent produit un avertissement, jamais une erreur
   globale.

Les identifiants sont stables : `nœud/nom-du-conteneur`.

## Alternatives

| Alternative | Pourquoi elle n’a pas été retenue |
|---|---|
| **Table d’inventaire persistée** | Stale dès qu’un conteneur change hors Guard ; demandera plus tard des snapshots pour l’historique, pas pour la vue courante. |
| **Base de graphe dédiée** | Complexité opérationnelle disproportionnée pour quelques dizaines de services. |
| **Découverte réseau active** (scan de ports, DNS) | Bruit, faux positifs et surface de sécurité ; les sources déclaratives suffisent. |
| **Service discovery externe** (Consul, etc.) | Nouvelle dépendance obligatoire, contraire au mono-conteneur. |

## Conséquences positives

- Vue toujours fraîche, sans migration ni tâche de fond.
- Réutilise les données et labels déjà exposés par les agents.
- Les URLs NPM et les dépendances réseaux/stacks deviennent visibles dans une
  seule page.
- Base directe pour les alertes (service critique arrêté, cible NPM absente) et
  pour Prometheus.

## Conséquences négatives

- Chaque rafraîchissement interroge tous les nœuds et NPM ; le cache de 10 s et
  les délais par agent limitent le coût, mais un agent lent ralentit la réponse.
- Aucun historique : pour « qui a changé quoi », le journal d’événements reste la
  source.
- Les liens sont **inférés** : un réseau partagé ne prouve pas une dépendance
  applicative, et un upstream NPM hors Docker n’est pas représenté.
- La vue graphique interactive n’est pas incluse ; la première version affiche
  une liste de dépendances.

## Références

- [`ADR-005`](ADR-005-event-history.md) — journal d’événements.
- [`ADR-006`](ADR-006-remote-agent-events.md) — événements des agents.
- [`CATALOG.md`](../CATALOG.md) — API, règles d’inférence et limites.
- Code : `backend/cmd/server/catalog.go`,
  `frontend/src/components/CatalogPanel.tsx`.
