# Contribuer à Homelab Guard

Merci de votre intérêt pour **Homelab Guard** ! Ce guide décrit le parcours de
contribution, les tests attendus et les règles communes.

En participant, vous acceptez le [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md) et le
fonctionnement décrit dans [`GOVERNANCE.md`](GOVERNANCE.md). Les mainteneurs et
leurs domaines sont listés dans [`MAINTAINERS.md`](MAINTAINERS.md).

## Façons de contribuer

- signaler un bug reproductible ou une régression ;
- proposer une fonctionnalité ou une RFC ;
- améliorer la documentation, les exemples ou les traductions ;
- ajouter ou renforcer les tests ;
- corriger un bug, une intégration ou un adaptateur ;
- relire les pull requests dans votre domaine.

Les issues `good first issue` et `help wanted` sont particulièrement adaptées
pour commencer.

## Prérequis

- Go 1.26+
- Node.js 22+ et npm
- Python 3.12+
- Docker ou Podman (pour les tests d’intégration)
- Git et un compte GitHub

## Mise en route

```bash
git clone https://github.com/overyanosh/homelab-guard.git
cd homelab-guard
cd backend && go mod download
cd ../frontend && npm ci
```

## Tests

### Backend

```bash
cd backend
go vet ./...
go test -count=1 ./...
```

### Agent

L’agent est compilé depuis le module backend ; le script prépare une copie
temporaire :

```bash
./scripts/test-agent.sh
```

### Intégration Docker

Les tests d’intégration touchent un moteur réel et sont protégés par un tag et
une variable :

```bash
cd backend
GUARD_INTEGRATION_DOCKER=1 \
DOCKER_HOST="unix:///run/user/$(id -u)/podman/podman.sock" \
  go test -tags integration -count=1 -v ./internal/updater
```

Avec Docker, omettre `DOCKER_HOST`.

### Interface

```bash
cd frontend
npm run build
```

### Documentation

```bash
python3 scripts/check-docs-links.py
```

Détails et limites : [`docs/TESTING.md`](docs/TESTING.md).

## Branches et pull requests

- Partez de `main` et travaillez dans une branche dédiée :
  `feat/...`, `fix/...`, `docs/...`, `test/...`.
- Ouvrez la pull request vers `main`. Les branches `Test` et `latest` sont
  réservées à la publication.
- Décrivez le problème, la solution, les tests exécutés et les impacts
  éventuels (sécurité, compatibilité, migration).
- Liez l’issue correspondante (`Fixes #123`).
- Une pull request doit rester ciblée : un sujet, un changement cohérent.
- Les changements structurants (protocole, API, schéma, rupture, gouvernance)
  nécessitent une RFC préalable (label `architecture`, voir
  [`GOVERNANCE.md`](GOVERNANCE.md)).

Le modèle de pull request liste les vérifications attendues.

## Commits et DCO

- Suivez les Conventional Commits : `feat:`, `fix:`, `docs:`, `test:`, `sec:`,
  `chore:`.
- Les messages de commit et les titres de PR peuvent rester en anglais.
- Chaque commit doit être signé avec le
  [Developer Certificate of Origin](DCO) :

  ```bash
  git commit -s -m "fix(agent): ..."
  ```

  Le trailer `Signed-off-by: Prénom Nom <email>` certifie que vous avez le droit
  de contribuer ce code sous la licence du projet.

## Normes de code

- Formater le code Go avec `gofmt` et vérifier `go vet ./...`.
- Conserver la compilation `CGO_ENABLED=0` pour `amd64` et `arm64`.
- Ne jamais journaliser de secret en clair, de clé privée SSH ou de jeton d’API.
- Respecter le moindre privilège : toute nouvelle capacité doit être explicite,
  contrôlée côté serveur et testée côté agent.
- Ajouter des tests pour tout correctif de comportement.
- Éviter les dépendances inutiles ; justifier les nouvelles dépendances.

## Documentation

- La documentation utilisateur (`README.md`, `docs/`) est rédigée en **français**.
- Lire [`docs/DOCUMENTATION.md`](docs/DOCUMENTATION.md) avant de modifier la
  documentation.
- Utiliser des chemins, domaines et adresses IP génériques. Les valeurs propres à
  une instance vont dans `docs/INSTANCE-NOTES.md`.
- Vérifier les liens et les ancres Markdown.
- Un changement visible par l’utilisateur nécessite une entrée technique dans
  `CHANGES.md` et un résumé dans [`docs/RELEASES.md`](docs/RELEASES.md).
- Le processus de publication est décrit dans
  [`docs/RELEASE-PROCESS.md`](docs/RELEASE-PROCESS.md).

## Sécurité

- Ne jamais ouvrir d’issue publique pour une vulnérabilité : utiliser GitHub
  Private Vulnerability Reporting (voir [`SECURITY.md`](SECURITY.md)).
- Ne jamais joindre de `MASTER_KEY`, jeton d’enrôlement, clé privée ou `.env`
  non expurgé.
- Les changements touchant l’authentification, les permissions, les WebSockets,
  le bastion SSH ou le protocole agent sont relus avec une attention
  particulière.

## Revue et fusion

- Au moins une approbation d’un mainteneur est requise.
- Les désaccords sont argumentés techniquement ; le mainteneur principal tranche
  en dernier recours.
- Le contributeur peut être invité à compléter les tests, la documentation ou la
  note de version avant fusion.
- Les PR peuvent être fusionnées en squash pour conserver un historique lisible.

## Licence

Homelab Guard est distribué sous **Apache 2.0** (voir [`LICENSE`](LICENSE)).
En contribuant, vous acceptez que votre contribution soit publiée sous cette
licence, accompagnée du sign-off DCO.

Merci pour votre aide !
