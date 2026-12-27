# Tests

Ce document décrit la stratégie de test, les commandes pour les exécuter en
local et ce que la CI vérifie. Les tests d’intégration ne touchent jamais aux
données de production : ils utilisent des bases temporaires, des noms uniques et
des piles jetables.

## Niveaux de test

| Niveau | Emplacement | Ce qui est vérifié |
|---|---|---|
| **Unitaire** | `backend/internal/...`, `backend/cmd/server/*_test.go` | Store SQLite, RBAC, validation Compose, parsing des labels, fenêtre de mise à jour, chiffrement, protocole (encodage). |
| **Protocole (intégration)** | `backend/internal/agenthub/protocol_integration_test.go` | WebSocket réel : handshake, heartbeat, refus de version, corrélation `request_id`, timeout, flux `exec` et SSH. |
| **Agent** | `agent/cmd/agent/*_test.go` via `scripts/test-agent.sh` | Logique de l’agent, capacités, relais SSH contre un serveur SSH embarqué. |
| **Docker (intégration)** | `backend/internal/updater/docker_integration_test.go` | Déploiement d’une pile réelle, échec de bascule, restauration automatique de l’ancien conteneur, mise à jour saine. |

## Commandes

### Tests unitaires et protocole

```bash
cd backend
go vet ./...
go test -count=1 ./...
```

Les tests de protocole démarrent un vrai serveur WebSocket en mémoire
(`httptest`) et parlent le protocole agent (`hello`, `heartbeat`, `command`,
`exec_*`, `ssh_*`). Ils sont rapides et font partie de `go test ./...`.

### Tests de l’agent

L’agent n’a pas de module Go propre : il est compilé depuis le module backend
(voir `Dockerfile`). Le script prépare une copie temporaire et exécute `go vet`
puis les tests.

```bash
./scripts/test-agent.sh
./scripts/test-agent.sh -run SSH -v
```

Pour inspecter la copie préparée :

```bash
GUARD_AGENT_TEST_DIR=/tmp/guard-agent-tests ./scripts/test-agent.sh
```

### Tests d’intégration Docker

Ils sont protégés par le tag de compilation `integration` et par
`GUARD_INTEGRATION_DOCKER=1`. Sans ces deux conditions, ils sont ignorés.

Avec Docker :

```bash
cd backend
GUARD_INTEGRATION_DOCKER=1 \
  go test -tags integration -count=1 -v ./internal/updater
```

Avec Podman rootless :

```bash
cd backend
GUARD_INTEGRATION_DOCKER=1 \
DOCKER_HOST="unix:///run/user/$(id -u)/podman/podman.sock" \
  go test -tags integration -count=1 -v ./internal/updater
```

Le test crée une pile `guardit<timestamp>`, déploie `alpine:3.20`, provoque un
échec de démarrage, vérifie que **le conteneur d’origine est restauré** avec la
même commande, puis applique une mise à jour saine. La pile est supprimée à la
fin, même en cas d’échec.

Prérequis :

- un moteur Docker ou Podman joignable ;
- le droit d’accès au socket ;
- un accès réseau au registre pour récupérer `alpine:3.20` (mise en cache
  ensuite) ;
- de quelques dizaines de secondes à plusieurs minutes selon la latence du
  registre et le nombre de récupérations.

## Intégration continue

Le workflow [`.github/workflows/tests.yml`](../.github/workflows/tests.yml) se
déclenche sur `main`, sur les pull requests et manuellement :

1. `go vet ./...` et `go test ./...` côté backend ;
2. `go vet` et tests de l’agent via `scripts/test-agent.sh` ;
3. tests Docker `-tags integration` sur le runner Ubuntu (Docker natif).

Les workflows de publication (`Test`, `latest`) exécutent aussi `go vet` et les
tests unitaires avant de construire les images.

## Ce qui n’est pas couvert

Les tests d’intégration restent volontairement limités :

- un vrai fournisseur OIDC (Authentik) et les sessions navigateur ;
- les API Cloudflare, NPM, AdGuard, Tailscale et Proxmox réelles ;
- les registres d’images privés ;
- les tests navigateur de bout en bout ;
- les scénarios multi-nœuds avec agents distants réels.

Ces éléments sont vérifiés manuellement sur l’instance de référence et décrits
dans [`COMPATIBILITY.md`](COMPATIBILITY.md).

## Ajouter un test d’intégration

- Utilisez un nom unique (`guardit<timestamp>`) et nettoyez dans `t.Cleanup`.
- Pour Docker, ajoutez `//go:build integration` en tête de fichier et appelez
  `integrationDocker(t)`.
- N’utilisez jamais un volume, un réseau ou un conteneur de production.
- Ne journalisez ni jeton, ni clé privée, ni secret.
- Documentez le nouveau scénario dans ce fichier et dans `CHANGES.md`.

## Dépannage

| Symptôme | Cause probable | Action |
|---|---|---|
| `Docker daemon unavailable` | Socket absent ou droits insuffisants | Vérifier `DOCKER_HOST`, le groupe `docker` ou le socket Podman rootless. |
| Test Docker ignoré | Variables absentes | Définir `GUARD_INTEGRATION_DOCKER=1` et utiliser `-tags integration`. |
| `container ... not found` | Échec de déploiement antérieur | Relire la sortie `DeployStack` ; supprimer la pile résiduelle avec le nom affiché. |
| Tests de l’agent absents de la CI | Ancien workflow | Utiliser `scripts/test-agent.sh`, qui prépare le module partagé. |
