# Architecture de Homelab Guard

> Version de référence : **0.13.21** · Dernière mise à jour : **2026-12-29**

Ce document décrit l'**architecture réellement implémentée** dans la version
courante, la compare à l'**architecture cible** de [`STRATEGY.md`](STRATEGY.md)
et distingue les fonctionnalités **livrées** de celles qui restent **prévues**.

Il complète :

- [`STRATEGY.md`](STRATEGY.md) — vision, principes et architecture cible ;
- [`ROADMAP.md`](ROADMAP.md) — phases et fonctionnalités planifiées ;
- [`ADR.md`](ADR.md) — décisions structurantes et compromis ;
- [`SECURITY.md`](SECURITY.md) — modèle de menace et durcissement.

> **Règle de lecture.** Le code et les ADR font foi pour l'architecture actuelle.
> `STRATEGY.md` décrit la cible, pas l'état présent. Une fonctionnalité n'est
> « livrée » que si elle est présente dans le code et documentée.

---

## 1. Vue d'ensemble

Homelab Guard est un **plan de contrôle auto-hébergé** livré sous forme d'un
conteneur unique :

- un **serveur Go** (`backend/`) qui expose l'API HTTP et les WebSockets, applique
  l'authentification, orchestre les opérations et sert l'interface ;
- une **SPA React/TypeScript** (`frontend/`) compilée puis embarquée dans le
  binaire via `go:embed` ;
- un **worker IA Python FastAPI** (`ai-worker/`), processus local sur
  `127.0.0.1:8001`, appelé uniquement par le serveur ;
- une base **SQLite** en mode WAL dans `/data/homelab-guard.db` ;
- des **adaptateurs** vers Docker/Podman, Proxmox, Cloudflare, NPM, AdGuard et
  Tailscale ; le SSH passe par un agent relais, jamais par une connexion sortante
  de Guard vers la cible ;
- des **agents distants** qui se connectent en sortie à Guard pour superviser
  d'autres machines.

Pour les opérations, le navigateur ne parle qu'à Guard ; l'authentification OIDC
le redirige vers le fournisseur d'identité. Les agents ne sont jamais joints en
entrée : ils ouvrent eux-mêmes une connexion WebSocket vers Guard.

---

## 2. Diagramme 1 — Architecture générale

```mermaid
flowchart LR
    subgraph CLIENT["Poste client"]
        B["Navigateur<br/>React / TypeScript"]
    end

    subgraph GUARD["Conteneur Homelab Guard"]
        API["API HTTP Go<br/>:9015"]
        SPA["SPA embarquée<br/>go:embed"]
        WS["WebSocket<br/>/ws/ssh · /ws/exec · /ws/agent"]
        HUB["Hub agents"]
        UPD["Moteur de mise à jour"]
        ADP["Adaptateurs<br/>Docker · Proxmox<br/>Cloudflare · NPM · AdGuard · Tailscale"]
        DB[("SQLite WAL<br/>/data/homelab-guard.db")]
        AI["Worker IA FastAPI<br/>127.0.0.1:8001"]
    end

    subgraph HOST["Hôte Guard et cibles SSH"]
        SOCK["Socket Docker / Podman"]
        SSH["Hôtes SSH cibles"]
    end

    subgraph NODES["Nœuds distants"]
        AGD["Agent Docker<br/>distroless nonroot"]
        AGP["Agent Proxmox<br/>sans socket Docker"]
        SOCKA["Socket Docker local"]
        PVE["API Proxmox VE"]
    end

    subgraph EXT["Services externes"]
        IDP["Fournisseur OIDC"]
        LLM["Point de terminaison IA"]
        APIS["Cloudflare · NPM<br/>AdGuard · Tailscale"]
    end

    B -->|"HTTPS"| API
    API --> SPA
    B <-->|"WSS"| WS
    API --> DB
    API --> HUB
    API --> UPD
    API --> ADP
    API --> AI
    UPD --> ADP
    AI -->|"HTTPS"| LLM
    API <-->|"OIDC"| IDP
    ADP <-->|"socket Unix"| SOCK
    ADP <-->|"HTTPS API"| APIS
    HUB <-->|"WSS sortant"| AGD
    HUB <-->|"WSS sortant"| AGP
    AGD <-->|"socket Unix"| SOCKA
    AGD -->|"SSH clé Ed25519"| SSH
    AGP -->|"SSH clé Ed25519"| SSH
    AGP <-->|"HTTPS local"| PVE
```

Points importants :

- **Un seul point d'entrée public** : navigateur et agents joignent `443` via
  NPM. Guard écoute sur `:9015` **uniquement dans le réseau Docker privé** de
  NPM ; le port n'est pas exposé sur le LAN. Le tunnel Cloudflare, Tailscale ou
  WARP reste devant NPM.
- **Les agents initient leur WSS** vers l'URL publique HTTPS
  (`https://guard.example.com` → `wss://…/ws/agent`) et ne doivent pas utiliser
  `http://<ip-lan>:9015`.
- **Mode d'installation et capacités sont séparés** : un agent Linux natif peut
  être relais SSH, puis recevoir explicitement Docker/Podman ou Proxmox. Les
  capacités autorisées par le serveur sont distinctes de celles annoncées par
  l'agent, qui les croise avec les permissions réelles de l'hôte.
- **mTLS interne NPM ↔ Guard** : durcissement recommandé, non bloquant, à
  planifier. Le déploiement actuel reste protégé par le TLS public NPM et le
  réseau Docker privé ; la liaison interne NPM → Guard est encore en HTTP dans
  ce réseau.
- **Le worker IA est interne** : il n'écoute que sur la boucle locale du
  conteneur et n'est jamais exposé.
- **Les agents sont sortants** : Guard ne se connecte ni à l'agent ni à la cible
  SSH ; c'est l'agent qui ouvre la connexion WebSocket et le TCP/SSH vers la
  cible.
- **La base SQLite ne contient pas les données applicatives** : elle stocke les
  définitions, réglages et secrets chiffrés. Les volumes des applications
  restent hors Guard.
- **Proxmox passe par un agent** : l'agent Proxmox détient le secret du jeton Proxmox et
  joint l'API `:8006` localement ; Guard ne stocke que l'identifiant du jeton,
  jamais son secret.

---

## 3. Diagramme 2 — Sécurité et flux réseau

```mermaid
flowchart TB
    subgraph NET["Internet"]
        U["Navigateur"]
        EDGE["Cloudflare Tunnel<br/>NPM · Tailscale · WARP"]
        IDP["Authentik / OIDC"]
    end

    subgraph LAN["LAN / VPN"]
        G["Guard :9015<br/>réseau Docker privé"]
        AI["Worker IA<br/>127.0.0.1:8001"]
        SOCK["Socket Docker<br/>pouvoir équivalent root"]
        SSH["Hôtes SSH :22"]
        EXT["APIs externes<br/>Cloudflare · NPM<br/>AdGuard · Tailscale"]
        LLM["Point de terminaison IA"]
    end

    subgraph AGENTS["Nœuds supervisés"]
        AG["Agent distant"]
        SOCKA["Socket Docker local"]
        PVE["Proxmox :8006"]
    end

    subgraph SECRETS["Secrets Guard"]
        MK["MASTER_KEY<br/>variable d'environnement"]
        DB[("Secrets chiffrés<br/>AES-256-GCM")]
    end

    U -->|"HTTPS 443"| EDGE
    EDGE -->|"HTTPS / WSS"| G
    U <-->|"redirection OIDC"| IDP
    G <-->|"échange de jetons"| IDP
    G <-->|"HTTPS"| EXT
    G <-->|"HTTP local"| AI
    AI -->|"HTTPS"| LLM
    G <-->|"socket Unix"| SOCK
    AG -->|"WSS sortant + Bearer<br/>mTLS optionnel"| G
    AG <-->|"socket Unix"| SOCKA
    AG -->|"SSH clé Ed25519"| SSH
    AG <-->|"HTTPS local"| PVE
    MK -->|"chiffre"| DB
    G --> DB
```

Principes de sécurité illustrés :

- **Aucun port entrant sur les nœuds** : seul l'agent initie la connexion. Le
  pare-feu des machines supervisées n'a pas à exposer Docker ni un port agent.
- **Le socket Docker n'est jamais exposé sur le réseau** : il reste un socket
  Unix monté dans Guard ou dans l'agent.
- **Deux secrets différents** : le jeton d'enrôlement authentifie l'agent ; la
  `MASTER_KEY` chiffre les secrets stockés. Les deux doivent être protégés
  séparément.
- **mTLS optionnel** : l'agent peut présenter un certificat client
  (`GUARD_CLIENT_CERT`/`GUARD_CLIENT_KEY`) et vérifier l'autorité
  (`GUARD_CA_CERT`). Sans certificat, la connexion reste protégée par TLS et le
  jeton Bearer.
- **WebSocket contrôlés** : les terminaux navigateur (`/ws/exec`, `/ws/ssh`)
  n'acceptent que leur propre origine (`Origin`), les trames sont bornées et
  les agents silencieux depuis plus de 60 s sont déconnectés. Voir
  [`SECURITY.md`](SECURITY.md).
- **Le bastion SSH ne sort pas de Guard** : Guard relaie la session vers
  l'agent déjà enrôlé, qui ouvre lui-même le SSH vers la cible. La clé privée
  SSH est chiffrée dans une enveloppe hybride destinée à l'identité X25519 de
  cet agent ; Guard ne transmet jamais de PEM et le navigateur ne reçoit jamais
  la clé privée.
- **Le worker IA reste local** : seul Guard peut l'appeler ; il ne reçoit que les
  données nécessaires à la requête.

> **Limite importante.** La sécurité de Guard repose sur la protection de son
> accès et de son socket Docker. Une personne qui atteint l'interface sans OIDC,
> ou qui obtient le socket, peut administrer l'infrastructure. Voir
> [`SECURITY.md`](SECURITY.md).

---

## 4. Diagramme 3 — Cycle de vie des agents

```mermaid
stateDiagram-v2
    state "Enrôlement" as Enrolement
    state "Connexion WSS" as Connexion
    state "Authentifié" as Authentifie
    state "En ligne" as EnLigne
    state "Hors ligne" as HorsLigne
    state "Révoqué" as Revoque
    state "Mise à jour" as MiseAJour

    [*] --> Enrolement: jeton créé par un administrateur
    Enrolement --> Connexion: GUARD_SERVER_URL + GUARD_ENROLL_TOKEN
    Connexion --> Authentifie: TLS 1.3, Bearer, mTLS optionnel
    Authentifie --> EnLigne: nœud enregistré
    EnLigne --> EnLigne: heartbeat + commandes
    EnLigne --> HorsLigne: coupure ou timeout
    HorsLigne --> Connexion: reconnexion automatique
    EnLigne --> Revoque: nœud supprimé
    HorsLigne --> Revoque: nœud supprimé
    EnLigne --> MiseAJour: nouvelle image de l'agent
    MiseAJour --> Connexion: redémarrage de l'agent
    Revoque --> [*]

    note right of EnLigne
      Requêtes corrélées par request_id
      Conteneurs, journaux, exec, Proxmox
    end note
```

Étapes :

1. **Enrôlement** — un administrateur crée un jeton dans l'interface. Le jeton
   n'est affiché qu'une fois et doit être créé sur l'instance cible.
2. **Connexion** — l'agent calcule l'URL WebSocket à partir de
   `GUARD_SERVER_URL` (`http` → `ws`, `https` → `wss`) et se connecte à
   `/ws/agent`.
3. **Authentification** — Guard vérifie le jeton Bearer, éventuellement le
   certificat client, puis enregistre le nœud. Un jeton d'une autre instance est
   refusé (`401`).
4. **En ligne** — l'agent envoie des heartbeats et exécute les commandes
   (`request_id`), y compris les flux `exec`. Guard met à jour l'état
   en ligne/hors ligne.
5. **Hors ligne** — une coupure ou un timeout marque le nœud hors ligne ; l'agent
   retente la connexion automatiquement.
6. **Révocation** — la suppression du nœud révoque son jeton et empêche toute
   reconnexion. Il faut recréer un agent et un jeton pour le réintégrer.
7. **Mise à jour** — une nouvelle image d'agent redémarre le conteneur ; l'agent
   se reconnecte avec le même jeton. Vérifier la compatibilité de version avec le
   serveur.

> Le hub d'agents conserve les sessions **en mémoire** : un redémarrage de Guard
> interrompt les sessions en cours, puis les agents se reconnectent.

---

## 5. Diagramme 4 — Cycle de mise à jour

```mermaid
flowchart TD
    A["Détection<br/>tags et digests OCI"] --> B{"Mise à jour disponible ?"}
    B -->|"non"| Z["up-to-date"]
    B -->|"oui"| C["1. Récupération de l'image<br/>pull"]
    C --> D["2. Bac à sable<br/>config :ro, données en volumes vides<br/>guard.sandbox=true"]
    D --> E{"3. Test de non-régression<br/>healthcheck · http · tcp · exec"}
    E -->|"échec"| F["Suppression du bac à sable<br/>production intacte"]
    F --> R["test-failed<br/>journaux + diagnostic IA"]
    E -->|"succès"| G["4. Bascule<br/>ancien renommé et conservé"]
    G --> H{"Démarrage et santé<br/>du remplaçant ?"}
    H -->|"oui"| P["promoted<br/>ancien supprimé"]
    H -->|"non"| Q["rolled-back<br/>ancien restauré automatiquement"]
```

Le pipeline comporte quatre phases :

1. **Détection et récupération** — vérification des étiquettes/digests, cache de
   24 h, puis `pull` de l'image cible.
2. **Bac à sable** — conteneur temporaire avec la configuration inspectée et les
   mêmes réseaux, sans ports publiés. Les montages de configuration sont en
   lecture seule ; pour un service avec état, les volumes de données sont
   remplacés par des volumes anonymes vides. La production continue de tourner.
3. **Non-régression** — le bac à sable doit rester en cours d'exécution et
   réussir la stratégie configurée (`healthcheck`, `http`, `tcp` ou `exec`),
   dans la limite de `guard.test.timeout`.
4. **Bascule avec retour arrière** — en cas d'échec du test, le bac à sable est
   supprimé et la production reste intacte (`test-failed`). Sinon l'ancien
   conteneur est renommé, arrêté proprement (60 s pour un service avec état),
   puis conservé pendant que le remplaçant démarre. Si celui-ci échoue ou devient
   `unhealthy`, il est supprimé et l'ancien conteneur est restauré sous son nom
   d'origine (`rolled-back`). En cas de succès, l'ancien est supprimé
   (`promoted`).

### Créneau automatique

Le planificateur de Guard (activable dans **Réglages → Containers**) exécute ce
pipeline une fois par occurrence de fenêtre, pour les conteneurs
`guard.update.mode=auto`, en local et sur les agents connectés. Les services
critiques et, par défaut, les services avec état sont exclus.

### Ce que le retour arrière ne couvre pas

Le pipeline protège contre une **image qui ne démarre pas**. Il ne protège pas
automatiquement contre :

- une **migration de données** incompatible avec l'ancienne version ;
- une modification de schéma déjà appliquée par la nouvelle version ;
- une corruption de volume ou une suppression de fichiers ;
- un échec survenant **après** la promotion (comportement métier incorrect).

Un retour arrière de conteneur ne restaure **ni les données ni le schéma**. Pour
les services avec état, sauvegarder les volumes avant la mise à jour et prévoir
une procédure de restauration testée. Voir
[`BACKUP-RESTORE.md`](BACKUP-RESTORE.md) et [`SECURITY.md`](SECURITY.md).

---

## 6. Architecture actuelle et architecture cible

| Domaine | Architecture actuelle (0.13.21) | Architecture cible (`STRATEGY.md`) |
|---|---|---|
| **Cœur** | Serveur Go monolithique, packages `internal/*` par domaine | Cœur métier séparé des technologies (`core/`, `adapters/`, `modules/`, `api/`) |
| **Interface** | SPA React embarquée via `go:embed` | Conservée |
| **Worker IA** | Processus Python local, appelé par le serveur | Conservé, avec agent IA transversal et outils |
| **Persistance** | SQLite WAL, un fichier | SQLite pour le déploiement simple ; séparation core/adapters |
| **Agents** | WebSocket JSON, protocole versionné `1.0` avec handshake, `request_id`, heartbeat, jeton Bearer, mTLS optionnel | Contrat versionné, capacités négociées, auth individuelle, rotation de certificats, mise à jour contrôlée |
| **Bastion SSH** | Relais via agent enrôlé (`ssh_open`/`ssh_output`), TOFU vérifié par l'agent ; Guard ne joint jamais la cible | Conservé, avec audit de session et contrôle de commande |
| **Politiques** | OIDC + rôles administrateur/utilisateur/spectateur, services critiques, approbations IA | Moteur de politiques commun pour toutes les opérations sensibles |
| **Supervision** | Conteneurs, métriques Proxmox, journaux, vérification d'images, journal d'événements, catalogue de services avec disponibilité dérivée des dépendances | Seuils, alertes, Prometheus/Grafana |
| **Sécurité** | Durcissement documenté, audit manuel | Centre de sécurité : configuration, vulnérabilités, conformité, résilience |
| **Sauvegardes** | Procédure documentée, manuelle | Vérification de l'état des sauvegardes et de la capacité de restauration |
| **Mises à jour** | Pipeline 4 phases, labels `guard.*`, retour arrière conteneur | Fiabilisation, retour arrière données, tests de scénarios de panne |

Cette comparaison est volontairement synthétique. Les détails et les compromis
de chaque décision sont dans [`ADR.md`](ADR.md).

---

## 7. Fonctionnalités livrées et fonctionnalités prévues

### 7.1 Livrées dans la version courante

| Domaine | Fonctionnalité | Référence |
|---|---|---|
| Conteneurs | Docker, Podman, Swarm, multi-nœuds, cycle de vie, journaux, `exec` | [`NODES.md`](NODES.md) |
| Stacks | Éditeur Compose, validation, application avec retour arrière | [`COMPOSE-FILES.md`](COMPOSE-FILES.md) |
| Mises à jour | Détection OCI, bac à sable, tests, promotion/retour arrière | [`IMAGE-UPDATES.md`](IMAGE-UPDATES.md) |
| Proxmox | VM/LXC, instantanés, clone Cloud-Init, métriques, agent dédié | [`PROXMOX-AGENT.md`](PROXMOX-AGENT.md) |
| SSH | Bastion web via agent relais, enveloppes X25519, TOFU, pré-épinglage | [`SSH-BASTION.md`](SSH-BASTION.md) |
| Sécurité WebSocket/SSH | WebSocket navigateur same-origin, limites de trames, timeouts, validation des cibles SSH, clé d'hôte revérifiée côté Guard (`fail-closed`) | [`SECURITY.md`](SECURITY.md), [`SSH-BASTION.md`](SSH-BASTION.md) |
| Réseau | Cloudflare Tunnel, NPM, WARP, DNS interne AdGuard | [`CLOUDFLARE.md`](CLOUDFLARE.md) |
| VPN | Tailscale, appareils, routes, DNS sélectif | [`TAILSCALE.md`](TAILSCALE.md) |
| IA | Points de terminaison multiples, console, outils, approbations | [`AI.md`](AI.md) |
| Identité | OIDC Authentik, rôles administrateur/utilisateur, mode sans OIDC en lecture seule | [`OIDC.md`](OIDC.md) |
| Interface | Bilingue FR/EN, thèmes jour/nuit/système | [`DESIGN-SYSTEM.md`](DESIGN-SYSTEM.md) |
| Publication | Pages publiques accueil, confidentialité, conditions | [`PUBLICATION.md`](PUBLICATION.md) |

### 7.2 Prévues mais non livrées

| Domaine | Fonctionnalité | Phase / référence |
|---|---|---|
| Sécurité | Consolidation RBAC, audit des API | Phase 1 — [`ROADMAP.md`](ROADMAP.md) |
| Agents | Protocole formalisé, capacités, rotation de certificats | Phase 1 |
| Qualité | Tests d'intégration, scénarios de panne | Phase 1 |
| Gouvernance | `CONTRIBUTING`, `CODE_OF_CONDUCT`, `GOVERNANCE`, `MAINTAINERS` | Phase 1 |
| Supervision | Catalogue de services, graphe de dépendances, alertes, historique | Phase 2 |
| Intégrations | Prometheus, Grafana, éventuellement Uptime Kuma | Phase 2 |
| Sécurité | Centre de sécurité, analyse Docker, scanner de vulnérabilités | Phase 3 |
| Résilience | Vérification des sauvegardes et des restaurations | Phase 3 |
| IA | Agent transversal, diagnostic multi-services, analyse d'impact | Phase 4 |
| Stabilité | API et protocole stabilisés, première v1.0 | Phase 4 |

> Les cases de la feuille de route ne sont cochées qu'après livraison du code, de
> la documentation et des tests correspondants. Une fonctionnalité présente dans
> `STRATEGY.md` n'est donc pas nécessairement disponible.

---

## 8. Limites connues de l'architecture actuelle

- **Monolithe Go** : le découpage `core/adapters/modules` de la cible n'est pas
  encore réalisé ; les packages `internal/*` portent à la fois métier et
  intégrations.
- **Pas de moteur de politiques unifié** : les contrôles sont répartis entre
  middleware OIDC, routes réservées aux administrateurs, services critiques et
  approbations IA.
- **Pas de bus d'événements** : la supervision reste majoritairement à la
  demande ou par interrogation périodique.
- **Pas de Centre de sécurité** : l'audit de configuration et des
  vulnérabilités reste manuel.
- **Retour arrière limité au conteneur** : les données et les migrations ne sont
  pas restaurées automatiquement.
- **Pas de haute disponibilité** : SQLite, le hub d'agents et les sessions
  WebSocket sont locaux à l'instance.
- **Relais SSH dépendant de l'agent** : Guard ne joint jamais la cible ; si
  l'agent relais est hors ligne ou ne peut pas joindre l'hôte, la session SSH
  échoue même si Guard voit la cible.
- **Worker IA dans le même conteneur** : pas de mise à l'échelle indépendante et
  couplage de cycle de vie.

---

## 9. Références

- Décisions : [`ADR.md`](ADR.md) — ADR-001 à ADR-009.
- Code : [`backend/cmd/server/main.go`](../backend/cmd/server/main.go),
  [`backend/internal/agenthub/hub.go`](../backend/internal/agenthub/hub.go),
  [`backend/internal/updater/engine.go`](../backend/internal/updater/engine.go),
  [`agent/cmd/agent/ssh.go`](../agent/cmd/agent/ssh.go),
  [`agent/cmd/agent/main.go`](../agent/cmd/agent/main.go),
  [`ai-worker/main.py`](../ai-worker/main.py).
- Construction : [`Dockerfile`](../Dockerfile), [`agent/Dockerfile`](../agent/Dockerfile),
  [`deploy/docker-compose.yml`](../deploy/docker-compose.yml),
  [`deploy/docker-compose-podman.yml`](../deploy/docker-compose-podman.yml).
- Documentation : [`STRATEGY.md`](STRATEGY.md), [`ROADMAP.md`](ROADMAP.md),
  [`AGENT-ARCHITECTURE.md`](AGENT-ARCHITECTURE.md), [`AGENT-PROTOCOL.md`](AGENT-PROTOCOL.md), [`SECURITY.md`](SECURITY.md),
  [`BACKUP-RESTORE.md`](BACKUP-RESTORE.md).
