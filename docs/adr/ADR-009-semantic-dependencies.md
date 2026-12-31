# ADR-009 — Dépendances sémantiques dirigées

| Rubrique | Contenu |
|---|---|
| **Statut** | Accepté |
| **Date** | 2026-12-29 |

## Contexte

L’ADR-007 inférait les liens du catalogue à partir des stacks, des réseaux
Docker et des upstreams NPM. En pratique, le réseau `proxy` partagé par NPM et
la plupart des services transforme le graphe en clique : *tout* devient
dépendant de *tout*, ce qui est faux. L’appartenance à une même stack Compose ne
prouve pas non plus une dépendance applicative.

Un graphe exploitable doit répondre à : « si X tombe, quoi casse ? », « que
faut-il redémarrer avant X ? », « quel risque avant de mettre X à jour ? ».

## Décision

Remplacer les liens non dirigés (stack/réseau) par des dépendances **dirigées et
qualifiées** :

- une arête `source → target` signifie **source dépend de target** ;
- chaque arête porte une **origine** et une **confiance** :

| Origine | Confiance | Source |
|---|---|---|
| `manual` | haute | déclaration dans l’interface, persistée en base |
| `label` | haute | `guard.depends_on=postgres,redis` |
| `compose` | haute | `depends_on`, `links`, `network_mode: service:…` des composes stockés |
| `ingress` | haute | service publié → NPM (disponibilité externe) |
| `ingress-path` | haute | proxy → cloudflared (chaîne d’exposition détectée) |
| `env` | moyenne | hôtes extraits de `DATABASE_URL`, `REDIS_HOST`, `*_URL`, etc. |

Règles :

1. les **réseaux Docker ne créent jamais** de dépendance ;
2. l’appartenance à une stack est un regroupement, pas une arête ;
3. les indices d’environnement sont résolus **d’abord dans la stack du service
   source**, puis, sur le même nœud, par **nom de conteneur exact** ; un nom de
   service Compose n’est jamais rapproché d’une autre stack ;
4. seules les variables qui désignent une adresse sont retenues (`*_HOST`,
   `*_URL`, `*_SERVER`, `*_ENDPOINT`, schéma `://`). Les valeurs de réglage
   (`DB_ENGINE`, `POSTGRES_DB`, `POSTGRES_USER`, `*_PASSWORD`, `*_PORT`) sont
   ignorées : ce sont des noms de base, des utilisateurs ou des pilotes, pas des
   hôtes ;
5. une déclaration manuelle ou un label prime sur une inférence ;
6. la priorité est `manual > label > compose > ingress > ingress-path > env` ;
7. une dépendance suffixée `?` dans `guard.depends_on` (`redis?`) est **non
   bloquante** : sa panne dégrade la source sans propager aux dépendants ; sans
   suffixe elle est bloquante par défaut. En cas de doublon, le bloquant gagne ;
8. une paire réciproque `A → B` / `B → A` est fusionnée en **une arête
   canonique** `bidirectional: true` (source = identifiant le plus petit,
   origine la plus forte). Le graphe affiche une double pointe ; l’ordre de
   redémarrage continue de signaler un cycle réel. Les directions dont
   l’optionalité diffère ne sont pas fusionnées ;
9. les dépendances manuelles sont stockées (`service_dependencies`) et
   modifiables via l’API/UI ; les inférences sont recalculées à chaque snapshot ;
10. le proxy (NPM, Traefik, Caddy, HAProxy, Envoy) et le tunnel (cloudflared)
    sont détectés **par image/nom**, sans label : les services publiés dépendent
    du proxy, le proxy dépend du tunnel ;
11. l’interface expose le graphe orienté, les dépendances directes/transitives,
    les services impactés par une panne, l’ordre de redémarrage et les cycles.

## Sélection du proxy (depuis 0.13.22)

Plusieurs conteneurs peuvent être classés `proxy` (par exemple deux NPM sur deux
nœuds). Le catalogue n’en modélise qu’un : celui que l’intégration NPM gère
réellement. La sélection est déterministe :

1. correspondance du nom/service du conteneur avec l’hôte de `NPM_URL` ou le
   service de `NPM_SERVICE` ;
2. nombre d’upstreams NPM activés dont le `ForwardHost` désigne un conteneur du
   nœud du proxy ;
3. nœud local (celui qui exécute Guard), puis identifiant le plus petit.

Ainsi, un NPM vide détecté sur un autre nœud ne capte plus les arêtes
`ingress` ; le tunnel `ingress-path` reste choisi sur le nœud du proxy retenu.

Les agents exposent deux champs supplémentaires dans `list_containers` :
`service` (label Compose/Guard) et `env_hosts` (hôtes extraits, jamais les
valeurs d’environnement).

## Disponibilité dérivée (depuis 0.13.13)

Le graphe sert aussi à qualifier la disponibilité de chaque service, exposée
dans `availability`, `availability_cause` et `availability_blocked_by` :

- `available` : conteneur en marche/sain et dépendances fonctionnelles
  disponibles ;
- `degraded` : service fonctionnel mais exposition publique interrompue
  (proxy/tunnel indisponible), dépendance non bloquante indisponible, ou
  démarrage en cours ;
- `down` : conteneur arrêté/unhealthy ou dépendance fonctionnelle bloquante
  indisponible ;
- `unknown` : état non communiqué.

Trois classes d’arêtes sont distinguées :

| Classe | Origines | Effet d’une cible indisponible |
|---|---|---|
| fonctionnelle bloquante | `manual`, `label`, `compose`, `env` | source `down`, propagation aux dépendants |
| fonctionnelle non bloquante | `label` avec suffixe `?` | source `degraded` (cause `optional`), pas de propagation |
| exposition | `ingress`, `ingress-path` | source `degraded` (non joignable de l’extérieur), pas de blocage interne |

Ainsi, un NPM ou un `cloudflared` arrêté rend les services publiés injoignables
de l’extérieur sans casser leurs appels internes, une base de données arrêtée
rend le service indisponible, tandis qu’un cache Redis marqué `redis?` ne fait
que dégrader le service. Un service qui dépend d’un service seulement dégradé à
l’extérieur reste disponible. Les cycles sont résolus par point fixe : un cycle
intégralement en marche reste disponible, un service arrêté dans le cycle rend
le cycle indisponible.

## Alternatives

| Alternative | Pourquoi elle n’a pas été retenue |
|---|---|
| **Conserver les liens réseau** | Faux positifs massifs via `proxy` ; inutilisable pour l’impact et l’ordre de redémarrage. |
| **Observation des flux** (eBPF, conntrack) | Donnerait des dépendances réelles, mais nécessite des privilèges, un agent noyau et une gestion de volumes importante. À étudier plus tard. |
| **Inférence IA** | Utile en complément, mais non déterministe et non auditable comme source principale. |
| **Déclaration uniquement** | Trop de travail pour l’opérateur ; labels, Compose et environnement couvrent déjà beaucoup de cas. |
| **Service discovery externe** | Nouvelle dépendance, contraire au mono-conteneur. |

## Conséquences positives

- Graphe précis et explicable : chaque arête a une origine et une confiance.
- Le réseau `proxy` ne pollue plus les dépendances.
- Impact de panne, dépendances transitives, ordre de redémarrage et cycles
  deviennent calculables.
- La chaîne NPM → cloudflared est détectée sans label : une panne du tunnel
  impacte tous les services publiés.
- Une dépendance non bloquante (`redis?`) peut tomber sans rendre le service
  indisponible : le catalogue distingue panne bloquante et dégradation.
- Les erreurs d’inférence sont corrigeables manuellement, sans redéploiement.
- Les agents n’exposent pas les valeurs d’environnement, seulement les hôtes.

## Conséquences négatives

- Une dépendance non déclarée et absente de l’environnement/Compose reste
  invisible ; l’opérateur doit ajouter un label ou une arête manuelle.
- Les heuristiques d’environnement peuvent produire des faux positifs
  (confiance moyenne, corrigeables). Depuis 0.13.10, les valeurs de réglage et
  les services homonymes d’une autre stack sont écartés pour limiter ces bruits.
- La fusion d’une paire réciproque ne conserve qu’une origine (la plus forte) :
  l’autre direction reste consultable indirectement via le marqueur `↔` et les
  tests, mais son origine détaillée n’est plus affichée séparément.
- Les dépendances inter-nœuds ne sont pas inférées depuis l’environnement
  (résolution limitée au même nœud).
- Les composes déployés hors Guard ne sont pas tous disponibles : seuls les
  composes stockés sont analysés.
- Un cycle de dépendances est signalé mais n’est pas corrigé automatiquement.
- Un seul proxy est modélisé : les services publiés par un second NPM (non
  configuré dans l’intégration) ne reçoivent pas d’arête `ingress`.

## Références

- [`ADR-007`](ADR-007-service-catalog.md) — catalogue de services (agrégation).
- [`CATALOG.md`](../CATALOG.md) — API, origines et interface.
- [`LABELS.md`](../LABELS.md) — `guard.depends_on`.
- [`AGENT-PROTOCOL.md`](../AGENT-PROTOCOL.md) — champs `service` et `env_hosts`.
- Code : `backend/internal/deps`, `backend/cmd/server/catalog.go`,
  `frontend/src/components/CatalogPanel.tsx`.
