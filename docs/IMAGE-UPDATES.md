# Détection des mises à jour d'images

La colonne **Mise à jour** de la page Containers indique si une image plus
récente est disponible. Elle ne déclenche aucune mise à jour : elle sert à
décider, notamment pour les services critiques.

## Fonctionnement

- Chaque image est vérifiée via son registre OCI.
- Le résultat est mis en cache **24 heures**.
- Un bouton **Vérifier les MAJ** permet de forcer une vérification immédiate.
- Le badge affiche le tag détecté, avec le détail et l'heure du contrôle en
  infobulle.

Deux cas sont couverts :

1. **Tag versionné** (`2026.8.7`, `1.27.3`, `16-alpine`…) :
   - comparaison avec les tags du même suffixe et de même forme ;
   - un tag plus récent affiche une mise à jour même si le tag courant est figé
     dans un `.env` ou un compose ;
   - le majeur est conservé : `postgres:16-alpine` reste proposé en `16.x`, il
     ne saute pas vers `17-alpine` (migration manuelle).
2. **Tag mobile** (`latest`, `stable`, `alpine`…) :
   - comparaison du digest distant avec **tous** les digests locaux connus pour
     l'image.

Une différence de digest sur un tag versionné est également signalée (tag
republié). La comparaison porte sur l'ensemble des `RepoDigests` : un tag
republié avec un contenu identique ne produit pas de faux positif.

## Registres pris en charge

- Docker Hub (`docker.io`, `library/…`) ;
- GHCR (`ghcr.io`) ;
- Quay (`quay.io`) ;
- Google Container Registry (`gcr.io`) ;
- Microsoft Container Registry (`mcr.microsoft.com`) ;
- GitLab (`registry.gitlab.com`) ;
- LinuxServer (`lscr.io`) ;
- Kubernetes (`registry.k8s.io`).

Les registres privés, les images locales (`localhost/…`) et les références par
digest ne sont pas vérifiés. La colonne affiche `—` avec l'erreur en infobulle.

## Lien vers la nouvelle version

Le badge **Nouvelle version** est un lien :

- vers la page de releases du projet lorsque l’image expose
  `org.opencontainers.image.source` ou `org.opencontainers.image.url` ;
- sinon vers la page des tags du registre (Docker Hub, Quay, etc.).

Cela permet de consulter les notes de version et les éventuels breaking changes
avant de décider d’une mise à jour.

## Mise à jour d’une stack

Lorsqu’un conteneur appartient à une stack, la colonne **Mise à jour** affiche
aussi **Voir la stack**. Ce lien ouvre l’onglet **Stacks** avec la recherche
préremplie sur le nom de la stack.

Dans l’onglet **Stacks**, le bouton **Mettre à jour** exécute le même pipeline
que la colonne Containers, service par service :

1. vérification fraîche de chaque image de la stack ;
2. pull de la version cible ;
3. test sandbox et non-régression ;
4. promotion ou rollback ;
5. réécriture du compose stocké pour conserver les nouveaux tags ;
6. confirmation unique si la stack contient des services critiques.

Les services déjà à jour sont ignorés ; les échecs et rollbacks sont listés dans
le panneau.

Le redéploiement d’une stack respecte sa section `networks` : réseaux externes
(`external: true`), réseaux propres à la stack (`<stack>_<réseau>`) et alias de
réseau. Le premier réseau déclaré reste le réseau principal du conteneur.

## Services critiques

La détection est **informative uniquement** :

- aucun conteneur n'est mis à jour automatiquement ;
- les services `guard.critical` restent protégés ;
- l'opérateur décide de lancer ou non **Test & Update** ;
- le badge permet de repérer les mises à jour disponibles avant une fenêtre de
  maintenance.

## Limitations

- Le calcul de version est heuristique : il compare les composants numériques
  et conserve le suffixe (`-alpine`, `-slim`, etc.). Seuls les tags de même
  forme et de même majeur sont proposés.
- Les tags de pré-release (`-rc`, `-beta`…) ne sont pas comparés à un tag stable
  sans suffixe.
- Les listes de tags sont paginées et limitées pour éviter les abus.
- Les limites de taux des registres publics peuvent retarder une vérification.
- Les registres nécessitant une authentification ne sont pas encore gérés.

## Dépannage

- **Aucun badge** : le tag courant est déjà le plus récent, ou le registre n'a
  pas pu être interrogé.
- **Infobulle avec erreur** : registre non supporté, image locale, référence par
  digest ou limite de taux.
- **Vérification forcée** : bouton **Vérifier les MAJ** dans la page Containers.
