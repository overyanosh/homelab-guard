# ADR-003 — Agent distant à connexion sortante

| Rubrique | Contenu |
|---|---|
| **Statut** | Accepté (`Accepted`) |
| **Date** | 2026-11-26 (révisé le 2026-11-29 pour l'agent Proxmox) |

## Contexte

Guard doit administrer les conteneurs de plusieurs machines, pas seulement de
l'hôte sur lequel il tourne. Les hôtes peuvent être derrière un NAT, un pare-feu
ou sur un réseau différent, et l'on ne veut pas exposer l'API Docker ni le socket
Docker sur le réseau.

Exposer l'API Docker en TCP revient souvent à donner un contrôle équivalent
`root` : toute personne qui l'atteint peut créer un conteneur privilégié et monter
l'hôte. Un tunnel SSH centralisé ou un maillage VPN complet ajouterait des
composants et une configuration réseau lourde pour un besoin de supervision.

Il faut donc un mécanisme qui :

- fonctionne derrière un NAT, sans port entrant sur la machine supervisée ;
- n'expose jamais le socket Docker ;
- s'authentifie et se révoque par nœud ;
- reste léger (pas de Docker ni de Podman requis sur certains hôtes, notamment
  Proxmox) ;
- remonte l'état et permette les opérations courantes (cycle de vie, journaux,
  `exec`, compose selon le type d'agent).

## Décision

Déployer un **agent** sur chaque machine supervisée, qui **initie lui-même** une
connexion WebSocket sortante vers Guard :

1. **Connexion sortante uniquement.** L'agent se connecte à `/ws/agent` du serveur
   Guard (`GUARD_SERVER_URL`), avec un **jeton d'enrôlement** (`GUARD_ENROLL_TOKEN`)
   transmis en en-tête `Authorization: Bearer`. Guard n'ouvre jamais de connexion
   entrante vers l'agent.
2. **Transport TLS.** `ws(s)` est dérivé automatiquement de l'URL fournie. TLS 1.3
   est le minimum ; **mTLS optionnel** via `GUARD_CLIENT_CERT`/`GUARD_CLIENT_KEY`
   et `GUARD_CA_CERT`. `GUARD_INSECURE_TLS` existe pour les environnements de test
   uniquement.
3. **Protocole request/response.** Chaque message porte un `type`, une `action` et
   un `request_id` ; le hub (`agenthub`) corrèle les réponses, les heartbeats et
   les flux `exec`. Le hub conserve les sessions en mémoire et expose l'état
   en ligne/hors ligne.
4. **Image minimale.** L'agent est compilé en Go statique et livré sur
   `gcr.io/distroless/static-debian12:nonroot`, sans shell ni gestionnaire de
   paquets. Le socket Docker est monté uniquement quand l'agent doit gérer des
   conteneurs.
5. **Deux profils d'agent.**
   - **Agent Docker/Swarm** : monte le socket Docker/Podman, remonte les
     conteneurs, les journaux, les réseaux et permet les opérations locales.
   - **Agent Proxmox** : ne monte aucun socket Docker ; il joint l'API Proxmox en
     HTTPS local et **reste le seul dépositaire** du jeton Proxmox. Guard ne
     reçoit ni ne stocke ce secret.
6. **Jeton par nœud.** Un jeton généré sur une instance est refusé par une autre
   (`401`). La suppression du nœud révoque son jeton et empêche toute
   reconnexion.

## Alternatives

| Alternative | Pourquoi elle n'a pas été retenue |
|---|---|
| **API Docker TCP + TLS exposée** | Donne un contrôle quasi `root`, exige des certificats clients et un filtrage réseau soigné ; trop dangereux par défaut. |
| **Tunnel SSH inverse par hôte** | Fonctionne, mais impose un compte SSH, une gestion de clés et un processus `ssh -R` à maintenir sur chaque machine. Moins intégré et plus fragile. |
| **Maillage VPN** (WireGuard/Tailscale) | Excellente sécurité, mais nécessite un plan d'adressage, des routes et un client sur chaque nœud ; trop lourd comme prérequis pour de simples conteneurs. |
| **Agent qui écoute en entrant** | Inverse le sens de connexion et oblige à ouvrir un port par nœud ; contraire à l'objectif « aucun port entrant ». |
| **Kubernetes / opérateur** | Hors périmètre d'un homelab Docker/Podman et beaucoup trop complexe pour l'installation visée. |
| **Exécution SSH à distance sans agent** | Ne remonte pas l'état en continu, ne gère pas les heartbeats et dépend d'un accès SSH permanent. |

## Conséquences positives

- **Aucun port entrant** sur les machines supervisées : compatible NAT, pare-feu
  et réseaux segmentés.
- **Pas d'exposition du socket Docker** : l'agent reste le seul point de contact
  local.
- **Moindre privilège** : l'agent Proxmox ne reçoit pas de socket Docker et
  conserve le secret Proxmox localement.
- **Image très petite et durcie** : distroless, nonroot, sans shell.
- **Supervision continue** : heartbeats, état en ligne/hors ligne, version de
  l'agent et inventaire des conteneurs.
- **Extensible** : le même protocole transporte des actions Docker, `exec`,
  Proxmox et des flux de terminaux.

## Conséquences négatives

- **Dépendance à la joignabilité de Guard** : chaque agent doit pouvoir joindre
  l'adresse LAN de Guard ; un changement d'adresse ou de certificat casse les
  connexions.
- **Gestion des jetons** : création, stockage et révocation par nœud ; un jeton
  fuité permet à un agent de s'enregistrer.
- **État du hub en mémoire** : un redémarrage de Guard perd les sessions ; les
  agents se reconnectent, mais les opérations en cours sont interrompues.
- **Dérive de versions** : le protocole doit rester compatible entre agents
  anciens et serveur récent ; les fonctions varient selon la version de l'agent.
- **Fonctions limitées à distance** : certaines opérations (création de
  conteneur, stacks, réseaux, images, volumes) restent désactivées dans la vue
  « Tous les nœuds » et exigent de sélectionner un nœud.
- **Surface de l'agent** : un agent compromis donne accès au socket Docker de sa
  machine, avec les mêmes risques qu'une instance Guard locale compromise.

## Références

- Code : [`agent/cmd/agent/main.go`](../../agent/cmd/agent/main.go),
  [`backend/internal/agenthub/hub.go`](../../backend/internal/agenthub/hub.go),
  [`backend/internal/proxmox/agent_transport.go`](../../backend/internal/proxmox/agent_transport.go),
  [`backend/internal/ctrinfo/ctrinfo.go`](../../backend/internal/ctrinfo/ctrinfo.go).
- Construction : [`agent/Dockerfile`](../../agent/Dockerfile), [`Dockerfile`](../../Dockerfile)
  (binaires agent `amd64`/`arm64` embarqués).
- Documentation : [`NODES.md`](../NODES.md), [`PROXMOX-AGENT.md`](../PROXMOX-AGENT.md),
  [`REMOTE-DEPLOY.md`](../REMOTE-DEPLOY.md), [`SECURITY.md`](../SECURITY.md).
- Historique : versions `0.2.0` (agents distants), `0.3.0` (enrôlement) et
  `0.9.51` (agent Proxmox en WSS), `CHANGES.md`.
