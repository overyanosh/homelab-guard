## Résumé

<!-- Décrivez le changement et son objectif. -->

## Issue liée

<!-- Fixes #123, Refs #456 -->

## Type de changement

- [ ] Correction de bug
- [ ] Nouvelle fonctionnalité
- [ ] Documentation
- [ ] Tests / CI
- [ ] Sécurité
- [ ] Rupture de compatibilité (RFC requise)

## Vérifications

- [ ] `go vet ./...` passe
- [ ] `go test ./...` passe
- [ ] `./scripts/test-agent.sh` passe si l’agent est modifié
- [ ] Tests d’intégration Docker exécutés si le moteur de mise à jour est modifié
- [ ] `npm run build` passe si l’interface est modifiée
- [ ] `python3 scripts/check-docs-links.py` passe si la documentation change
- [ ] `CHANGES.md` et `docs/RELEASES.md` sont à jour si le comportement change
- [ ] La version est mise à jour si nécessaire

## Sécurité

- [ ] Aucun secret, jeton, clé privée ou donnée d’instance n’est inclus
- [ ] Les permissions et capacités restent au moindre privilège
- [ ] Une vulnérabilité éventuelle a été signalée en privé, pas dans cette PR

## DCO

- [ ] J’ai signé mes commits avec `git commit -s` et j’accepte le
      [Developer Certificate of Origin](../DCO).
