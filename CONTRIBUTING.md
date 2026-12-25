# Contribuer à Homelab Guard

Merci de votre intérêt pour **Homelab Guard** !

## Prérequis

- Go 1.26+
- Node.js 22+ et npm
- Python 3.12+
- Docker

## Normes de code

- Formater le code Go avec `gofmt` et vérifier que `go vet ./...` passe.
- Conserver la compatibilité `CGO_ENABLED=0` pour la compilation croisée statique `amd64`/`arm64`.
- Ne jamais journaliser de secret en clair, de clé privée SSH ou de jeton d’API.
- Suivre les Conventional Commits (`feat:`, `fix:`, `docs:`, `sec:`, `chore:`).

## Documentation et langue

- La documentation utilisateur (`README.md`, `docs/`) et ce guide sont rédigés en **français**.
- Le code, les commentaires de code et les messages de commit peuvent rester en anglais.
- Lire [`docs/DOCUMENTATION.md`](docs/DOCUMENTATION.md) avant de modifier la documentation.
- Utiliser des chemins, domaines et adresses IP génériques dans la documentation produit. Ne jamais publier de valeur propre à une instance réelle ; les exemples vont dans [`docs/INSTANCE-NOTES.md`](docs/INSTANCE-NOTES.md).
- Vérifier les liens et les ancres Markdown avant d’ouvrir une PR :

  ```bash
  python3 scripts/check-docs-links.py
  ```

- Un changement visible par l’utilisateur nécessite une entrée technique dans `CHANGES.md` et un résumé dans [`docs/RELEASES.md`](docs/RELEASES.md).
