# Résumés utilisateur des versions

Ce document donne, pour chaque version, ce qui change **concrètement** pour une
personne qui exploite Homelab Guard. Le détail technique (cause, correctif,
fichiers, tests) reste dans [`CHANGES.md`](../CHANGES.md).

## Comment lire une entrée

| Champ | Signification |
|---|---|
| **Version** | Version publiée. |
| **Résumé** | Ce que l'utilisateur constate. |
| **Action** | Ce qu'il faut faire après la mise à jour (redéploiement, vérification, migration). |

Une version est considérée comme documentée lorsque `CHANGES.md` contient le
détail technique et que ce fichier contient le résumé utilisateur.

## Versions récentes

| Version | Date | Résumé utilisateur | Action |
|---|---|---|---|
| **0.13.22** (déployée) | 2026-12-31 | Le graphe rattache les services publiés au proxy NPM réellement configuré, et non plus au dernier conteneur NPM détecté sur un autre nœud. Un NPM sans proxy host ne capte plus les liens. | Déployé sur le serveur de référence ; agents `0.13.11` inchangés. |
| **0.13.21** (déployée) | 2026-12-29 | Les réponses de la console IA sont affichées en Markdown : titres, listes, tableaux, liens, code inline et blocs de code avec bouton Copier. Le HTML brut et les images distantes ne sont pas exécutés. | Déployé sur le serveur de référence ; agents `0.13.11` inchangés. Recharger l’interface (`Ctrl+F5`). |
| **0.13.20** (déployée) | 2026-12-29 | `ssh_exec` ignore le marqueur de fin échoé dans la ligne de commande et attend le vrai marqueur avec code de sortie numérique. Corrige définitivement `invalid SSH output` sur un hôte de test. | Déployé sur le serveur de référence ; agents `0.13.11` inchangés. Recharger l’interface (`Ctrl+F5`). |
| **0.13.19** (déployée) | 2026-12-29 | `ssh_exec` vérifie que le shell a bien reçu et exécuté un ping avant d’envoyer la commande, avec plusieurs tentatives. | Déployé sur le serveur de référence ; agents `0.13.11` inchangés. |
| **0.13.18** (déployée) | 2026-12-29 | Corrige l’exécution `ssh_exec` de la console IA : la commande est envoyée sur une ligne et la session est synchronisée après `ssh_ready`, ce qui évite `invalid SSH output`. | Déployé sur le serveur de référence ; agents `0.13.11` inchangés. |
| **0.13.17** (déployée) | 2026-12-29 | L’agent IA peut exécuter une commande sur les hôtes du bastion SSH après approbation, au lieu de vous demander de changer de fenêtre pour la lancer vous-même. L’historique de la conversation est conservé quand vous changez d’onglet/fenêtre ou rechargez la page. | Déployé sur le serveur de référence ; agents `0.13.11` inchangés. Recharger l’interface (`Ctrl+F5`). |
| **0.13.16** (déployée) | 2026-12-29 | Corrige les 6 alertes Code Scanning : fuite du message d’erreur interne dans le worker IA, conversion/plafond des événements, permissions minimales des workflows CI. Aucun changement visible dans l’usage courant. | Déployé sur le serveur de référence ; agents `0.13.11` inchangés. |
| **0.13.15** (déployée) | 2026-12-29 | Le bastion SSH garde les sessions ouvertes : chaque système sélectionné ouvre un onglet, et passer de l’un à l’autre ne perd ni la commande en cours ni l’historique. Fermer l’onglet ou **Déconnecter** ferme la session. | Déployé sur le serveur de référence ; agents `0.13.11` inchangés. Recharger l’interface (`Ctrl+F5`). |
| **0.13.14** (déployée) | 2026-12-29 | Un `?` dans `guard.depends_on` (ex. `redis?`) marque une dépendance non bloquante : si elle tombe, le service passe en dégradé (orange) au lieu d’indisponible, et ses dépendants ne sont pas impactés. Sans `?`, la dépendance reste bloquante par défaut. Le terminal web affiche aussi les symboles Nerd Font du prompt si une telle police est installée sur le poste. | Déployé sur le serveur de référence ; agents `0.13.11` inchangés. Ajouter le `?` dans le compose puis redéployer le service concerné pour appliquer le label. |
| **0.13.13** (déployée) | 2026-12-29 | Chaque cartouche indique la disponibilité réelle du service : vert disponible, orange non joignable de l’extérieur (proxy/tunnel indisponible), rouge indisponible (conteneur arrêté/unhealthy ou dépendance HS, avec propagation), gris inconnu. Une infobulle et le détail expliquent la cause. Les pastilles se rafraîchissent toutes les 10 s et le cache est invalidé dès qu’un conteneur change. | Déployé sur le serveur de référence ; agents `0.13.11` inchangés. Recharger l’interface (`Ctrl+F5`). |
| **0.13.12** (déployée) | 2026-12-29 | Les liens du graphe se raccordent automatiquement au côté le plus proche des deux cartouches, même après un déplacement : plus de courbe qui part vers l’arrière ou traverse une carte. Le glisser du fond sélectionne au lasso, et une grille avec aimant permet d’aligner les cartouches (clic milieu pour déplacer la vue). | Déployé sur le serveur de référence ; agents `0.13.11` inchangés. Recharger l’interface (`Ctrl+F5`). |
| **0.13.11** (déployée) | 2026-12-29 | Les agents appliquent la même extraction d’environnement que le serveur : les nœuds distants ne remontent plus de fausses dépendances (`DB_ENGINE`, noms de base, mots de passe, ports). Le serveur réembarque les binaires d’agents alignés. | Serveur et tous les agents de l'instance de référence en `0.13.11`. |
| **0.13.10** (déployée) | 2026-12-29 | Le graphe ne montre plus de fausses dépendances entre services sans rapport : les variables de réglage (`DB_ENGINE`, `POSTGRES_DB`, mots de passe, ports) ne sont plus prises pour des hôtes, et les noms de service sont résolus dans leur propre stack. Une dépendance réciproque A ↔ B s’affiche désormais en un seul lien à double flèche. | Déployé sur le serveur de référence ; agents `0.13.4` inchangés (réinstaller les agents distants pour la même précision de leurs `env_hosts`). |
| **0.13.9** (déployée) | 2026-12-29 | Le graphe de dépendances masque désormais les conteneurs arrêtés (exited/dead/created), qui encombraient la vue ; une case permet de les réafficher. | Déployé sur le serveur de référence ; agents `0.13.4` inchangés. |
| **0.13.8** (déployée) | 2026-12-29 | Le zoom à la molette fonctionne, le clic milieu déplace la vue, et plusieurs cartouches peuvent être sélectionnées (Ctrl/Cmd/Shift+clic) puis déplacées ensemble. Correctif inclus : le pan au clic milieu accepte bien le bouton du milieu. | Déployé sur le serveur de référence ; agents `0.13.4` inchangés. |
| **0.13.7** (déployée) | 2026-12-29 | Le graphe de dépendances est plus grand et dispose du zoom (molette/boutons), du déplacement de la vue et d’un bouton d’ajustement. La disposition des cartouches reste mémorisée. | Déployé sur le serveur de référence ; agents `0.13.4` inchangés. |
| **0.13.6** (déployée) | 2026-12-29 | L’installation des agents utilise désormais l’URL publique Cloudflare par défaut et avertit si une adresse LAN est saisie. L’image conteneur GHCR est republiée à chaque version pour ne plus installer l’ancienne 0.9.51. | Déployé sur le serveur de référence ; image agent `latest` republiée sur GHCR (`0.13.4`). |
| **0.13.5** (déployée) | 2026-12-29 | Les approbations de la console IA fonctionnent à nouveau : l’identifiant d’appel du fournisseur est conservé et les schémas d’outils sont acceptés par tous les providers. | Déployé sur le serveur de référence ; agents `0.13.4` inchangés. |
| **0.13.4** (déployée) | 2026-12-29 | Corrige les mises à jour qui échouaient au test sandbox (`rw,ro`, notamment SearXNG) et la console IA : les erreurs du fournisseur s’affichent en clair, sans page HTML, et l’IA retrouve les échecs par nom de conteneur. | Déployé sur l'instance de référence ; agents alignés. Agent Proxmox à mettre à jour à son redémarrage. |
| **0.13.3** (déployée) | 2026-12-29 | Les anciens rollbacks ne s’accumulent plus : Guard garde une seule version précédente par conteneur, supprime les autres, et permet de régler la durée de conservation (7 jours par défaut). Un bouton « Nettoyer maintenant » est disponible. | Déployé sur l'instance de référence ; agents alignés. Agent Proxmox à mettre à jour à son redémarrage. |
| **0.13.2** (déployée) | 2026-12-29 | Les cartouches du graphe de dépendances peuvent être déplacés librement et la disposition est mémorisée, avec un bouton de réinitialisation. | Déployé sur le serveur de référence ; agents `0.13.1` inchangés. |
| **0.13.1** (déployée) | 2026-12-29 | Le graphe détecte automatiquement le proxy et cloudflared : si le tunnel ou NPM tombe, tous les services publiés sont marqués impactés. Aucun label supplémentaire n’est nécessaire. | Déployé sur l'instance de référence ; agents alignés. Agent Proxmox à mettre à jour à son redémarrage. |
| **0.13.0** (main, non déployée) | 2026-12-29 | Le catalogue affiche un véritable graphe de dépendances : labels `guard.depends_on`, Compose, variables d’environnement, NPM et corrections manuelles. Les réseaux partagés ne créent plus de fausses dépendances. Impact d’une panne, ordre de redémarrage et cycles sont visibles. | Mettre à jour le serveur **et les agents** (nouveaux champs `service` et `env_hosts`). |
| **0.12.1** (déployée) | 2026-12-28 | Corrige la recréation des conteneurs sur Podman en cgroup v2 : les mises à jour et retours arrière n’échouent plus sur `memory swappiness`. | Déployé sur le serveur et les agents de l'instance de référence. Agent Proxmox à mettre à jour avec `install-proxmox-agent.sh --upgrade` à son redémarrage. |
| **0.12.0** (main, non déployée) | 2026-12-28 | Les mises à jour deviennent transactionnelles : validation prolongée, reprise automatique après un crash et conservation de la version précédente. Un bouton **retour arrière** permet de restaurer la version précédente depuis l’interface. | Mettre à jour le serveur **et les agents** (le rollback et la reprise sont exécutés côté agent). |
| **0.11.0** (déployée) | 2026-12-28 | Nouvel onglet **Catalogue** : tous les services de tous les nœuds, leurs stacks, groupes, réseaux, ports et URLs publiées via NPM, avec les dépendances déduites. Les agents hors ligne sont signalés sans bloquer la vue. | Déployé sur le serveur de référence ; agents `0.10.2` inchangés. |
| **0.10.2** (déployée) | 2026-12-28 | L’historique couvre désormais les conteneurs de **tous les agents**, ainsi que les déploiements Compose et de stacks. Les échecs de déploiement sont visibles avec les logs et le diagnostic, et la console IA peut les analyser. | Déployé sur l'instance de référence. Agent Proxmox encore en `0.9.79` : exécuter `install-proxmox-agent.sh --upgrade` pour activer ses événements. |
| **0.10.1** (déployée) | 2026-12-28 | Les échecs de mise à jour sont désormais conservés avec le message, les journaux du conteneur et le diagnostic IA. La console IA peut les relire, relancer une mise à jour et suivre le job, avec approbation. L’historique permet de déplier ces détails. | Déployé sur le serveur de référence ; agents inchangés (`0.9.79`). Aucun changement d’agent requis. |
| **0.10.0** (non déployée) | 2026-12-28 | Nouvel onglet **Historique** : journal des créations, démarrages, arrêts, suppressions, événements de santé, mises à jour et actions API, avec filtres et recherche. Les changements faits hors Guard sur l’hôte sont désormais visibles (moteur Docker local). | Redémarrer le serveur. Optionnel : `GUARD_EVENT_RETENTION_DAYS` (30 par défaut). Les agents n’ont pas besoin d’être mis à jour pour cette fonction. |
| **0.9.79** (déployée) | 2026-12-28 | Durcissement de l’API issu de l’audit : requêtes trop volumineuses refusées (413), limites de débit sur la connexion, l’IA, les vérifications d’images et l’enrôlement des agents (429), mutations protégées contre le cross-site (403/415), RBAC fail-closed, timeouts HTTP, en-têtes de sécurité (CSP/HSTS) et journal d’audit des actions. Aucune migration ; vérifier que le reverse proxy transmet `X-Forwarded-Proto`/`X-Forwarded-For`. | Déployé sur l’instance de référence (serveur et agents ; agent Proxmox à passer en `0.9.79`). Vérifier `GUARD_PUBLIC_URL` et les en-têtes du reverse proxy. |
| **0.9.78** (main, non déployée) | 2026-12-27 | Audit complet de l’API : inventaire des routes, revue RBAC et des secrets, analyse statique, avis de dépendances et plan de remédiation priorisé. Aucun changement visible dans l’application. | Aucune action ; lire [`docs/API-AUDIT.md`](API-AUDIT.md). |
| **0.9.77** (main, non déployée) | 2026-12-27 | Le projet se dote d’une gouvernance communautaire : code de conduite, rôles et prise de décision, mainteneurs, DCO, modèles d’issue et de pull request, support et processus de publication. Aucun changement visible dans l’application. | Aucune action ; consulter `CONTRIBUTING.md`, `GOVERNANCE.md` et `SUPPORT.md`. |
| **0.9.76** (main, non déployée) | 2026-12-27 | Les mises à jour de Guard sont désormais couvertes par des tests d’intégration : protocole agent sur un vrai WebSocket, tests de l’agent dans la CI et vérification du rollback de pile sur un moteur Docker/Podman réel. Aucun changement visible dans l’interface. | Aucune action requise ; déploiement inutile pour les tests seuls. |
| **0.9.75** (main, déployée) | 2026-12-27 | Le protocole entre Guard et les agents est officiellement versionné (`1.0`) : poignée de main au connect, version visible dans les journaux, catalogue des commandes documenté et erreurs structurées. Les agents antérieurs continuent de fonctionner en mode legacy. | Mettre à jour le serveur et les agents. Aucune migration. |
| **0.9.74** (main, déployée) | 2026-12-27 | La colonne **Image** de l’onglet Containers est tronquée à 40 caractères (le nom complet reste visible au survol) et la page ne s’élargit plus : les colonnes d’actions restent visibles. | Mettre à jour le serveur uniquement ; agents inchangés. |
| **0.9.73** (main, non déployée) | 2026-12-27 | Les mises à jour ne suppriment plus l'ancien conteneur avant d'avoir validé le nouveau : en cas d'échec, la version précédente est restaurée automatiquement. Les stacks sont recréées dans l'ordre `depends_on` (base de données d'abord) et un échec interrompt les services suivants. Les bases de données sont testées dans un bac à sable avec des volumes vides, sans toucher aux données réelles. Nouveau **créneau de mise à jour automatique** dans les réglages Containers. | Mettre à jour le serveur et les agents. Renseigner `guard.update.mode: "auto"` sur les services à mettre à jour automatiquement, puis activer le créneau. Sauvegarder les données des services avec état avant une mise à jour. |
| **0.9.72** (main, déployée) | 2026-12-27 | Consolidation RBAC : matrice centralisée, permission explicite `compose_validate`, refus par défaut des mutations non déclarées et journalisation de la permission évaluée. Aucun changement des rôles administrateur/utilisateur/spectateur. | Mettre à jour le serveur et les agents ; aucune migration de base. |
| **0.9.71** (déployée) | 2026-12-27 | Durcissement des WebSockets et du bastion SSH : les terminaux navigateur n'acceptent que leur propre origine, les trames et les tailles de terminal sont bornées, les agents silencieux sont déconnectés, les cibles SSH sont validées et la clé d'hôte est revérifiée côté serveur (échec fermé). | Mettre à jour le serveur et les agents. Renseigner `GUARD_PUBLIC_URL` (ou `GUARD_ALLOWED_ORIGINS` si le proxy réécrit `Host`) ; aucune migration de base. |
| **0.9.70** (Test/latest) | 2026-12-05 | Identité cryptographique par agent et enveloppes chiffrées pour les clés SSH : Guard ne transmet plus de clé privée en clair. Migration automatique des hôtes existants, rotation/révocation admin. Les commandes/entrypoints scalaires Compose sont découpés correctement en arguments, avec avertissement de validation. Export ZIP partiel ou total des configurations Docker (`docker-compose.yml` + `.env`) depuis les réglages, en local ou via un agent. Agents Linux natifs avec capacités optionnelles Docker/Podman et Proxmox, validation de l’utilisateur et du socket Podman rootless, sans régression du bastion SSH. | Mettre à jour les agents avec le volume d'identité ; vérifier les hôtes SSH migrés. mTLS interne NPM ↔ Guard : durcissement recommandé, non bloquant, à planifier. Protéger les archives d'export contenant des `.env`. |
| **0.9.69** (main, non publiée) | 2026-12-03 | Le menu est personnalisable : ordre des onglets et vue par défaut configurables, mémorisés dans le navigateur. La page Agents n'est plus imposée au démarrage. | Recharger l'interface ; utiliser l'icône de disposition du menu. |
| **0.9.68** (main, non publiée) | 2026-12-03 | La page **Agents** passe en tête du menu et devient l'onglet d'accueil : on commence par déployer les agents avant d'utiliser les autres modules. | Aucune. |
| **0.9.67** (main, non publiée) | 2026-12-03 | Nouvelle page **Agents** dédiée au déploiement et à la gestion. L'agent détecte automatiquement Docker ou Podman et expose son moteur, sa version et ses capacités ; la gestion des agents quitte les réglages Conteneurs. | Mettre à jour les agents et vérifier leur présence dans la page Agents. |
| **0.9.66** | 2026-12-03 | Le mode sans OIDC est strictement en lecture seule ; les utilisateurs OIDC gardent lecture, compose en lecture seule et générateur IA ; agents et SSH sont réservés aux administrateurs. Le bastion SSH passe par l'agent relais : Guard ne joint plus directement les cibles. | Mettre à jour les agents ; vérifier le relais SSH sur les hôtes sensibles. |
| **0.9.65** | 2026-12-02 | Le sélecteur de modèle IA devient filtrable et trié, pratique avec les fournisseurs à nombreux modèles (OpenRouter). | Aucune. |
| **0.9.64** | 2026-12-02 | Le bastion SSH vérifie la clé d'hôte : mémorisation au premier contact, refus en cas de changement, pré-épinglage possible. | Vérifier les hôtes sensibles et pré-épingler leur empreinte SHA-256. |
| **0.9.63** | 2026-12-02 | Thèmes Jour/Nuit/Système ; les déploiements de stacks n'attendent plus 3 minutes un contrôle de santé. | Aucune. |
| **0.9.62** | 2026-12-02 | Dans l'onglet Cloudflare, le domaine d'un service devient un lien direct vers le site. | Aucune. |
| **0.9.61** | 2026-12-01 | Les services d'une stack peuvent de nouveau se joindre par leur nom ; le déploiement attend jusqu'à 3 minutes un contrôle de santé. | Redéployer les stacks concernées si des services ne se résolvaient pas. |
| **0.9.60** | 2026-12-01 | Retour à la mire de connexion : logo, bouton OIDC et liens légaux, tout en conservant les pages publiques. | Aucune. |
| **0.9.59** | 2026-12-01 | La page d'accueil publique redevient une présentation courte avec bouton de connexion. | Aucune. |
| **0.9.58** | 2026-12-01 | Accueil public pour la validation de marque, politique de confidentialité enrichie et vérification Google Search Console. | Configurer éventuellement `GOOGLE_SITE_VERIFICATION`. |
| **0.9.57** | 2026-12-01 | La page de connexion habituelle revient ; nouveau logo robot sur la connexion, les pages légales et le favicon. | Aucune. |
| **0.9.56** | 2026-12-01 | Ajout des pages publiques accueil, confidentialité et conditions, accessibles sans session. | Renseigner les URL publiques si une plateforme les demande. |
| **0.9.55** | 2026-12-01 | Les déploiements longs (stacks, compose, mises à jour) ne renvoient plus de 504 : ils continuent en arrière-plan. | Aucune ; l'interface suit le job automatiquement. |
| **0.9.54** | 2026-12-01 | Les stacks conservent `entrypoint`, `healthcheck`, `user`, capacités, `tmpfs`, etc. lors d'un redéploiement. | Redéployer les stacks pour restaurer les champs perdus. |
| **0.9.53** | 2026-12-01 | Les stacks respectent leurs réseaux Compose, y compris les réseaux externes et les alias. | Redéployer les stacks pour rétablir les réseaux. |
| **0.9.52** | 2026-12-01 | « Test et mise à jour » teste réellement la version cible ; le bouton des stacks applique le même pipeline. | Relancer une mise à jour si un badge restait incohérent. |
| **0.9.51** | 2026-11-29 | Proxmox passe par un agent en WSS : Guard n'a plus besoin d'accéder directement à l'API Proxmox. | Recréer les clusters Proxmox créés avant 0.9.51 ; agent ≥ 0.9.51. |
| **0.9.50** | 2026-11-29 | Vue « Tous les nœuds » : conteneurs de l'hôte et des agents dans un seul tableau. | Aucune. |

## Versions antérieures

Les versions `0.9.0` à `0.9.49` restent documentées dans `CHANGES.md` avec leur
détail technique. Leur résumé utilisateur sera ajouté progressivement, sans
réécrire l'historique.

## Modèle pour une nouvelle version

```markdown
| **X.Y.Z** | AAAA-MM-JJ | Résumé en une ou deux phrases, orienté usage. | Action concrète ou « Aucune ». |
```

Règles :

- ne pas recopier le titre technique de `CHANGES.md` ;
- dire ce qui change pour l'utilisateur, pas comment le code est organisé ;
- préciser toute action de migration, redémarrage, sauvegarde ou vérification ;
- mentionner une limite ou un comportement inchangé si cela évite une confusion.

## Documents liés

- [`CHANGES.md`](../CHANGES.md) — journal technique détaillé.
- [`DOCUMENTATION.md`](DOCUMENTATION.md) — politique de documentation.
- [`COMPATIBILITY.md`](COMPATIBILITY.md) — versions testées et supportées.
- [`BRANCHES.md`](BRANCHES.md) — canaux `main`, `Test`, `latest`.
