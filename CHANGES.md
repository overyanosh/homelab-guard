> **Journal technique.** Les résumés orientés utilisateur, version par version,
> sont dans [`docs/RELEASES.md`](docs/RELEASES.md). Une version est complète
> lorsque les deux entrées existent.

## Version 0.13.22 (2026-12-31) — Proxy d'entrée cohérent avec l'intégration NPM

- Le catalogue ne choisit plus le dernier conteneur NPM détecté : il retient le
  proxy réellement configuré dans l'intégration NPM.
- La sélection utilise d'abord l'hôte de `NPM_URL` et le service de
  `NPM_SERVICE`, puis le nombre d'upstreams NPM qui désignent un conteneur du
  nœud, et enfin le nœud local. Un NPM sans proxy host sur un autre nœud ne
  capte plus les arêtes `ingress`.
- La chaîne `ingress` → `ingress-path` reste détectée sans label ; le tunnel
  relié est celui du proxy retenu.
- Tests ajoutés avec deux NPM (un configuré, un vide sur un autre nœud) : les
  liens vont au bon proxy, avec indice explicite, par les upstreams, et en
  repli sur le nœud local.
- Aucun changement d'agent ou de protocole.

## Version 0.13.21 (2026-12-29) — Markdown dans la console IA

- Les réponses de la console **Agent IA Ops** sont rendues en **Markdown** :
  titres, paragraphes, listes, citations, tableaux GFM, liens cliquables, code
  inline et blocs de code avec bouton **Copier**.
- Le HTML brut du modèle n'est pas exécuté et les images distantes ne sont pas
  chargées (confidentialité) ; les liens n'acceptent que `http(s)` et `mailto`.
- Les messages de l'utilisateur restent en texte brut pour ne pas interpréter
  les caractères Markdown d'une commande.
- Dépendances frontend ajoutées : `react-markdown` et `remark-gfm`.
- Aucun changement de backend, d'agent ou de protocole.

## Version 0.13.20 (2026-12-29) — Parsing fiable de la sortie `ssh_exec`

- La cause exacte du dernier `invalid SSH output` était le marqueur de fin
  **échoé dans la ligne de commande** : le parseur le prenait pour le résultat
  et tentait de lire un code de sortie après `%s`.
- `ssh_exec` n’accepte désormais qu’un marqueur **suivi d’un code de sortie
  numérique** ; le marqueur présent dans l’écho est ignoré. Le serveur continue
  à lire la sortie jusqu’au vrai résultat.
- Test ajouté : un écho seul n’est jamais interprété comme un résultat.
- Les diagnostics restent journalisés (hôte + extrait de sortie, jamais la
  commande). Aucun changement d’agent.

## Version 0.13.19 (2026-12-29) — Synchronisation fiable de `ssh_exec`

- `ssh_exec` envoie maintenant un **ping de synchronisation** au shell avant la
  commande : le serveur attend que le marqueur soit à la fois **renvoyé en écho** et
  **exécuté** (preuve que l’agent a enregistré la session et que le shell lit
  l’entrée), avec jusqu’à 4 tentatives.
- Cela couvre les agents 0.13.11, qui envoient `ssh_ready` juste avant
  d’enregistrer la session, et les shells dont le MOTD/prompt est encore en
  cours. Le ping n’a aucun effet de bord.
- Les erreurs `invalid SSH output` sont désormais journalisées avec un extrait
  de la sortie brute pour diagnostic (hôte + sortie, jamais la commande).
- Tests de parsing/quotation conservés ; aucun changement d’agent.

## Version 0.13.18 (2026-12-29) — Correctif d’exécution SSH de la console IA

- `ssh_exec` envoie désormais la commande sur **une seule ligne**. Le script
  multi-ligne laissait bash/zsh en mode PS2 (continuation) : la commande
  apparaissait dans le terminal mais n’était pas exécutée, d’où
  `invalid SSH output`.
- Une synchronisation de **250 ms** après `ssh_ready` évite que l’entrée soit
  perdue par les agents 0.13.11, qui enregistrent la session juste après avoir
  envoyé `ssh_ready`.
- Le délai de démarrage du shell et le prompt sont ainsi absorbés avant l’envoi
  de la commande ; aucun changement d’agent requis.
- Tests de parsing/quotation conservés.

## Version 0.13.17 (2026-12-29) — Console IA : SSH via bastion et historique

- La **conversation de la console IA est conservée** dans `sessionStorage` :
  changer d’onglet ou de fenêtre, ou recharger la page, ne perd plus les
  messages ni le contexte. Le bouton **Vider la conversation** efface aussi le
  stockage local à l’onglet.
- Nouvel outil **`ssh_exec`** : l’agent IA peut exécuter une commande
  **non interactive** sur un hôte SSH enregistré, via le même relais que le
  bastion, après **approbation** de l’administrateur. Résultat : sortie nettoyée
  (ANSI retiré), code de sortie, hôte. Timeout 30 s par défaut (120 s max),
  sortie plafonnée à 32 Kio.
- La clé d’hôte est vérifiée/épinglée comme pour le terminal (TOFU) ; la clé
  privée SSH reste dans l’enveloppe de l’agent et n’est jamais exposée au
  modèle.
- Aucun changement d’agent ni de protocole : l’outil réutilise `ssh_open`,
  `ssh_input` et `ssh_close` existants.
- Tests ajoutés sur le parsing des marqueurs de sortie et le quoting shell.
- Serveur/UI uniquement.

## Version 0.13.16 (2026-12-29) — Correctifs Code Scanning

- **Worker IA** : le middleware d’erreur JSON ne renvoie plus le message
  d’exception au client. L’exception reste journalisée côté serveur ; la réponse
  est `{"detail":{"error":"internal_error"}}`. Corrige
  `py/stack-trace-exposure`.
- **Événements** : le paramètre `limit` est parsé avec `strconv.Atoi` (plus de
  conversion `int64` → `int`) et l’allocation de la liste est plafonnée par une
  constante (500 maximum). Corrige `go/incorrect-integer-conversion` et
  `go/uncontrolled-allocation-size`.
- **Workflows Tests et Docs** : ajout de `permissions: contents: read` au niveau
  du workflow, moindre privilège pour `GITHUB_TOKEN`. Corrige les alertes
  `actions/missing-workflow-permissions`.
- Test ajouté sur le parsing de `limit` (valeurs invalides, négatives et
  débordement).
- Aucun changement de protocole ni d’agent ; serveur/UI uniquement.

## Version 0.13.15 (2026-12-29) — Sessions SSH persistantes dans le bastion

- Le bastion SSH ouvre désormais **un onglet par système**. Changer d’onglet ne
  démonte plus le terminal : la connexion WebSocket, la session SSH côté agent,
  la commande en cours et l’historique xterm restent actifs.
- Sélectionner un hôte déjà ouvert réactive son onglet au lieu d’ouvrir une
  seconde session. La croix d’un onglet ou le bouton **Déconnecter** ferme
  uniquement cette session.
- Les terminaux masqués ne redimensionnent plus le PTY à 0 ; ils se réajustent
  et reprennent le focus au retour sur l’onglet.
- Quitter l’onglet **Bastion SSH** de Guard ou fermer le navigateur termine
  toujours les sessions : la persistance est côté navigateur, pas un démon.
- Aucun changement de protocole ni d’agent : l’agent gardait déjà la session
  tant que le WebSocket navigateur restait ouvert. Serveur/UI uniquement.

## Version 0.13.14 (2026-12-29) — Dépendances non bloquantes

- `guard.depends_on` accepte le suffixe **`?`** pour marquer une dépendance
  **non bloquante** : `guard.depends_on=postgres,redis?`. Sans suffixe, la
  dépendance reste bloquante par défaut.
- Si une dépendance non bloquante est indisponible, le service passe en
  **dégradé** (orange, cause `optional`) au lieu d’indisponible, et ses propres
  dépendants ne sont pas impactés. Une dépendance bloquante indisponible rend
  toujours le service indisponible (rouge) et propage la panne.
- L’API expose `optional: true` sur l’arête ; une paire réciproque dont les deux
  directions n’ont pas la même optionalité n’est pas fusionnée, pour ne pas
  fausser la disponibilité d’un sens.
- Interface : lien en pointillé fin, badge **non bloquante** dans le tableau et
  marqueur `~` dans le détail ; la raison de dégradation est explicitée.
- Terminal web (SSH et conteneurs) : la pile de polices inclut les **Nerd Fonts**
  (`JetBrainsMono Nerd Font`, `JetBrainsMono NF`, `JetBrainsMono Nerd Font Mono`,
  `JetBrainsMonoNL Nerd Font`) avant les polices classiques, pour afficher les
  glyphes des prompts starship/Powerline/oh-my-zsh. Repli sur
  JetBrains Mono/Fira Code/Hack/monospace.
- Le suffixe `?` voyage déjà dans `guard.depends_on` : **aucune mise à jour
  d’agent n’est nécessaire**, y compris pour les nœuds distants.
- Tests : dépendance optionnelle dégradante, absence de propagation, défaut
  bloquant, priorité bloquante, fusion réciproque mixte.

## Version 0.13.13 (2026-12-29) — Disponibilité dérivée des dépendances

- Chaque service expose une disponibilité calculée à partir de son état et du
  graphe de dépendances :
  - `available` : conteneur en marche (et sain) avec toutes ses dépendances
    fonctionnelles ;
  - `degraded` : service fonctionnel mais **non joignable de l’extérieur** parce
    que le proxy ou le tunnel d’exposition est indisponible (ou démarrage en
    cours) ;
  - `down` : conteneur arrêté/unhealthy, ou dépendance fonctionnelle
    indisponible — la panne se propage aux services dépendants ;
  - `unknown` : état non communiqué.
- Les arêtes `ingress`/`ingress-path` (NPM, cloudflared) ne bloquent pas le
  fonctionnement interne : elles dégradent seulement l’exposition publique. Une
  base de données arrêtée, elle, rend le service indisponible.
- L’API expose `availability`, `availability_cause` et
  `availability_blocked_by` (identifiants des services bloquants).
- L’interface affiche une pastille colorée sur chaque cartouche, une légende,
  une infobulle explicative, la même pastille dans le tableau et le détail de
  disponibilité dans le panneau du service.
- Tests : cascade de dépendance, chaîne proxy/tunnel, dépendance interne vs
  exposition, conteneur unhealthy/en démarrage, cycles.
- Rafraîchissement quasi temps réel : le catalogue est rechargé toutes les
  **10 s** lorsque l’onglet est visible (et immédiatement au retour de focus ou
  de visibilité). Le cache serveur de 10 s est **invalidé dès qu’un conteneur
  change**, via les événements Docker locaux et ceux des agents. La latence
  typique passe d’environ 60 s à 10 s maximum.
- Aucun changement de protocole ni d’agent ; serveur/UI uniquement.

## Version 0.13.12 (2026-12-29) — Liens qui suivent les cartouches et lasso

- Le graphe raccorde chaque arête au **côté le plus proche** des deux
  cartouches : gauche/droite quand ils sont côte à côte, haut/bas quand ils sont
  empilés, y compris après un déplacement manuel. La courbe quitte chaque
  cartouche perpendiculairement à son bord, ce qui supprime les liens qui
  traversent une carte ou repartent vers l’arrière.
- Les flèches simples et doubles (`↔`) conservent leur orientation.
- **Sélection au lasso** : glisser directement sur le fond (le clic milieu déplace
  la vue). Tous les cartouches touchés par le rectangle sont sélectionnés ;
  Ctrl/Cmd/Maj ajoute à la sélection existante.
- **Grille et aimant** : grille de 20 px alignée sur la disposition automatique ;
  le bouton **Aimant** active ou désactive l’alignement des cartouches déplacés
  sur la grille. Le réglage est mémorisé dans le navigateur.
- Aucun changement d’API, de dépendance ou d’agent ; serveur/UI uniquement.
- Agents alignés : l’agent Proxmox est passé en `0.13.11` (tous les nœuds le sont).

## Version 0.13.11 (2026-12-29) — Agents alignés sur l’extraction d’environnement

- L’agent 0.13.11 embarque le correctif d’inférence `env` de la 0.13.10 : les
  valeurs de réglage (`DB_ENGINE`, `POSTGRES_DB`, `*_USER`, `*_PASSWORD`,
  `*_PORT`) ne sont plus envoyées comme hôtes dans `env_hosts`. Les nœuds
  distants produisent donc les mêmes dépendances que le nœud local.
- Le serveur 0.13.11 réembarque les binaires d’agent amd64/arm64 alignés et
  l’installeur natif `--upgrade` sert cette version.
- Aucun changement de protocole (`1.0`), de schéma de base ni d’interface.
- Mise à jour des agents recommandée pour bénéficier de la précision du
  catalogue sur les nœuds distants.

## Version 0.13.10 (2026-12-29) — Graphe sans fausses dépendances

- L’inférence `env` ne traite plus les **valeurs de réglage** comme des hôtes :
  `DB_ENGINE=postgres`, `POSTGRES_DB=litellm`, `POSTGRES_USER`, `*_PASSWORD`
  et `*_PORT` sont ignorés. Seules les variables qui désignent réellement une
  adresse (`*_HOST`, `*_URL`, `*_SERVER`, `*_ENDPOINT`, schéma `://`) sont
  retenues. Fin de la dépendance fantôme
  `ciso-assistant-backend → litellm-postgres`.
- Les noms de service Compose sont résolus **dans la stack du service source**
  avant le reste du nœud : `postgres` ou `db` appartenant à un autre projet ne
  capturent plus l’arête. Les indices `env` ne se rabattent plus sur un service
  homonyme d’une autre stack.
- Une paire d’arêtes réciproques `A → B` et `B → A` est fusionnée en **une seule
  arête canonique** (`bidirectional: true`) rendue avec une double pointe dans
  le graphe et un marqueur `↔` dans le tableau. L’origine la plus forte est
  conservée ; l’ordre de redémarrage signale toujours un cycle réel.
- Tests : valeurs d’environnement de production (CISO-assistant / ai-front),
  résolution par stack et fusion réciproque.
- Aucun changement de protocole agent, aucune migration ; serveur/UI uniquement.

## Version 0.13.9 (2026-12-29) — Graphe sans conteneurs arrêtés

- Le graphe masque par défaut les conteneurs `exited`, `dead` et `created`
  (rollbacks historiques, jobs terminés) qui n’apportent pas de dépendances
  utiles.
- Case **Afficher les conteneurs arrêtés** pour les réafficher.
- Le tableau et la vue détaillée continuent de lister tous les services.
- Aucune nouvelle dépendance ; version serveur/UI 0.13.9.

## Version 0.13.8 (2026-12-29) — Molette, pan milieu et sélection multiple

- Correction du zoom molette : le listener est rattaché après le chargement du
  graphe (il ne l’était pas quand le SVG n’existait pas encore).
- Déplacement de la vue au **clic milieu** maintenu, en plus du glisser du fond.
- Sélection multiple des cartouches : Ctrl/Cmd/Shift+clic (graphe ou tableau),
  surbrillance de toutes les cartouches, puces de sélection dans le détail.
- Déplacement groupé : glisser une cartouche sélectionnée déplace toutes les
  cartouches sélectionnées.
- Correction du pan au clic milieu : `startPan` acceptait seulement le bouton gauche ; le clic milieu est maintenant autorisé et l’autoscroll navigateur est neutralisé.
- Aucune nouvelle dépendance ; version serveur/UI 0.13.8.

## Version 0.13.7 (2026-12-29) — Zoom et déplacement du graphe

- Graphe de dépendances dans une vue de 560 px avec zoom (molette et boutons),
  déplacement de la vue par glisser du fond, et bouton **Ajuster**.
- La position des cartouches reste mémorisée ; le zoom recalcule correctement
  le déplacement des cartouches.
- Aucune nouvelle dépendance. Une vue 3D réelle nécessiterait un moteur WebGL
  ou une bibliothèque supplémentaire ; elle n’est pas incluse dans ce correctif.

## Version 0.13.6 (2026-12-29) — Installation des agents via Cloudflare

- `GET /api/version` expose `public_url` (`GUARD_PUBLIC_URL` ou origine de la
  requête).
- L’écran Agents utilise cette URL par défaut et avertit lorsqu’une adresse
  privée (LAN, localhost, `.local`) est saisie : un agent distant ne peut pas la
  joindre, et le WebSocket `/ws/agent` échouerait.
- Journaux de rejet WebSocket agent (jeton invalide, identité manquante, échec
  d’upgrade) avec IP, sans jamais journaliser le jeton.
- Nouveau workflow `publish-agent-main.yml` : publication de l’image agent
  (`latest` + version) sur GHCR à chaque évolution de l’agent, pour éviter que
  le mode conteneur installe l’ancienne image 0.9.51.
- Les commandes conteneur restent optionnelles ; le mode Linux natif passe
  entièrement par Cloudflare.
- Aucun changement de protocole agent.

## Version 0.13.5 (2026-12-29) — Approbations IA et schémas d’outils

- Correction du `tool_call_id` envoyé après approbation : il utilise désormais
  l’identifiant du fournisseur (`call_…`) et non l’identifiant interne de
  l’action. Corrige `No tool output found for function call …`.
- `required` des schémas d’outils est toujours un tableau (`[]`), jamais `null` ;
  certains fournisseurs (Azure via OpenRouter) rejetaient `guard_snapshot`.
- Tests des schémas et de la conservation interne du `tool_call_id`.
- Aucun changement d’agent ni d’API.

## Version 0.13.4 (2026-12-29) — Correctifs mises à jour et console IA

- Sandbox : normalisation des options de bind (`rw,ro` → `ro`), qui faisait
  échouer la mise à jour de SearXNG et de tout conteneur avec un montage `rw`.
- Journal : les échecs de mise à jour sont enregistrés sous le nom du conteneur
  (et non l’ID), donc `list_update_events` les retrouve par nom.
- Console IA : `upgrade_container` force par défaut une mise à jour explicite
  (`notify-only` n’est plus retourné par inadvertance).
- Console IA : les erreurs fournisseur ne renvoient plus de HTML. Le worker
  renvoie un JSON structuré, le backend un message lisible avec `request_id`,
  et le frontend n’affiche plus de page HTML brute.
- Format des messages d’outils : suppression du champ legacy `name` et envoi
  explicite de `content: null` pour les appels d’outils de l’assistant
  (compatibilité OpenRouter/providers stricts).
- Tests : options de bind, format des messages, parsing des erreurs.
- L’événement historique SearXNG a été reclassé sous son nom en base.

## Version 0.13.3 (2026-12-29) — Purge et rétention des rollbacks

- Purge automatique des rollbacks de déploiement `<base>-<chiffres>` : un seul
  est conservé par base (`homelab-guard`, `homelab-guard-agent`), les autres sont
  supprimés immédiatement.
- Purge des `<service>__guard_prev` après la durée de conservation configurée.
- Réglage **Rollbacks et versions précédentes** dans les réglages Docker :
  conservation en jours (0 = illimitée, défaut 7) et bouton **Nettoyer
  maintenant**.
- API : `GET/PUT /api/settings/rollback` et
  `POST /api/settings/rollback/cleanup` (admin).
- Purge au démarrage et toutes les 6 heures, sur le serveur et via la commande
  agent `cleanup_rollbacks` pour les nœuds distants.
- Agents `0.13.3` requis pour la purge distante ; les anciens agents ignorent la
  commande et sont nettoyés à la prochaine mise à jour.
- Tests de reconnaissance des suffixes de rollback.

## Version 0.13.2 (2026-12-29) — Graphe de dépendances déplaçable

- Les cartouches du graphe peuvent être déplacés à la souris ou au doigt.
- La disposition personnalisée est mémorisée par service dans le navigateur
  (`hg.catalog.positions`) et survit aux rafraîchissements.
- Bouton **Réinitialiser la disposition** pour revenir au layout automatique.
- Le canevas SVG s’étend pour accueillir les cartouches déplacés.
- Aucun changement d’API ni d’agent.

## Version 0.13.1 (2026-12-29) — Chaîne d’exposition automatique

- Détection sans label des composants d’entrée : NPM, Traefik, Caddy, HAProxy,
  Envoy (rôle `proxy`) et cloudflared (rôle `tunnel`).
- Arête automatique `proxy → cloudflared` (`ingress-path`) : une panne du tunnel
  impacte le proxy et tous les services publiés.
- Les services publiés dépendent du proxy via les upstreams NPM ; aucun label
  n’est requis.
- Rôles exposés dans l’API et l’UI (badges proxy/tunnel), impact et ordre de
  redémarrage calculés sur la chaîne complète.
- Tests de détection par image/nom et de la chaîne ingress.
- Limite : routage exact du tunnel inconnu ; plusieurs tunnels sont reliés de
  façon conservatrice.

## Version 0.13.0 (2026-12-29) — Dépendances sémantiques dirigées

- ADR-009 : abandon des liens par réseau/stack, introduction d’arêtes dirigées
  `source → target` avec origine et confiance.
- Origines : `manual` (base), `label` (`guard.depends_on`), `compose`
  (`depends_on`/`links`/`network_mode`), `ingress` (NPM), `env`
  (`DATABASE_URL`, `REDIS_HOST`, …).
- Aucun lien créé par un réseau Docker partagé (`proxy` inclus) ; la stack reste
  un regroupement.
- Résolution des indices d’environnement limitée au même nœud ; une dépendance
  inconnue déclarée produit un avertissement.
- Agents : `list_containers` expose `service` et `env_hosts` (hôtes seulement,
  jamais les valeurs d’environnement).
- API : `POST /api/catalog/dependencies` et
  `DELETE /api/catalog/dependencies/{id}` (admin), cache invalidé.
- UI : graphe SVG orienté (vue complète/voisinage), dépendances
  directes/transitives, impact d’une panne, ordre de redémarrage, cycles,
  ajout/suppression manuelle.
- Tests : extraction d’environnement, labels, Compose, ingress, priorité
  manuelle, absence de dépendance inter-nœuds, store des dépendances.
- Limites : dépendances non déclarées invisibles, heuristiques à confiance
  moyenne, composes hors Guard non analysés.

## Version 0.12.1 (2026-12-28) — Compatibilité Podman cgroup v2

- `sanitizeHostConfigForRecreate` retire un `MemorySwappiness=0` explicite avant
  de recréer un conteneur ; Podman/crun refuse cette valeur en cgroup v2, Docker
  l’accepte.
- Repli supplémentaire si la création échoue sur `memory swappiness`.
- Validé par un cycle réel promotion → `__guard_prev` → rollback sur Podman.
- Aucun changement d’API ni de protocole.

## Version 0.12.0 (2026-12-28) — Mises à jour transactionnelles et rollback

- ADR-008 : cycle transactionnel conservant l’ancien conteneur jusqu’à la
  validation complète.
- Après succès, l’ancien conteneur devient `<nom>__guard_prev` (stoppé) au lieu
  d’être supprimé ; une seule version précédente est conservée.
- Reprise au démarrage des `__guard_backup_*` laissés par un crash : restauration
  si le remplacement a disparu, conversion en version précédente s’il tourne.
- Restauration d’échec avec erreurs vérifiées et journalisées.
- Validation : healthcheck jusqu’à `GUARD_DEPLOY_VALIDATE_GRACE` (60 s par
  défaut), observation `GUARD_DEPLOY_SETTLE` (5 s par défaut), rollback si arrêt,
  code non nul ou `unhealthy`.
- API et UI de retour arrière local et distant : recréation depuis la
  configuration/image de `__guard_prev` via le même swap transactionnel.
- Événements `container.rollback` (statuts `rolled-back`/`rollback-failed`).
- Commandes agent `container_previous` et `container_rollback`.
- Tests de nommage, de validation et de durée d’observation.
- Limites : une seule version précédente, migrations de schéma non annulées,
  pas de surveillance post-commit prolongée.

## Version 0.11.0 (2026-12-28) — Catalogue de services (Phase 2)

- ADR-007 : catalogue calculé à la demande, sans table d’inventaire.
- `GET /api/catalog` (permission `read`) : agrégation du moteur local et des
  agents Docker, labels `guard.*`/Compose, réseaux, ports, URLs NPM, cache 10 s.
- Liens inférés : stacks, réseaux Docker non standard (par nœud) et upstreams
  NPM ; déduplication et plafond de 2 000 liens.
- Onglet **Catalogue** : compteurs, filtres nœud/recherche, tableau des services
  et tableau des dépendances, avertissements agents/NPM.
- Tests unitaires d’agrégation (URLs NPM par nœud, réseaux cross-node, doublons).
- Documentation `CATALOG.md`, ADR-007 et mise à jour roadmap/architecture.
- Aucun changement de protocole agent.

## Version 0.10.2 (2026-12-28) — Événements des agents et déploiements

- ADR-006 : trame `event` non sollicitée sur le WebSocket agent, compatible
  avec les anciens pairs.
- Les agents remontent les événements Docker filtrés (`create`, `start`, `die`,
  `stop`, `kill`, `destroy`, `pause`, `unpause`, `oom`, `update`, `rename`,
  `health_status`) ; file bornée côté serveur et nœud local ignoré (doublons).
- Journalisation des résultats `compose.apply` et `stack.deploy` (local et
  distant) avec logs et diagnostic en cas d’échec.
- Console IA : `list_update_events` couvre aussi les déploiements Compose/stack.
- UI Historique : nouveaux types Compose/stack.
- Tests : mapping, filtres `Kinds`, résultats Compose/stack, filtre d’actions
  agent.
- Limite : la livraison d’événements agent est au mieux (pas de rejeu après
  déconnexion) ; les erreurs de validation avant déploiement restent en 400.

## Version 0.10.1 (2026-12-28) — Reprise des échecs de mise à jour par l’IA

- Colonne `details` dans `events` (migration douce) : journaux du conteneur et
  diagnostic IA pour les échecs de mise à jour.
- Journalisation des résultats d’upgrade locaux, distants, de flotte et de la
  console IA, avec statut `promoted`, `test-failed`, `rolled-back` ou `error`.
- Console IA : `list_update_events` (lecture des échecs), `upgrade_container`
  (relance asynchrone, test en bac à sable, rollback, confirmation des services
  critiques) et `get_job` (suivi).
- UI Historique : dépliage des détails (logs + diagnostic) sur un échec.
- Tests : migration `details`, contenu des échecs, filtre des outils IA.
- Limite : les erreurs de déploiement Compose ne sont pas encore journalisées.

## Version 0.10.0 (2026-12-28) — Journal d’événements (Phase 2)

- ADR-005 : décision d’un journal append-only dans SQLite, sources, rétention et
  limites (agents distants non inclus).
- Table `events` et index (date, nœud, type, conteneur), purge configurable
  (`GUARD_EVENT_RETENTION_DAYS`, 30 jours par défaut, `0` = illimité).
- Collecte des événements Docker du moteur local : création, démarrage, arrêt,
  sortie, suppression, pause, OOM, santé, mise à jour, renommage.
- Ingestion des mutations API (`api.mutation`) et des résultats de la fenêtre de
  mise à jour (`container.update`).
- `GET /api/events` (permission `read`) avec filtres nœud/type/conteneur,
  recherche et pagination par curseur.
- Onglet **Historique** FR/EN : filtres, recherche, actualisation automatique,
  pagination et badges de statut.
- Documentation `docs/EVENTS.md` et mise à jour ADR/architecture/roadmap.
- Limites assumées : événements Docker des agents distants, jobs asynchrones
  (effets visibles via `docker events`) et séries temporelles (Prometheus) hors
  périmètre de ce lot.

## Version 0.9.79 (2026-12-28) — Durcissement HTTP issu de l’audit

- Limites de corps par famille (1/2/4/8 Mio) avec réponse `413`, y compris
  pour les corps chunked (`http.MaxBytesError` converti en 413).
- RBAC fail-closed : `PermissionDeny` refusé pour tous les rôles, permission
  `PermissionAdmin` explicite (export, clés publiques, configurations
  Cloudflare/Tailscale, jobs), allowlist des lectures et deux tests
  d’inventaire (lectures + 90 mutations).
- `http.Server` avec `ReadHeaderTimeout` 10 s, `IdleTimeout` 120 s et
  `MaxHeaderBytes` 1 Mio.
- Limitation de débit en mémoire (auth/agent par IP, IA et registre par
  utilisateur) avec `429`/`Retry-After` ; `GUARD_RATE_LIMIT=off` pour désactiver.
- Contrôle `Origin` + `Sec-Fetch-Site` + `Content-Type: application/json` sur
  les mutations `/api/*`.
- Réponses 5xx génériques avec `request_id` ; détail conservé dans les journaux
  (110 emplacements).
- Journal d’audit structuré des mutations (rôle, utilisateur, route, statut,
  durée, IP).
- `requestOrigin` : `GUARD_PUBLIC_URL` prioritaire, hôte canonique validé.
- `RandomToken` retourne une erreur ; plus de repli sur l’horloge.
- En-têtes de sécurité (CSP, `frame-ancestors`, HSTS, `Referrer-Policy`) et CSP
  à nonce pour la coquille SPA.
- Assainissement des valeurs de journal et annotations gosec justifiées.
- Constats AUD-01/AUD-02 acceptés pour ce déploiement privé et documentés.

## Version 0.9.78 (2026-12-27) — Audit API

- Inventaire des 149 enregistrements de routes (HTTP, WebSockets, public,
  installateurs, SPA) et revue de la chaîne
  authentification → RBAC → capacités d’agent.
- Revue des lectures sensibles, du masquage des secrets, des erreurs, des
  journaux et des WebSockets.
- Analyse statique : `go vet`, `govulncheck`, `gosec`, avis Dependabot.
- Constats documentés avec preuve, gravité et recommandation :
  OIDC fail-open sans groupes/allowlist, `email_verified` ignoré, absence de
  limite de corps HTTP, RBAC par défaut trop permissif sur les lectures,
  administrateur autorisé sur permission vide, absence de timeouts HTTP,
  absence de limitation de débit, CSRF/origine, fuites d’erreurs, audit des
  mutations, `Host` dans le sitemap, repli de `RandomToken`, en-têtes de
  sécurité, `InsecureSkipVerify` opt-in, lecture `.env` admin, log injection,
  avis Docker non atteignables.
- Plan de remédiation en trois priorités et commandes de reproduction.
- Aucun changement d’exécution ; version destinée à la traçabilité.

## Version 0.9.77 (2026-12-27) — Gouvernance communautaire

- `CODE_OF_CONDUCT.md` : Contributor Covenant 2.1 adapté, avec signalement privé
  et mesures graduées.
- `GOVERNANCE.md` : rôles, consensus paresseux, RFC pour les changements
  structurants, nomination et retrait des mainteneurs, continuité et sécurité.
- `MAINTAINERS.md` : mainteneur actuel, domaines, disponibilité et accès.
- `SUPPORT.md` : canaux d’aide, informations à fournir et limites du support.
- `DCO` + sign-off obligatoire (`git commit -s`) ; `CONTRIBUTING.md` réécrit
  (parcours, tests, branches, revue, documentation, sécurité).
- Modèles GitHub : rapport de bug, proposition de fonctionnalité, configuration
  des contact links et modèle de pull request.
- `docs/RELEASE-PROCESS.md` : checklist de version, validation, publication
  `Test`/`latest`, correctifs de sécurité, dépréciation et retour arrière.
- Discussions GitHub activées et labels de triage complétés (`security`,
  `architecture`, `monitoring`, `ai`, `breaking-change`, `needs-triage`).
- Aucun changement de comportement à l’exécution. Version destinée à la
  traçabilité documentaire ; aucun déploiement nécessaire.

## Version 0.9.76 (2026-12-27) — Tests d’intégration

- Tests d’intégration du protocole agent sur un vrai WebSocket
  (`backend/internal/agenthub/protocol_integration_test.go`) : handshake
  `hello`/`registered` côté hub, heartbeat, refus d’une version majeure
  incompatible, corrélation `request_id`, timeout, flux `exec` et SSH.
- Test d’intégration Docker du moteur de mise à jour
  (`backend/internal/updater/docker_integration_test.go`, tag `integration`) :
  déploiement d’une pile réelle, échec de démarrage du remplaçant, restauration
  du conteneur d’origine (même ID et même commande), puis mise à jour saine.
  Protégé par `GUARD_INTEGRATION_DOCKER=1`.
- Les tests de l’agent sont désormais exécutables hors de l’image :
  `scripts/test-agent.sh` prépare une copie du module backend et lance `go vet`
  puis `go test ./agent/...`.
- Nouveau workflow CI `.github/workflows/tests.yml` : backend, agent et
  intégration Docker sur `main` et les pull requests.
- Documentation [`docs/TESTING.md`](docs/TESTING.md) : niveaux, commandes,
  variables, limites et dépannage.
- Aucun changement de comportement à l’exécution. Version 0.9.76 destinée à la
  traçabilité ; aucun déploiement n’est nécessaire pour les tests seuls.

## Version 0.9.75 (2026-12-27) — Protocole agent versionné

- Nouveau paquet partagé `backend/internal/agentproto` : enveloppe, types de
  trames, heartbeat, `hello`/`registered`, erreurs et constantes de limites.
- Protocole `1.0` : handshake envoyé par l’agent à la connexion, réponse
  `registered` avec `protocol_version` et `server_version`, heartbeat versionné.
- Compatibilité par composant majeur ; version absente = pair legacy `1.0`.
  Un majeur différent produit une trame `error` `protocol_incompatible` et la
  fermeture du canal.
- Erreurs structurées (`error` + `code` optionnel) ; une action inconnue renvoie
  désormais `unsupported_action` au lieu d’une réponse nulle.
- `ConnectedNode` expose le protocole négocié ; `/api/nodes` le transmet.
- Documentation normative [`docs/AGENT-PROTOCOL.md`](docs/AGENT-PROTOCOL.md) :
  transport, enveloppe, handshake, heartbeat, catalogue des commandes, flux
  `exec`/SSH, limites, évolution et compatibilité.
- Tests du contrat : versions, legacy, enveloppe, `hello`, erreurs.
- Aucun changement de schéma de base ; les agents antérieurs restent acceptés.

## Version 0.9.74 (2026-12-27) — Affichage de la liste des conteneurs

- La colonne **Image** est limitée à 40 caractères (début et fin conservés,
  valeur complète dans l’infobulle).
- `main` reçoit `min-w-0` : la zone de contenu ne s’élargit plus avec la table,
  le défilement horizontal reste confiné et la colonne **Actions** est visible.
- Aucun changement de protocole ni d’agent ; serveur et interface uniquement.

## Version 0.9.73 (2026-12-27) — Fiabilité des mises à jour

- Recréation d'une stack : l'ancien conteneur n'est plus supprimé avant la
  création du nouveau. Il est renommé (`<nom>__guard_backup_<horodatage>`),
  arrêté proprement, conservé jusqu'au démarrage et à la santé du remplaçant,
  puis supprimé. Un échec de création, de démarrage ou de health check restaure
  automatiquement l'ancien conteneur.
- Ordre de déploiement basé sur `depends_on` : les bases de données et courtiers
  sont mis à jour avant les services qui en dépendent. Un échec interrompt la
  suite et les services restants sont marqués `skipped`, pour éviter qu'une
  application passe à une version attendant un schéma que la base a refusé.
- Arrêt gracieux : `stop_grace_period` du compose est respecté, avec un délai de
  60 s par défaut pour les services avec état (au lieu de 15 s).
- Bac à sable des services avec état : les volumes de données nommés et les
  montages sous les répertoires de données usuels sont remplacés par des volumes
  anonymes vides. L'image démarre et s'initialise sans verrouiller ni modifier
  les données de production ; les fichiers de configuration restent montés en
  lecture seule.
- Statuts distincts : `test-failed` (le bac à sable a échoué, la production n'a
  pas été touchée) et `rolled-back` (le remplaçant a échoué et l'ancien
  conteneur a été restauré). Les messages et journaux sont remontés dans l'API.
- Promotion d'image : remplacement par renommage/sauvegarde au lieu d'une
  suppression suivie d'une création. En cas d'échec, l'ancien conteneur est
  restauré au lieu de laisser le service supprimé.
- Nouveau créneau de mise à jour automatique dans **Réglages → Containers** :
  activation, jours, heure de début, durée, inclusion optionnelle des services
  avec état et des agents distants. Une seule exécution par occurrence, y
  compris après un redémarrage du serveur.
- Éligibilité : `guard.enable=true` et `guard.update.mode=auto` sont requis. Les
  services critiques sont toujours exclus (`critical-hold`), les services avec
  état sont exclus par défaut (`stateful-hold`), et `guard.update.schedule`
  (cron) peut restreindre la fenêtre. Les mises à jour distantes passent par
  `upgrade_container` sur les agents connectés.
- Dernière exécution (horodatage, résultats par conteneur) persistée et affichée
  dans les réglages.
- Tests : calcul de fenêtre (dont passage de minuit), validation de
  configuration, cron, ordre `depends_on` et détection des images avec état.
- Aucun changement de schéma de base. Les agents doivent être alignés en 0.9.73
  pour bénéficier du nouveau pipeline de recréation des stacks.

## Version 0.9.72 (2026-12-27) — Consolidation RBAC

- Matrice d’autorisation centralisée : chaque requête est associée à une
  permission explicite (`read`, `compose_read`, `compose_validate`,
  `compose_write`, `exec`, `docker_write`, `agents_manage`, `ssh_*`,
  `cloudflare_write`, `adguard_write`, `tailscale_write`, `proxmox_write`,
  `settings_write`, `ai_compose`, `ai_console`).
- Les mutations non déclarées sont refusées par défaut ; les rôles
  utilisateur et spectateur restent en lecture seule.
- Les contrôles de handler (`exec`, console IA, Tailscale, réglages) utilisent
  les mêmes permissions que le middleware.
- Les refus RBAC journalisent et renvoient la permission évaluée.
- Tests : mapping méthode/chemin → permission, matrice des rôles, refus des
  mutations inconnues et validation Compose réservée aux rôles autorisés.
- Aucun changement de rôle ni de schéma de base. Les agents sont réalignés en 0.9.72 sans changement de protocole.

## Version 0.9.71 (2026-12-27) — Durcissement WebSocket et SSH

- WebSockets navigateur `/ws/exec` et `/ws/ssh` : validation `same-origin`
  obligatoire de l'en-tête `Origin` (avec `GUARD_PUBLIC_URL`,
  `GUARD_ALLOWED_ORIGINS` et reconstitution via `Host`/`X-Forwarded-*`).
  `/ws/agent` accepte un client non navigateur sans `Origin`, mais refuse une
  origine étrangère.
- Limites de trames (1 Mio navigateur, 8 Mio agent), délai d'écriture de 10 s
  sur les WebSockets navigateur et agent, et déconnexion d'un agent sans
  heartbeat depuis 60 s (heartbeat toutes les 15 s). Un échec d'écriture du
  heartbeat ferme désormais le canal pour déclencher la reconnexion.
- Les vérifications d'autorisation (capacité `exec`/`ssh`, enveloppe SSH
  présente) sont faites avant l'upgrade WebSocket, avec réponse HTTP adaptée.
  Les écritures navigateur sont sérialisées et datées (corrige une course
  possible entre la sortie du terminal distant et une erreur de relais).
- Tailles de terminal bornées à 500 colonnes × 200 lignes côté serveur et agent.
- Cibles SSH validées côté serveur à la création et côté agent avant le
  `ssh.Dial` (hôte, port 1–65535, utilisateur ; IPv6 entre crochets normalisée ;
  caractères de contrôle refusés). Le nom d'hôte SSH est également validé.
- Clé d'hôte SSH : Guard revérifie la clé rapportée par l'agent, exige sa
  présence au premier contact, la compare à l'empreinte pré-épinglée et à la clé
  mémorisée, et ferme la session en cas de refus ou de conflit d'enregistrement.
  L'erreur « hôte introuvable » ne renvoie plus de détail interne.
- Variables `GUARD_ALLOWED_ORIGINS` et `GUARD_PUBLIC_URL` transmises au
  conteneur par les fichiers Compose.
- Tests : validation d'origine navigateur/agent, validation des cibles SSH,
  bornes de terminal, vérification de clé d'hôte au premier contact/mismatch,
  rejet d'une cible SSH invalide par l'agent.

## Version 0.9.70 (2026-12-05) — Identité agent et enveloppes SSH

- Chaque agent possède une **identité X25519** persistante, distincte du jeton
  d'enrôlement. La clé privée est un fichier `0600` sur volume, jamais en
  variable d'environnement ni dans le protocole.
- Les clés privées SSH sont stockées dans des **enveloppes hybrides** liées à
  l'agent, à l'hôte, à la version et à l'usage. Guard ne transmet plus de PEM.
- Migration automatique des hôtes existants vers les enveloppes à la première
  connexion de leur agent ; aucun fallback PEM.
- Rotation/révocation admin de l'identité agent ; invalidation des enveloppes.
- AAD et version d'enveloppe vérifiées strictement par l'agent.
- Tests : cryptographie, mauvais destinataire, AAD, migration, révocation,
  absence de sérialisation des secrets, et intégration agent → serveur SSH local.
- Documentation : architecture, bastion SSH, sécurité, déploiement/NPM et
  variables d'environnement.
- Les agents utilisent désormais le point d'entrée public HTTPS/WSS
  (`https://guard.example.com`) ; le port interne `9015` n'est plus exposé sur
  le LAN et reste privé au réseau Docker de NPM.
- Le mTLS interne NPM ↔ Guard est requalifié en **durcissement recommandé**,
  non bloquant, à planifier. Le déploiement actuel reste protégé par le TLS
  public NPM et le réseau Docker privé ; la liaison interne reste en HTTP dans
  ce réseau.
- `command` et `entrypoint` scalaires sont désormais découpés en arguments selon
  la syntaxe shell-like de Compose (guillemets et échappements), sans exécution
  de shell. La validation avertit sur les formes scalaires multi-mots et les
  opérateurs shell ; des tests couvrent le cas Valkey, les listes et les
  guillemets.
- Nouvelle exportation ZIP des configurations Docker depuis les réglages :
  sélection partielle ou export total des stacks et conteneurs, en local ou
  depuis un agent, avec `docker-compose.yml`, `.env` disponible, manifeste et
  avertissements. Export réservé aux administrateurs OIDC.
- Agents Linux natifs : installateur systemd sans Docker/Podman, capacités
  séparées (`ssh`, `docker`, `exec`, `proxmox`), heartbeat adapté, activation
  explicite de Docker/Podman et affichage des agents Proxmox dans la page
  Agents. Les capacités autorisées sont contrôlées côté serveur et côté agent.
- Podman rootless : l'installateur valide l'utilisateur, le socket
  `/run/user/<uid>/podman/podman.sock`, sa lisibilité et la connexion `_ping`,
  puis configure le service sous ce compte avec `XDG_RUNTIME_DIR` et
  `DOCKER_HOST`.
- Documentation de la vision d'architecture de l'agent en cinq couches
  (`docs/AGENT-ARCHITECTURE.md`) : Agent Core, Linux Adapter, Container
  Adapters, Infrastructure Adapter et Policy Engine.
- Documentation entièrement en français (`CONTRIBUTING.md`, `SECURITY.md`,
  pages légales) et suppression des valeurs d'infrastructure réelles des
  documents et exemples. Les pages légales utilisent l'origine de la requête et
  `GUARD_CONTACT_EMAIL`.

## Version 0.9.69 (2026-12-03) — Menu personnalisable

- La page **Agents** n'est plus imposée comme vue par défaut : la vue d'ouverture
  est configurable.
- Nouvelle boîte **Disposition du menu** (icône à côté du thème et de la langue) :
  réordonner Agents, Containers, Proxmox VE, Cloudflare, Tailscale, Bastion SSH
  et Agent IA Ops avec des boutons monter/descendre.
- L'ordre et la vue par défaut sont conservés dans `localStorage`
  (`hg.nav.order`, `hg.nav.default`) et restaurés au rechargement.
- Bouton **Réinitialiser** pour revenir à l'ordre et à la vue d'origine.

## Version 0.9.68 (2026-12-03) — Agents en tête de navigation

- La page **Agents** devient le premier élément du menu et l'onglet par défaut,
  pour refléter l'ordre logique : déployer les agents, puis utiliser les autres
  modules.
- Aucun changement de comportement serveur ou de protocole agent.

## Version 0.9.67 (2026-12-03) — Agent agnostique et page dédiée

- **Nouvelle page `Agents`** dans la navigation principale : déploiement,
  renommage, suppression et supervision des agents Docker/Podman, avec état,
  moteur détecté, version, capacités et dernier heartbeat.
- La gestion des agents est **retirée des réglages Conteneurs** ; les types
  critiques restent dans les réglages Docker/Podman.
- L'agent est **agnostique du moteur** : il détecte automatiquement Docker ou
  Podman via les sockets surveillés, sans choix de runtime dans Guard.
- Le heartbeat agent expose `runtime`, `version` et `capabilities` (`docker`,
  `exec`, `ssh`, `proxmox`) pour préparer les futurs relais de services.
- Commandes de déploiement Docker et Podman rootless générées depuis la page
  Agents ; jeton d'enrôlement affiché une seule fois.
- RBAC : la page Agents est consultable par tous, mais création/renommage/
  suppression restent réservés aux administrateurs.

## Version 0.9.66 (2026-12-03) — RBAC affiné et relais SSH par agent

- Nouvelle couche **`rbacMiddleware`** appliquée à toutes les routes `/api/` et
  `/ws/` : rôle effectif `admin`, `user` ou `viewer`, avec refus `403` explicite.
- **Sans OIDC** : rôle `viewer` strictement en lecture seule. Consultation,
  journaux et **générateur de compose IA** uniquement ; pas de compose, pas de
  `exec`, pas d'écriture, pas d'agent, pas de tunnel/DNS/ingress, pas de SSH.
- **OIDC utilisateur** : lecture, compose **en lecture seule**, validation de
  compose et générateur de compose IA. Aucune écriture, aucun `exec`, aucun
  agent, aucun SSH, aucune publication tunnel/DNS/ingress, aucun réglage.
- **OIDC administrateur** : accès complet.
- `GET /auth/me` expose `role` et `permissions` ; l'interface masque ou désactive
  les contrôles correspondants (actions conteneurs, compose, exec, agents, SSH,
  Cloudflare, Tailscale, réglages, console IA).
- Les panneaux Cloudflare et Tailscale passent en **lecture seule** pour les
  rôles non administrateurs au lieu d'être totalement bloqués.
- `canManageSettings` refuse désormais explicitement le mode sans OIDC.
- **`AgentsManage`, `SSHCreate` et `SSHConnect` sont réservés aux
  administrateurs** : l'API Proxmox de création d'agent et les routes agents/SSH
  sont refusées aux utilisateurs OIDC.
- **Bastion SSH relayé par agent** : Guard n'initie plus de TCP vers les
  serveurs gérés. Le navigateur parle à Guard, Guard relaie sur le WebSocket
  sortant de l'agent, puis l'agent ouvre le SSH vers la cible.
- Nouveau protocole agent `ssh_open`, `ssh_input`, `ssh_resize`, `ssh_close`
  et événements `ssh_ready`, `ssh_output`, `ssh_exit`, avec flux binaire encodé
  base64 et corrélation par `request_id`.
- `ssh_hosts` reçoit `node_id` (agent relais) ; l'interface permet de choisir le
  relais et affiche la colonne **Relais**. Les hôtes existants sans relais sont
  migrés vers l'agent local.
- La clé d'hôte est vérifiée par l'agent relais (TOFU) ; Guard persiste la clé
  observée à la première connexion et conserve le pré-épinglage.
- Tests : matrice RBAC (`allowed`), capacités par rôle, `/auth/me` sans OIDC et
  middleware avec refus des écritures et du compose.
- Documentation : [`OIDC.md`](docs/OIDC.md) (matrice détaillée),
  [`README.md`](README.md), [`SECURITY.md`](docs/SECURITY.md),
  [`AI.md`](docs/AI.md) et [`SSH-BASTION.md`](docs/SSH-BASTION.md).

## Documentation (2026-12-02) — Maturité documentaire

- Nouveau **`docs/DOCUMENTATION.md`** : langue de référence, trois niveaux de
  documentation (produit, déploiement de référence, notes d'instance), variables
  de chemins/domaines, politique de versions, liens et résumés.
- Nouveau **`docs/i18n/README.md`** : organisation des traductions, français
  langue de référence, anglais à venir.
- Nouveau **`docs/INSTANCE-NOTES.md`** : valeurs de l'installation de référence
  (domaine, chemins de l’hôte, nœuds, versions), explicitement non obligatoires.
- Nouveau **`docs/RELEASES.md`** : résumé utilisateur par version, à partir de
  0.9.50, et modèle pour les versions suivantes.
- Nouveau **`scripts/check-docs-links.py`** et workflow **`.github/workflows/docs.yml`** :
  vérification automatique des liens Markdown et des ancres internes.
- `CLOUDFLARE.md`, `TAILSCALE.md` et `PUBLICATION.md` : portée explicite,
  variables d'exemple, séparation avec les notes d'instance.
- `BACKUP-RESTORE.md`, `SECURITY.md` et `COMPOSE-FILES.md` : chemins de l’hôte
  remplacés par des variables ou des exemples génériques.
- README : langue de référence et liens vers la politique, les notes d'instance
  et les résumés de version.

## Documentation (2026-12-02) — Architecture réelle et limites de sécurité

- Nouveau **`docs/ARCHITECTURE.md`** : architecture actuelle vs cible,
  fonctionnalités livrées vs prévues, et quatre diagrammes Mermaid (vue générale,
  sécurité et flux réseau, cycle de vie des agents, cycle de mise à jour).
- **`docs/SECURITY.md`** : niveaux de retour arrière (conteneur, données, stack),
  risque du premier contact SSH, conditions du pré-épinglage TOFU et quatre
  niveaux de sauvegarde (cohérente, chiffrée, hors site, restauration testée).
- **`docs/SSH-BASTION.md`** : scénario de risque du premier contact, conditions
  d'utilisation de l'empreinte pré-épinglée et procédure en cas de changement
  de clé d'hôte.
- **`docs/BACKUP-RESTORE.md`** : quatre niveaux de sauvegarde, chiffrement et
  copie hors site, restauration selon le mode de déploiement (Docker Compose
  uid 10001, Docker root hérité, Podman rootless) et distinction explicite entre
  retour arrière conteneur, données et stack.
- README et documents liés : lien vers l'architecture.

## Documentation (2026-12-02) — Décisions d'architecture structurées

- **`docs/ADR.md`** devient un index : statuts, format commun, procédure d'ajout
  et liens vers chaque décision.
- **`docs/adr/ADR-001-go-react-python.md`** : serveur Go, interface React et
  worker IA Python dans un artefact unique.
- **`docs/adr/ADR-002-ssh-bastion.md`** : bastion SSH web, coffre Ed25519 chiffré
  et vérification TOFU des clés d'hôte.
- **`docs/adr/ADR-003-remote-agent.md`** : agents à connexion WebSocket sortante,
  mTLS optionnel et agent Proxmox sans socket Docker.
- **`docs/adr/ADR-004-container-update-pipeline.md`** : pipeline de mise à jour en
  quatre phases (récupération, bac à sable, non-régression, promotion ou retour
  arrière).
- README : lien vers l'index des ADR dans le tableau de documentation.

## Déploiement (2026-12-02) — Compose Docker natif

- `deploy/docker-compose.yml` monte désormais `/var/run/docker.sock` et ne
  contient plus les options Podman (`userns_mode`, `label=disable`, socket
  rootless). Le fichier `deploy/docker-compose-podman.yml` reste la variante
  rootless dédiée.
- Le démarrage rapide du README utilise le fichier Docker par défaut et documente la
  variante Podman.

## Documentation (2026-12-02) — Adoption : installation, dépannage, compatibilité

- **`docs/INSTALLATION.md`** : prérequis, différences Docker/Podman, trois
  niveaux (minimal, sécurisé, complet), `MASTER_KEY`, port et réseau, première
  connexion, OIDC, premier nœud, vérification, mise à jour et désinstallation.
- **`docs/TROUBLESHOOTING.md`** : dépannage centralisé avec tableau
  symptôme/diagnostic/cause/résolution et liens vers les documents détaillés.
- **`docs/COMPATIBILITY.md`** : matrice des versions testées, supportées et non
  testées (moteurs, OS, architectures, agents, navigateurs).
- README : démarrage rapide enrichi et liens Documentation ; `REQUIRED-SERVICES.md`
  renvoie vers le parcours d'installation et le dépannage.

## Documentation (2026-12-02) — Installation de l'agent Proxmox

- `PROXMOX-AGENT.md` : avertissements sur `curl | sh`, secrets en arguments /
  historique / `ps`, et confiance dans le serveur Guard qui sert à la fois le
  binaire et son SHA-256.
- Méthode recommandée : téléchargement et vérification avant installation,
  secrets lus silencieusement (`read -s`) et écrits dans `agent.env`, unité
  systemd manuelle ; procédures de mise à jour et de désinstallation locales.
- Recommandations de signature/provenance (cosign, minisign, GPG, SLSA) et
  limites actuelles du SHA-256 same-origin.

## Documentation (2026-12-02) — Mode sans OIDC explicite

- README : section d'avertissement **« Mode sans OIDC »** et tableau
  authentification / RBAC / approbation / exposition.
- `OIDC.md` : avertissement en tête et section **0. Mode sans OIDC**.
- `SECURITY.md`, `AI.md`, `COMPOSE-FILES.md`, `REQUIRED-SERVICES.md`,
  `BRANCHES.md` et `SSH-BASTION.md` : clarifications et liens vers
  l'avertissement.

## Documentation (2026-12-02) — Stratégie du logiciel libre

- **`docs/STRATEGY.md`** : positionnement, six principes fondateurs, quatre
  piliers (Administration, Supervision, Sécurité, Intelligence), architecture à
  adaptateurs et architecture IA indépendante des modèles.
- **Stratégie technique** : cœur/adaptateurs, contrats agents, moteur de
  politiques, événementiel et tests de scénarios de panne.
- **Communauté** : gouvernance, niveaux de contribution, organisation GitHub et
  politique de versions.
- Liens ajoutés dans le README et la feuille de route.

## Documentation (2026-12-02) — Feuille de route 2026-2027

- **`docs/ROADMAP.md`** : phases Fondations, Visibilité, Protection et
  Intelligence, versions cibles `v0.10` → `v1.0`, objectifs et listes de vérification.
- Lien ajouté dans le tableau de documentation du README.

## Version 0.9.65 (2026-12-02) — Recherche et tri des modèles IA

- Dans Réglages → IA, le sélecteur de modèle par défaut devient une liste
  **filtrable et triée A→Z** : recherche instantanée, compteur filtrés/total et
  liste scrollable.
- Indispensable pour **OpenRouter** et ses 450+ modèles. Le champ « Modèle par
  défaut » reste éditable pour saisir un identifiant personnalisé.
- Documentation : `docs/AI.md` et README.

## Version 0.9.64 (2026-12-02) — Vérification TOFU des clés d'hôte SSH

- Le bastion SSH n'utilise plus `ssh.InsecureIgnoreHostKey`.
- **TOFU** : la première connexion mémorise la clé d'hôte après une
  authentification réussie ; les connexions suivantes comparent strictement la
  clé et échouent en cas de changement.
- Champ optionnel **« empreinte SHA256 attendue »** à la création d'un hôte pour
  pré-épingler les machines critiques.
- Bouton admin **« Oublier la clé d'hôte »** dans Réglages → SSH.
- Colonnes `host_key*` ajoutées à `ssh_hosts`, lues avec la ligne de l'hôte déjà
  chargée : aucune requête supplémentaire, aucun impact sur les performances.
- Documentation : `docs/SSH-BASTION.md`.

## Version 0.9.63 (2026-12-02) — Thèmes jour / nuit / système

- **Sélecteur de thème** dans le pied de la barre latérale et sur la page de
  connexion : Jour, Nuit, Système.
- **Jour** : fond de page blanc, surfaces et texte neutres adaptés ; les accents
  orange, émeraude, rouge et sky sont conservés.
- **Nuit** : palette actuelle « Vigilance industrielle ».
- **Système** : suit `prefers-color-scheme` et se met à jour en direct.
- Préférence persistée dans `localStorage` (`hg.theme`) et appliquée avant le
  premier rendu par un script inline, pour éviter un flash de thème.
- Les classes neutres passent par des tokens Tailwind (`bg-app`, `bg-panel`,
  `bg-control`, `border-line`, `text-ink`, `text-muted`, `text-faint`) et des
  variables CSS.
- **Déploiements de stacks** : le contrôle de santé Docker n’est plus attendu jusqu’à
  3 minutes. Guard attend 10 s maximum (`GUARD_DEPLOY_HEALTH_GRACE`), puis
  déclare le service déployé avec `health check still starting` s’il tourne
  déjà.
- **Homepage** : Guard est listé dans le groupe « Utilitaires ».

## Version 0.9.62 (2026-12-02) — Liens des services Cloudflare

Dans l’onglet **Tunnel Cloudflare**, le nom de domaine affiché dans la colonne
**Service** est maintenant un lien vers `https://<domaine>` : il ouvre le site
dans un nouvel onglet, avec une icône de lien externe.

Les domaines joker (`*.example.com`) restent affichés en texte simple.

## Documentation (2026-12-02) — Sécurité et sauvegarde

- **`docs/SECURITY.md`** : modèle de menace, durcissement de l’hôte et de
  Docker, OIDC, secrets, `MASTER_KEY`, exposition Internet, images, supervision,
  réponse à incident et liste de vérification.
- **`docs/BACKUP-RESTORE.md`** : contenu exact de la base Guard, ce qu’il faut
  sauvegarder (volume, `MASTER_KEY`, données, NPM/Authentik/Cloudflare/
  Tailscale, agents), sauvegarde à froid et à chaud (SQLite `.backup`), volumes,
  instantanés, règle 3-2-1, ordre de restauration et vérifications.
- Liens ajoutés dans le README, `COMPOSE-FILES.md`, `REMOTE-DEPLOY.md` et
  `OIDC.md`.

## Version 0.9.61 (2026-12-01) — Réseaux compose et santé des stacks

### 🔗 Alias de service sur les réseaux compose

Lorsqu’un compose déclare `networks`, chaque conteneur reçoit désormais le nom
de son service comme **alias réseau** (`db`, `backend`, …), comme le fait
`docker compose`. Sans cet alias, les services ne pouvaient pas se joindre par
leur nom de service (cas de la stack CISO Assistant).

### ⏳ Attente de santé portée à 3 minutes

`DeployStack` et `ApplyCompose` attendaient au maximum 40 s. Un contrôle de santé avec
`start_period: 60s`, ou un service qui attend sa base de données, était donc
déclaré en échec trop tôt. La limite passe à **3 minutes**.

## Version 0.9.60 (2026-12-01) — Retour à la mire de connexion

La page d’accueil publique est remplacée par la **mire de connexion** : logo
robotique, bouton **Se connecter avec OIDC** et liens légaux en pied de carte.

- `/` sert le SPA ; sans session, la mire de connexion s’affiche ;
- avec une session, la console s’affiche ;
- le pied de page conserve :

```
© 2026 Homelab Guard — logiciel auto-hébergé distribué sous licence Apache-2.0.
Politique de confidentialité · Conditions d’utilisation · Code source
```

- `/privacy`, `/terms`, `robots.txt` et `sitemap.xml` restent publics.

## Version 0.9.59 (2026-12-01) — Accueil public simplifié

Retour au contenu précédent de la page d’accueil publique : présentation
courte, fonctionnalités, accès, résumé des données et bouton **Se connecter**.

Le pied de page est conservé :

```
© 2026 Homelab Guard — logiciel auto-hébergé distribué sous licence Apache-2.0.
Politique de confidentialité · Conditions d’utilisation · Code source
```

Les pages `/privacy` et `/terms`, le logo et la page de connexion restent
inchangés.

## Version 0.9.58 (2026-12-01) — Conformité pour la validation de marque

### 🏠 Page d’accueil publique

La validation de marque exige une page d’accueil accessible **sans connexion**
et qui explique l’objectif de l’application. `/` affiche donc de nouveau une
page publique :

- objectif de l’application et public visé ;
- fonctionnalités principales ;
- conditions d’accès (privé, OIDC, pas d’inscription publique) ;
- résumé des données traitées et liens légaux ;
- bouton **Se connecter** ;
- version anglaise détaillée pour les relecteurs.

Avec une session valide, `/` sert la console comme avant.

### 🔒 Politique de confidentialité étoffée

La page `/privacy` détaille désormais les catégories de données, les exemples,
les finalités, les bases légales, les durées de conservation, les destinataires,
les cookies, les transferts, la sécurité et les droits RGPD, avec un tableau
récapitulatif et une synthèse anglaise.

### 🤖 Vérification de propriété

- `robots.txt` et `sitemap.xml` publics ;
- prise en charge de `GOOGLE_SITE_VERIFICATION` pour injecter la balise meta de
  Google Search Console sur les pages publiques.

## Version 0.9.57 (2026-12-01) — Retour à la page de connexion

### 🔐 Page de connexion restaurée

La page d’accueil statique de la 0.9.56 est retirée : `/` sert de nouveau la
page de connexion habituelle (SPA), avec en pied de carte les liens
**Confidentialité** et **Conditions**.

Les pages `/privacy` et `/terms` restent disponibles sans session pour la
publication de l’application.

### 🤖 Logo

La page de connexion et l’en-tête des pages légales utilisent désormais le logo
`frontend/public/logo-robot.png` (emblème robotique au halo orange, fond
transparent). Il sert aussi de favicon.

## Version 0.9.56 (2026-12-01) — Pages publiques de publication

### 🌐 Accueil, confidentialité et conditions accessibles sans session

Ajout des trois pages demandées par les plateformes de publication
d’applications :

- `https://guard.example.com/` — page d’accueil publique (présentation, bouton de
  connexion, liens légaux) servie quand aucune session valide n’est présente ;
- `https://guard.example.com/privacy` — politique de confidentialité ;
- `https://guard.example.com/terms` — conditions d’utilisation.

Les pages sont en HTML statique (sans JavaScript), en français avec un résumé
anglais. Elles restent accessibles aux robots de vérification et n’exposent
aucune donnée. La console privée reste protégée par OIDC. Documentation :
[`docs/PUBLICATION.md`](docs/PUBLICATION.md).

## Version 0.9.55 (2026-12-01) — Déploiements longs sans 504

### ⏱️ Les opérations longues ne dépendent plus du proxy

Un déploiement de stack ou de conteneur pouvait dépasser les 60 s du timeout
NPM et renvoyer une page **504 Gateway Time-out** (openresty). Pire, la coupure
de la connexion annulait le contexte Go et pouvait interrompre le déploiement
au milieu.

Les opérations longues (déploiement de stack, création/application de compose,
**Test et mise à jour**) s’exécutent désormais dans un **job en arrière-plan** :

- `POST …?async=true` renvoie `202 {job_id}` immédiatement ;
- l’UI interroge `GET /api/jobs/{id}` jusqu’au résultat ;
- le job utilise un contexte détaché, donc un timeout NPM/Cloudflare ne
  l’annule plus ;
- les appels synchrones restent supportés pour compatibilité, mais avec le même
  contexte détaché.

## Version 0.9.54 (2026-12-01) — Fidélité des stacks

### 🧩 Point d’entrée, contrôle de santé et options compose conservés

Le déploiement d’une stack recréait les conteneurs à partir d’un sous-ensemble du
compose : `entrypoint`, `healthcheck`, `user`, `working_dir`, `cap_add`,
`cap_drop`, `security_opt`, `extra_hosts`, `dns`, `tmpfs`, `init`, `privileged`
et `stop_grace_period` étaient perdus.

Ils sont désormais repris dans le conteneur créé. Concrètement, un service
`nextcloud-cron` avec `entrypoint: /cron.sh` redémarre bien en mode cron, et les
contrôles de santé compose sont réutilisés par le pipeline de vérification.

## Version 0.9.53 (2026-12-01) — Réseaux des stacks préservés

### 🔌 Les stacks respectent leurs réseaux compose

Le déploiement et le redéploiement d'une stack utilisaient le réseau Docker par
défaut (`bridge`) et ignoraient la section `networks` du compose. Une mise à
jour pouvait donc sortir les conteneurs de leurs réseaux applicatifs.

- prise en charge de `networks` en forme courte et longue (alias, IPv4/IPv6) ;
- résolution des réseaux externes (`external: true`) et des réseaux propres à
  la stack (`<stack>_<réseau>`) ;
- création automatique des réseaux non externes manquants, vérification des
  réseaux externes avant de toucher aux conteneurs ;
- le premier réseau du service redevient le réseau principal du conteneur ;
- préparation (récupération + réseaux) avant suppression de l'ancien conteneur.

Le pipeline **Test et mise à jour** individuel conservait déjà les attachements ; le
redéploiement de stack et l'application d'un compose les conservent désormais
aussi.

## Version 0.9.52 (2026-12-01) — Test et mise à jour fiabilisés

### 🔄 Le test et la mise à jour appliquent réellement la nouvelle version

Le pipeline **Test et mise à jour** teste désormais la version cible dans le bac à sable
avant de recréer le conteneur en production, au lieu de récupérer à nouveau l’étiquette déjà
installée.

- comparaison des digests corrigée : un tag republié avec le même contenu
  (plusieurs repo digests sur la même image locale) n'est plus signalé comme
  une mise à jour ;
- sélection des versions limitée à la même forme et au même majeur
  (`postgres:16-alpine` reste en 16.x, pas de saut vers 17) ;
- après promotion, Guard refait le contrôle sur l'image réellement installée et
  invalide le cache du registre : le badge disparaît s'il n'y a plus rien à
  faire.

### 📦 Mise à jour des stacks

Le bouton **Mettre à jour** de l'onglet Stacks exécute maintenant le même test
de non-régression que la colonne Conteneurs, conteneur par conteneur :

1. contrôle frais de chaque image de la stack ;
2. récupération de la version cible ;
3. test en bac à sable, puis promotion ou retour arrière ;
4. réécriture du compose stocké pour conserver les nouveaux tags ;
5. confirmation unique si la stack contient des services critiques.

Le détail des échecs éventuels (retour arrière, image en erreur) est affiché dans le
panneau.

## Version 0.9.51 (2026-11-29) — Proxmox via agent (WSS)

### 🌐 Connexion Proxmox portée par l'agent

L'onglet **Proxmox VE** ne crée plus d'accès direct depuis Guard. Enregistrer un
cluster crée un **agent Proxmox dédié**, qui initie lui-même la connexion vers
Guard puis joint l'API Proxmox :

```
Guard ◄──WSS sortant── Agent ──HTTPS local──► API Proxmox
```

- Formulaire : nom du cluster, URL Proxmox, Token ID/Secret, TLS et
  **URL du serveur Guard**.
- À l'enregistrement, Guard génère un **jeton d'enrôlement** et affiche une
  commande d'installation complète (jeton affiché une seule fois).
- **Aucun Docker/Podman requis sur Proxmox** : le serveur Guard embarque les
  binaires agent `linux/amd64` et `linux/arm64` et les sert avec leur SHA-256.
  L'installateur crée un utilisateur système, un fichier d'environnement et un
  service systemd `homelab-guard-agent`.
- L'agent reçoit `GUARD_PROXMOX_URL`, `GUARD_PROXMOX_TOKEN_ID`,
  `GUARD_PROXMOX_TOKEN_SECRET` et `GUARD_PROXMOX_INSECURE_TLS` ; **il est le seul
  à détenir le secret Proxmox**. Guard ne reçoit ni ne stocke ce secret.
- Les agents Proxmox (`kind=proxmox`) sont gérés depuis l'onglet Proxmox et
  masqués des sélecteurs Docker/Podman.
- Cartes VM/LXC enrichies : **sparklines CPU et RAM historisées côté serveur**
  sur 60 min (échantillon toutes les 60 s), occupation disque, **tags colorés**
  et **adresses IP** remontées par l'agent invité QEMU ou les interfaces LXC.
- Installateur agent : nouveau mode `--upgrade` qui met à jour uniquement le
  binaire en réutilisant `/etc/homelab-guard/agent.env`, sans ressaisir les
  jetons.
- Nouvel onglet **Cloudflare & WARP** : configuration Cloudflare/NPM,
  publications NPM → tunnel (CNAME + ingress), gestion des listes d’accès NPM
  pour WARP et édition des profils WARP (include/exclude, DNS de secours).
- Nouvel onglet **Tailscale** : état des **conteneurs Tailscale gérés** (hôte principal et
  second nœud), appareils du tailnet (autorisation, renommage, suppression,
  expiration de clé), approbation des routes, exit node, clés
  d'authentification, DNS (global, recherche, MagicDNS, split DNS), ACL éditable
  avec contrôle de version, et contrôle start/stop/restart par nœud.
- **Réglages → Tailscale** : jeton API, tailnet, DNS (serveurs, recherche,
  MagicDNS, override, split DNS) et **ajout/suppression de nœuds Tailscale**
  (nœud local ou agent Docker, conteneur et hostname).
- Conteneur `homelab-guard-tailscale` déployé sur l’hôte principal en mode userspace,
  routes `192.0.2.0/24` et exit node approuvés.
- Second nœud Tailscale sur node-b (`192.0.2.20`) en mode userspace,
  route `192.0.2.0/24` approuvée ; split DNS `example.com` aligné sur le replica
  AdGuard `192.0.2.20`.
- WARP/Gateway : règle **Do Not Inspect** pour `example.com` (le certificat
  Let's Encrypt de NPM reste présenté aux navigateurs) et override DNS Gateway
  aligné sur le replica AdGuard `192.0.2.20`.
- WARP : correction de l’enregistrement des réseaux **include/exclude** ;
  Guard conserve les valeurs sauvegardées pendant la propagation asynchrone
  côté Cloudflare et vide la liste opposée avant de changer de mode.
- **SSO WARP** : la Warp Login App Cloudflare Access est forcée sur Authentik
  (OIDC, redirection directe) ; le profil WARP accepte aussi les emails
  `@example.com`. Guard affiche l’état SSO dans **Réglages → Cloudflare & WARP**.
- Documentation et exemples anonymisés (plages RFC 5737, `example.com`,
  `node-a`/`node-b`) ; les IP/domaines AdGuard et WARP restent configurés via
  Guard, sans valeur réelle codée en dur.
- Nouvelle page [`docs/REQUIRED-SERVICES.md`](docs/REQUIRED-SERVICES.md) :
  services et prérequis pour activer toutes les fonctionnalités (Docker,
  Authentik, NPM, Cloudflare, AdGuard, Tailscale, Proxmox, SSH, IA).
- **Console Agent IA et opérations** : harnais conversationnel avec outils Guard
  (conteneurs, Proxmox, WARP, Tailscale, SSH, points de terminaison IA), approbation
  obligatoire des actions d’écriture et masquage des secrets. Documentation
  détaillée des outils et limites : [`docs/AI.md`](docs/AI.md).
- **Agent IA et opérations** : gestion de plusieurs points de terminaison OpenAI-compatibles
  (LiteLLM, OpenRouter, Open WebUI, Ollama…), clés chiffrées, récupération des
  modèles disponibles, point de terminaison/modèle par défaut et sélection dans l’onglet IA.
  Documentation : [`docs/AI.md`](docs/AI.md).
- Documentation : [`docs/TAILSCALE.md`](docs/TAILSCALE.md).
- DNS interne AdGuard : ajout de l'action **Désactiver** (réécriture conservé mais
  `enabled: false`), en complément de Créer/Activer/Remplacer.
- DNS interne AdGuard : réécritures par service poussés sur le main
  (`192.0.2.10:3000`), avec détection `manquant/désactivé/différent`, création
  à la publication et activation/remplacement manuels. Le réplica reste géré par
  AdGuardHome-sync.
- Page de publication Cloudflare : création d'un proxy host NPM (nom, cible,
  port, websockets, mode public/local) et bascule **Public / Local Only** avec
  retrait automatique du tunnel public en mode local.
- Connexions Cloudflare/NPM et profils WARP déplacés dans **Réglages →
  Cloudflare & WARP** ; l'onglet principal ne garde que les publications/tunnel.
- Documentation : [`docs/CLOUDFLARE.md`](docs/CLOUDFLARE.md).
- Onglet **Conteneurs** : champ de recherche à droite des onglets, filtrage
  instantané des conteneurs sur le nom, l’image, l’état, le moteur, les réseaux,
  les ports, le nœud et les labels Guard.
- **Mises à jour d’images** : vérification réelle des tags/digests OCI
  (Docker Hub, GHCR, Quay, GCR, MCR, GitLab, lscr, k8s), cache 24 h, bouton de
  vérification forcée et affichage du tag disponible dans la colonne **Mise à
  jour**. Documentation : [`docs/IMAGE-UPDATES.md`](docs/IMAGE-UPDATES.md).
- Lien du badge de mise à jour vers les notes de version ou le registre, bouton
  **Voir la stack** pour ouvrir l’onglet Stacks, et bouton **Mettre à jour** par
  stack (récupération + recréation, confirmation des services critiques).
- Recherche étendue à **tous les onglets** Conteneurs : conteneurs, stacks,
  réseaux, images et volumes.
- Documentation réseau des agents : Guard doit être joignable sur l’IP de
  l’hôte (`:9015`) ; le réseau Docker `proxy` reste optionnel et spécifique aux
  installations NPM/cloudflared. Redémarrer Guard après un `network connect`.
- Onglet **Podman, Docker & Swarm** renommé **Conteneurs**.
- Colonne **Journaux & exec** : nouveau terminal interactif (`xterm.js`) dans le
  conteneur, équivalent à `docker exec -it`, pour l'hôte local et les agents
  distants. Redimensionnement PTY, accès réservé aux administrateurs lorsque
  OIDC est activé.
- Nouveau WebSocket `/ws/exec/{node}/{id}` et messages agent `exec_start`,
  `exec_input`, `exec_resize`, `exec_output`, `exec_exit`.
- Bastion SSH : hôtes regroupés dans un **menu déroulant** (nom du système
  seul), connexion à la sélection et bouton **Déconnecter** sous le terminal.
- Fiabilité des appels Proxmox : écritures WebSocket de l'agent sérialisées
  (heartbeats, réponses et commandes concurrentes), client HTTP Proxmox partagé
  avec keep-alive, et timeout par requête transmis à l'agent (20 s max, 6 s
  pour les détails invité) pour éviter les « agent command timed out ».
- Couleurs de tags par constructeur : `nvidia` → vert NVIDIA **#76B900**,
  `amd`/`radeon` → rouge AMD **#ED1C24**, `intel`/`iris`/`igfx` → bleu Intel
  **#0071C5** ; palette déterministe pour les autres tags.
- Historique Proxmox en mémoire : 60 échantillons par cluster (1 h), collectés
  par le serveur toutes les 60 s ; le navigateur ne rafraîchit le tableau
  qu'une fois par minute (fin de l'interrogation périodique toutes les 5 s).
- Nouvel point de terminaison `GET /api/proxmox/clusters/{id}/ips` : adresses IP via
  `network-get-interfaces`/interfaces LXC et occupation disque QEMU via
  `get-fsinfo`, appels guest agent parallélisés (4 max) avec timeout de 6 s par
  VM ; les invités sans agent renvoient simplement une liste vide.
- Bouton **Tester** sur chaque connexion pour vérifier l'API via l'agent.
- Nouvelle commande agent **`proxmox_request`** : Guard envoie méthode, URL,
  en-têtes et corps ; l'agent injecte lui-même l'authentification et renvoie
  statut, en-têtes et corps.
- Durcissement agent : cible imposée par `GUARD_PROXMOX_URL` (Guard ne fournit
  que le chemin `/api2/json/...`), méthodes GET/POST/PUT/DELETE, redirections
  refusées, timeout 20 s, réponse max 16 Mio.
- Le client Proxmox existant est réutilisé via un `http.RoundTripper` ; les
  handlers resources/power/instantané/clone ne changent pas.
- Tests transport serveur, validation d'URL agent, rejet d'un autre hôte et
  exécution HTTP locale.
- Documentation : [`docs/PROXMOX-AGENT.md`](docs/PROXMOX-AGENT.md).

> Serveur, agent et UI alignés sur **0.9.51**. Un cluster existant sans agent
> (`node_id=0`) doit être recréé depuis l'onglet Proxmox.

## Version 0.9.50 (2026-11-29) — vue « Tous les nœuds »

### 🌐 Conteneurs de tous les hôtes/agents dans une seule liste

- Nouvelle option **« Tous les nœuds »** dans le sélecteur.
- Agrégation des conteneurs de l'hôte local et de tous les agents enregistrés.
- Colonne **Nœud** dédiée, triable, affichée uniquement dans cette vue.
- Chaque action (démarrer/arrêter/supprimer/journaux/Test et mise à jour/compose) est
  routée vers le bon nœud, y compris avec des IDs de conteneurs identiques.
- Création de conteneur, stacks, réseaux, images et volumes restent liés à un
  nœud précis : ces boutons/onglets sont désactivés en vue globale.

### 📚 Documentation et sécurité

- Nouvelle page [`docs/NODES.md`](docs/NODES.md) : types de nœuds, pastilles,
  vue consolidée, renommage et bascule d’une instance complète en agent.
- README et `docs/BRANCHES.md` mis à jour ; agent aligné sur **0.9.50**.
- `SECURITY.md` précise que les avis Dependabot limités au **daemon Docker**
  (`docker cp`, plugins) ne sont pas atteignables via le client utilisé par
  Homelab Guard et sont donc écartés avec justification.
- Activation du scan CodeQL par défaut sur le dépôt et vérification des
  alertes de sécurité.

## Version 0.9.49 (2026-11-29) — renommage des agents

### ✏️ Noms d’affichage des agents modifiables

- Nouvel point de terminaison `PATCH /api/nodes/{id}` pour renommer un agent enregistré.
- Bouton **Renommer** dans **Réglages → Docker / Podman / Swarm**, édition en
  ligne, validation par Entrée ou bouton, annulation par Échap.
- Le nom affiché est mis à jour immédiatement dans le sélecteur de nœud.
- Nouveau champ stable `local` en base : l’agent local reste protégé et marqué
  en ligne même si son nom est modifié (plus de dépendance au libellé
  `Local Host`).
- Noms uniques, 80 caractères maximum.

### 🔄 Instance locale remplacée par un agent

- L’ancienne instance complète locale est remplacée par l’agent léger, connecté
  au tableau de bord de l’hôte. Les données de l’ancienne instance restent dans
  `data/` pour un éventuel retour arrière.

## Version 0.9.48 (2026-11-29) — état des agents dans le sélecteur

### 🟢 Pastille de connexion dans la sélection de nœud

Le sélecteur d'hôte/agent affiche désormais une pastille colorée devant chaque
entrée :

- **🟢 vert** : agent joignable ;
- **🟠 orange** : agent hors ligne.

L'hôte local est affiché en vert.

## Version 0.9.47 (2026-11-29) — pastilles critiques alignées

### 🎯 Icônes de service critique à droite de la colonne

Dans la liste des conteneurs, l'icône critique n'est plus collée au nom du
service : elle est alignée à droite de la colonne **Service**. Les noms longs
sont tronqués avec une infobulle, ce qui garde une colonne homogène.

## Version 0.9.46 (2026-11-29) — correctif sécurité Proxmox

### 🔒 SSRF potentielle / alerte CodeQL `go/request-forgery`

L'alerte CodeQL #2 (`Uncontrolled data used in network request`) pointait
`backend/internal/proxmox/client.go` : l'URL Proxmox est construite à partir
d'un point de terminaison saisi par l'utilisateur, et `POST /api/proxmox/clusters`
n'était pas réservé aux administrateurs.

- **Configuration Proxmox réservée aux admins** (ajout/suppression de cluster) ;
  les utilisateurs conservent la consultation et les actions sur les VM/LXC.
  Sans OIDC, l'instance étant ouverte, la configuration reste accessible.
- Nouvelle validation `proxmox.ValidateEndpoint` : schéma `http`/`https`
  uniquement, hôte obligatoire, pas d'identifiants, de query, de fragment ni de
  partie opaque ; normalisation du slash final.
- `proxmox.NewClient` retourne désormais une erreur ; le point de terminaison stocké est
  revalidé à chaque utilisation.
- Suppression CodeQL ciblée et justifiée à l'appel `http.Client.Do`, le temps
  que l'analyse comprenne la frontière « admin + validation ».
- Tests `ValidateEndpoint` (cas valides/invalides) ajoutés.

> Correctif sur `main`, non publié sur `latest` à ce stade.

## Version 0.9.45 (2026-11-29) — interface FR / EN

### 🌍 Localisation de l'interface (français + anglais)

- Moteur i18n léger basé sur un contexte React, sans dépendance lourde.
- Sélecteur **FR / EN** dans la barre latérale et sur la page de connexion.
- Langue par défaut : préférence enregistrée (`localStorage` `hg.lang`), sinon
  langue du navigateur (`fr` si français, `en` sinon) ; `<html lang>` synchronisé.
- Traduction de l'interface : navigation, tableau des conteneurs, actions et
  confirmations, modales (journaux, compose, création), ressources Docker
  (réseaux/images/volumes/espace disque), stacks, réglages (agents, types
  critiques, Proxmox, bastion SSH, worker IA), page de connexion et écran
  d'erreur.
- Les **messages renvoyés par l'API** restent en français dans cette phase
  (validation compose, erreurs agents, SSH, etc.) ; ils seront localisés dans
  une phase ultérieure.
- Unités de taille harmonisées (`B/KB/MB/GB/TB`) pour être lisibles dans les
  deux langues.

### 🔢 Versions alignées

- Serveur, agent et interface alignés sur **0.9.45** avant publication
  `latest` (`appVersion`, `agentVersion`, `frontend/package.json` et
  `package-lock.json`).

### 📚 Documentation

- Nouvelle page [`docs/SSH-BASTION.md`](docs/SSH-BASTION.md) : architecture,
  accès hors LAN, clé publique admin et vérification de clé d'hôte.
- README, `docs/BRANCHES.md` et `docs/REMOTE-DEPLOY.md` mis à jour (édition de
  compose/stacks à distance, versions, images `:latest`).
- **Anonymisation** des exemples : IP privées remplacées par des plages de
  documentation RFC 5737 (`192.0.2.0/24`), domaines `example.com`, hôtes et
  utilisateurs neutres. Les identifiants et chemins spécifiques à une
  installation ont été retirés de la documentation et des exemples de
  déploiement.

## Version 0.9.44 (2026-11-29) — clé publique SSH (admin)

### 🔑 Réaffichage admin de la clé publique du bastion

- `GET /api/ssh/hosts` **ne renvoie plus** `public_key` : la clé n'est plus
  exposée dans la liste générale.
- Nouvel point de terminaison `GET /api/ssh/hosts/{id}/public-key`, **strictement réservé
  aux administrateurs OIDC** (`403` sinon, y compris quand OIDC est désactivé).
  Il renvoie la clé et son empreinte `SHA256:...` (calculée côté serveur).
- Bouton **« Clé publique »** sur chaque hôte enregistré, visible uniquement
  pour un admin. Modale avec clé complète, empreinte, bouton **Copier** et
  **Télécharger `.pub`**.
- Le store lit uniquement `name` + `public_key` (pas de déchiffrement inutile
  de la clé privée).
- La réponse de **création** d'un hôte continue de renvoyer la clé une fois
  (affichage initial), indépendamment de ce bouton.

## Version 0.9.43 (2026-11-29) — stacks distantes hors labels `guard.*`

### 🧩 Repli sur les labels Compose natifs

Les projets déployés hors Homelab Guard ne portent que les labels natifs
`com.docker.compose.project` / `com.docker.compose.service`, sans
`guard.stack` / `guard.service`. C'est le cas sur `node-b` : l'agent ne
remontait donc **aucune stack** (ou des stacks incomplètes).

- `stacks_list` de l'agent utilise `com.docker.compose.project` et
  `com.docker.compose.service` en repli ;
- ouverture/édition d'une stack distante (`stack_compose`) : même repli, donc
  les projets existants sont éditables et leur compose est reconstruit avec les
  bons noms de services ;
- `DeployStack` accepte la propriété `com.docker.compose.project` pour recréer
  les conteneurs d'une stack existante ;
- côté serveur local, la liste et l'édition des stacks appliquent le même repli ;
- `critical_in_stack` et les noms de services utilisent aussi ces labels.

Tests ajoutés pour `stackNameOf` / `serviceNameOf` (agent et serveur) et
validation de bout en bout avec un agent connecté.

## Version 0.9.42 (2026-11-29) — pastille critique compacte

### 🛡 Badge « Critique » réduit à une icône

Dans la liste des conteneurs, la pastille critique n'affiche plus le texte
« Critique » : seule l'icône **bouclier rouge sur fond rouge sombre** est
conservée, avec une infobulle (type détecté, garde-fous actifs). Gain de place
dans la colonne Service.

## Version 0.9.41 (2026-11-29) — faux positifs des types critiques

### 🎯 Correspondance par composants (plus de sous-chaîne arbitraire)

La détection `guard.critical` automatique comparait les motifs en **sous-chaîne**
brute : `squid` matchait `squidfunk/mkdocs-material`, donc le wiki MkDocs était
considéré comme critique. La règle est maintenant :

- découpage de l'image/nom sur `/`, `.`, `:`, `_`, puis sur les `-` ;
- correspondance d'un **composant complet** ou d'une **suite contiguë** de
  composants ;
- les globs `*` restent disponibles.

Résultats :

| Image / nom | Motif | Critique |
| :--- | :--- | :--- |
| `squidfunk/mkdocs-material` | `squid` | ❌ non (corrigé) |
| `swaggerapi/swagger-ui` | `swag` | ❌ non (corrigé) |
| `sameersbn/squid` | `squid` | ✅ oui |
| `linuxserver/swag` | `swag` | ✅ oui |
| `traefik-v3` | `traefik` | ✅ oui |
| `homelab-guard-agent` | `homelab-guard` | ✅ oui |
| `authentik-server` | `authentik` | ✅ oui |
| `knot-resolver` | `knot` | ✅ oui |

- Ajout du motif `goauthentik` (image `ghcr.io/goauthentik/server`).
- Tests anti-faux-positifs ajoutés (`squidfunk`, `swaggerapi`, `adguardhome`
  vs `adguard`, etc.).
- Les réglages éventuellement personnalisés restent valables ; seuls les motifs
  qui reposaient sur une sous-chaîne au milieu d'un mot doivent être ajustés
  (utiliser `*motif*` si nécessaire).

## Version 0.9.40 (2026-11-29) — types critiques automatiques

### 🛡 Réglages « Types de services critiques automatiques »

Nouvelle section dans **Réglages Docker / Podman / Swarm** permettant de
déclarer des familles de services critiques sans étiqueter chaque projet :

| Type | Motifs par défaut |
| :--- | :--- |
| DNS | `adguard`, `pihole`, `technitium`, `coredns`, `unbound`, `powerdns`, `bind9`… |
| Authentification | `authelia`, `authentik`, `keycloak`, `lldap`, `oauth2-proxy`, `zitadel`… |
| Proxy / reverse proxy | `nginx-proxy-manager`, `traefik`, `caddy`, `haproxy`, `envoy`, `swag`… |
| Cloudflare Tunnel | `cloudflared`, `cloudflare/cloudflared` |
| Homelab Guard | `homelab-guard` |

- **Détection automatique** : un conteneur dont l'image, le nom ou le service
  correspond à un motif est traité comme `guard.critical` **immédiatement**,
  même sans label (badge « Critique », double confirmation, blocage des mises à
  jour automatiques). Fonctionne aussi sur les agents distants : les motifs
  sont transmis à l'agent pour l'évaluation des stacks.
- **Déclaration dans les composes** : le label `guard.critical: "true"` est
  ajouté automatiquement (insertion textuelle, commentaires préservés) aux
  composes **enregistrés, déployés, appliqués et générés**, pour les services
  détectés. Les services déjà étiquetés ne sont pas modifiés.
- Les deux comportements sont désactivables indépendamment. Les catégories,
  libellés et motifs sont éditables et persistés en base ; bouton « Défauts »
  pour restaurer la liste initiale. Les écritures sont réservées aux
  administrateurs OIDC (ou libres quand OIDC est désactivé).
- Un motif contenant `*` est un glob ; sinon la recherche est une sous-chaîne
  insensible à la casse.

## Version 0.9.39 (2026-11-29) — éditeur de stacks

### 💾 Bouton « Enregistrer » dans l'éditeur de stack

L'éditeur ne proposait que « Déployer la stack », ce qui recréait les
conteneurs. Il dispose maintenant d'un bouton **Enregistrer** :

- enregistre `docker-compose.yml` et `.env` dans la base Homelab Guard
  **sans toucher aux conteneurs en cours** ;
- utile pour préparer une modification, la relire, puis déployer plus tard ;
- la source passe à `stored` et un message rappelle que le déploiement reste
  une action explicite ;
- disponible pour les stacks locales **et** distantes (agent) ;
- validation du compose avant écriture (`409`/`400` en cas d'erreur), sans
  confirmation critique puisqu'aucun service n'est interrompu.

## Version 0.9.38 (2026-11-28) — outillage & services critiques

### 🛡 Label `guard.critical` : protection des services vitaux

Un nouveau label déclare un service dont l'interruption impacte toute
l'infrastructure (DNS, reverse proxy, fournisseur d'identité) :

```yaml
labels:
  guard.critical: "true"
```

- **UI** : badge rouge « Critique » dans la liste des conteneurs ; double
  confirmation pour arrêter/suspendre/redémarrer, saisie du nom exact pour
  supprimer, confirmation renforcée pour « Test et mise à jour » et pour l'application
d'un compose.
- **API locale** : les handlers destructifs exigent l'en-tête
  `X-Guard-Critical-Confirm: true` et renvoient `409` avec la liste des services
  protégés, sinon.
- **Agent distant** : même contrôle côté agent (défense en profondeur) pour
  `container_action`, `container_remove`, `upgrade_container`, `compose_apply`,
  `stack_deploy` et `stack_remove`.
- **Stacks** : un redéploiement ou une suppression contenant un service critique
  renvoie `409` avant toute action ; l'UI propose une confirmation explicite.
- **Mises à jour automatiques** : un service critique n'est **jamais** mis à jour
  automatiquement (`critical-hold`), même en mode `auto`/fleet reconcile.
- `deploy/add-guard-labels.py` pose automatiquement `guard.critical=true` sur
  les projets `adguard`, `pihole`, `proxy`, `authentik` et `socketproxy`, y
  compris sur les composes déjà annotés.

### 🏷 `deploy/add-guard-labels.py` : labels `guard.*` en masse

Utilitaire idempotent pour annoter des composes existants (utile pour des
projets déployés hors Homelab Guard) :

```bash
python3 deploy/add-guard-labels.py /srv/stacks            # simulation
python3 deploy/add-guard-labels.py --apply /srv/stacks    # application
```

- Ajoute `guard.enable`, `guard.stack` (= projet compose), `guard.service`,
  `guard.group`, `guard.update.mode=notify`, `guard.update.schedule` (décalé par
  projet), `guard.test.strategy=healthcheck`, `guard.test.timeout=120s`,
  `guard.ai.context`, `guard.backup.pre-update`.
- Préserve les commentaires (insertion textuelle), gère les labels en **liste**
  ou en **map**, ne touche pas aux services déjà annotés.
- **Sauvegarde** chaque fichier (`*.guard-bak-<horodatage>`) et **valide le YAML**
  avant/après (restauration implicite : rien n'est écrit si le résultat est
  invalide).

Appliqué sur l’hôte de référence : **25 composes annotés** (`/srv/stacks`), 25 sauvegardes,
`docker compose config` valide sur les 26 projets. Les labels ne prennent effet
qu'à la **recréation** des conteneurs (`docker compose up -d`).

## Version 0.9.37 (2026-11-28) — local uniquement

### 🔑 Bastion SSH « 404 » : MASTER_KEY erroné + garde-fous

Symptôme : `ws://…/ws/ssh/1` → **404** (`ssh host not found`). En réalité la clé
privée stockée **ne se déchiffrait pas** : le conteneur de l’hôte tournait avec le
`MASTER_KEY` d’une autre instance au lieu du sien.

- Redéploiement de l’hôte avec le **bon** `MASTER_KEY` (les secrets redeviennent
  lisibles).
- Au démarrage, l'application **compte les secrets indéchiffrables** et avertit :
  `WARNING: N stored secret(s) cannot be decrypted with the current MASTER_KEY`.
- Le handler SSH renvoie désormais un **500 explicite**
  (`ssh host unavailable: decrypt ssh key: …`) au lieu d'un 404 trompeur, et
  journalise l'erreur.
- `deploy/remote-deploy.sh` **refuse** de changer le `MASTER_KEY` d'un conteneur
  existant (sauf `FORCE_KEY_CHANGE=1`) pour éviter cette perte d'accès.

## Version 0.9.36 (2026-11-28) — local uniquement

### 🔎 Bastion SSH : erreurs visibles au lieu de « [Disconnected] »

Le pont SSH fonctionne (test de bout en bout : prompt, `echo`, `stty size`
corrects). En cas d'échec, le terminal affiche désormais la **cause réelle** :

```
[SSH error] ssh dial failed: dial tcp 192.0.2.10:22: connect: connection refused
[SSH error] ssh: handshake failed: unable to authenticate ...
```

- Le serveur journalise `ssh: session <nom> (<user>@<host>:<port>) failed: …`
  et renvoie le message au navigateur avant de fermer.
- Les échecs d'*upgrade* WebSocket sont aussi journalisés
  (`ssh: websocket upgrade failed …`).

Rappel des causes fréquentes : hôte injoignable depuis le conteneur, clé publique
non présente dans `authorized_keys`, ou accès via un **reverse proxy** qui ne
relaie pas les WebSockets (`Upgrade`/`Connection`).

## Version 0.9.35 (2026-11-28) — local uniquement

### 🖥 Terminal SSH : plein écran et programmes plein-écran (nano, vi, htop)

- **Hauteur** : le terminal ne faisait que 460 px. Il occupe désormais la hauteur
  restante de la fenêtre (`calc(100vh - 210px)`, minimum 280 px) et se
  redimensionne avec la fenêtre (`ResizeObserver` + `FitAddon`).
- **Taille du PTY** : elle était **figée à 40×120** et jamais transmise. Le client
  envoie maintenant un message de contrôle `{"type":"resize","cols":…,"rows":…}`
  (frame **texte**) à l'ouverture et à chaque changement de taille ; les frappes
  clavier restent en frames **binaires**. Le serveur applique
  `session.WindowChange(rows, cols)`.
- `TERM=xterm-256color` (déjà via `RequestPty`), scrollback 5000, thème aligné sur
  le design system.
- Sans cette propagation, `nano`/`vi` dessinaient avec un buffer de mauvaise
  taille (artefacts d'affichage).

Vérifié de bout en bout (client WebSocket réel → agent SSH → hôte de référence) :
`stty size` renvoie **`30 100`**, puis **`50 132`**, puis **`24 80`** après chaque
resize.

## Version 0.9.34 (2026-11-28)

### 🔧 Authentik : `invalid_request` au clic sur « Se connecter »

Le provider OIDC avait été créé avec `grant_types: []` (défaut de l'API
Authentik 2025) : le point de terminaison d'autorisation refusait `authorization_code`
(log `Invalid grant_type for provider`, réponse `error=invalid_request`).

- `grant_types` corrigé : `["authorization_code","refresh_token"]`.
- Le script `deploy/setup-authentik.sh` définit désormais ce champ (création et
  mise à jour) ; `docs/OIDC.md` documente le piège.
- Vérifié : les deux instances redirigent maintenant vers le flux
  d'authentification (`/if/flow/default-authentication-flow/`) au lieu d'une
  erreur.

Membres constatés : `homelab_guard_admin` → admin-1, admin-2 ;
`homelab_guard_user` → user-1, user-2, user-3.

## Version 0.9.33 (2026-11-28) — configuration Authentik

### 🔑 Intégration Authentik réalisée

- Groupes **`homelab_guard_admin`** et **`homelab_guard_user`** créés.
- Scope mapping **`groups`** créé (`return {"groups": [group.name …]}`).
- Provider OIDC **confidentiel** + application **`homelab-guard`** :
  - issuer `https://sso.example.com/application/o/homelab-guard/`
  - redirects `http://192.0.2.10:9015/auth/callback` et
    `http://192.0.2.20:9015/auth/callback`
  - scopes `openid profile email groups`, claims dans l'id_token.
- OIDC **activé** sur l'instance locale et sur l'hôte de référence : `/auth/config →
  enabled:true`, API → **401** sans session, `/auth/login` → 302 avec PKCE.
- `deploy/.env` (600) et `~/.config/homelab-guard/oidc.env` (600) contiennent la
  configuration.

**⚠️ Prérequis** : les deux groupes sont **vides**. Tant qu'aucun compte n'y est
ajouté, la connexion est refusée (403) — ajouter l'utilisateur au groupe
`homelab_guard_admin` dans Authentik (Directory → Groups → Add existing user).

## Version 0.9.32 (2026-11-28) — local uniquement

### 🔐 Accès aux fichiers compose/.env réservé aux administrateurs OIDC

- Rôles portés par les **groupes OIDC** : `homelab_guard_admin` (par défaut
  `OIDC_ADMIN_GROUP`) et `homelab_guard_user` (`OIDC_USER_GROUP`).
  Hors de ces groupes → **403**.
- La lecture des fichiers d'origine (`source: filesystem`) est **conditionnée à
  une session admin**. Un `user`, ou une instance **sans OIDC**, obtient la
  reconstruction classique (`generated`, secrets `***`, pas de `.env`).
- La décision est prise **côté serveur** et transmise à l'agent (`allow_files`)
  pour `compose_get`/`stack_compose` : l'agent ne peut pas contourner le rôle.
- `GET /auth/me` expose `admin`, `groups`, `admin_group` ; l'UI affiche un badge
  **admin / user** et adapte le bandeau de l'éditeur (`files_allowed`).
- Nouveau [`docs/OIDC.md`](docs/OIDC.md) + script
  [`deploy/setup-authentik.sh`](deploy/setup-authentik.sh) (groupes, scope mapping
  `groups`, provider OIDC, application, sortie des variables `OIDC_*`).

## Version 0.9.31 (2026-11-28) — documentation

### 📚 Documentation : résolution des composes et sécurité

- Nouveau [`docs/COMPOSE-FILES.md`](docs/COMPOSE-FILES.md) :
  - **ordre de résolution** `stored` → `filesystem` → `generated` (avec la
    garantie qu'une résolution existe toujours, même sans montage) ;
  - **note de sécurité** : un `.env` lu = secrets en clair dans l'UI ; monter
    uniquement le répertoire des composes en `ro`, jamais `/` ; activer OIDC hors
    réseau de confiance ;
  - **bonnes pratiques** : `/srv/stacks` (monté, composes + `.env`) séparé de
    `/srv/data` (jamais monté), variante volumes nommés, exemples de compose et
    de `.env`, anti-patterns.
- `README.md` : section **Documentation** + encadré sécurité de la lecture des
  compose/.env.
- `docs/REMOTE-DEPLOY.md` : renvoi vers le nouveau document.

## Version 0.9.30 (2026-11-28) — local uniquement

### 📂 Lecture des fichiers compose/.env d'origine

Le conteneur ne voyait que le socket Docker — pas le système de fichiers de
l'hôte — d'où la reconstruction du compose (et l'absence du vrai `.env`).

- Nouveau `composegen.ProjectFiles` : lit le **docker-compose.yml** et le
  **.env** d'origine via les labels `com.docker.compose.project.*`, avec
  traduction des chemins par `GUARD_HOST_ROOT`.
- Priorité : définition enregistrée → **fichiers d'origine** → reconstruction.
- Appliqué au serveur **et** à l'agent (`compose_get`, `stack_compose`).
- L'éditeur affiche « Définition lue depuis les fichiers d'origine » (bandeau
  vert) au lieu du message de reconstruction.
- Déploiement : monter le répertoire des projets en lecture seule.
  - hôte de référence : `-v /srv/stacks:/host/srv/stacks:ro -e GUARD_HOST_ROOT=/host`
  - node-b (agent) : `-v /srv/stacks:/host/srv/stacks:ro -e GUARD_HOST_ROOT=/host`
  - `deploy/remote-deploy.sh` accepte `COMPOSE_DIR=/srv/stacks` (ou autre) pour
    ajouter ce montage automatiquement.

Vérifié : stack `app` (hôte de référence) → compose **et .env réels** (386 octets) ;
conteneur `monitoring` (node-b, via agent) → compose d'origine lu depuis
`/host/srv/stacks/app/docker-compose.yml`.

## Version 0.9.29 (2026-11-28) — local uniquement

### 🧩 Édition d'une stack créée par une autre instance

Les définitions de stacks sont stockées **côté instance qui les déploie**. En
ouvrant une stack créée ailleurs (autre instance, ou `docker compose` sur l'hôte
avec labels `guard.*`), la modale retombait sur le **modèle de création**.

- `GET /api/docker/stacks/{name}` (et `/api/nodes/{id}/stacks/{name}`) : si aucune
  définition n'est enregistrée, le compose est **reconstruit depuis les
  conteneurs** de la stack (`composegen.FromStack`, nouveau).
- Nouvelle commande agent `stack_compose` pour le même comportement à distance.
- Bandeau explicite dans l'éditeur : *« compose reconstruit depuis les conteneurs
  en cours ; le .env d'origine n'est pas disponible ici »*.
- Reconstruction : `image`, `container_name`, `restart`, `ports` (**dédupliqués**
  IPv4/IPv6), `environment` (**secrets masqués**), `labels` (guard.* et labels
  utilisateur ; `com.docker.compose.*` filtrés), `command`, `entrypoint`,
  `volumes`.

Vérifié sur une stack de l’hôte de référence (créée via `docker compose`) : compose
complet reconstruit, port `9119:9119` unique, 10 labels `guard.*` conservés,
secrets `***`.

## Version 0.9.27 (2026-11-28) — local uniquement

### 🐛 Bouton « Copier » inopérant en HTTP

`navigator.clipboard` n'existe qu'en **contexte sécurisé** (HTTPS ou
`localhost`). Sur une instance accédée en `http://192.0.2.10:9015`, l'appel
échouait silencieusement : le bouton « Copier » ne faisait rien (clé SSH générée,
commande de déploiement d'agent…).

- Repli automatique via un `textarea` masqué + `document.execCommand('copy')`,
  qui fonctionne en HTTP.
- En cas d'échec réel, message explicite sous le bouton :
  *« Copie bloquée par le navigateur : sélectionnez le texte et faites Ctrl+C. »*
- Retour visuel « Copié » conservé.

## Version 0.9.26 (2026-11-28)

### 🏷 Publication : un seul tag par canal

Les flux de travail ne publient plus de tags de version en plus du canal :

- branche **`Test`** → **`:test`** uniquement (plus `:0.1`, `:0.1.<build>`)
- branche **`latest`** → **`:latest`** uniquement (plus `:1`, `:1.<build>`)

La version reste traçable dans le label OCI
`org.opencontainers.image.version` (et `.../revision`), donc aucun tag dédié
n'est nécessaire.

## Version 0.9.25 (2026-11-28)

### 🔒 Scan de sécurité et durcissement de l'image

Scans exécutés : **govulncheck** (Go), **npm audit**, **pip-audit**, **Dependabot**
et **Trivy** (image, HIGH/CRITICAL).

| Scan | Avant | Après |
|---|---|---|
| govulncheck (atteignables) | 0 | **0** |
| npm audit (prod) | 0 | **0** |
| pip-audit | 0 | **0** |
| Trivy image (fixables) | 5 | **0** (hors faux positif setuptools) |

Correctifs appliqués à l'image d'exécution `python:3.12-slim-bookworm` :
- `apt-get update && apt-get -y upgrade` → **CVE-2025-6020** (libpam ×4) corrigée
  et mises à jour Debian appliquées ;
- `setuptools >= 78.1.1` (installé : 84.2.1) → **CVE-2025-47273** (path traversal).

**Restant, sans correctif disponible** :
- Debian : 99 HIGH + 2 CRITICAL `Fixed: n/a` — `zlib1g` (CVE-2023-45853,
  *will_not_fix* par Debian) et `libsqlite3-0` (CVE-2025-7458 ; Homelab Guard
  utilise SQLite en pur Go, pas la libc).
- Go : `github.com/docker/docker` — 4 avis Dependabot + 2 CVE Trivy sans version
  corrigée publiée (module limité à `v28.5.2`) ; concernent des points de terminaison du
  démon (cp/archive/plugins) que nous n'exposons pas.

# Journal des modifications - Homelab Guard

## Version 0.9.23 (2026-11-27) — agent 0.9.22

### 🌐 Contrôle total des agents distants (réseaux, images, volumes, compose, stacks)

Les onglets **Réseaux / Images / Volumes / Stacks**, les boutons **Nouveau** et
**Stacks**, et l'édition de **compose** fonctionnent désormais pour un agent
distant : les opérations sont envoyées à l'agent par le hub WebSocket.

**Nouvelles commandes agent** : `networks_list`, `network_create`,
`network_remove`, `networks_prune`, `images_list`, `image_remove`,
`images_prune`, `volumes_list`, `volume_create`, `volume_remove`,
`volumes_prune`, `disk_usage`, `build_cache_prune`, `compose_get`,
`compose_apply`, `container_create`, `stacks_list`, `stack_deploy`,
`stack_remove`.

**Nouveaux points de terminaison serveur** (miroir de `/api/docker/*`) :

- `/api/nodes/{id}/networks[...]`, `/images[...]`, `/volumes[...]`,
  `/disk-usage`, `/build-cache/prune`
- `/api/nodes/{id}/containers/compose` (création), `/containers/{cid}/compose`
  (GET/PUT), `/containers/{cid}/compose/apply`
- `/api/nodes/{id}/stacks` (GET/POST), `/stacks/{name}` (GET/DELETE)

**Stockage** : les définitions compose/.env des agents sont conservées côté
serveur (clé `node<id>/…`), donc rechargeables depuis l'UI.

**Refactor** : la logique Docker est centralisée dans `internal/dockerops` et la
génération de compose dans `internal/composegen`, utilisées par le serveur **et**
l'agent (mêmes données, même format).

**UI** : toutes les vues sont paramétrées par le nœud sélectionné
(`/api/docker/...` en local, `/api/nodes/{id}/...` pour un agent).

Vérifié de bout en bout depuis l’hôte de référence vers `node-b` : réseaux, images et
volumes détectés, déploiement + suppression d'une stack, création et suppression
d'un conteneur, lecture du compose généré.

> Non publié sur GitHub (Test/latest) à la demande.

## Version 0.9.22 (2026-11-27)

### 🖱 Boutons distants réellement activés dans l'UI

Correctif d'interface : les boutons **journaux**, **suspendre** et **arrêter**
gardaient `disabled={isRemote}` (le remplacement précédent n'avait pas couvert
ces trois occurrences). Ils sont désormais actifs pour un agent distant, comme le
prouvaient déjà les appels API.

Seuls restent **locaux** : « Nouveau », « Stacks », les onglets Réseaux / Images /
Volumes / Stacks et l'édition du **compose**.

Vérifié depuis l’hôte de référence vers `node-b` :
`GET .../logs` → 200, `POST .../action {"action":"pause"}` → 200,
`{"action":"unpause"}` → 200.

## Version 0.9.21 (2026-11-27)

### 🎛 Cycle de vie, journaux et suppression pour les agents distants

Réponse à la question : ce n'était **pas possible** avant cette compilation — l'agent
n'exposait que `list_containers` et `upgrade_container`. C'est maintenant
disponible.

**Nouvelles commandes agent** (protocole WebSocket existant) :

| Commande | Effet |
|---|---|
| `container_action` | `start`, `stop`, `restart`, `pause`, `unpause` |
| `container_logs` | 200 dernières lignes (paramètre `tail`) |
| `container_remove` | suppression (`force`) |

**Nouveaux points de terminaison serveur** :

- `POST /api/nodes/{id}/containers/{cid}/action` (corps `{"action":"start"}`)
- `GET  /api/nodes/{id}/containers/{cid}/logs?tail=200`
- `DELETE /api/nodes/{id}/containers/{cid}?force=true`

**Interface** : les boutons ▶ / ⏸ / ⏹, l'œil (journaux) et la corbeille sont
désormais **actifs pour un agent distant**. Seul le **compose** reste local
(édition non supportée à distance).

**Sécurité** : l'agent **refuse** les actions et la suppression sur **son propre
conteneur** (sinon il se couperait en pleine requête).

**Correctif journaux** : les flux multiplexés Docker sont décodés
(`stdcopy.StdCopy`) côté agent **et** côté serveur — plus d'octets binaires dans
la fenêtre de journaux.

Vérifié sur `node-b` via l’hôte de référence : journaux de `monitoring` remontés proprement,
`pause`/`unpause` → 200, `stop`/`start`, suppression → 204.

## Version 0.9.20 (2026-11-27)

### 🔍 Agent : diagnostic précis des droits sur le socket

Le client Docker renvoie **le même message** (« Cannot connect to the Docker
daemon… Is the docker daemon running? ») pour un socket absent **et** pour un
`EACCES`. Cas réel rencontré sur `node-b` : socket présent mais agent en
**uid 65532** sans appartenance au groupe `docker` (gid `<gid>`).

- L'agent effectue un **`Ping` au démarrage** et journalise :
  - `Docker API reachable (…)` en cas de succès ;
  - sinon `Warning: Docker API unreachable …: permission denied` suivi des deux
    causes possibles et du remède (`--group-add <gid>` ou `--user 0:0`, avec
    `stat -c %g /var/run/docker.sock`).
- Le message renvoyé à l'UI distingue désormais « socket non monté » et
  « droits insuffisants ».
- `deploy/remote-deploy.sh` (mode `agent`) **détecte le gid du socket** sur la
  cible et ajoute automatiquement `--group-add <gid>` (repli `--user 0:0`).
- Documentation complétée (exemple `--group-add <gid>`).

## Version 0.9.19 (2026-11-27)

### 🔌 Agent : détection du socket Docker et erreurs actionnables

Symptôme : l'agent affiche « Connected to control plane » mais l'UI renvoie
`Cannot connect to the Docker daemon at unix:///var/run/docker.sock`.

- L'agent **détecte automatiquement** le socket : `DOCKER_HOST` prioritaire, puis
  `/var/run/docker.sock`, `/run/docker.sock`, socket rootless
  `$XDG_RUNTIME_DIR/docker.sock` et `/run/user/<uid>/docker.sock`, puis Podman
  (`/run/podman/podman.sock`, `$XDG_RUNTIME_DIR/podman/podman.sock`,
  `/run/user/<uid>/podman/podman.sock`).
- Journalisation : `Docker endpoint: …` au démarrage, et liste des chemins testés
  si aucun socket n'est trouvé.
- Les erreurs renvoyées à l'UI sont **explicites** :
  - socket absent → « montez `-v /var/run/docker.sock:/var/run/docker.sock` ou
    définissez `DOCKER_HOST` (rootless : `unix:///run/user/<uid>/docker.sock`) » ;
  - `permission denied` → « ajoutez le groupe docker (`--group-add <gid>` ou
    `--user 0:0`) ».
- Documentation : section de dépannage dans `docs/REMOTE-DEPLOY.md`.

## Version 0.9.18 (2026-11-27)

### 🏷 Agent : version et URL affichées au démarrage

L'agent journalise désormais son compilation et l'URL réellement utilisée :

```
Homelab Guard agent 0.9.18 starting (server="http://192.0.2.10:9015",
websocket="ws://192.0.2.10:9015")
Connected to control plane: ws://192.0.2.10:9015
```

Cela permet d'identifier immédiatement :
- une **ancienne image** d'agent (la correction `http://` → `ws://` date de 0.9.17) ;
- une **URL erronée** (schéma, hôte, port).

Rappel : le message `malformed ws or wss URL` ne peut provenir que d'un agent
**antérieur à 0.9.17**. Mettre à jour l'image de l'agent, puis vérifier les deux
lignes ci-dessus.

## Version 0.9.17 (2026-11-27)

### 🔌 Agents distants : correctifs et affichage dans l'UI

**Pourquoi `node-b` n'apparaissait pas**

1. L'agent exigeait une URL `ws://`/`wss://` alors que l'UI génère une URL
   `http://` → boucle `malformed ws or wss URL`. L'agent **convertit maintenant
   automatiquement** `http(s)://` → `ws(s)://` (ou accepte un hôte nu).
2. Le **jeton d'enrôlement doit être créé sur l'instance cible** : un jeton
   venant d'une autre instance est refusé (401) et l'agent boucle.
3. L'UI **n'affichait pas du tout** les conteneurs des agents distants.

**Nouveautés**

- **Sélecteur de nœud** en haut de la page Podman/Docker : `Local Host` + chaque
  agent, avec `●` en ligne / `(hors ligne)`.
- Affichage des conteneurs de l'agent sélectionné, avec son état et un message
  d'erreur explicite si l'agent est injoignable.
- L'agent renvoie désormais **exécution, réseaux et ports** (nouveau paquet partagé
  `internal/ctrinfo`, utilisé par le serveur *et* l'agent).
- « Test et mise à jour » fonctionne sur un agent distant ; cycle de vie, journaux, compose
  et suppression sont désactivés pour les agents distants (infobulle).

**Correctif annexe** : la protection du nœud local bloquait la suppression de
tout agent dont le nom contenait « local ». Détection désormais sur le **nom
exact** `Local Host` (backend + UI).

**Diagnostic**

```bash
docker logs homelab-guard-agent      # doit afficher "Connected to control plane"
curl -s http://<serveur>:9015/api/nodes
```

Agent sur la même machine que le serveur (conteneurs séparés) :
`http://host.containers.internal:9015` + `--add-host host.containers.internal:host-gateway`.

## Version 0.9.15 (2026-11-27)

### 🔧 Page Réseaux : utilisation réelle des réseaux

La colonne « Conteneurs » affichait **0 / inutilisé** pour tous les réseaux,
alors que des conteneurs les utilisent (`proxy`, `ai`, `arr_default`…).

**Cause** : l'usage était lu dans `NetworkList.Containers`, champ vide avec
Podman et non fiable avec Docker.

**Correctif** : l'usage est calculé par **inspection des conteneurs** (même
source que la colonne « Réseaux » du tableau) :

- compteur exact + **infobulle listant les noms des conteneurs** ;
- les réseaux réellement utilisés remontent en tête de liste ;
- les **modes réseau** qui n'ont pas d'objet réseau (Podman rootless : `pasta`,
  `slirp4netns`, `host`, `none`, réseau personnalisé) apparaissent comme
  entrées **« mode réseau »** en lecture seule (suppression désactivée).

Vérifié sur l’hôte Docker de référence : **25 réseaux, 18 utilisés** — `proxy` → **19
conteneurs**, `arr_default` → 7, `ai` → 3, etc. Sur Podman : `pasta` (mode)
utilisé par `homelab-guard`.

## Version 0.9.14 (2026-11-27)

### ↕ Tri des colonnes du tableau des conteneurs

Dans **Podman, Docker & Swarm → Conteneurs**, chaque en-tête de colonne est
cliquable :

- clic sur un en-tête : tri **A→Z** (ou croissant) ;
- second clic : tri inverse (**Z→A**) ;
- indicateur visuel ▲/▼ sur la colonne active, ⇅ discret sur les autres.

Colonnes triables : **Service**, **Image**, **État**, **Moteur**, **Réseaux**,
**Ports**, **Mode / Test**, **Mise à jour** (les conteneurs avec mise à jour
disponible remontent en premier en tri descendant).

- Le tri est **persisté** dans le navigateur (`localStorage`), donc conservé
  après rechargement.
- Tri insensible à la casse, valeurs vides gérées.
- Colonnes non triables : Compose, Journaux, Actions.

## Version 0.9.13 (2026-11-27)

### 🏷 Étiquettes `guard.*` ajoutées au compose de Homelab Guard

Le compose de Homelab Guard déclare désormais ses propres labels de gestion,
dans `deploy/docker-compose.yml`, `deploy/docker-compose-podman.yml` **et** dans
le compose stocké (modale Compose du conteneur `homelab-guard`) :

```yaml
    labels:
      guard.enable: "true"
      guard.group: "platform"
      guard.update.mode: "notify"
      guard.update.schedule: "0 4 * * *"
      guard.test.strategy: "healthcheck"
      guard.test.timeout: "120s"
      guard.ai.context: "Console Homelab Guard : API/UI sur 9015 + worker IA sur 8001."
      guard.backup.pre-update: "false"
```

- `notify` : les mises à jour sont **signalées** mais jamais appliquées
  automatiquement au conteneur qui sert l'interface.
- `healthcheck` : l'image ne déclarant pas de `HEALTHCHECK`, le moteur retombe
  proprement sur son contrôle « conteneur stable » après 5 s.
- Vérifié : un conteneur créé avec ces labels est bien lu comme
  `enabled=true, group=platform, mode=notify, schedule=0 4 * * *,
  strategy=contrôle de santé, timeout=120s`.

**À noter** : les labels ne seront actifs sur le conteneur `homelab-guard` qu'au
prochain **redémarrage/recréation** (l'auto-application est refusée par
l'interface pour ne pas couper le service). Le compilation local a été mis à jour,
`Test` n'a **pas** été publié (à la demande).

## Version 0.9.12 (2026-11-27)

### 🧹 Variables OIDC en commentaire + validateur corrigé

- `deploy/docker-compose.yml`, `deploy/docker-compose-podman.yml` et
  **`deploy/.env`** contiennent désormais un bloc **OIDC entièrement commenté**
  (il suffit de décommenter pour activer la connexion).
- Le **compose stocké du conteneur `homelab-guard`** (visible dans la modale
  Compose) est lui aussi un modèle propre avec le bloc OIDC commenté — et sans
  secret masqué (`MASTER_KEY=***`) qui aurait cassé le chiffrement au prochain
  apply.
- **Correctif du validateur** : les variables citées **dans des commentaires**
  (`# - MASTER_KEY=${MASTER_KEY}`) ne déclenchent plus de faux avertissement
  « variable absente du .env ». Le scan des `${VAR}` ignore désormais les
  commentaires YAML (en respectant les chaînes entre guillemets).

Vérifié : le compose de `homelab-guard` valide **0 erreur / 0 avertissement**.

## Version 0.9.11 (2026-11-27)

### 🔐 Connexion OIDC optionnelle

Une page de connexion **OpenID Connect** est ajoutée, **activée uniquement si
`OIDC_ISSUER` et `OIDC_CLIENT_ID` sont fournis** dans l'environnement du
conteneur (compose). Sans ces variables, le comportement reste identique
(accès libre, aucune page de connexion, `enabled: false`).

#### Configuration
| Variable | Requis | Rôle |
|---|---|---|
| `OIDC_ISSUER` | ✅ | URL de l'émetteur (realm Keycloak, Authentik, Authelia…) |
| `OIDC_CLIENT_ID` | ✅ | Client ID |
| `OIDC_CLIENT_SECRET` | ⬜ | Secret client |
| `OIDC_REDIRECT_URL` | ⬜ | Callback (défaut `<scheme>://<host>/auth/callback`) |
| `OIDC_SCOPES` | ⬜ | Défaut `openid profile email` |
| `OIDC_ALLOWED_EMAILS` / `OIDC_ALLOWED_DOMAINS` | ⬜ | Allowlist |
| `OIDC_SESSION_SECRET` | ⬜ | Signature du cookie (défaut `MASTER_KEY`) |

#### Sécurité
- Flow **authorization code + PKCE (S256)**, `state` et `nonce` aléatoires dans
  un cookie signé **à usage unique**.
- Échange de code côté serveur, puis lecture des claims via `userinfo`.
- Session **HMAC-SHA256** (12 h), cookie `HttpOnly`, `SameSite=Lax`, `Secure`
  derrière TLS.
- Allowlist par email/domaine (refus **403**).
- Routes protégées : `/api/*` (sauf `health`/`version`) et `/ws/*` (sauf
  `/ws/agent`, authentifié par jeton).
- SPA et assets statiques publics, pour afficher la page de connexion.

#### Interface
- Page de connexion dédiée (« Se connecter avec OIDC ») affichée seulement
  quand OIDC est actif et la session absente.
- Email de l'utilisateur + « Se déconnecter » en bas de la barre latérale.
- Vérification de session toutes les 60 s (retour automatique à l'écran de
  connexion à expiration).

#### Serveur
- Nouveau package `internal/oidc` (discovery, PKCE, échange, userinfo, session).
- Nouveau fichier `cmd/server/auth.go` (routes + middleware).
- Points de terminaison : `GET /auth/config`, `GET /auth/login`, `GET /auth/callback`,
  `GET /auth/me`, `POST /auth/logout`.

#### Tests (fournisseur OIDC simulé)
`/auth/config` → `enabled:true` ; API protégée → **401** sans session ;
`/auth/login` → **302** vers l'IdP avec `code_challenge` S256, `state`, `nonce` ;
`/auth/callback` (code + state valides) → **302 /** + cookie de session ;
`/auth/me` → `authenticated:true, email:alice@example.com` ; API → **200** ;
state invalide → **400** ; allowlist → **403** ; logout → API **401**.

## Version 0.9.10 (2026-11-27)

### 📐 Modales compose / stack : hauteur 90 % et barre d'actions toujours visible

Avec un gros compose et beaucoup d'erreurs, la modale dépassait l'écran et le
bouton de validation devenait inatteignable.

Corrections sur les **trois** modales (Nouveau, Compose d'un conteneur, Stack) :

- conteneur en colonne `max-h-[90vh]` avec marge `p-4` sur l'overlay ;
- **en-tête fixe** (`shrink-0`) ;
- **zone centrale scrollable** (`flex-1 min-h-0 overflow-y-auto`) contenant
  l'éditeur, le panneau de validation, les variables `.env` et le résultat ;
- **barre d'actions fixe** en bas (`shrink-0`, bordure haute) : *Créer* /
  *Enregistrer* / *Enregistrer et Appliquer* / *Déployer la stack* restent
  **toujours accessibles**, quel que soit le nombre d'erreurs ;
- éditeurs dimensionnés en `min(38vh, 420px)` pour laisser de la place au
  panneau d'erreurs et au pied de modale.

## Version 0.9.9 (2026-11-27)

### 🔢 Numéros de ligne dans les éditeurs compose / stacks

Nouveau composant `CodeEditor` (marge de numéros synchronisée au défilement),
utilisé dans les **trois** éditeurs :

- création d'un conteneur simple (« Nouveau »),
- édition du compose d'un conteneur existant,
- création/édition d'une **stack**.

Détails :
- numérotation 1..N alignée sur les lignes réelles (`wrap="off"`, donc pas de
  décalage dû au retour à la ligne) ;
- les **lignes en erreur** (renvoyées par la validation) apparaissent en **rouge
  gras** dans la marge → on trouve immédiatement la ligne signalée ;
- onglet `.env` également numéroté.

### 🧹 Avertissement multi-services supprimé

Le message « *x services définis : sélectionnez le service à déployer* » n'a
plus lieu d'être (le sélecteur de service et la frame Stacks l'ont remplacé) :

- supprimé du validateur backend (`ValidateCompose`) ;
- le cas multi-services reste visible là où il est utile :
  - **Nouveau** : encart orange invitant à utiliser **Stacks** ;
  - **Compose d'un conteneur** : sélecteur de service ;
  - **Stacks** : déploiement de tous les services.

## Version 0.9.8 (2026-11-27)

### 📦 Couverture du graphe de dépendances (npm + Python)

#### Interface : fichier de verrouillage npm
- Ajout de **`frontend/package-lock.json`** (généré depuis `package.json`) : le
  graphe de dépendances GitHub analyse désormais **npm**, donc Dependabot peut
  alerter sur les vulnérabilités JS.
- Le Dockerfile utilise **`npm ci`** (compilation reproductible, versions exactes du
  lockfile) au lieu de `npm install`.
- `npm audit --omit=dev` : **0 vulnérabilité**.

#### Worker IA : dépendances pinnées et auditées
- `ai-worker/requirements.txt` **épinglé** (versions exactes, y compris la
  transitive `starlette`) :
  - `fastapi` 0.115.5 → **0.165.0**
  - `starlette` 0.41.3 → **1.10.0** (corrige **14** avis PYSEC)
  - `uvicorn` 0.32.1 → **0.54.0**
  - `openai` 1.55.3 → **3.60.0**
  - `pydantic` 2.10.2 → **2.14.4**
  - `PyYAML` 6.0.2 → **6.0.4**
- Le Dockerfile met à jour **pip** (≥ 26.2) lors de la compilation : 4 avis PYSEC sur pip
  25.0.1 sont ainsi éliminés.
- `pip-audit -r ai-worker/requirements.txt` : **aucune vulnérabilité connue**.

#### Vérifications après mise à jour
- Worker IA démarre (uvicorn), `GET /health` → `{"status":"ok",...}`.
- `GET /api/ai/config` → `worker_online: true`.
- Validation Pydantic opérationnelle (`422 Field required` sur requête vide).
- Compilation de l'image OK (`npm ci` + `pip` pinné), conteneur `Up`, `/api/health` OK.

## Version 0.9.7 (2026-11-27)

### 🔒 Sécurité : dépendances mises à jour (Dependabot / govulncheck)

**22 alertes Dependabot** étaient ouvertes sur `backend/go.mod`.

| Paquet | Avant | Après | Alertes résolues |
|---|---|---|---|
| `golang.org/x/crypto` | v0.29.0 | **v0.59.0** | 17 (dont 9 critiques, 2 hautes) |
| `github.com/gorilla/websocket` | v1.5.3 | **v1.5.4-0.20240701034025-d67f41855da4** | 1 (GO-2026-6278, PRNG faible) |
| `github.com/docker/docker` | v27.3.1+incompatible | **v28.5.2+incompatible** | 1 (GHSA-4vq8-7jfc-9cvp) |

- `govulncheck ./...` : **0 vulnérabilité atteignable** dans notre code
  (avant : GO-2026-6278 via `websocket`).
- Client Docker v28 validé contre le socket Podman : conteneurs, inspect,
  compose, journaux, images, volumes, réseaux, stacks, start/stop/pause/unpause.

### ⚠️ Alertes restantes (sans correctif publié)

4 alertes `github.com/docker/docker` n'ont **aucune version corrigée**
disponible (`patched: null`) ; la 5ᵉ exigerait `>= 29.3.1`, non publié comme
module Go (le module s'arrête à `v28.5.2+incompatible`).

Elles concernent des points du **démon** (`docker cp`, `PUT /containers/{id}/archive`,
validation de privilèges des plugins), pas le client que nous utilisons.
Exposition actuelle limitée : Homelab Guard parle à un **socket Podman local**
et n'expose aucun de ces points de terminaison.

### 📋 Couverture du graphe de dépendances

- Interface : **pas de `package-lock.json`** → npm n'est pas analysé par
  Dependabot. À ajouter pour activer le suivi.
- `ai-worker/requirements.txt` : versions **non figées** → analyse pip peu
  pertinente. À épingler (`pip-audit`).

## Version 0.9.6 (2026-11-27)

### 🐛 Pages blanches (Réglages Proxmox, Réglages SSH)

Cause : `GET /api/proxmox/clusters` et `GET /api/ssh/hosts` renvoyaient **`null`**
au lieu de `[]` lorsque la liste était vide (slice Go nil sérialisée en JSON
`null`). Le composant faisait ensuite `clusters.map(...)` sur `null` → exception
de rendu → **écran blanc** (React démonte tout l'arbre).

Correctifs :
- **Serveur** : les listes vides sont désormais sérialisées en `[]`
  (`ListProxmoxClusters`, `ListSSHHosts`, `ListAgentNodes`).
- **Interface** : garde-fous `?? []` sur toutes les listes chargées
  (réglages Docker/Proxmox/SSH, conteneurs PVE, images, volumes, réseaux,
  stacks).
- **`ErrorBoundary`** ajouté autour de l'application : une exception dans un
  composant affiche désormais un écran d'erreur lisible (message, « Réessayer »,
  « Recharger la page ») au lieu d'une page blanche.

Vérifié : `/api/proxmox/clusters` et `/api/ssh/hosts` renvoient `[]` ; les pages
de réglages s'affichent.

## Version 0.9.5 (2026-11-27)

### 🧹 Fin des problèmes de cache de l'interface

Le shell de l'application (`index.html`) pouvait rester en cache navigateur et
continuer à charger **l'ancien bundle JS**, ce qui donnait l'impression que les
correctifs serveur « ne marchaient pas ».

- `index.html` → `Cache-Control: no-cache, no-store, must-revalidate`
  (+ `Pragma`, `Expires`).
- Assets hachés `/assets/*` → `public, max-age=31536000, immutable`
  (leur nom change à chaque compilation, donc aucun risque).

### 🆕 Détection de version obsolète

- `GET /api/version` → `{ version, asset, engine, started_at }`.
  `asset` est le nom du bundle référencé par l'`index.html` embarqué.
- L'interface compare ce nom au script qu'elle exécute (vérifié au chargement et
  toutes les 60 s). En cas d'écart, un **bandeau orange** propose
  « Recharger maintenant » (rechargement avec paramètre anti-cache).
- La **version et le nom du bundle** sont affichés en bas de la barre latérale :
  on voit immédiatement si le navigateur exécute l'ancienne version.

Exemple :

```
Homelab Guard v0.9.5
index-BsAhWFPv.js
```

## Version 0.9.4 (2026-11-27)

### 🗑 Suppression de stack : tous les conteneurs associés sont bien supprimés

La suppression d'une stack s'appuie désormais sur une détection **élargie** et
un teardown **résilient** :

- reconnaissance des conteneurs par **`guard.stack`** *ou*
  **`com.docker.compose.project`** (insensible à la casse) ;
- prise en compte des conteneurs **arrêtés, en pause, renommés**
  (`container_name`) ou en erreur ;
- un échec sur un conteneur **n'interrompt plus** la suppression des autres :
  chaque échec est collecté et renvoyé ;
- la définition stockée n'est supprimée que si **aucun** échec n'est survenu ;
- réponse détaillée : `{ "stack": "...", "removed": [...], "failed": [...] }` ;
- l'interface affiche un **bilan** (« 2 conteneur(s) supprimé(s) : a, b ») ou la
  liste des échecs ;
- journalisation serveur : `stack down: name="x" matched=2 removed=2 failed=0`
  pour diagnostiquer immédiatement un cas où aucun conteneur ne correspond.

Testé avec succès sur : conteneur au `container_name` explicite, conteneur
arrêté (`Exited 137`), conteneur en pause → tous supprimés.

## Version 0.9.3 (2026-11-27)

### ▶️⏸⏹ Actions de cycle de vie des conteneurs

Trois boutons d'action dans la colonne **Actions** du tableau, à côté de
« Test et mise à jour » et de la corbeille :

| Bouton | Icône | Actif quand | Action |
|---|---|---|---|
| **Démarrer / Reprendre** | ▶ | conteneur arrêté (`exited`, `created`) ou **suspendu** | `start` (ou `unpause` si suspendu) |
| **Suspendre** | ⏸ | conteneur en cours d'exécution | `pause` ; devient ▶ « Reprendre » si déjà suspendu |
| **Arrêter** | ⏹ | en cours ou suspendu | `stop` (timeout 10 s) |

Les boutons sont **désactivés** quand l'action n'a pas de sens (démarrer un
conteneur déjà lancé, arrêter un conteneur arrêté, etc.).

### 🛡 Protection
- Les actions `stop`, `pause`, `unpause` et `start` sur le **conteneur Homelab
  Guard lui-même** sont refusées (**409**) : arrêter ou suspendre le conteneur
  couperait l'interface qui sert la requête.

### 🔧 Serveur
- `POST /api/docker/containers/{id}/start`
- `POST /api/docker/containers/{id}/stop`
- `POST /api/docker/containers/{id}/pause`
- `POST /api/docker/containers/{id}/unpause`

## Version 0.9.2 (2026-11-27)

### 🔧 CI/CD : deux flux de travail, deux branches (plus de runs sur `main`)

L'unique flux de travail `release.yml` se déclenchait sur chaque push `main`, sur les
tags et sur les demandes de tirage — trop d’exécutions pour rien.

| Branche  | Rôle                    | Versionnement  | Flux de travail             |
|----------|-------------------------|----------------|----------------------|
| `main`   | compilation **locale**  | `vX.X.1`       | ❌ **aucun**         |
| `Test`   | tests / préversion     | `vX.1.<build>` | `publish-test.yml`   |
| `latest` | version **stable**      | `v1.<build>`   | `publish-latest.yml` |

- `publish-test.yml` → `:test`, `:0.1`, `:0.1.<run>` (+ agent).
- `publish-latest.yml` → `:latest`, `:1`, `:1.<run>` (+ agent).
- Plus de déclenchement sur tags ni sur demandes de tirage ; `concurrency` annule le
  exécution précédente de la même branche.
- Caches de compilation séparés par branche.
- `release.yml` supprimé.
- Documentation : `docs/BRANCHES.md`.

## Version 0.9.1 (2026-11-27)

### 🏷 Étiquettes (et commande) incluses dans le compose généré

Le compose généré depuis un conteneur omettait complètement les `labels` — vous
ne rêviez pas. Il inclut désormais :

- **`labels`** : labels utilisateur et `guard.*` (`guard.enable`, `guard.group`,
  `guard.stack`, `guard.service`, …), triés ;
- **`command`** et **`entrypoint`** lorsqu'ils sont définis sur le conteneur.

Sont filtrés les labels de « bruit » issus des images de base et des outils
(`io.buildah.version`, `io.container.manager`, `org.opencontainers.image.*`,
`org.systemd.property.*`, `io.buildkit.*`) pour garder le fichier lisible.

Conséquence : un cycle **générer → appliquer** conserve les labels et la
commande, donc les conteneurs restent **gérés par `guard.*`** après recréation.

Vérifié :
- génération → `labels: app.role=web`, `guard.enable=true`, `guard.group=prod`
  et `command: ["sh","-c","sleep 300"]` ;
- apply du compose généré → labels et commande préservés ;
- création depuis un compose avec `labels:` → labels appliqués au conteneur.

## Version 0.9.0 (2026-11-27)

### 🐛 « Actualiser » inopérant, conteneurs invisibles, « fantômes »

Cause : les réponses JSON n'avaient **aucun en-tête de cache**. Le navigateur
resservait une liste périmée, d'où :
- bouton **Actualiser** sans effet visible ;
- conteneurs créés mais **pas affichés** (« il n'en est rien ») ;
- noms **déjà pris** par des conteneurs qui n'existaient plus (fantômes).

Correctifs :
- `Cache-Control: no-store, max-age=0` sur toutes les réponses JSON ;
- `cache: 'no-store'` sur les requêtes de listes côté frontend.

### ↩️ Retour en arrière : « Nouveau » = **un seul conteneur**

Le bouton **« Nouveau »** crée de nouveau un **conteneur simple** :
- pas de sélecteur de service, le compose doit déclarer **un seul service** ;
- si plusieurs services sont présents, la création est refusée avec un message
  qui renvoie vers **Stacks** ;
- les variables `.env` manquantes sont toujours ajoutées automatiquement et la
  validation en direct reste active.

### 🆕 Bouton **« Stacks »** (compose multi-services)

Nouveau bouton à côté de « Nouveau », plus un onglet **Stacks** dans le
sous-menu Podman/Docker/Swarm.

- **Déployer une stack** : chaque service devient un conteneur nommé
  `container_name` ou `<stack>-<service>`, étiqueté
  `guard.stack=<stack>`, `guard.service=<service>` et
  `com.docker.compose.project/service`.
- **Redéploiement idempotent** : les conteneurs de la stack sont recréés ; un
  conteneur portant le même nom mais **hors stack** est signalé sans être touché.
- **Liste des stacks** : services, état actif/inactif, compteur, boutons
  « Modifier / Redéployer » et « Arrêter et supprimer ».
- Compose et `.env` **persistés** en base (`stacks`), donc rechargeables.
- Validation et saisie des variables `.env` manquantes identiques aux autres
  modales.

### 🗑 Suppression d'un conteneur depuis l'interface

- Bouton corbeille dans la colonne Actions (avec confirmation) pour nettoyer un
  conteneur résiduel et libérer son nom.
- `DELETE /api/docker/containers/{id}` refuse (**409**) la suppression du
  conteneur Homelab Guard lui-même.

### 🔧 Serveur
- `GET/POST /api/docker/stacks`, `GET /api/docker/stacks/{name}`,
  `POST /api/docker/stacks/{name}/down`, `DELETE /api/docker/stacks/{name}`
- `DELETE /api/docker/containers/{id}`
- `updater.DeployStack`, `updater.RemoveStack`, `updater.ParseComposeServices`
- Table `stacks`

## Version 0.8.4 (2026-11-27)

### 🎉 Conflits de nom de conteneur détectés avant création

Créer un second conteneur (`tokar-2`) à partir d'un service existant pouvait
échouer avec le message brut de Podman :

```
container create: creating container storage: the container name "tokar" is
already in use by ...
```

Corrections :

- **Vérification préalable** côté serveur : si le nom demandé est déjà utilisé,
  renvoi immédiat d'un message actionnable avec l'ID fautif :
  `un conteneur nommé "tokar" existe déjà (id 68673643bb7a) : choisissez un autre
  nom ou supprimez-le d'abord`.
- **Interface** : dès que le nom saisi correspond à un conteneur existant, un
  bandeau rouge l'indique et propose un nom libre en un clic
  (**« Utiliser « tokar-3 » »**). Le bouton « Créer » est désactivé.
- `autoComplete="off"` sur le champ nom pour éviter qu'un remplissage automatique
  du navigateur ne réinjecte un ancien nom (source probable du conflit).
- **Journalisation** de chaque création :
  `compose create: name="tokar-2" service="tokar" image="..."` pour diagnostiquer
  les cas limites.

### ✅ Précision de comportement

Le **nom saisi dans le formulaire est toujours prioritaire** sur un éventuel
`container_name` déclaré dans le service composé (vérifié : service avec
`container_name: tokar` créé sous le nom `tokar-3`).

## Version 0.8.3 (2026-11-27)

### 🎉 Compose multi-services : choix du service à déployer

Ajouter un service à un compose existant ne provoque plus d'erreur
`service "X" not found in compose file`.

- La résolution du service est désormais plus tolérante, dans cet ordre :
  1. clé de service égale au nom du conteneur ;
  2. service dont `container_name` correspond au conteneur ;
  3. unique service du fichier ;
  4. sinon **message explicite** listant les services disponibles.
- Un **sélecteur « Service »** apparaît dans les deux modales dès que le compose
  contient plusieurs services :
  - présélection automatique sur le service correspondant au conteneur ;
  - si aucun ne correspond, l'action (**Créer** / **Enregistrer et Appliquer**)
    reste **désactivée** jusqu'à ce qu'un service soit choisi — pas d'application
    accidentelle d'une autre définition.
- Le service sélectionné est transmis au backend (`service` dans le corps de
  `POST /api/docker/containers/compose` et
  `POST /api/docker/containers/{id}/compose/apply`).
- L'avertissement est reformulé : « N services définis : sélectionnez le service
  à déployer dans la liste ».

### 💡 Créer le nouveau service sous un autre nom

La modale « Nouveau conteneur » permet de **créer un conteneur portant un nom
différent du service** (ex. service `redis` → conteneur `redis-copy`), ce qui
permet de déployer un second service du même fichier compose.

## Version 0.8.2 (2026-11-27)

### 🎉 Validation appliquée aussi à « Enregistrer et Appliquer »

La modale Compose des conteneurs **existants** profite désormais de la même
validation que la création :

- Analyse **en direct** (debounce 350 ms) du compose et du `.env`.
- Bandeau **vert** (valide + services), **rouge** (erreurs avec ligne/champ) et
  **orange** (avertissements).
- **Clés `.env` manquantes ajoutées automatiquement**, avec compteur sur
  l'onglet `.env` et champs de saisie inline (masqués si nom sensible).
- Le bouton **« Enregistrer et Appliquer » est désactivé** tant que le compose
  est invalide ou en cours d'analyse, avec infobulle explicative.
- **« Enregistrer »** reste disponible : il est possible de conserver un
  brouillon non valide sans toucher au conteneur.

### 🛡 Serveur
- `POST /api/docker/containers/{id}/compose/apply` **valide avant toute action** :
  si le compose est invalide, réponse **HTTP 400** avec le résultat structuré et
  le conteneur en cours n'est **pas modifié** (ni renommé, ni arrêté).

### ♻️ Refactorisation de l'interface
- Nouveau composant partagé `components/ComposeValidation.tsx`
  (`ComposeValidationPanel`, `EnvGapBadge`, helpers `envKeys` / `setEnvValue` /
  `addEnvKeys`), utilisé par les deux modales — plus de duplication.

## Version 0.8.1 (2026-11-27)

### 🎉 Variables `.env` manquantes : clés ajoutées automatiquement

Lorsqu'un compose référence une variable (`${SECRET_KEY}`, `$API_TOKEN`) qui
n'existe pas dans le `.env`, la modale « Nouveau conteneur » :

1. **ajoute automatiquement la clé** au `.env` avec une valeur vide
   (`SECRET_KEY=`), active l'onglet `.env` et affiche un **compteur orange** sur
   cet onglet ;
2. affiche un panneau **« Variables requises par le compose »** listant chaque
   clé avec :
   - un **champ de saisie** (masqué pour les noms sensibles : `*KEY*`,
     `*SECRET*`, `*TOKEN*`, `*PASSWORD*`),
   - un badge d'état : **`absente`** (rouge) ou **`valeur manquante`** (orange) ;
3. met à jour le `.env` en direct à chaque frappe (la ligne existante est
   remplacée, sinon la clé est ajoutée).

Les variables avec valeur par défaut (`${VAR:-défaut}`) sont ignorées : elles
n'ont pas besoin d'être déclarées.

### 🔧 Serveur
- `ValidationResult` expose désormais `missing_env[]` et `empty_env[]`
  (triés, sans doublon) en plus des avertissements.
- Distinction explicite des messages :
  - `variable ${X} référencée mais absente du .env`
  - `variable ${X} déclarée dans le .env sans valeur`

## Version 0.8.0 (2026-11-26)

### 🎉 Validation YAML en direct dans la création de compose (sans IA)

La modale « Nouveau conteneur » valide désormais le compose **pendant la
saisie** (debounce 350 ms), avant tout déploiement :

- Bandeau vert **« Compose valide »** avec la liste des services détectés.
- Bandeau rouge **« Compose invalide »** listant chaque erreur avec **numéro de
  ligne**, champ concerné et message.
- Bandeau orange pour les **avertissements** (non bloquants).
- Le bouton **« Créer le conteneur » est désactivé** tant que le compose est
  invalide, avec une infobulle explicative.
- La création renvoie aussi une **erreur JSON structurée** (HTTP 400) si la
  validation échoue, donc aucun appel au moteur pour un compose cassé.

### 🔍 Contrôles effectués

**Syntaxe / structure**
- YAML invalide → erreur avec ligne.
- **Tabulations** dans l'indentation (interdites en YAML) → erreur ciblée.
- **Indentation impaire** (ex. 3 espaces) → erreur pointant la **vraie ligne
  fautive** (le parseur YAML, lui, signale souvent la ligne précédente).
- Espaces en fin de ligne → avertissement.
- Racine non-objet, section `services` absente ou vide.

**Sémantique (ce qui ferait échouer le déploiement)**
- `image` obligatoire et **référence d'image validée** (`distribution/reference`) ;
  `build` signalé comme non supporté.
- `container_name` valide, `restart` dans l'énumération autorisée.
- **Ports** : format `hôte:conteneur` / `conteneur` / `ip:hôte:conteneur`,
  numéricité, protocole, syntaxe longue (`target`/`published`).
- **Variables d'environnement** : `CLE=VALEUR`, noms valides.
- **Volumes** : espaces interdits, volume anonyme signalé.
- `command`/`entrypoint`/`labels` : type attendu.
- `version` obsolète et clés de premier niveau inconnues → avertissements.
- **`${VAR}` absente du `.env`** → avertissement explicite.
- Plusieurs services → avertissement (seul celui du nom sera créé).

### 🔧 Serveur
- `POST /api/docker/compose/validate` → résultat structuré
  (`valid`, `errors[]`, `warnings[]`, `services[]`).
- Nouveau fichier `backend/internal/updater/validate.go`.

## Version 0.7.1 (2026-11-26)

### 🎉 Réseaux et ports visibles dans la liste des conteneurs

Deux nouvelles colonnes dans le tableau **Podman, Docker & Swarm → Conteneurs** :

- **Réseaux** — nom du réseau si unique ; sinon petite icône réseau avec `…`
  et une **infobulle au survol** listant tous les réseaux.
- **Ports** — mapping si unique (ex. `8080:80/tcp`) ; sinon icône avec `…` et
  infobulle listant tous les ports.
- Aucun réseau/port → `—`.

#### Serveur
- `GET /api/docker/containers` renvoie désormais `networks` et `ports`.
- Les réseaux proviennent de `NetworkSettings.Networks` et, lorsque l'API
  Docker-compatible de Podman les renvoie vides (Podman rootless), du **mode
  réseau** (`pasta`, `bridge`, `host`, réseau personnalisé).
- Les ports sont normalisés : ports publiés `hôte:conteneur/proto`, ports
  seulement exposés `conteneur/proto`, sans doublon.

## Version 0.7.0 (2026-11-26)

### 🎉 Création de conteneur depuis un compose (sans IA)

Bouton **« Nouveau »** (orange) à côté d'« Actualiser » sur la page Podman,
Docker & Swarm. Il ouvre la même interface que l'éditeur Compose, mais :

- le **nom du conteneur se saisit dans un champ** placé après le titre de la
  modale (au lieu de reprendre le nom du conteneur courant) ;
- les onglets **docker-compose.yml** et **.env** sont disponibles, avec
  **substitution `${VAR}`** depuis le `.env` ;
- le squelette YAML se met à jour automatiquement avec le nom saisi tant que
  l'utilisateur n'a pas modifié le contenu.

À la création :
1. Pull best-effort de l'image.
2. Création puis démarrage du conteneur avec le nom saisi (`restart`, `ports`,
   `volumes`, `environment`, `labels`, `command`, `network_mode`).
3. Contrôle de santé (jusqu'à 40 s) ; en cas d'échec le conteneur est
   **supprimé** et les journaux + diagnostic IA sont affichés.
4. Le compose et le `.env` sont **enregistrés** pour ce conteneur (onglet Compose
   pré-rempli ensuite).
5. Nom validé (`[a-zA-Z0-9][a-zA-Z0-9_.-]*`), sinon HTTP 400.

### 🔧 Moteur de conteneurs reconnu

- La colonne **Moteur** affiche désormais le moteur d'exécution réel. Il est détecté au
  démarrage via `/version` (Podman expose un composant « Podman Engine »),
  avec repli sur `/info` ; journalisé : `Container engine detected: podman`.
- `runtime` est renvoyé par `GET /api/docker/containers` (auparavant absent, la
  colonne affichait « inconnu »).

### 🐛 Correctifs
- `buildConfig` plantait (nil pointer) lors d'une création depuis zéro, car
  `ContainerJSON.ContainerJSONBase` est nil quand aucun conteneur n'existe.

## Version 0.6.1 (2026-11-26)

### 🛡 Sécurisation de la suppression d'images

- `DELETE /api/docker/images/{id}` **refuse (HTTP 409)** la suppression d'une
  image utilisée par un conteneur, sauf `?force=true` explicite.
  *Motif : `podman rmi --force` supprime aussi les conteneurs qui utilisent
  l'image — une suppression « inoffensive » pouvait donc détruire un conteneur
  en production.*
- L'interface désactive également le bouton « Supprimer » pour les images
  utilisées, avec une infobulle explicative.

### 📊 Mesures d'espace corrigées

- La taille des images affichée utilise désormais le **stockage unique de
  couches** (`LayersSize`) au lieu de la somme des tailles d'images, qui
  comptait plusieurs fois les couches partagées (surévaluation ×10).
- L'espace « récupérable » ne compte que les images réellement supprimables
  (celles listées par `ImageList`), en excluant les couches intermédiaires
  figées par leur image enfant.
- L'espace réellement libéré par un nettoyage est **mesuré avant/après** sur ce
  stockage unique, et non estimé par addition.
- Le nettoyage s'exécute en **plusieurs passes** : supprimer une image peut
  révéler ses parents comme nouvelles images inutilisées.
- `deleted` est toujours renvoyé sous forme de tableau (jamais `null`).

## Version 0.6.0 (2026-11-26)

### 🎉 Sous-menu de gestion des ressources

Le module « Podman, Docker & Swarm » possède désormais un **sous-menu** :

`Conteneurs` | `Réseaux` | `Images` | `Volumes`

#### Barre « Espace disque » (visible sur tous les onglets)
- Taille des **images**, des **couches d'écriture des conteneurs**, des
  **volumes** et du **cache de compilation**.
- Met en avant l'**espace récupérable** (images et volumes non utilisés).
- Bouton **« Récupérer l'espace »** : enchaîne la suppression des images
  inutilisées, des volumes non montés et du cache de compilation, puis affiche la
  quantité réellement libérée.

#### Réseaux
- Liste (nom, driver, portée, nombre de conteneurs, utilisé/inutilisé).
- Création : nom, driver (`bridge`, `macvlan`, `ipvlan`, `overlay`), sous-réseau,
  option « réseau interne ».
- Suppression unitaire (désactivée si des conteneurs y sont attachés) et
  **« Supprimer les inutilisés »**.

#### Images
- Liste triée **images inutilisées d'abord**, avec taille, date, tags/`dangling`,
  et badge **utilisée / inutilisée** calculé à partir des conteneurs existants.
- Compteur « N inutilisée(s) · X Go » et filtre **« Inutilisées seulement »**.
- Suppression unitaire forcée + **« Supprimer les inutilisées »** avec espace
  récupéré.

#### Volumes (données temporaires des conteneurs)
- Liste (nom, driver, taille, nombre de montages, utilisé/inutilisé).
- Création et suppression (forcée, avec confirmation explicite sur la perte de
  données).
- **« Supprimer les non utilisés »** avec espace récupéré.

### 🔧 Serveur
- `GET/POST /api/docker/networks`, `DELETE /api/docker/networks/{id}`,
  `POST /api/docker/networks/prune`
- `GET /api/docker/images`, `DELETE /api/docker/images/{id}`,
  `POST /api/docker/images/prune`
- `GET/POST /api/docker/volumes`, `DELETE /api/docker/volumes/{name}`,
  `POST /api/docker/volumes/prune`
- `GET /api/docker/disk-usage`, `POST /api/docker/build-cache/prune`
- Nouveau fichier `backend/cmd/server/resources.go`

### ⚠️ Notes Podman
- Le cache de compilation n'est pas exposé par l'API compatible Docker de Podman :
  le point de terminaison répond `supported: false` avec un message explicite au lieu d'une
  erreur.
- Les volumes et images « utilisés » sont déterminés par croisement avec les
  conteneurs existants (pas seulement par les compteurs du démon).

## Version 0.5.0 (2026-11-26)

### 🎉 « Enregistrer et Appliquer » dans l'éditeur de compose

La modale Compose dispose maintenant de deux actions :

- **Enregistrer** — persiste `docker-compose.yml` et `.env` (inchangé).
- **Enregistrer et Appliquer** — enregistre **puis recrée le conteneur** à partir
  de la définition éditée, avec **retour arrière automatique**.

#### Déroulé de l'application
1. Enregistrement de la définition (jamais perdue, même si l'application échoue).
2. Pull best-effort de l'image (ignore les échecs réseau).
3. Le conteneur actuel est **renommé en sauvegarde** (`<nom>__guard_backup_<ts>`)
   puis arrêté.
4. Création/démarrage du nouveau conteneur avec la config du compose.
5. Attente jusqu'à 40 s : le conteneur doit rester **en cours d’exécution** et devenir
   **healthy** s'il déclare un contrôle de santé.
6. **Succès** → la sauvegarde est supprimée.
   **Échec** (création, démarrage, sortie non nulle, unhealthy) → le nouveau
   conteneur est supprimé, la sauvegarde est renommée et redémarrée, et les journaux
   du conteneur en échec sont renvoyés avec un diagnostic IA.

#### Champs du compose pris en charge
`image`, `container_name`, `restart`, `ports` (court et long), `volumes`,
`environment` (liste et map), `labels`, `command`, `network_mode`, avec
**substitution `${VAR}` / `${VAR:-default}`** depuis l'onglet `.env`.

#### Sécurité
- **Refus de recréer le conteneur Homelab Guard lui-même** (il sert la requête) :
  HTTP 400 avec message explicite — l'application doit venir d'un agent distant.
- Le diagnostic IA renvoie désormais le **statut HTTP et le corps** en cas
  d'erreur du worker (au lieu de « Failed to parse AI diagnosis »).
- Correctif : les champs cgroup v1 renvoyés par Podman (`MemorySwappiness`,
  `OomKillDisable`) sont retirés lors de la recréation, sinon crun échoue
  (`cannot set memory swappiness with cgroupv2`).

### 🔧 Serveur
- `POST /api/docker/containers/{id}/compose/apply`
- Nouveau module `internal/updater/compose.go` (parsing YAML + moteur d'apply)

## Version 0.4.0 (2026-11-26)

### 🎉 Compose par service + renommage du menu

- Le menu « Docker & Swarm » devient **« Podman, Docker & Swarm »** (idem pour
  l'en-tête de page et le titre des réglages).
- Nouvelle colonne **Compose** dans le tableau des conteneurs (juste avant
  « Mise à jour »), avec une icône ouvrant une modale d'**affichage / édition**
  du `docker-compose` du service.
  - Si aucune définition n'est enregistrée, un compose est **généré depuis
    l'inspection du conteneur** (image, restart, ports, variables
    d'environnement, volumes).
  - Les variables sensibles (`*KEY*`, `*SECRET*`, `*TOKEN*`, `*PASSWORD*`) sont
    **masquées** (`***`) dans l'aperçu.
  - Le compose peut être **modifié puis enregistré** (persisté en SQLite par
    service).

### 🔧 Serveur
- `GET /api/docker/containers/{id}/compose` (généré ou enregistré)
- `PUT /api/docker/containers/{id}/compose` (enregistre la définition)
- Table `compose_files` (service, yaml, updated_at)

## Version 0.3.0 (2026-11-26)

### 🎉 Pages de réglages par module

Chaque section du menu latéral dispose désormais d'une icône d'engrenage (⚙) en fin
de ligne, ouvrant une page de réglages dédiée.

#### Docker & Swarm
- Formulaire de **déploiement d'un nouvel agent** Docker ou Podman (nom, exécution,
  URL du serveur Guard).
- Génération du **jeton d'enrôlement** (affiché une seule fois) et de la commande
  `docker/podman run` prête à coller, avec bouton « Copier ».
- Liste des agents enregistrés avec état en ligne/hors ligne et suppression.
- **L'agent local est protégé** : impossible à supprimer (badge « local »).

#### Proxmox VE
- Formulaire de **nouvelle connexion** (nom, point de terminaison, token ID/secret, TLS).
- La connexion est testée avant enregistrement.
- Liste des connexions enregistrées avec suppression.

#### Bastion SSH
- Formulaire de **nouvelle connexion SSH** (nom, hôte, port, utilisateur).
- Génération automatique d'une paire de clés Ed25519 ; la clé publique est
  affichée (avec bouton « Copier ») pour l'ajouter à `authorized_keys`.
- Liste des hôtes enregistrés avec suppression.

#### Agent IA et opérations
- Page d'état du worker IA : en ligne/hors ligne, modèle et point de terminaison.
- Bouton « Tester » (via `GET /api/ai/config`).

### 🔧 Serveur
- `DELETE /api/nodes/{id}` (protège l'agent local)
- `DELETE /api/proxmox/clusters/{id}`
- `DELETE /api/ssh/hosts/{id}`
- `GET /api/ai/config` (état + configuration non sensible du worker)
- `GET /health` ajouté au worker IA

## Version 0.2.0 (2026-11-26)

### 🎉 Nouvelles fonctionnalités

#### 1. Prise en charge multi-moteur (Docker et Podman) ✅
Le serveur détecte automatiquement et supporte à la fois les exécution Docker et Podman sur le même nœud local ou distant.

**Améliorations apportées :**
- Nouveau module `internal/podman/client.go` qui tente de se connecter aux sockets Podman rootless
- Point de terminaison `/api/docker/containers` retourne maintenant des conteneurs de tous les runtimes détectés
- Chaque conteneur est étiqueté avec son exécution (`docker`, `podman`) dans l'interface UI

**Configuration automatique :**
```go
// Le serveur tente automatiquement ces chemins de socket :
/run/user/$UID/podman/podman.sock
/run/podman/podman.sock
/var/run/podman/podman.sock
/run/docker.sock
```

#### 2. Visualisation des journaux des conteneurs ✅
Nouvelle fonctionnalité permettant de visualiser les 100 dernières lignes des journaux de n'importe quel conteneur depuis l'interface web.

**Interface utilisateur :**
- Colonne "Journaux" ajoutée au tableau des conteneurs
- Bouton œil (Eye icon) pour ouvrir la modale de journaux
- Modale responsive affichant les journaux en format monospace
- Chargement asynchrone avec indicateur de progression

**API point de terminaison :**
```http
GET /api/docker/containers/{id}/logs
```

#### 3. Détection automatique des versions disponibles ✅
Le système vérifie automatiquement si une version plus récente existe pour chaque image de conteneur en interrogeant Docker Hub ou GitHub Conteneur Registry.

**Fonctionnalités :**
- Badge vert avec icône `PackageCheck` indiquant la disponibilité d'une nouvelle version
- Colonne "Mise à jour" dans le tableau des conteneurs
- Vérification asynchrone pendant le chargement des conteneurs
- Support pour Docker Hub et ghcr.io (extension facile vers d'autres registries)

**API point de terminaison :**
```http
POST /api/docker/images/check-update
Content-Type: application/json
{
  "image_name": "nginx:latest"
}
```

### 🔧 Améliorations techniques

#### Serveur Go
- **File créée:** `backend/internal/podman/client.go`
  - Client wrapper pour Podman compatible avec Docker API
  - Tentative multiple de connection aux sockets Podman
  - Mécanisme de repli élégant
  
- **Fichier modifié:** `backend/cmd/server/main.go`
  - Détection automatique du moteur d'exécution au démarrage
  - Points de terminaison enrichis pour journaux et check version
  - Gestion propre des erreurs multi-exécution

#### Interface React/TypeScript
- **Fichier modifié:** `frontend/src/App.tsx`
  - Interface table élargie avec 8 colonnes
  - État géré pour modale journaux et versions récentes
  - Composants Lucide React supplémentaires (`Eye`, `PackageCheck`)
  - Style amélioré avec Tailwind CSS

### 📦 Structures de données

#### ContainerItem (interface)
```typescript
interface ContainerItem {
  id: string;
  names: string[];
  image: string;
  state: string;
  status: string;
  guard: {
    enabled: boolean;
    group: string;
    update_mode: string;
    test_strategy: string;
  };
  runtime: string;                    // ← NOUVEAU
  newer_version_available?: boolean;  // ← NOUVEAU
}
```

### 🎨 Interface utilisateur

#### Nouveau tableau des conteneurs
| Colonne       | Description | Icones |
|--------------|-------------|--------|
| Service      | Nom du conteneur | - |
| Image        | Reference de l'image | - |
| État         | Running/Stopped/etc. | ● Rouge/Jaune/Vert |
| Moteur       | Exécution utilisé | - |
| Mode/Test    | Configuration guard.* | - |
| Mise à jour  | Badge vert si mise à jour disponible | ✓ PackageCheck |
| Journaux         | Accès rapide aux journaux | 👁 Eye |
| Actions      | Bouton Test et mise à jour | → |

### 🛠️ Utilisation

#### Consulter les journaux
1. Cliquer sur l'icône œil dans la colonne "Journaux"
2. La modale s'ouvre avec les 100 dernières lignes
3. Scroller vertical pour voir plus de contenu
4. Fermer avec la croix ou cliquer en dehors

#### Voir les mises à jour disponibles
- Les badges verts apparaissent automatiquement après le chargement
- Actualiser (⭕ Refresh) pour forcer une nouvelle vérification

#### Prise en charge mixte Docker/Podman
- Aucune configuration nécessaire
- Détection automatique au démarrage
- Tous les conteneurs affichés ensemble

### 📋 Notes de Migration

Pour les utilisateurs existants :
- Aucune action requise
- Compatible rétroversionnelle
- Les données existantes (SSH hosts, Proxmox clusters, etc.) restent intactes

### 🔮 Vers la Version Suivante

- [ ] Support pour registries privés avec authentification
- [ ] Export des journaux en fichier .log
- [ ] Alertes email/notification pour nouvelles versions
- [ ] Filtrage par exécution dans l'UI
- [ ] Tests unitaires pour nouveaux points de terminaison

---

*Développé avec ❤️ pour la communauté Homelab*
