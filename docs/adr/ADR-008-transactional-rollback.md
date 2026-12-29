# ADR-008 — Mise à jour transactionnelle et retour arrière manuel

| Rubrique | Contenu |
|---|---|
| **Statut** | Accepté |
| **Date** | 2026-12-28 |

## Contexte

Le swap actuel (`swapWithBackup`) renomme l’ancien conteneur, le stoppe, crée et
démarre le nouveau, puis le restaure si la création, le démarrage ou le
healthcheck échoue. Il reste toutefois quatre trous :

1. après un succès, l’ancien conteneur est **supprimé** : aucun retour arrière
   possible depuis l’interface ;
2. un crash du serveur ou de l’agent **entre le renommage et le commit** laisse
   l’ancien conteneur arrêté sous un nom technique, sans reprise ;
3. `restoreBackupState` ignore les erreurs de renommage/démarrage : le service
   peut rester arrêté sans signal clair ;
4. la validation post-démarrage est courte (10 s de healthcheck, 0 s sans
   healthcheck) et le conteneur est validé même si la santé reste `starting`.

## Décision

Rendre le cycle de mise à jour **transactionnel** et conserver une version
précédente exploitable :

1. **Sauvegarde temporaire** : l’ancien conteneur est renommé
   `<nom>__guard_backup_<timestamp>` et stoppé.
2. **Création / démarrage / validation** : le nouveau conteneur doit démarrer,
   devenir `healthy` (ou rester `starting` au-delà d’un délai configurable,
   `GUARD_DEPLOY_VALIDATE_GRACE`, 60 s par défaut), puis survivre à une période
   d’observation (`GUARD_DEPLOY_SETTLE`, 5 s par défaut). Un arrêt, un code de
   sortie non nul ou un état `unhealthy` déclenche le rollback.
3. **Commit** : le backup devient `<nom>__guard_prev` (stoppé). Une seule
   version précédente est conservée par service ; l’ancienne précédente est
   supprimée. Sa durée de conservation est configurable (7 jours par défaut,
   `0` = illimitée) ; une purge périodique supprime aussi les anciens rollbacks
   de déploiement `<base>-<chiffres>` en gardant le plus récent.
4. **Rollback d’échec** : le nouveau conteneur est supprimé, le backup est
   renommé et redémarré ; toute erreur de restauration est remontée et
   journalisée.
5. **Reprise après crash** : au démarrage, Guard et chaque agent parcourent les
   conteneurs `__guard_backup_*` :
   - remplacement en marche → le backup devient la version précédente ;
   - remplacement absent → le backup est restauré sous son nom d’origine ;
   - remplacement arrêté → avertissement, aucune action destructive.
6. **Retour arrière manuel** : l’API et l’interface proposent de recréer le
   conteneur à partir de la configuration et de l’image de `__guard_prev`, via
   le **même swap transactionnel**. L’ancien conteneur courant devient la
   nouvelle version précédente, ce qui permet aussi de revenir en avant.

Le rollback manuel ne annule pas une migration de schéma déjà appliquée par la
version fautive ; l’interface le rappelle.

## Alternatives

| Alternative | Pourquoi elle n’a pas été retenue |
|---|---|
| **Conserver N versions en conteneurs stoppés** | Coût en métadonnées et confusion ; une seule version précédente couvre le besoin immédiat. |
| **Stocker les configurations dans SQLite côté serveur** | Les agents n’ont pas de base ; le conteneur stoppé est déjà la source de vérité locale et fonctionne aussi hors ligne. |
| **Blue-green avec deux noms et bascule de proxy** | Plus complexe (DNS/NPM, ports, volumes) et hors de portée d’un redémarrage de conteneur. |
| **Rollback par re-pull du tag précédent** | Un tag peut avoir bougé ; la configuration exacte (env, volumes, réseau) doit être conservée. |
| **Supprimer l’ancien dès le succès du healthcheck** | Interdit le retour arrière manuel demandé par les opérateurs. |

## Conséquences positives

- Un échec de création/démarrage/validation restaure réellement le service.
- Un crash au mauvais moment est réparé au redémarrage suivant.
- Le retour arrière est disponible depuis l’interface, sans reconstruction
  manuelle.
- La période de validation est configurable et couvre les conteneurs sans
  healthcheck.

## Conséquences négatives

- Chaque service garde un conteneur stoppé supplémentaire (métadonnées, pas de
  port ni de CPU).
- Les mises à jour attendent la validation (jusqu’à 60 s + 5 s), ce qui allonge
  les fenêtres automatiques.
- Les agents doivent être mis à jour pour bénéficier du rollback et de la
  reprise après crash.
- Le rollback manuel partage les volumes : une migration de schéma n’est pas
  annulée.
- Aucune surveillance post-commit prolongée : un conteneur qui devient
  `unhealthy` après la fenêtre de validation devra être rollbacké manuellement.

## Références

- [`IMAGE-UPDATES.md`](../IMAGE-UPDATES.md) — cycle et retour arrière.
- [`EVENTS.md`](../EVENTS.md) — événements `container.rollback`.
- Code : `backend/internal/updater/engine.go`,
  `backend/cmd/server/main.go`, `agent/cmd/agent/main.go`,
  `frontend/src/App.tsx`.
