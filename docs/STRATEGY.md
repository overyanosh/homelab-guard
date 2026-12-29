# Stratégie d'évolution de Homelab Guard — Vision du logiciel libre

**HOMELAB GUARD**  
*Le plan de contrôle pour votre homelab, en logiciel libre.*

**Administrer · Superviser · Sécuriser · Automatiser**

> Administration : Docker, Podman, Proxmox, agents, stacks.  
> Supervision : santé, performances, dépendances, alertes.  
> Sécurité : audit, conformité, vulnérabilités, résilience.  
> Intelligence : IA, diagnostic, automatisation, remédiation.

**Une seule plateforme, quatre responsabilités.**

> Ce document décrit l'**architecture cible** et la direction du projet. L'état
> réellement implémenté, les diagrammes et les écarts sont décrits dans
> [`ARCHITECTURE.md`](ARCHITECTURE.md).

---

## Positionnement

Homelab Guard ne doit pas chercher à être le meilleur outil dans chacune des
quatre catégories prises isolément. Il doit devenir le meilleur outil pour
**comprendre et administrer globalement un homelab, quel que soit son
environnement**. C'est là que se trouve la différenciation.

Le projet est construit comme un **projet communautaire de logiciel libre**, avec une
architecture suffisamment solide pour accueillir des contributeurs, des
intégrations et des usages très différents — pas comme un outil personnel auquel
on ajoute progressivement des fonctionnalités.

## Six principes fondateurs

| Principe | Conséquence |
|---|---|
| **Auto-hébergement d'abord** | Aucune dépendance obligatoire au cloud. |
| **Logiciel libre réellement accessible** | Installation et fonctionnement documentés. |
| **Multi-environnement** | Docker, Podman, Proxmox et extensions. |
| **Sécurité dès la conception** | Privilèges minimaux, traçabilité, validation. |
| **IA optionnelle** | Toutes les fonctions essentielles restent utilisables sans IA. |
| **Contrôlé par l'utilisateur** | L'administrateur conserve le contrôle des opérations. |

Deux principes sont particulièrement structurants :

- **L'IA ne doit jamais devenir une dépendance fonctionnelle.** Un homelab doit
  rester administrable lorsque les API externes sont indisponibles, que le
  fournisseur IA tombe ou que le modèle local est arrêté.
- **Homelab Guard ne doit pas devenir un point de défaillance unique** pour les
  autres services. Guard doit pouvoir surveiller et administrer une
  infrastructure sans être indispensable à son fonctionnement.

## Les quatre piliers

| Pilier | Responsabilité |
|---|---|
| **A — Administration** | Socle fonctionnel : nœuds, stacks, mises à jour, sauvegardes, bastion. |
| **B — Supervision** | Comprendre l'infrastructure et distinguer santé technique et disponibilité réelle. |
| **C — Sécurité** | Centre de sécurité Guard : configuration, vulnérabilités, conformité, résilience. |
| **D — Intelligence** | Agent IA transversal, diagnostic, remédiation et approbation. |

---

## Pilier A — Administration

**Objectif :** permettre de gérer l'ensemble de son infrastructure depuis un
point central.

| Fonctionnalité | Priorité |
|---|---|
| Docker / Podman multi-nœuds | **P0** |
| Gestion des stacks Compose | **P0** |
| Gestion Proxmox | P1 |
| Bastion SSH | P1 |
| Gestion des mises à jour | **P0** |
| Gestion des sauvegardes | P1 |
| Catalogue de services | P1 |
| Gestion des dépendances | P1 |

Il ne faut pas multiplier immédiatement les intégrations. Il faut d'abord définir
une **interface d'intégration commune**, afin de pouvoir ajouter ensuite
Kubernetes, LXC, Incus ou d'autres technologies sans reconstruire le cœur du
produit.

### Architecture à adaptateurs

Le cœur de Guard connaît les concepts de **nœud**, **service**, **action** et
**état**. Les adaptateurs savent comment les traduire en opérations Docker,
Podman ou Proxmox.

```
Cœur Guard
  nœud · service · action · état
        │
        ├── Adaptateur Docker
        ├── Adaptateur Podman
        ├── Adaptateur Proxmox
        └── Extensions futures (Kubernetes, LXC, Incus…)
```

---

## Pilier B — Supervision

C'est probablement le pilier qui mérite le plus d'investissement après la
consolidation. La vue globale de l'infrastructure est regroupée en quatre
niveaux :

1. **Infrastructure** : disponibilité des machines, CPU, RAM, stockage, réseau.
2. **Plateforme** : Docker, Podman, Proxmox, agents.
3. **Services** : disponibilité, contrôles de santé, dépendances, temps de réponse.
4. **Expérience utilisateur** : un service est-il réellement accessible et
   fonctionnel ?

La distinction entre **santé technique** et **disponibilité réelle** est
essentielle : un conteneur peut être `running` alors que le service est
inutilisable.

Fonctionnalités complémentaires :

- historique des métriques ;
- système de seuils et d'alertes ;
- événements corrélés ;
- tableaux de disponibilité ;
- rapports de maintenance.

Pour éviter de réimplémenter des moteurs existants, privilégier les intégrations
avec **Prometheus**, **Grafana** et éventuellement **Uptime Kuma**.

---

## Pilier C — Sécurité

**Le Centre de sécurité Guard** a quatre missions :

### 1. Configuration

- conteneurs privilégiés ;
- montage du socket Docker ;
- utilisation de `root` ;
- ports exposés ;
- secrets en clair ;
- configurations dangereuses.

### 2. Vulnérabilités

- images obsolètes ;
- CVE des images ;
- dépendances vulnérables ;
- versions non maintenues.

### 3. Conformité

- CIS Docker Benchmark ;
- contrôles de durcissement Linux ;
- contrôles de sécurité des agents ;
- bonnes pratiques réseau.

### 4. Résilience

- état des sauvegardes ;
- capacité de restauration ;
- dépendances critiques ;
- points de défaillance uniques ;
- disponibilité des moyens de récupération.

**Un score de sécurité n'est pas une garantie.** Chaque constat doit être
accompagné de sa preuve, de sa gravité et de ses limites.

---

## Pilier D — Intelligence artificielle

Le fonctionnement **multi-points de terminaison** actuel est conservé : chaque utilisateur
doit pouvoir utiliser son propre fournisseur. L'architecture d'outils IA est
indépendante des modèles.

```
Agent IA Guard
  Planification, raisonnement, orchestration
        │
        ├── Outils Administration
        ├── Outils Supervision
        ├── Outils Sécurité
        └── Outils Résilience
        │
Moteur de politiques et d'approbation
  Droits, validation, limites, audit
        │
Adaptateurs d'infrastructure
  Docker · Podman · Proxmox · SSH · API externes
```

Cinq capacités sont développées progressivement :

1. comprendre l'état global du homelab ;
2. identifier les anomalies ;
3. expliquer leurs causes probables ;
4. préparer un plan de correction ;
5. exécuter les corrections après autorisation.

> **Règle importante :** l'IA ne doit jamais pouvoir contourner le moteur de
> permissions parce qu'elle est administratrice ou parce qu'un utilisateur lui
> demande une action. L'autorisation doit être vérifiée par le serveur,
> indépendamment du modèle.

---

## 3. Stratégie technique — consolider avant d'élargir

C'est probablement la décision la plus importante pour la pérennité du projet.

Il ne s'agit pas d'une refonte complète : l'architecture **Go + React + agents
distants** est une base cohérente. Cinq chantiers structurent la consolidation.

### A. Un cœur métier indépendant des technologies

Organisation logique cible :

```text
homelab-guard/
├── backend/
│   ├── core/
│   │   ├── infrastructure/
│   │   ├── services/
│   │   ├── policies/
│   │   ├── events/
│   │   └── audit/
│   ├── adapters/
│   │   ├── docker/
│   │   ├── podman/
│   │   ├── proxmox/
│   │   ├── ssh/
│   │   └── integrations/
│   ├── modules/
│   │   ├── administration/
│   │   ├── monitoring/
│   │   ├── security/
│   │   ├── backup/
│   │   └── ai/
│   └── api/
├── agent/
├── frontend/
├── docs/
├── deploy/
├── tests/
└── .github/
```

Cette arborescence est une **cible**, pas une réorganisation à imposer
immédiatement. Elle sépare :

- les règles métier ;
- les technologies prises en charge ;
- les modules fonctionnels ;
- les interfaces utilisateurs.

Bénéfice : un contributeur qui développe l'intégration Incus ne devrait pas avoir
à comprendre tout le fonctionnement de l'agent IA.

### B. Formaliser les contrats des agents

Le protocole agent est une **API publique interne au projet**. Il doit garantir :

- la compatibilité entre versions ;
- la négociation des capacités ;
- l'authentification individuelle ;
- la révocation ;
- la rotation des certificats ;
- la détection des agents obsolètes ;
- la mise à jour contrôlée.

Versionner explicitement le protocole et documenter chaque message.

### C. Définir un moteur de politiques commun

Composant transversal pour toutes les opérations sensibles :

| Opération | Règle |
|---|---|
| Lire les métriques | Autorisation lecture |
| Lire les journaux | Autorisation lecture |
| Redémarrer un service | Permission opérateur |
| Modifier Compose | Approbation |
| Supprimer une VM | Approbation renforcée |
| Modifier les règles réseau | Approbation renforcée |
| Action IA | Même contrôle que l'action humaine |

Gérer aussi les opérations irréversibles, les délais d'approbation et les
conflits entre actions simultanées.

### D. Priorité à l’événementiel plutôt qu’à l’interrogation périodique généralisée

Pour la supervision et les agents, privilégier progressivement une architecture
événementielle :

1. Un agent signale une modification d'état.
2. Le serveur enregistre l'événement.
3. Les modules concernés sont notifiés.
4. Le moteur de supervision actualise les informations.
5. Le moteur d'alertes évalue les conditions.

Cela évite de multiplier les interrogations inutiles et permet de corréler les
événements. Conserver l'interrogation périodique pour les systèmes qui ne proposent pas
d'événements fiables.

### E. Tester les scénarios de panne

Au-delà des tests unitaires, couvrir les scénarios suivants :

- serveur Guard indisponible ;
- agent déconnecté pendant une opération ;
- hôte local inaccessible ;
- base SQLite indisponible ;
- fournisseur IA indisponible ;
- nouvelle image Docker défectueuse ;
- mise à jour interrompue ;
- perte de la clé de chiffrement ;
- restauration après corruption.

C'est indispensable pour un outil qui administre des infrastructures réelles.

---

## 4. Construire une véritable communauté du logiciel libre

Un projet de logiciel libre ne devient pas communautaire simplement parce que son code
est public. Il faut permettre aux autres de comprendre, utiliser, tester,
proposer et maintenir le logiciel.

### A. Gouvernance

Documents à formaliser progressivement :

| Document | Fonction |
|---|---|
| `CONTRIBUTING.md` | Comment contribuer |
| `CODE_OF_CONDUCT.md` | Règles communautaires |
| `GOVERNANCE.md` | Organisation et décisions |
| `MAINTAINERS.md` | Responsabilités |
| `docs/ROADMAP.md` | Direction du projet |
| `docs/RELEASE-PROCESS.md` | Processus de publication |
| `SECURITY.md` | Signalement des vulnérabilités |
| `docs/ARCHITECTURE.md` | Architecture générale |

Ces documents sont en place depuis la version **0.9.77**.

La licence **Apache 2.0** déjà annoncée est un bon choix pour faciliter les
contributions et les réutilisations.

Prévoir une politique **DCO ou CLA**, avec une préférence initiale pour le
**DCO**, plus léger à administrer.

Ces pratiques rejoignent les recommandations de l'**OpenSSF Best Practices
Working Group**.

### B. Une organisation de contribution progressive

| Niveau | Rôle |
|---|---|
| **Utilisateur** | Teste le logiciel, rapporte les bugs et propose des fonctionnalités. |
| **Contributor** | Corrige des bugs, améliore la documentation et ajoute des tests. |
| **Maintainer** | Examine les PR, valide les évolutions et accompagne les contributeurs. |
| **Core Maintainer** | Décide des orientations architecturales et des versions majeures. |

Éviter de tout centraliser durablement sur une seule personne. L'objectif est de
faire émerger des **mainteneurs spécialisés** : Docker, Proxmox, sécurité,
interface, documentation.

### C. Une organisation GitHub orientée communauté

- **Discussions** pour les idées et les questions générales ;
- **Issues** pour les bugs et les fonctionnalités ;
- **Demandes de tirage** pour les contributions ;
- **Projects** pour la feuille de route ;
- **Security Advisories** pour les vulnérabilités.

Prévoir des templates d'issues bien conçus et les labels suivants :

`good-first-issue`, `help-wanted`, `security`, `architecture`, `documentation`,
`monitoring`, `ai`, `breaking-change`.

Cela permet aux nouveaux contributeurs de trouver rapidement où intervenir.

### D. Une politique de versions claire

| Version | Signification |
|---|---|
| **0.x** | Développement et changements encore importants |
| **1.0** | Première version stable et contractuelle |
| **1.x** | Ajouts compatibles |
| **2.0** | Changements incompatibles annoncés |

Cadence de publication réaliste : une version stable toutes les **6 à 8
semaines**, avec des correctifs de sécurité dès que nécessaire.

Chaque publication doit disposer de **notes de version**, d'une **procédure de mise à
jour** et d'une **procédure de retour arrière**.

---

## Ce que Guard ne cherche pas à être

- Le meilleur outil isolé de chaque catégorie.
- Un control plane dépendant obligatoirement du cloud.
- Un outil dont les fonctions essentielles dépendent de l'IA.
- Un point de défaillance unique pour l'infrastructure.

## Références d'inspiration

- `vigil.edcs.app` — inspiration pour la vue globale de supervision.
- `defendly.ai` — inspiration pour le positionnement du Centre de sécurité.

Ces références sont citées comme sources d'inspiration, pas comme dépendances.

## Documents liés

- [`ARCHITECTURE.md`](ARCHITECTURE.md) — architecture actuelle, cible et diagrammes.
- [`ROADMAP.md`](ROADMAP.md) — phases et jalons 2026-2027.
- [`AI.md`](AI.md) — agent IA, points de terminaison et modèles.
- [`SECURITY.md`](SECURITY.md) — durcissement et réponse à incident.
- [`SSH-BASTION.md`](SSH-BASTION.md) — bastion SSH et vérification TOFU.
- [`BACKUP-RESTORE.md`](BACKUP-RESTORE.md) — sauvegarde et restauration.
- [`BRANCHES.md`](BRANCHES.md) — branches, versionnement et publication.
