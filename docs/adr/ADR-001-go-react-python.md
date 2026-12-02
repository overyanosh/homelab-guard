# ADR-001 — Serveur Go, interface React et worker IA Python

| Rubrique | Contenu |
|---|---|
| **Statut** | Accepté (`Accepted`) |
| **Date** | 2026-11-24 |

## Contexte

Homelab Guard doit piloter un homelab hétérogène depuis une interface web unique :
Docker/Podman, Proxmox VE, SSH, Cloudflare, Tailscale et un agent IA optionnel.
Le produit est distribué comme **un seul conteneur** à installer chez soi.

Cette contrainte impose plusieurs exigences simultanées :

- un binaire serveur autonome, sans dépendance runtime lourde ni orchestrateur ;
- un service capable de gérer de nombreuses connexions longues (WebSocket,
  terminaux `exec`, journaux, streaming d'agents) et des appels d'API parallèles ;
- une interface riche, réactive et bilingue (FR/EN) ;
- un accès à l'écosystème IA Python (SDK OpenAI, validation YAML, FastAPI) ;
- une image de conteneur raisonnablement petite et facile à durcir.

Le projet devait aussi rester accessible à des contributeurs : un serveur Go, une
SPA React/TypeScript et un worker Python sont trois compétences distinctes, mais
trois écosystèmes matures et très documentés.

## Décision

Adopter une architecture **trois langages, un seul artefact** :

1. **Serveur de contrôle en Go** (`backend/`) : API HTTP, authentification OIDC,
   orchestration Docker/Podman/Proxmox, bastion SSH, hub d'agents, moteur de mise
   à jour et embarquement des fichiers statiques.
2. **Interface React/TypeScript** (`frontend/`), compilée par Vite puis intégrée
   au binaire Go via `go:embed` (`backend/web/embed.go`).
3. **Worker IA Python FastAPI** (`ai-worker/`), lancé comme processus local dans le
   même conteneur, à l'écoute sur `127.0.0.1:8001`, appelé uniquement par le
   serveur Go. Il n'est jamais exposé directement au navigateur.

Le tout est construit par un `Dockerfile` multi-étapes (`node` → `go` → `python`)
et livré comme **une image unique** : le serveur Go et le worker Python tournent
sous le même utilisateur non privilégié (`uid 10001`), le worker n'étant joignable
que depuis la boucle locale du conteneur.

## Alternatives

| Alternative | Pourquoi elle n'a pas été retenue |
|---|---|
| **Monolithe Node/TypeScript** (NestJS/Next.js) | Bon pour l'interface, moins adapté aux connexions longues, au streaming de terminaux et aux opérations système concurrentes. Le typage statique de Go et sa gestion native des goroutines simplifient le hub d'agents et le proxy SSH. |
| **Tout en Python** (Django/FastAPI + SPA) | Réduirait le nombre de langages, mais alourdirait l'image, compliquerait la distribution d'un binaire unique et offrirait de moins bonnes garanties de concurrence pour les connexions persistantes. |
| **Tout en Go**, worker IA inclus | Supprimerait Python, mais forcerait à réimplémenter l'appel aux fournisseurs IA, la validation YAML et les schémas Pydantic, avec moins de flexibilité pour suivre l'écosystème des modèles. |
| **Rust** pour le serveur | Excellentes performances et sûreté mémoire, mais courbe d'apprentissage et écosystème Docker/Proxmox moins direct, au détriment de la contributivité. |
| **Worker IA dans un conteneur séparé** | Plus « microservice », mais impose un second conteneur, un réseau interne et une configuration supplémentaire pour un bénéfice limité : le worker reste un composant local et optionnel. |
| **Rendu serveur** (templates Go) | Simplifierait la pile, mais rendrait l'interface temps réel (journaux, terminaux, mises à jour) beaucoup plus difficile à maintenir. |

## Conséquences positives

- **Distribution simple** : une seule image, un seul conteneur, pas d'orchestrateur
  obligatoire ; l'interface est embarquée dans le binaire.
- **Binaire serveur autonome** : `CGO_ENABLED=0`, déploiement statique, démarrage
  rapide et surface runtime réduite.
- **Concurrence adaptée** : Go gère naturellement les WebSockets, les flux `exec`,
  les heartbeats d'agents et les appels parallèles aux API externes.
- **Interface moderne** : React/TypeScript permet un rendu riche, le bilinguisme,
  les thèmes et les mises à jour temps réel.
- **Écosystème IA** : Python donne accès au SDK OpenAI, à Pydantic et à FastAPI
  sans contaminer le cœur métier Go.
- **Isolation du worker** : le worker IA n'écoute que sur `127.0.0.1` et ne détient
  aucune route publique ; le serveur Go reste le seul point d'entrée.
- **Contributivité** : chaque partie utilise un langage et des outils standards,
  avec des frontières de dossiers claires (`backend/`, `frontend/`, `ai-worker/`).

## Conséquences négatives

- **Trois chaînes d'outils** à maintenir (Go, npm/Vite, pip) : versions, mises à
  jour de sécurité et CI plus lourdes.
- **Pas de types partagés** entre Go, TypeScript et Python : les contrats d'API
  doivent être maintenus manuellement et testés côté serveur.
- **Image plus grosse** qu'un simple binaire Go à cause de Python et de ses
  dépendances ; la surface d'attaque augmente (pip, bibliothèques Python).
- **Couplage de cycle de vie** : le worker Python et le serveur Go vivent dans le
  même conteneur ; un incident Python peut affecter le conteneur, et les journaux
  sont mélangés.
- **Compilation plus longue** : trois étapes multi-étapes, téléchargement des
  dépendances Node, Go et Python.
- **Worker non scalable indépendamment** : on ne peut pas répliquer seulement le
  worker IA sans répliquer tout le conteneur.

## Références

- Code : [`backend/cmd/server/main.go`](../../backend/cmd/server/main.go),
  [`backend/web/embed.go`](../../backend/web/embed.go),
  [`backend/cmd/server/ai.go`](../../backend/cmd/server/ai.go),
  [`ai-worker/main.py`](../../ai-worker/main.py),
  [`frontend/src/App.tsx`](../../frontend/src/App.tsx).
- Construction : [`Dockerfile`](../../Dockerfile), [`frontend/vite.config.ts`](../../frontend/vite.config.ts),
  [`backend/go.mod`](../../backend/go.mod), [`ai-worker/requirements.txt`](../../ai-worker/requirements.txt).
- Documentation : [`STRATEGY.md`](../STRATEGY.md), [`AI.md`](../AI.md),
  [`INSTALLATION.md`](../INSTALLATION.md).
- Historique : commit initial `1ef4b44` (2026-11-24), `CHANGES.md`.
