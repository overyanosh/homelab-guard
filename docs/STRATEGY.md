# Stratégie d'évolution de Homelab Guard — Vision Open Source

**HOMELAB GUARD**  
*The open-source control plane for your homelab.*

**Administrer · Superviser · Sécuriser · Automatiser**

> Administration : Docker, Podman, Proxmox, agents, stacks.  
> Supervision : santé, performances, dépendances, alertes.  
> Sécurité : audit, conformité, vulnérabilités, résilience.  
> Intelligence : IA, diagnostic, automatisation, remédiation.

**Une seule plateforme, quatre responsabilités.**

---

## Positionnement

Homelab Guard ne doit pas chercher à être le meilleur outil dans chacune des
quatre catégories prises isolément. Il doit devenir le meilleur outil pour
**comprendre et administrer globalement un homelab, quel que soit son
environnement**. C'est là que se trouve la différenciation.

Le projet est construit comme un **projet Open Source communautaire**, avec une
architecture suffisamment solide pour accueillir des contributeurs, des
intégrations et des usages très différents — pas comme un outil personnel auquel
on ajoute progressivement des fonctionnalités.

## Six principes fondateurs

| Principe | Conséquence |
|---|---|
| **Self-hosted first** | Aucune dépendance obligatoire au cloud. |
| **Open source réellement accessible** | Installation et fonctionnement documentés. |
| **Multi-environnement** | Docker, Podman, Proxmox et extensions. |
| **Security by design** | Privilèges minimaux, traçabilité, validation. |
| **AI optional** | Toutes les fonctions essentielles restent utilisables sans IA. |
| **User-controlled** | L'administrateur conserve le contrôle des opérations. |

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
| **C — Sécurité** | Guard Security Center : configuration, vulnérabilités, conformité, résilience. |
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
3. **Services** : disponibilité, healthchecks, dépendances, temps de réponse.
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

**Guard Security Center** a quatre missions :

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

Le fonctionnement **multi-endpoints** actuel est conservé : chaque utilisateur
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
> demande une action. L'autorisation doit être vérifiée par le backend,
> indépendamment du modèle.

---

## Ce que Guard ne cherche pas à être

- Le meilleur outil isolé de chaque catégorie.
- Un control plane dépendant obligatoirement du cloud.
- Un outil dont les fonctions essentielles dépendent de l'IA.
- Un point de défaillance unique pour l'infrastructure.

## Références d'inspiration

- `vigil.edcs.app` — inspiration pour la vue globale de supervision.
- `defendly.ai` — inspiration pour le positionnement du Security Center.

Ces références sont citées comme sources d'inspiration, pas comme dépendances.

## Documents liés

- [`ROADMAP.md`](ROADMAP.md) — phases et jalons 2026-2027.
- [`AI.md`](AI.md) — agent IA, endpoints et modèles.
- [`SECURITY.md`](SECURITY.md) — durcissement et réponse à incident.
- [`SSH-BASTION.md`](SSH-BASTION.md) — bastion SSH et vérification TOFU.
- [`BACKUP-RESTORE.md`](BACKUP-RESTORE.md) — sauvegarde et restauration.
- [`BRANCHES.md`](BRANCHES.md) — branches, versionnement et publication.
