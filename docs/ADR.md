# Journal des décisions d'architecture (ADR) — Homelab Guard

* **ADR-001** : serveur Go + worker IA Python FastAPI + SPA React/TypeScript
  embarquée via `go:embed` dans un conteneur multi-étapes unique.
* **ADR-002** : bastion SSH web zéro confiance — les clés privées ne quittent
  jamais la mémoire du serveur.
* **ADR-003** : agent Docker/Swarm distant en WebSocket/mTLS sortant uniquement
  (`distroless:nonroot`).
* **ADR-004** : pipeline transactionnel de mise à jour des conteneurs en
  4 phases (*téléchargement -> bac à sable en lecture seule -> vérification de
  non-régression -> promotion ou retour arrière diagnostiqué par IA*).
