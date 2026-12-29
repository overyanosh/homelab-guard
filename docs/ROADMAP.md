# 🗺️ Feuille de route Homelab Guard

**Décembre 2026 → Décembre 2027**

> Feuille de route indicative : les phases, versions cibles et priorités peuvent évoluer
> selon les retours, les incidents et les contributions. Les cases sont cochées
> à chaque livraison.
>
> Cette feuille de route applique la stratégie décrite dans
> [`STRATEGY.md`](STRATEGY.md).
>
> Version de référence : **0.13.16** · Dernière mise à jour : **2026-12-29**
>
> Légende : `[ ]` planifié · `[x]` livré

## Vue d'ensemble

| Phase | Mois | Versions | Objectif |
|---|---|---|---|
| **1 — Fondations** | 1 à 3 | v0.10 → v0.11 | Un socle fiable et accueillant pour les contributeurs. |
| **2 — Visibilité** | 4 à 6 | v0.12 → v0.13 | Comprendre l'infrastructure depuis Guard. |
| **3 — Protection** | 7 à 9 | v0.14 → v0.15 | Faire de Guard un outil de protection de l'infrastructure. |
| **4 — Intelligence** | 10 à 12 | v0.16 → v1.0 | Une plateforme complète, documentée et exploitable durablement. |

---

## Phase 1 — Fondations

**Mois 1 à 3 · v0.10 → v0.11**

**Objectif :** disposer d'un socle fiable et accueillant pour les contributeurs.

- [x] Sécurisation WebSocket et SSH.
- [x] Consolidation RBAC.
- [x] Fiabilisation des mises à jour et rollbacks.
- [x] Audit des API.
- [x] Formalisation du protocole agent.
- [x] Tests d'intégration.
- [x] Gouvernance communautaire.

---

## Phase 2 — Visibilité

**Mois 4 à 6 · v0.12 → v0.13**

**Objectif :** comprendre l'infrastructure depuis Guard.

- [x] Catalogue de services.
- [x] Graphe de dépendances sémantiques dirigées (labels, Compose, environnement, NPM, corrections manuelles) avec impact, ordre de redémarrage et vue graphique.
- [ ] Supervision des nœuds.
- [x] Historique des événements (moteur local, agents distants et déploiements Compose).
- [ ] Système d'alertes.
- [ ] Premières intégrations Prometheus.

---

## Phase 3 — Protection

**Mois 7 à 9 · v0.14 → v0.15**

**Objectif :** faire de Guard un outil de protection de l'infrastructure.

- [ ] Centre de sécurité.
- [ ] Analyse des configurations Docker.
- [ ] Intégration scanner de vulnérabilités.
- [ ] Contrôles de durcissement.
- [ ] mTLS interne NPM ↔ Guard (durcissement recommandé, non bloquant).
- [ ] Vérification des sauvegardes.
- [ ] Rapports de sécurité.

---

## Phase 4 — Intelligence

**Mois 10 à 12 · v0.16 → v1.0**

**Objectif :** une plateforme complète, documentée et exploitable durablement.

- [ ] Agent IA transversal.
- [ ] Diagnostic multi-services.
- [ ] Analyse d'impact.
- [ ] Plans de remédiation.
- [ ] Approbation avancée.
- [ ] Stabilisation API et protocole.
- [ ] Première version stable si les critères sont atteints.

> La publication de la **v1.0** reste conditionnée par l'atteinte des critères
> de stabilité et de qualité définis avant la phase 4.

---

## Principes de pilotage

- **Fiabilité d'abord** : sécurité, sauvegardes et rollbacks avant les nouvelles
  fonctionnalités.
- **Petites livraisons** : une phase = plusieurs jalons de version, avec une
  revue en fin de phase.
- **Traçabilité** : chaque case cochée doit être couverte par la documentation,
  les tests et une entrée dans `CHANGES.md`.
- **Communauté** : les retours et contributions sont pris en compte à chaque
  revue de la feuille de route.

## Documents liés

- [`ARCHITECTURE.md`](ARCHITECTURE.md) — architecture actuelle et cible.
- [`STRATEGY.md`](STRATEGY.md) — positionnement et principes fondateurs.
- [`BRANCHES.md`](BRANCHES.md) — branches, versionnement et publication.
- [`SECURITY.md`](SECURITY.md) — durcissement et réponse à incident.
- [`SSH-BASTION.md`](SSH-BASTION.md) — bastion SSH et vérification TOFU.
- [`AI.md`](AI.md) — agent IA, points de terminaison et modèles.
- [`BACKUP-RESTORE.md`](BACKUP-RESTORE.md) — sauvegarde et restauration.
