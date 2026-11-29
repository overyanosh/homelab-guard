# Security Policy

## Security Architecture
* **Encrypted Secret Vault (`AES-256-GCM`)**: SSH keys and Proxmox tokens are encrypted at rest in SQLite using `MASTER_KEY`.
* **Zero-Trust Web SSH Bastion**: SSH private keys are decrypted strictly in server memory and never sent to the browser.
* **Outbound-Only Agent Connectivity (`mTLS` / `WSS`)**: Remote Docker/Swarm agents connect outbound using hashed enrollment tokens (`SHA-256`) and optional client certificates.
* **Read-Only Sandbox Testing**: Automated container regression tests mount volumes in `:ro` mode.

## Reporting a Vulnerability
Please use **GitHub Private Vulnerability Reporting** under **Security -> Advisories** rather than opening a public issue.

## Dependency advisories

Homelab Guard imports the Docker **client** library (`github.com/docker/docker`),
but never runs a Docker daemon. Dependabot advisories that only affect daemon
endpoints — `docker cp` archive handling, legacy plugin privilege validation —
are therefore not reachable from this application. They are dismissed as
“not used” with a justification, and the dependency will be upgraded as soon as
a patched Go module version is published.

