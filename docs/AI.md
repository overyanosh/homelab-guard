# Agent IA d'opérations

L'agent IA de Guard génère des stacks `docker-compose.yml` et diagnostique les
régressions de mise à jour. Il utilise un ou plusieurs points de terminaison
**compatibles OpenAI**, configurés directement dans Guard.

## Gérer les points de terminaison

Dans **Réglages → Agent IA et opérations** :

- ajouter plusieurs points de terminaison ;
- choisir un nom, une URL de base, un chemin de modèles et un modèle par défaut ;
- stocker une clé API chiffrée par point de terminaison ;
- récupérer la liste des modèles disponibles ;
- filtrer et trier (A→Z) la liste des modèles — utile pour OpenRouter et ses
  450+ modèles ;
- définir le point de terminaison et le modèle par défaut ;
- activer, désactiver ou supprimer un point de terminaison.

La configuration est enregistrée en base et s'applique immédiatement : aucun
redémarrage du conteneur n'est nécessaire.

### Exemples de points de terminaison

| Service | URL de base | Chemin modèles |
|---|---|---|
| **LiteLLM** | `https://litellm.example.com/v1` | `/models` |
| **OpenRouter** | `https://openrouter.ai/api/v1` | `/models` |
| **Open WebUI** | `http://openwebui.example.com/api` | `/models` |
| **Ollama** | `http://host.docker.internal:11434/v1` | `/models` |
| **OpenAI** | `https://api.openai.com/v1` | `/models` |

L'URL de base doit être celle utilisée par le client OpenAI : Guard envoie
ensuite les générations vers `<base_url>/chat/completions`.

Le bouton **Récupérer les modèles** appelle `<base_url><models_path>` avec la
clé API du point de terminaison. La liste est mise en cache et proposée dans l'onglet IA.

Dans les réglages, la liste des modèles est **triée alphabétiquement** et
dispose d'un **champ de recherche instantané** (compteur filtrés/total, liste
scrollable). Le champ « Modèle par défaut » reste éditable pour saisir un
identifiant absent de la liste.

## Onglet Agent IA d'opérations

L'onglet **Agent IA et opérations** contient deux vues :

- **Console** : harnais conversationnel pour interroger et modifier Guard ;
- **Générateur Compose** : génération de `docker-compose.yml` et de labels
  `guard.*`.

Les deux vues utilisent le point de terminaison et le modèle sélectionnés.

### Console Guard

La console est un harnais conversationnel : le modèle choisit des outils, Guard
les exécute, puis renvoie le résultat au modèle pour continuer la réponse.

La console est réservée aux **administrateurs OIDC**
(`homelab_guard_admin`). Les utilisateurs OIDC et le mode sans OIDC n'ont accès
qu'au **générateur de compose** : le harnais d'outils et les approbations
d'écriture sont désactivés pour eux.

Même pour un administrateur, **l'approbation des actions de l'agent n'est pas
une authentification** : elle contrôle l'exécution, mais ne remplace pas
l'identité OIDC. Voir le [README — Mode sans OIDC](../README.md) et
[`OIDC.md`](OIDC.md).

L'historique de la conversation est conservé dans le `sessionStorage` du
navigateur : il survit aux changements d'onglet/fenêtre et au rechargement de la
page, et il est supprimé par **Vider la conversation**. Une action en attente
d'approbation n'est pas persistée (les arguments peuvent contenir des secrets) :
si la page est rechargée pendant l'approbation, il faut reformuler la demande.

Les réponses sont rendues en **Markdown** : titres, listes, citations, tableaux
GFM, liens, code inline et blocs de code avec bouton **Copier**. Le HTML brut du
modèle n'est pas exécuté et les images distantes ne sont pas chargées ; les liens
sont limités à `http(s)` et `mailto`. Les messages de l'utilisateur restent en
texte brut.

## Actions réalisables par l'agent

### Lecture

| Outil | Action | Arguments |
|---|---|---|
| `guard_snapshot` | Résumé global : nœuds, conteneurs, clusters Proxmox, profils WARP, appareils Tailscale, hôtes SSH, points de terminaison IA | — |
| `list_nodes` | Lister les nœuds locaux et agents | — |
| `list_containers` | Lister les conteneurs et leur état | `node` optionnel : `local`, nom ou id |
| `list_proxmox_clusters` | Lister les clusters Proxmox configurés, sans secret | — |
| `list_warp_profiles` | Lister les profils WARP, tunnel sélectif et DNS de secours | — |
| `list_tailscale_devices` | Lister les appareils, IP, routes, état et expiration | — |
| `list_tailscale_keys` | Lister les clés d'authentification Tailscale, sans secret | — |
| `list_ssh_hosts` | Lister les hôtes SSH, sans clé privée | — |
| `list_ai_endpoints` | Lister les points de terminaison IA, modèles en cache, point de terminaison par défaut et présence d'une clé | — |
| `list_update_events` | Lister les échecs récents de mise à jour, de retour arrière et de déploiement Compose avec message, journaux et diagnostic IA | `node`, `container`, `limit`, `failures_only` optionnels |
| `get_job` | Suivre un job asynchrone de mise à jour | `job_id` |

### Écriture, avec approbation

| Outil | Action | Arguments |
|---|---|---|
| `ssh_exec` | Exécuter une commande non interactive sur un hôte SSH via le bastion, après approbation ; renvoie sortie et code de retour | `host` (nom ou id), `command`, `timeout_seconds` optionnel (1–120, défaut 30) |
| `rename_node` | Renommer un agent | `node`, `name` |
| `container_action` | Démarrer, arrêter, redémarrer, suspendre ou reprendre un conteneur | `container`, `action`, `node` optionnel |
| `update_warp_profile` | Modifier un profil WARP | `profile_id`, `enabled`, `include`, `exclude`, `fallback_domains` |
| `tailscale_action` | Gérer un appareil Tailscale | `device_id`, `action`, `routes` |
| `save_ai_endpoint` | Créer ou modifier un point de terminaison IA | `id` optionnel, `name`, `base_url`, `models_path`, `default_model`, `api_key`, `clear_api_key`, `enabled` |
| `delete_ai_endpoint` | Supprimer un point de terminaison IA | `id` |
| `set_default_ai_endpoint` | Définir le point de terminaison IA par défaut | `endpoint_id`, `model` optionnel |
| `upgrade_container` | Lancer une mise à jour de conteneur (pull, test, promotion, rollback) | `container`, `node`, `target_image`, `force`, `confirm_critical` |

#### Conteneurs

L'agent peut :

- lister les conteneurs de tous les nœuds ou d'un nœud précis ;
- démarrer, arrêter, redémarrer, suspendre et reprendre un conteneur ;
- cibler le nœud local ou un agent Docker ;
- lire les échecs de mise à jour avec les journaux et le diagnostic IA capturés ;
- relancer une mise à jour (`upgrade_container`) et suivre son job (`get_job`).

Il **ne peut pas** ouvrir de terminal, lire les journaux en dehors d'un échec de
mise à jour, éditer un compose ou déployer une stack.

#### WARP

L'agent peut :

- lire les profils WARP ;
- activer/désactiver un profil ;
- modifier les réseaux **include** ou **exclude** ;
- modifier les DNS de secours.

Les listes `include` et `exclude` sont mutuellement exclusives. Guard vide la
liste opposée avant de changer de mode.

#### Tailscale

L'agent peut :

- lister les appareils et les clés ;
- définir les routes approuvées d'un appareil ;
- autoriser ou désautoriser un appareil ;
- activer ou désactiver l'expiration de clé.

Il **ne peut pas** créer ou révoquer une clé Tailscale, modifier l'ACL ou le DNS
Tailscale.

#### Proxmox

L'agent peut lister les clusters Proxmox configurés. Il **ne peut pas** démarrer,
arrêter, cloner ou supprimer une VM/LXC, ni prendre un instantané.

#### SSH

L'agent peut :

- lister les hôtes du bastion ;
- exécuter une commande **non interactive** sur un hôte enregistré avec
  `ssh_exec`, via son agent relais et après approbation. La commande tourne avec
  l'utilisateur SSH configuré pour l'hôte ; la sortie (ANSI retiré) et le code de
  retour sont renvoyés au modèle. Timeout 30 s par défaut (120 s max), sortie
  plafonnée à 32 Kio ;
- utiliser cette voie pour les commandes de diagnostic (`systemctl status`,
  `docker ps`, `journalctl`, etc.) au lieu de demander à l'utilisateur de changer
  de fenêtre.

Il **ne peut pas** créer un hôte, régénérer une clé, ni piloter un shell
interactif (pas de `sudo` avec mot de passe, pas de `vi`/`htop`).

##### Exemple : vérifier un healthcheck

Demande :

> Utilise `ssh_exec` sur node-b pour exécuter
> `docker inspect web --format '{{json .State.Health}}'`.

Déroulement :

1. le modèle appelle `ssh_exec` avec `host`, `command` et éventuellement
   `timeout_seconds` ;
2. Guard affiche une **action en attente** avec la commande exacte ;
3. après approbation, Guard ouvre une session courte via l'agent relais,
   synchronise le shell, exécute la commande et renvoie `output` + `exit_code` ;
4. le modèle analyse le résultat dans la **même conversation** ; aucun changement
   de fenêtre n'est nécessaire.

La commande doit tenir sur **une ligne** (pas de here-doc ni de script
multi-ligne), et le shell distant doit être disponible. Une commande qui attend
une saisie (mot de passe `sudo`, `vi`, `htop`) expirera.

#### Points de terminaison IA

L'agent peut :

- lister les points de terminaison ;
- créer ou modifier un point de terminaison ;
- supprimer un point de terminaison ;
- définir le point de terminaison et le modèle par défaut.

La récupération des modèles disponibles reste une action explicite des
réglages : l'agent utilise les modèles déjà en cache.

#### Nœuds

L'agent peut lister les nœuds et renommer un agent. Le nœud local ne peut pas
être renommé.

## Approbation des écritures

Toute action d'écriture suit ce flux :

1. le modèle propose un outil et ses arguments ;
2. Guard crée une **action en attente** ;
3. l'interface affiche un résumé et les arguments ;
4. les champs sensibles (`api_key`, `token`, `password`, `secret`) sont masqués ;
5. l'utilisateur clique sur **Approuver** ou **Refuser** ;
6. l'action est exécutée ou rejetée, puis le résultat est renvoyé au modèle.

Une action en attente expire après **15 minutes**. Une seule action d'écriture
peut être approuvée à la fois ; les appels suivants sont ignorés avec une erreur
explicite.

## Exemples de demandes

```text
Quels conteneurs sont arrêtés ?
Liste les appareils Tailscale et leurs routes.
Affiche les profils WARP et leurs réseaux inclus.
Redémarre le conteneur homepage sur node-b.
Ajoute 192.0.2.0/24 aux réseaux inclus du profil WARP actif.
Autorise la route 192.0.2.0/24 sur l'appareil Tailscale node-b.
Désactive l'expiration de clé de node-b.
Renomme le nœud « node-b » en « node-c ».
Définis le point de terminaison LiteLLM comme point de terminaison IA par défaut.
```

Pour les points de terminaison IA, évitez de saisir une clé API dans le chat : créez
le point de terminaison sans clé, puis renseignez la clé dans **Réglages → Agent IA et opérations**.
Le fournisseur du modèle pourrait voir les arguments envoyés.

## Actions non couvertes

La console ne remplace pas encore l'interface complète pour :

- les journaux et le terminal `exec` de conteneur (`ssh_exec` couvre le SSH, pas le shell de conteneur) ;
- l'édition et le déploiement de composes/stacks ;
- les actions VM/LXC Proxmox et les instantanés ;
- les proxy hosts NPM et les publications Cloudflare ;
- les listes d’accès NPM et les politiques Cloudflare Access/Gateway ;
- la création/révocation de clés Tailscale et l'édition d'ACL ;
- la création d'hôtes SSH et la rotation de clés ;
- les types critiques, les réglages OIDC et les secrets bruts.

## Diagnostic de régression

Le diagnostic automatique après un test et une mise à jour utilise le point de terminaison et le
modèle **par défaut**. Le serveur transmet l'URL, la clé et le modèle au worker
au moment de la requête.

## Amorçage par variables d'environnement

Les variables `AI_BASE_URL`, `AI_API_KEY` et `AI_MODEL` ne servent plus qu'à
créer un point de terminaison initial au premier démarrage. Une fois le point de terminaison créé depuis
l'interface, la configuration en base est la source de vérité.

## Sécurité

- Les clés API sont stockées chiffrées avec la `MASTER_KEY`.
- Les points de terminaison ne sont jamais renvoyés avec leur clé API.
- La gestion des points de terminaison est réservée aux administrateurs OIDC lorsque
  l'authentification est active.
- Utilisez un point de terminaison interne ou un proxy inverse TLS pour éviter de transmettre
  les clés en clair sur le réseau.
- `ssh_exec` exécute des commandes arbitraires avec l'utilisateur SSH de l'hôte cible.
  L'approbation affiche la commande exacte : la relire avant d'approuver. La clé
  privée SSH reste dans l'enveloppe de l'agent ; elle n'est jamais envoyée au
  modèle.
