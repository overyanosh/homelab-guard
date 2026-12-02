# Détection des mises à jour d'images

La colonne **Mise à jour** de la page Conteneurs indique si une image plus
récente est disponible. Elle ne déclenche aucune mise à jour : elle sert à
décider, notamment pour les services critiques.

## Fonctionnement

- Chaque image est vérifiée via son registre OCI.
- Le résultat est mis en cache **24 heures**.
- Un bouton **Vérifier les MAJ** permet de forcer une vérification immédiate.
- Le badge affiche l'étiquette détectée, avec le détail et l'heure du contrôle en
  infobulle.

Deux cas sont couverts :

1. **Tag versionné** (`2026.8.7`, `1.27.3`, `16-alpine`…) :
   - comparaison avec les étiquettes du même suffixe et de même forme ;
   - une étiquette plus récente affiche une mise à jour même si l'étiquette courante est figée
     dans un `.env` ou un compose ;
   - le majeur est conservé : `postgres:16-alpine` reste proposé en `16.x`, il
     ne saute pas vers `17-alpine` (migration manuelle).
2. **Tag mobile** (`latest`, `stable`, `alpine`…) :
   - comparaison du digest distant avec **tous** les digests locaux connus pour
     l'image.

Une différence de digest sur une étiquette versionnée est également signalée
(étiquette republiée). La comparaison porte sur l'ensemble des `RepoDigests` :
une étiquette republiée avec un contenu identique ne produit pas de faux positif.

## Registres pris en charge

- Docker Hub (`docker.io`, `library/…`) ;
- GHCR (`ghcr.io`) ;
- Quay (`quay.io`) ;
- Google Conteneur Registry (`gcr.io`) ;
- Microsoft Conteneur Registry (`mcr.microsoft.com`) ;
- GitLab (`registry.gitlab.com`) ;
- LinuxServer (`lscr.io`) ;
- Kubernetes (`registry.k8s.io`).

Les registres privés, les images locales (`localhost/…`) et les références par
digest ne sont pas vérifiés. La colonne affiche `—` avec l'erreur en infobulle.

## Lien vers la nouvelle version

Le badge **Nouvelle version** est un lien :

- vers la page de publications du projet lorsque l’image expose
  `org.opencontainers.image.source` ou `org.opencontainers.image.url` ;
- sinon vers la page des étiquettes du registre (Docker Hub, Quay, etc.).

Cela permet de consulter les notes de version et les éventuels breaking changes
avant de décider d’une mise à jour.

## Mise à jour d’une stack

Lorsqu’un conteneur appartient à une stack, la colonne **Mise à jour** affiche
aussi **Voir la stack**. Ce lien ouvre l’onglet **Stacks** avec la recherche
préremplie sur le nom de la stack.

Dans l’onglet **Stacks**, le bouton **Mettre à jour** exécute le même pipeline
que la colonne Conteneurs, service par service :

1. vérification fraîche de chaque image de la stack ;
2. récupération de la version cible ;
3. test en bac à sable et non-régression ;
4. promotion ou retour arrière ;
5. réécriture du compose stocké pour conserver les nouvelles étiquettes ;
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
- l'opérateur décide de lancer ou non **Test et mise à jour** ;
- le badge permet de repérer les mises à jour disponibles avant une fenêtre de
  maintenance.

## Limitations

- Le calcul de version est heuristique : il compare les composants numériques
  et conserve le suffixe (`-alpine`, `-slim`, etc.). Seules les étiquettes de même
  forme et de même majeur sont proposés.
- Les étiquettes de préversion (`-rc`, `-beta`…) ne sont pas comparés à une étiquette stable
  sans suffixe.
- Les listes d'étiquettes sont paginées et limitées pour éviter les abus.
- Les limites de taux des registres publics peuvent retarder une vérification.
- Les registres nécessitant une authentification ne sont pas encore gérés.

## Dépannage

- **Aucun badge** : l'étiquette courante est déjà le plus récent, ou le registre n'a
  pas pu être interrogé.
- **Infobulle avec erreur** : registre non supporté, image locale, référence par
  digest ou limite de taux.
- **Vérification forcée** : bouton **Vérifier les MAJ** dans la page Conteneurs.
