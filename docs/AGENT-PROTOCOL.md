# Protocole Guard ↔ agent

**Version du protocole :** `1.0`
**Dernière mise à jour :** 2026-12-27

Ce document est la référence normative du contrat entre Homelab Guard et ses
agents. Il décrit le transport, le format des trames, la poignée de main, le
catalogue des commandes, les flux d’exécution et les règles de compatibilité.
Le code de référence est
[`backend/internal/agentproto`](../backend/internal/agentproto/agentproto.go) ;
le serveur et l’agent partagent ce paquet pour éviter deux définitions
divergentes.

> **Portée.** Le protocole couvre le canal de contrôle WSS entre Guard et un
> agent. Il ne décrit ni l’API HTTP de Guard, ni le protocole OIDC, ni les API
> Docker/Podman/Proxmox utilisées localement par l’agent.

## 1. Principes

- **Connexion sortante unique.** L’agent initie la connexion WSS vers
  `GET /ws/agent`. Guard ne se connecte jamais vers l’agent.
- **Un seul canal de contrôle.** Commandes, réponses, heartbeat et erreurs
  partagent la même connexion. Les terminaux `exec` et SSH sont multiplexés par
  `request_id`.
- **JSON strict.** Chaque trame est un objet JSON UTF-8. Les champs inconnus
  doivent être ignorés pour permettre l’évolution du protocole.
- **Version explicite.** Une poignée de main échange la version du protocole.
  La compatibilité se décide sur le composant majeur.
- **Moindre privilège.** Guard reste autoritaire sur les capacités ; l’agent
  vérifie aussi les permissions réelles de l’hôte avant d’exécuter.
- **Aucun secret dans le protocole.** Les clés privées SSH et les secrets
  Proxmox restent locaux à l’agent. Le canal ne transporte que des enveloppes
  chiffrées ou des résultats.

## 2. Transport et authentification

| Élément | Valeur |
|---|---|
| URL | `wss://<guard>/ws/agent` |
| En-tête | `Authorization: Bearer <jeton d’enrôlement>` |
| Identité | `X-Agent-Public-Key: <clé X25519, base64 sans padding>` |
| Origine | Aucune pour un agent ; si `Origin` est présent, il doit être de même origine |
| TLS | Vérification normale ; `GUARD_INSECURE_TLS=true` réservé aux tests |
| Taille maximale d’une trame | 8 Mio (`agentproto.MaxMessageBytes`) |
| Délai d’écriture | 10 s (`agentproto.WriteTimeout`) |
| Délai de lecture | 60 s sans trame = canal mort (`agentproto.ReadTimeout`) |

Règles :

1. Le jeton est comparé à un hachage côté Guard. Un jeton inconnu reçoit
   `401`.
2. Une clé publique déjà enregistrée ne peut pas être remplacée par le canal :
   la rotation exige une réinitialisation explicite côté Guard (`409` sinon).
3. Si l’agent est déjà enregistré sans clé, la première clé présentée est
   épinglée.
4. Un agent sans `Origin` est accepté ; un agent avec une origine étrangère est
   refusé avant l’upgrade.

## 3. Enveloppe

Toutes les trames partagent la même enveloppe :

```json
{
  "type": "command",
  "request_id": "req-2-1735312345678901234",
  "action": "list_containers",
  "payload": { "all": true }
}
```

| Champ | Type | Obligatoire | Description |
|---|---|---|---|
| `type` | chaîne | oui | Type de trame (voir §4 à §8). |
| `request_id` | chaîne | selon le type | Corrèle une réponse ou un flux à sa requête. |
| `action` | chaîne | `command` uniquement | Action demandée. |
| `payload` | objet JSON | selon le type | Charge utile, encodée en JSON brut. |

Règles :

- un `type` inconnu **DOIT** être ignoré par le récepteur (compatibilité
  ascendante) ;
- une réponse sans `request_id` correspondant à une requête en attente est
  ignorée ;
- le payload d’une réponse de commande est toujours un objet JSON. En cas
  d’erreur, il contient au minimum `error` (voir §6.3).

## 4. Poignée de main

### 4.1 `hello` (agent → Guard)

Envoyé immédiatement après l’établissement du WebSocket, avant toute commande.

```json
{
  "type": "hello",
  "payload": {
    "protocol_version": "1.0",
    "agent_version": "0.9.75",
    "runtime": "docker",
    "hostname": "node-1",
    "capabilities": ["docker", "exec", "ssh"]
  }
}
```

### 4.2 `registered` (Guard → agent)

Guard répond après validation du jeton et de l’identité :

```json
{
  "type": "registered",
  "payload": {
    "node_id": 6,
    "capabilities": ["docker", "exec", "ssh"],
    "protocol_version": "1.0",
    "server_version": "0.9.75"
  }
}
```

`capabilities` est la liste **autorisée par le serveur**. L’agent intersecte
cette liste avec ce que l’hôte peut réellement faire et n’annonce que le
résultat dans son heartbeat.

### 4.3 Règles de compatibilité

- la version est de la forme `majeur.mineur` ; la compatibilité se décide sur le
  **majeur** ;
- une version absente désigne un agent ou un serveur **antérieur à la poignée de
  main** : il est traité comme `1.0 (legacy)` ;
- si les majeurs diffèrent, le serveur envoie une trame `error` avec le code
  `protocol_incompatible` puis ferme la connexion ; l’agent journalise l’erreur
  et retente plus tard ;
- un serveur plus ancien ignore `hello` et répond `registered` sans
  `protocol_version` : l’agent considère alors le pair comme legacy et continue.

## 5. Heartbeat

L’agent envoie un heartbeat toutes les 15 s (`agentproto.HeartbeatInterval`).

```json
{
  "type": "heartbeat",
  "payload": {
    "hostname": "node-1",
    "runtime": "docker",
    "version": "0.9.75",
    "protocol": "1.0",
    "capabilities": ["docker", "exec", "ssh"],
    "swarm_active": false,
    "swarm_node_role": "",
    "containers": 14,
    "timestamp": 1766841600
  }
}
```

Guard remplace l’état précédent à chaque heartbeat. Un silence de 60 s ferme le
canal ; l’agent se reconnecte avec un délai de 5 s.

### 5.1 `event` (agent → Guard)

Trame non sollicitée qui remonte un événement Docker du nœud. Les actions
utiles sont filtrées par l’agent ; les trames `exec_*`, réseau et images ne sont
pas envoyées. Voir [`ADR-006`](adr/ADR-006-remote-agent-events.md).

```json
{
  "type": "event",
  "payload": {
    "Type": "container",
    "Action": "die",
    "Actor": {
      "ID": "abc123",
      "Attributes": { "name": "/sonarr", "image": "lscr.io/linuxserver/sonarr:latest", "exitCode": "137" }
    },
    "timeNano": 1766841600000000000
  }
}
```

Le payload est le message `docker events` brut. Guard applique le même mapping
que pour le moteur local et ignore les événements du nœud local pour éviter les
doublons. Une trame perdue n’est pas rejouée : la livraison est au mieux.

## 6. Commandes

### 6.1 Requête

```json
{ "type": "command", "request_id": "req-2-...", "action": "container_logs",
  "payload": { "container_id": "abc123", "tail": "200" } }
```

### 6.2 Réponse

```json
{ "type": "response", "request_id": "req-2-...",
  "payload": { "logs": "..." } }
```

Chaque requête attend **une** réponse. Guard applique un délai par commande
(15 s à 20 min selon l’action). Une réponse tardive est ignorée.

### 6.3 Erreurs

Un échec renvoie une réponse dont le payload contient `error`. Le champ `code`
est optionnel mais recommandé pour les nouveaux chemins :

```json
{ "type": "response", "request_id": "req-2-...",
  "payload": { "code": "capability_denied", "error": "capacité docker non autorisée pour cet agent" } }
```

Codes normalisés :

| Code | Signification |
|---|---|
| `invalid_request` | Payload incomplet ou invalide. |
| `unsupported_action` | Action inconnue de l’agent. |
| `capability_denied` | Capacité non accordée par le serveur ou absente sur l’hôte. |
| `protocol_incompatible` | Version majeure incompatible. |
| `not_found` | Ressource absente (conteneur, stack, hôte). |
| `internal` | Erreur locale inattendue. |

Les réponses existantes qui ne renseignent que `error` restent valides.

### 6.4 Catalogue

La capacité indiquée est celle exigée par l’agent. Guard applique en plus son
propre RBAC et ses confirmations de services critiques.

| Action | Capacité | Payload (requête) | Réponse (aperçu) |
|---|---|---|---|
| `list_containers` | `docker` | — | tableau de conteneurs (`id`, `names`, `service`, `image`, `state`, `status`, `runtime`, `networks`, `ports`, `stack`, `env_hosts`, `guard`). `env_hosts` ne contient que des noms d’hôtes extraits, jamais les valeurs d’environnement. |
| `upgrade_container` | `docker` | `container_id`, `target_image`, `force`, `confirm_critical` | résultat de mise à jour (`status`, `updated`, `container_id`, `message`, `logs`, `ai_diagnosis`). |
| `container_previous` | `docker` | `container_id` | version précédente (`container_id`, `name`, `image`, `created`) ou erreur. |
| `container_rollback` | `docker` | `container_id` | résultat de retour arrière (`status` `rolled-back`/`rollback-failed`, `image`, `message`, `logs`). |
| `container_action` | `docker` | `container_id`, `action` (`start`/`stop`/`restart`/`pause`/`unpause`), `confirm_critical` | `{status, action}`. |
| `container_logs` | `docker` | `container_id`, `tail` | `{logs}`. |
| `container_remove` | `docker` | `container_id`, `force`, `confirm_critical` | `{status}`. |
| `networks_list` | `docker` | — | réseaux. |
| `network_create` | `docker` | `name`, options | `{id, name}`. |
| `network_remove` | `docker` | `id` | `{status}`. |
| `networks_prune` | `docker` | — | `{deleted}`. |
| `images_list` | `docker` | — | images. |
| `image_remove` | `docker` | `id`, `force` | `{status}`. |
| `images_prune` | `docker` | — | `{deleted, space_reclaimed}`. |
| `volumes_list` | `docker` | — | volumes. |
| `volume_create` | `docker` | `name`, `driver` | `{name}`. |
| `volume_remove` | `docker` | `name`, `force` | `{status}`. |
| `volumes_prune` | `docker` | — | `{deleted, space_reclaimed}`. |
| `disk_usage` | `docker` | — | usage disque Docker. |
| `build_cache_prune` | `docker` | — | `{supported, space_reclaimed}`. |
| `compose_get` | `docker` | `container_id`, `allow_files` | `{service, yaml, env, source, env_exists}`. |
| `compose_apply` | `docker` | `container_id`, `service`, `yaml`, `env`, `confirm_critical` | résultat d’application (`status`, `message`, `logs`, `ai_diagnosis`). |
| `container_create` | `docker` | `name`, `service`, `yaml`, `env` | résultat de création. |
| `stacks_list` | `docker` | — | stacks (`name`, `services`, `total`, `running`). |
| `stack_deploy` | `docker` | `name`, `yaml`, `env`, `confirm_critical` | `{stack, services}`. |
| `stack_compose` | `docker` | `name`, `allow_files` | définition compose d’une stack. |
| `stack_remove` | `docker` | `name`, `confirm_critical` | `{stack, removed, failed}`. |
| `critical_in_stack` | `docker` | `name`, `patterns` | `{critical}`. |
| `proxmox_request` | `proxmox` | `method`, `path` ou `url`, `headers`, `body`, `timeout_ms` | `{status, headers, body}` ou `{error}`. |

Les schémas détaillés sont ceux des structures Go du paquet `updater` et de
`agent/cmd/agent/main.go`. Toute nouvelle action **DOIT** être ajoutée à ce
tableau, testée côté serveur et côté agent, puis documentée dans `CHANGES.md`.

## 7. Flux `exec`

Ouvre un terminal dans un conteneur. Les données binaires sont encodées en
base64.

| Trame | Sens | Payload |
|---|---|---|
| `exec_start` | Guard → agent | `container_id`, `cols`, `rows` |
| `exec_input` | Guard → agent | `data` (base64) |
| `exec_resize` | Guard → agent | `cols`, `rows` |
| `exec_close` | Guard → agent | — |
| `exec_output` | agent → Guard | `data` (base64) |
| `exec_exit` | agent → Guard | `error` éventuel, fin de session |

Le `request_id` identifie la session pendant toute sa durée. Toutes les trames
d’une session partagent cet identifiant. L’agent ferme la session sur
`exec_close`, à la sortie du processus ou à la déconnexion.

## 8. Flux SSH

Le bastion SSH passe par l’agent relais. La clé privée de l’hôte reste chiffrée
pour l’agent et n’est jamais envoyée en clair.

| Trame | Sens | Payload |
|---|---|---|
| `ssh_open` | Guard → agent | `host`, `port`, `username`, `agent_id`, `ssh_host_id`, `envelope`, `host_key`, `expected_host_key_fingerprint` |
| `ssh_input` | Guard → agent | `data` (base64) |
| `ssh_resize` | Guard → agent | `cols`, `rows` |
| `ssh_close` | Guard → agent | — |
| `ssh_ready` | agent → Guard | `host_key`, `fingerprint` (TOFU) |
| `ssh_output` | agent → Guard | `data` (base64) |
| `ssh_exit` | agent → Guard | `error` éventuel, fin de session |

Guard vérifie la clé d’hôte avant d’ouvrir le terminal. Un changement de clé
non explicitement accepté ferme la session.

## 9. Limites et délais

| Limite | Valeur |
|---|---|
| Trame maximale (serveur et agent) | 8 Mio |
| Trame navigateur (`/ws/exec`, `/ws/ssh`) | 1 Mio |
| Écriture d’une trame | 10 s |
| Silence maximal sur le canal de contrôle | 60 s |
| Heartbeat | 15 s |
| Commande standard | 15 à 60 s selon l’action |
| Mise à jour de conteneur | jusqu’à 20 min |
| Corps Proxmox | 16 Mio |
| Taille de terminal | 500 × 200 |

## 10. Évolution et compatibilité

- **Ajout de champ** : autorisé dans une version mineure. Les récepteurs
  ignorent les champs inconnus.
- **Ajout d’action** : autorisé ; un agent ancien répond
  `unsupported_action`, Guard doit traiter ce code comme un échec explicite.
- **Ajout de type de trame** : autorisé ; les récepteurs ignorent les types
  inconnus.
- **Changement de sémantique ou suppression** : impose une version majeure.
- **Retrait d’une version majeure** : annoncé dans `CHANGES.md` et
  `docs/COMPATIBILITY.md` au moins une version avant.

Le serveur et l’agent **DOIVENT** rester dans le même majeur. Un décalage de
version mineure est supporté ; le décalage de version d’agent est visible dans
`/api/nodes` (`last_heartbeat.version`) et dans les réglages Agents.

## 11. Vérifications

- Tests unitaires du contrat :
  [`backend/internal/agentproto/agentproto_test.go`](../backend/internal/agentproto/agentproto_test.go).
- Tests de sécurité WebSocket :
  [`backend/cmd/server/ws_security_test.go`](../backend/cmd/server/ws_security_test.go).
- Tests de capacités et de nœuds :
  [`backend/cmd/server/node_capabilities_test.go`](../backend/cmd/server/node_capabilities_test.go).
- Le handshake réel est visible dans les journaux : `agent … handshake:
  version=… protocol=…` côté Guard et `Registered as agent node id=…
  protocol=…` côté agent.
