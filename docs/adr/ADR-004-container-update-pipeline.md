# ADR-004 — Pipeline de mise à jour des conteneurs

| Rubrique | Contenu |
|---|---|
| **Statut** | Accepté (`Accepted`) |
| **Date** | 2026-12-01 |

## Contexte

Mettre à jour automatiquement des conteneurs est pratique, mais une nouvelle
image peut casser un service au démarrage : configuration incompatible, migration
de base, volume, permission, mauvaise variable d'environnement. Recréer le
conteneur « en production » puis constater l'échec laisse le service indisponible
et ne fournit que des journaux bruts.

Les outils classiques de type Watchtower remplacent le conteneur directement dès
qu'une image plus récente existe. Ce comportement est inacceptable pour des
services d'infrastructure (DNS, reverse proxy, fournisseur d'identité), et il ne
permet ni test préalable ni retour arrière automatique.

Guard doit donc :

- vérifier qu'une mise à jour est réellement disponible ;
- tester la nouvelle image **avant** de toucher à la production ;
- revenir automatiquement en arrière en cas d'échec ;
- laisser l'opérateur décider pour les services sensibles ;
- fonctionner pour un conteneur isolé comme pour une stack complète.

## Décision

Adopter un **pipeline transactionnel en quatre phases**, piloté par les
étiquettes `guard.*` :

1. **Récupération de l'image cible.** Guard vérifie les étiquettes et digests du
   registre OCI (cache 24 h), puis télécharge l'image demandée. Si l'image est
   déjà à jour et que la référence n'a pas changé, le pipeline s'arrête
   (`up-to-date`).
2. **Bac à sable en lecture seule.** Guard crée un conteneur temporaire à partir
   de la configuration inspectée, avec les mêmes réseaux et les **volumes montés
   en lecture seule** (`:ro`), marqué `guard.sandbox=true`. La production continue
   de tourner pendant le test.
3. **Vérification de non-régression.** Le bac à sable doit rester en cours
   d'exécution et réussir la stratégie configurée :
   - `healthcheck` : état Docker `healthy` (ou démarrage stable sans healthcheck) ;
   - `http` : réponse 2xx sur un point de terminaison ;
   - `tcp` : port ouvert ;
   - `exec` : commande de test sortant avec le code 0.
   Le délai est borné par `guard.test.timeout` (60 s par défaut).
4. **Promotion ou retour arrière.** En cas de succès, le conteneur de production
   est arrêté, supprimé et recréé avec la configuration d'origine et les réseaux
   préservés, puis démarré. En cas d'échec, le bac à sable est supprimé, la
   production reste intacte et le diagnostic est renvoyé avec les journaux et,
   si un worker IA est configuré, une **analyse de cause racine**.

Les garde-fous associés :

- `guard.update.mode` : `notify`, `manual` ou `auto` ;
- `guard.critical` : un service critique n'est **jamais** mis à jour
  automatiquement ; il exige une action explicite et confirmée ;
- `guard.enable` : opt-in par conteneur ; sans étiquette, aucune mise à jour
  automatique ;
- application d'un compose : même logique de sauvegarde, de recréation et de
  **retour arrière automatique** en cas d'échec de santé.

## Alternatives

| Alternative | Pourquoi elle n'a pas été retenue |
|---|---|
| **Watchtower / recréation directe** | Simple, mais aucun test préalable ni retour arrière ; unacceptable pour les services critiques. |
| **Mise à jour en place** (redémarrage sur la nouvelle image) | Ne permet pas de tester sans interrompre la production et complique le retour arrière. |
| **Blue/green complet** | Plus sûr, mais coûteux en ressources et difficile à généraliser à des conteneurs avec volumes et ports fixes sur un homelab. |
| **Canary avec répartition de trafic** | Nécessite un proxy et une gestion de trafic que Guard ne contrôle pas universellement. |
| **Mises à jour manuelles uniquement** | Sûr, mais fastidieux et contraire à l'automatisation recherchée ; ne teste pas davantage la nouvelle image. |
| **Test d'intégration complet avant promotion** | Idéal, mais impossible à générer automatiquement pour chaque application ; le test de démarrage couvre déjà la majorité des régressions. |

## Conséquences positives

- **Réduction du risque** : une image qui ne démarre pas est détectée avant la
  production.
- **Retour arrière automatique** : en cas d'échec, le service reste disponible et
  l'opérateur reçoit un diagnostic exploitable.
- **Politique par conteneur** : les étiquettes `guard.*` permettent d'adapter
  mode, stratégie et délai sans code spécifique.
- **Protection des services critiques** : DNS, proxy ou identité ne sont jamais
  mis à jour sans confirmation.
- **Cohérence stacks et conteneurs** : le même pipeline s'applique service par
  service lors de la mise à jour d'une stack.
- **Traçabilité** : statuts explicites (`up-to-date`, `ignored`, `notify-only`,
  `critical-hold`, `rolled-back`, `promoted`) et diagnostic IA optionnel.

## Conséquences négatives

- **Ce n'est pas un test d'intégration** : le pipeline vérifie le démarrage et un
  point de contrôle, pas le comportement métier complet.
- **Le bac à sable partage le réseau et les volumes** : malgré le montage en
  lecture seule, un service peut avoir des effets de bord (appels externes,
  écritures sur des sockets, conflits de ports).
- **Ressources doublées pendant le test** : CPU, RAM et espace disque
  supplémentaires le temps de la vérification.
- **Applications avec état** : cloner un conteneur peut ne pas être pertinent
  (migrations, verrous, bases embarquées) ; le test peut échouer à tort.
- **Brève interruption à la promotion** : le conteneur est arrêté puis recréé,
  ce qui n'est pas un basculement sans coupure.
- **Diagnostic IA optionnel et variable** : sans worker IA, seuls les journaux
  sont fournis ; avec un modèle, la qualité du diagnostic dépend du modèle.
- **Dépendance aux registres** : limites de taux, authentification et
  disponibilité des registres peuvent retarder ou bloquer une mise à jour.

## Références

- Code : [`backend/internal/updater/engine.go`](../../backend/internal/updater/engine.go),
  [`backend/internal/updater/compose.go`](../../backend/internal/updater/compose.go),
  [`backend/internal/labels/parser.go`](../../backend/internal/labels/parser.go),
  [`backend/internal/imageupdate/checker.go`](../../backend/internal/imageupdate/checker.go),
  [`ai-worker/main.py`](../../ai-worker/main.py).
- Documentation : [`IMAGE-UPDATES.md`](../IMAGE-UPDATES.md), [`LABELS.md`](../LABELS.md),
  [`AI.md`](../AI.md), [`SECURITY.md`](../SECURITY.md).
- Historique : versions `0.5.0` (application de compose avec retour arrière),
  `0.9.52` (pipeline fiabilisé) et `0.9.55` (déploiements longs en arrière-plan),
  `CHANGES.md`.
