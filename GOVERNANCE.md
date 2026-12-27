# Gouvernance de Homelab Guard

**Version :** 1.0 · **Date :** 2026-12-27

Ce document décrit comment le projet prend ses décisions, qui en est responsable
et comment rejoindre la communauté. Il complète
[`CONTRIBUTING.md`](CONTRIBUTING.md), [`MAINTAINERS.md`](MAINTAINERS.md),
[`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md) et
[`docs/RELEASE-PROCESS.md`](docs/RELEASE-PROCESS.md).

## 1. Principes

- **Logiciel libre et auto-hébergé** : le projet reste utilisable sans service
  cloud obligatoire.
- **Sécurité d’abord** : aucune fonctionnalité ne justifie de dégrader la
  sécurité par défaut.
- **Transparence** : les décisions structurantes sont prises dans des issues ou
  des pull requests publiques, avec une justification.
- **Consensus plutôt que vote** : le vote n’est utilisé qu’en dernier recours.
- **Réduction du facteur bus** : les accès et responsabilités doivent être
  partagés dès que des mainteneurs supplémentaires sont disponibles.

## 2. Rôles

| Rôle | Responsabilités | Droits |
|---|---|---|
| **Utilisateur** | Utilise Guard, signale les bugs, propose des idées. | Issues, discussions. |
| **Contributeur** | Corrige, documente, teste, traduit. | Pull requests, revues informelles. |
| **Réviseur de domaine** | Relit les changements d’un domaine (Docker, Proxmox, sécurité, interface, documentation). | Revue demandée, labels de triage selon délégation. |
| **Mainteneur** | Triage, revue, fusion, publication, réponse aux incidents. | Écriture sur le dépôt, fusion, publication. |
| **Mainteneur principal** | Arbitre les désaccords, porte l’architecture et les versions majeures, modifie la gouvernance. | Décision finale documentée. |

Les personnes actuelles et leurs domaines sont listés dans
[`MAINTAINERS.md`](MAINTAINERS.md).

## 3. Prise de décision

### 3.1 Consensus paresseux

La plupart des changements sont acceptés par **consensus paresseux** :

- une pull request ouverte depuis au moins **72 heures** ;
- aucun blocage motivé d’un mainteneur ;
- au moins **une approbation** d’un mainteneur ;
- tests et documentation requis présents.

Un mainteneur peut bloquer une PR pour un motif technique, sécurité,
compatibilité ou gouvernance. Le blocage doit être explicite et argumenté.

### 3.2 Changements structurants (RFC)

Une **RFC** (issue avec le label `architecture`) est obligatoire pour :

- un changement de protocole agent, de schéma de base ou d’API publique ;
- une rupture de compatibilité ou une dépréciation ;
- l’ajout d’un adaptateur majeur (Kubernetes, Incus, etc.) ;
- une modification de la gouvernance, de la licence ou du modèle de sécurité ;
- une version majeure.

La RFC reste ouverte au moins **7 jours**. La décision est consignée dans
l’issue : acceptée, refusée ou reportée, avec les raisons.

### 3.3 Désaccord

En cas de désaccord persistant :

1. rechercher une solution technique commune dans l’issue ;
2. demander l’avis d’un réviseur de domaine ;
3. à défaut, le mainteneur principal tranche et documente sa décision.

Le désaccord doit rester technique et respectueux ; le
[`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md) s’applique.

## 4. Devenir mainteneur

Un contributeur peut être nommé mainteneur lorsqu’il réunit :

- une contribution régulière et significative (code, tests, documentation,
  revues) sur au moins **trois mois** ;
- une connaissance du domaine concerné ;
- le respect des règles de sécurité et de confidentialité ;
- l’adhésion au code de conduite ;
- une nomination par un mainteneur existant.

La nomination fait l’objet d’une issue publique ouverte **7 jours** aux
commentaires. Elle est acceptée par consensus des mainteneurs existants.

## 5. Retrait et statut émérite

- Un mainteneur inactif depuis **six mois** peut passer au statut **émérite**,
  avec conservation de la reconnaissance et retrait des droits d’écriture.
- Un mainteneur peut être retiré en cas de violation du code de conduite, de
  manquement grave à la sécurité ou de conflit d’intérêts non résolu.
- Le retour au statut actif se fait par nomination selon la section 4.

## 6. Publication et versions

- Les versions suivent le schéma documenté dans
  [`docs/BRANCHES.md`](docs/BRANCHES.md) et
  [`docs/RELEASE-PROCESS.md`](docs/RELEASE-PROCESS.md).
- Un mainteneur assure le rôle de **responsable de publication** pour chaque
  version : tests, notes, images, vérifications et retour arrière.
- Les correctifs de sécurité peuvent être publiés hors cadence, avec une
  divulgation coordonnée.
- Une dépréciation est annoncée au moins une version mineure avant le retrait.

## 7. Sécurité

- Les vulnérabilités se signalent via **GitHub Private Vulnerability
  Reporting**, jamais dans une issue publique (voir
  [`SECURITY.md`](SECURITY.md)).
- Les mainteneurs ne divulguent pas publiquement les détails avant qu’un
  correctif soit disponible.
- Les secrets, jetons et données d’instance ne doivent jamais être publiés dans
  une issue, une PR ou un journal.

## 8. Communication

| Canal | Usage |
|---|---|
| **Issues GitHub** | Bugs, propositions, RFC, suivi des travaux. |
| **Discussions GitHub** | Questions, idées, entraide (si activé). |
| **Pull requests** | Revue de code et de documentation. |
| **Security Advisories** | Vulnérabilités et divulgation coordonnée. |

Les canaux publics ne remplacent pas un support commercial : les mainteneurs
répondent au mieux de leurs disponibilités, sans engagement de délai.

## 9. Accès et continuité

- Les droits d’administration du dépôt et de publication des images sont
  limités aux mainteneurs qui en ont besoin.
- Lorsque plusieurs mainteneurs existent, au moins deux doivent pouvoir
  publier une version et accéder aux sauvegardes nécessaires.
- Les secrets d’infrastructure ne sont jamais stockés dans le dépôt.

## 10. Modification de la gouvernance

Toute modification de ce document suit le processus RFC :

1. pull request avec le label `architecture` ;
2. commentaires ouverts **7 jours** ;
3. consensus des mainteneurs ;
4. mise à jour de la version et de la date en tête du document.

---

## Documents liés

- [`CONTRIBUTING.md`](CONTRIBUTING.md) — contribuer, tests et conventions.
- [`MAINTAINERS.md`](MAINTAINERS.md) — mainteneurs et domaines.
- [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md) — règles communautaires.
- [`SUPPORT.md`](SUPPORT.md) — obtenir de l’aide.
- [`SECURITY.md`](SECURITY.md) — signalement des vulnérabilités.
- [`docs/RELEASE-PROCESS.md`](docs/RELEASE-PROCESS.md) — publier une version.
- [`docs/ROADMAP.md`](docs/ROADMAP.md) — direction du projet.
