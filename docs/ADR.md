# Journal des décisions d'architecture (ADR) — Homelab Guard

Ce journal conserve les décisions structurantes du projet, leur contexte et leurs
compromis. Il explique **pourquoi** l'architecture actuelle est ce qu'elle est,
pas seulement comment elle fonctionne.

Une décision acceptée n'est jamais réécrite : si elle doit évoluer, un nouvel ADR
la **remplace** et référence l'ancien.

## Statuts

| Statut | Signification |
|---|---|
| **Proposé** | Décision en discussion, non encore appliquée. |
| **Accepté** | Décision validée et appliquée dans le code. |
| **Remplacé** | Décision conservée pour l'historique, remplacée par un ADR plus récent. |

## Index

| ADR | Sujet | Statut | Date |
|---|---|---|---|
| [ADR-001](adr/ADR-001-go-react-python.md) | Serveur Go, interface React et worker IA Python | Accepté | 2026-11-24 |
| [ADR-002](adr/ADR-002-ssh-bastion.md) | Bastion SSH web et coffre de clés | Accepté | 2026-11-24 |
| [ADR-003](adr/ADR-003-remote-agent.md) | Agent distant à connexion sortante | Accepté | 2026-11-26 |
| [ADR-004](adr/ADR-004-container-update-pipeline.md) | Pipeline de mise à jour des conteneurs | Accepté | 2026-12-01 |
| [ADR-005](adr/ADR-005-event-history.md) | Journal d’événements de l’infrastructure | Accepté | 2026-12-28 |
| [ADR-006](adr/ADR-006-remote-agent-events.md) | Événements Docker des agents distants | Accepté | 2026-12-28 |
| [ADR-007](adr/ADR-007-service-catalog.md) | Catalogue de services calculé à la demande | Accepté | 2026-12-28 |
| [ADR-008](adr/ADR-008-transactional-rollback.md) | Mise à jour transactionnelle et retour arrière manuel | Accepté | 2026-12-28 |
| [ADR-009](adr/ADR-009-semantic-dependencies.md) | Dépendances sémantiques dirigées | Accepté | 2026-12-29 |

## Format d'un ADR

Chaque décision suit la structure suivante :

| Rubrique | Contenu |
|---|---|
| **Statut** | Proposé, accepté ou remplacé. |
| **Date** | Date de la décision (format ISO `AAAA-MM-JJ`). |
| **Contexte** | Problème à résoudre, contraintes et forces en présence. |
| **Décision** | Choix retenu, formulé de manière affirmative. |
| **Alternatives** | Solutions étudiées et raisons de leur rejet. |
| **Conséquences positives** | Bénéfices attendus et constatés. |
| **Conséquences négatives** | Compromis, limites et coûts acceptés. |
| **Références** | Code, documentation, versions et commits concernés. |

## Ajouter un ADR

1. Prendre le numéro suivant (`ADR-005`, etc.).
2. Créer `docs/adr/ADR-00N-sujet-court.md` à partir du format ci-dessus.
3. Ajouter la ligne correspondante dans l'index.
4. Relier l'ADR aux documents et au code concernés.
5. Pour remplacer une décision : passer l'ancien statut à **Remplacé**, pointer
   vers le nouvel ADR, et expliquer le changement dans le nouveau.

## Documents liés

- [`ARCHITECTURE.md`](ARCHITECTURE.md) — architecture actuelle, cible et diagrammes.
- [`STRATEGY.md`](STRATEGY.md) — vision, principes et architecture cible.
- [`SECURITY.md`](SECURITY.md) — modèle de menace et durcissement.
- [`SSH-BASTION.md`](SSH-BASTION.md) — fonctionnement du bastion.
- [`PROXMOX-AGENT.md`](PROXMOX-AGENT.md) — agent Proxmox.
- [`IMAGE-UPDATES.md`](IMAGE-UPDATES.md) — vérification des images.
- [`LABELS.md`](LABELS.md) — politique de mise à jour par étiquettes.
