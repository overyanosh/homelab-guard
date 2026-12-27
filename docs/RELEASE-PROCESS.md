# Processus de publication

Ce document décrit comment préparer, valider et publier une version de Homelab
Guard. Les branches et les workflows sont détaillés dans
[`BRANCHES.md`](BRANCHES.md) ; les résumés utilisateur dans
[`RELEASES.md`](RELEASES.md) ; la matrice de compatibilité dans
[`COMPATIBILITY.md`](COMPATIBILITY.md).

## Principes

- **Petites versions** : une version = un ensemble cohérent de changements.
- **Traçabilité** : chaque version a une entrée technique (`CHANGES.md`) et un
  résumé utilisateur (`docs/RELEASES.md`).
- **Tests avant publication** : aucun envoi sur `Test` ou `latest` sans CI verte.
- **Retour arrière préparé** : sauvegarde de la base et image précédente
  disponibles avant tout déploiement.
- **Sécurité** : les correctifs de sécurité peuvent suivre un processus accéléré
  et confidentiel.

## Rôles

Le **responsable de publication** est un mainteneur désigné pour la version. Il
est responsable de la checklist, de la décision de publier et de la
communication. Il peut déléguer des étapes, pas la responsabilité finale.

## Versionnement

| Version | Signification |
|---|---|
| `0.x.y` | Développement actif, changements encore possibles. |
| `1.0.0` | Première version stable et contractuelle. |
| `1.x.y` | Ajouts compatibles et corrections. |
| `2.0.0` | Rupture de compatibilité annoncée. |

Le numéro est mis à jour dans :

- `backend/cmd/server/main.go` (`appVersion`) ;
- `agent/cmd/agent/main.go` (`agentVersion`) ;
- `frontend/package.json` et `frontend/package-lock.json`.

## Checklist de publication

### 1. Préparation

- [ ] Le périmètre est gelé et les RFC nécessaires sont closes.
- [ ] `CHANGES.md` contient l’entrée technique.
- [ ] `docs/RELEASES.md` contient le résumé utilisateur et l’action attendue.
- [ ] `docs/COMPATIBILITY.md` est à jour (serveur, agents, moteurs, OS).
- [ ] La version est mise à jour partout (serveur, agent, interface).
- [ ] Les liens Markdown sont valides :
  `python3 scripts/check-docs-links.py`.

### 2. Validation

- [ ] `go vet ./...` et `go test ./...` passent dans `backend/`.
- [ ] Les tests de l’agent passent : `./scripts/test-agent.sh`.
- [ ] Les tests d’intégration Docker passent si la version touche le moteur de
  mise à jour, les stacks ou les agents.
- [ ] Le build de l’interface passe (`npm run build`).
- [ ] Le workflow **Tests** est vert sur GitHub Actions.
- [ ] Aucun secret, jeton ou valeur d’instance n’est présent dans les fichiers
  versionnés.
- [ ] Les dépendances et avis de sécurité ont été relus.

### 3. Déploiement de référence

- [ ] Sauvegarde de la base Guard effectuée et vérifiée.
- [ ] Image serveur construite et déployée sur l’instance de référence.
- [ ] Agents alignés si le protocole ou l’agent change.
- [ ] Vérifications : `/api/health`, `/api/version`, connexion des agents,
  handshake du protocole, opérations critiques.
- [ ] Procédure de retour arrière testée ou relue (image précédente + base).

### 4. Publication

- [ ] Fusion de `main` vers `Test`, puis publication de l’image `:test`.
- [ ] Validation sur `Test` pendant la durée convenue.
- [ ] Fusion de `Test` vers `latest`, puis publication de l’image `:latest`.
- [ ] Notes de version publiées (GitHub Releases si utilisées).
- [ ] Annonce aux utilisateurs avec les actions requises.

## Correctifs de sécurité

1. Le signalement reste privé (GitHub Private Vulnerability Reporting).
2. Le correctif est préparé dans une branche privée ou un fork restreint.
3. Les tests de non-régression et le build sont exécutés.
4. Une version de correctif est publiée dès que possible.
5. Un avis de sécurité est publié après disponibilité du correctif, avec les
   versions concernées et les mesures de contournement.

Ne jamais inclure de détails exploitables dans une issue publique avant la
publication du correctif.

## Dépréciations

- Une fonctionnalité dépréciée est annoncée au moins **une version mineure**
  avant son retrait.
- La documentation indique la version de retrait et l’alternative.
- Les changements de protocole suivent la politique de
  [`AGENT-PROTOCOL.md`](AGENT-PROTOCOL.md).

## Retour arrière

En cas de régression après publication :

1. identifier la dernière version saine et l’image correspondante ;
2. restaurer la base depuis la sauvegarde si le schéma a changé ;
3. redéployer l’image précédente ;
4. documenter l’incident dans `CHANGES.md` et, si nécessaire, publier un
   correctif ;
5. informer les utilisateurs.

Le retour arrière d’un conteneur ne restaure ni les données ni le schéma : voir
[`BACKUP-RESTORE.md`](BACKUP-RESTORE.md).

## Après la publication

- [ ] Mettre à jour `HANDOFF.local.md` sur l’instance de référence (fichier
  local, jamais versionné).
- [ ] Vérifier les tableaux de bord ou alertes de l’instance.
- [ ] Ouvrir les issues de suivi pour les points reportés.
