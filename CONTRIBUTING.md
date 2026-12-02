# Contributing to Homelab Guard

Thank you for your interest in contributing to **Homelab Guard**!

## Prerequisites
* Go 1.26+
* Node.js 22+ & npm
* Python 3.12+
* Docker

## Coding Standards
* Format Go code with `gofmt` and ensure `go vet ./...` passes.
* Keep `CGO_ENABLED=0` compatibility for static `amd64`/`arm64` cross-compilation.
* Never log plaintext secrets, SSH private keys, or API tokens.
* Follow Conventional Commits (`feat:`, `fix:`, `docs:`, `sec:`, `chore:`).

## Documentation and language
* User-facing documentation (`README.md`, `docs/`) uses **French** as the reference language.
* Code, code comments, commit messages and this file remain in English.
* Read [`docs/DOCUMENTATION.md`](docs/DOCUMENTATION.md) before changing documentation.
* Use generic paths, domains and IPs in product docs. Instance-specific values belong in
  [`docs/INSTANCE-NOTES.md`](docs/INSTANCE-NOTES.md).
* Check Markdown links and anchors before opening a PR:

  ```bash
  python3 scripts/check-docs-links.py
  ```

* A user-visible change needs both a technical entry in `CHANGES.md` and a summary in
  [`docs/RELEASES.md`](docs/RELEASES.md).
