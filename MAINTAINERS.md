# Mainteneurs

**Dernière mise à jour :** 2026-12-27

Ce document liste les responsabilités opérationnelles. Les règles de nomination,
de retrait et de décision sont dans [`GOVERNANCE.md`](GOVERNANCE.md).

## Mainteneurs actuels

| Personne | Rôle | Domaines | GitHub |
|---|---|---|---|
| **overyanosh** | Mainteneur principal | Architecture, backend Go, agents, sécurité, publications, documentation | [@overyanosh](https://github.com/overyanosh) |

Le projet est actuellement porté par un mainteneur principal. L’objectif est de
faire émerger des mainteneurs spécialisés (Docker, Proxmox, sécurité, interface,
documentation) conformément à [`docs/STRATEGY.md`](docs/STRATEGY.md).

## Responsabilités

Un mainteneur :

- triage les issues et applique les labels ;
- relit et fusionne les pull requests après tests ;
- garantit la cohérence de la documentation et des notes de version ;
- veille à la sécurité, à la compatibilité et au respect du code de conduite ;
- assure ou délègue le rôle de responsable de publication ;
- répond aux signalements de sécurité via GitHub Private Vulnerability
  Reporting ;
- documente les décisions structurantes dans les issues ou les RFC.

## Disponibilité

La maintenance est assurée **au mieux**, sans engagement de délai. Les
signalements de sécurité et les régressions bloquantes sont traités en priorité.

## Domaines recherchés

Les contributions suivantes peuvent conduire à un rôle de réviseur puis de
mainteneur :

- adaptateurs Docker/Podman et compatibilité des moteurs ;
- intégration Proxmox et infrastructure ;
- sécurité, durcissement et audit ;
- interface React, accessibilité et internationalisation ;
- documentation, traduction et parcours d’installation ;
- tests d’intégration et outillage CI.

## Accès et continuité

- Le dépôt GitHub et la publication GHCR sont contrôlés par le mainteneur
  principal.
- Les secrets d’infrastructure ne sont jamais stockés dans le dépôt.
- Lorsque plusieurs mainteneurs seront nommés, au moins deux devront pouvoir
  publier une version et restaurer les sauvegardes nécessaires.

## Contacts

- **Code de conduite** : contacter un mainteneur en privé via GitHub.
- **Vulnérabilités** : GitHub Private Vulnerability Reporting
  (voir [`SECURITY.md`](SECURITY.md)).
- **Support** : voir [`SUPPORT.md`](SUPPORT.md).
