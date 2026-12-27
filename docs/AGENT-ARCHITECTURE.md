# Architecture cible de l’agent Guard

Cette page décrit la vision d’évolution de l’agent, indépendamment du langage ou
du mode de déploiement. Elle complète [`ARCHITECTURE.md`](ARCHITECTURE.md),
[`NODES.md`](NODES.md), [`PROXMOX-AGENT.md`](PROXMOX-AGENT.md) et
[`SECURITY.md`](SECURITY.md).

## Principes

- **Connexion sortante uniquement** : l’agent initie le WSS vers Guard. Guard
  n’ouvre jamais de connexion directe vers l’hôte géré.
- **Mode d’installation distinct des capacités** : « conteneur » ou « Linux
  natif » décrit l’installation ; `ssh`, `docker`, `exec`, `proxmox` et les
  futures capacités décrivent ce que l’agent peut faire.
- **Capacités autorisées par le serveur** : Guard reste autoritaire sur les
  capacités accordées. L’agent croise cette autorisation avec les permissions
  réelles de l’hôte et n’annonce que ce qui est réellement disponible.
- **Moindre privilège par défaut** : un agent Linux natif démarre avec le relais
  SSH. L’accès à un socket Docker rootful est une décision explicite, car il est
  équivalent à un accès root sur l’hôte.
- **Secrets protégés** : identité X25519 persistante, enveloppes SSH liées au
  destinataire, secrets Proxmox locaux, aucun PEM ou token dans les logs ou le
  protocole.
- **Compatibilité progressive** : les agents `docker` et `proxmox` existants
  restent supportés pendant la migration.

## Les cinq couches

### 1. Cœur de l’agent (Agent Core)

**Rôle** : stabiliser le contrat commun entre Guard et tous les agents.

- transport WSS sortant, TLS et enrôlement ;
- identité cryptographique de l’agent et rotation ;
- version du protocole, `request_id`, heartbeat et capacités ;
- gestion des reconnexions et des erreurs ;
- exécution distante générique et arrêt propre des sessions ;
- aucune logique propre à Docker, Podman, Proxmox ou systemd à ce niveau.

**État actuel** : agent Go commun, WebSocket JSON, identité X25519,
enveloppes SSH, heartbeat et capacités autorisées. Le contrat est versionné
(`1.0`) avec handshake `hello`/`registered` ; voir
[`AGENT-PROTOCOL.md`](AGENT-PROTOCOL.md).

**Cible** : tests de contrat entre Guard et l’agent, capacités négociées plus
finement et politique de dépréciation outillée.

### 2. Adaptateur Linux (Linux Adapter)

**Rôle** : représenter l’hôte Linux lui-même, indépendamment des conteneurs.

- inventaire : distribution, noyau, architecture, hostname, interfaces ;
- systemd : état du système, services, unités et journaux ;
- ressources : CPU, mémoire, charge, disques, systèmes de fichiers ;
- réseau : adresses, routes, DNS, liens et erreurs ;
- informations de sécurité : mises à jour disponibles, état de l’horloge,
  paramètres sensibles.

**État actuel** : heartbeat minimal et relais SSH. Aucune métrique système
détaillée n’est encore collectée.

**Cible** : page de surveillance des hôtes, avec collecte à la demande ou
périodique, sans accord implicite de privilèges supplémentaires. Les métriques
lisibles par l’utilisateur de l’agent restent accessibles ; les commandes
privilégiées devront être explicitement autorisées.

### 3. Adaptateurs de conteneurs (Container Adapters)

**Rôle** : exposer une interface commune aux moteurs de conteneurs.

- inventaire des conteneurs, images, réseaux, volumes et stacks ;
- cycle de vie, journaux, `exec` et mises à jour ;
- capacités communes et différences explicites Docker/Podman ;
- compatibilité avec les installations conteneurisées et natives ;
- refus propre des opérations si le moteur ou l’autorisation manque.

**État actuel** : Docker et Podman partagent déjà une grande partie du client
Docker-compatible ; l’agent détecte le moteur et Guard filtre les nœuds selon
la capacité `docker`. Les différences de socket, de rootless et de cycle de vie
ne sont pas encore abstraites dans une interface dédiée.

**Cible** : adapters Docker et Podman derrière un contrat commun, avec
spécificités exposées comme capacités ou options, sans masquer les différences
de sécurité.

### 4. Adaptateur d’infrastructure (Infrastructure Adapter)

**Rôle** : intégrer les infrastructures autres que les conteneurs.

- Proxmox VE : nœuds, VM/LXC, snapshots, tâches et API ;
- SSH : relais de sessions, clés, vérification des hôtes et audit ;
- futures intégrations : réseau, stockage, hyperviseurs ou appliances ;
- autorisations dédiées par capacité et par hôte.

**État actuel** : Proxmox passe par un agent dédié/natif et le bastion SSH par
un agent relais. Les enveloppes SSH et le TOFU sont en place. L’agent Proxmox
apparaît désormais comme un agent Linux natif doté de la capacité Proxmox.

**Cible** : modèles d’autorisation explicites par fournisseur et par ressource,
audit des sessions SSH et des opérations Proxmox, sans donner à Guard un accès
réseau direct aux infrastructures.

### 5. Moteur de politiques (Policy Engine)

**Rôle** : centraliser les décisions d’autorisation, de validation et d’audit.

- RBAC OIDC commun à toutes les opérations ;
- politiques par capacité, nœud, hôte, stack et service ;
- confirmations explicites pour les actions critiques ;
- validation centralisée des configurations et des commandes ;
- journal d’audit corrélé aux sessions et aux actions ;
- approbations éventuelles pour les opérations sensibles.

**État actuel** : RBAC réparti entre middleware, routes administrateur, services
critiques et approbations IA. Les capacités d’agent sont contrôlées côté serveur
et côté agent, mais il n’existe pas encore de moteur de politiques unique.

**Cible** : un point de décision unique, testable et auditable, qui reçoit le
contexte (utilisateur, rôle, nœud, capacité, ressource, action) et renvoie une
décision explicite. Les agents restent responsables de l’exécution et des
permissions locales ; le Policy Engine ne remplace pas les protections système.

## Flux cible

```text
Navigateur
   │ HTTPS / WSS
   ▼
Guard  ── Policy Engine (RBAC, capacités, validations, audit)
   │ WSS sortant déjà établi par l’agent
   ▼
Agent Core
   ├── Linux Adapter        → inventaire, systemd, ressources, réseau
   ├── Container Adapter    → Docker / Podman
   ├── Infrastructure       → Proxmox / SSH
   └── exécution locale     → permissions système réelles
```

## Règles de sécurité

- Guard ne se connecte jamais directement à une cible SSH ou à l’API Proxmox
  lorsqu’un agent relais est requis.
- Un socket Docker rootful doit être activé explicitement et documenté comme
  root-equivalent. Aucun socket proxy n’est ajouté par défaut.
- Un agent sans capacité Docker ne peut pas exécuter les API de gestion Docker,
  même si son heartbeat est manipulé.
- Les métriques système ne doivent pas justifier à elles seules des privilèges
  d’administration.
- Toute nouvelle capacité doit être ajoutée au modèle, testée côté serveur et
  côté agent, puis documentée.

## Étapes de livraison

1. **Agent Core** : formaliser le contrat et les capacités, préserver la
   compatibilité des agents existants.
2. **Linux Adapter** : inventaire et métriques système, sans privilèges
   supplémentaires par défaut.
3. **Container Adapters** : interface commune Docker/Podman et différences
   explicites.
4. **Infrastructure Adapter** : unifier Proxmox et SSH autour d’autorisations
   dédiées.
5. **Policy Engine** : centraliser les décisions et l’audit, sans déplacer les
   permissions système dans Guard.
