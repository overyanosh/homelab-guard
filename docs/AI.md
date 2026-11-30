# Agent IA Ops

L'agent IA de Guard génère des stacks `docker-compose.yml` et diagnostique les
régressions de mise à jour. Il utilise un ou plusieurs endpoints
**OpenAI-compatibles**, configurés directement dans Guard.

## Gérer les endpoints

Dans **Réglages → Agent IA & Ops** :

- ajouter plusieurs endpoints ;
- choisir un nom, une URL de base, un chemin de modèles et un modèle par défaut ;
- stocker une clé API chiffrée par endpoint ;
- récupérer la liste des modèles disponibles ;
- définir l'endpoint et le modèle par défaut ;
- activer, désactiver ou supprimer un endpoint.

La configuration est enregistrée en base et s'applique immédiatement : aucun
redémarrage du conteneur n'est nécessaire.

### Exemples d'endpoints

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
clé API de l'endpoint. La liste est mise en cache et proposée dans l'onglet IA.

## Onglet Agent IA Ops

L'onglet **Agent IA Ops** contient deux vues :

- **Console** : harnais conversationnel pour interroger et modifier Guard ;
- **Générateur Compose** : génération de `docker-compose.yml` et de labels
  `guard.*`.

Les deux vues utilisent l'endpoint et le modèle sélectionnés.

### Console Guard

La console est réservée aux administrateurs OIDC. Elle peut appeler des outils
pour :

- lire un résumé de l'infrastructure ;
- lister les nœuds et conteneurs ;
- démarrer, arrêter, redémarrer, suspendre ou reprendre un conteneur ;
- lister les clusters Proxmox ;
- lister et modifier les profils WARP (include/exclude, fallback DNS) ;
- lister et gérer les appareils Tailscale (routes, autorisation, expiration) ;
- lister les hôtes SSH ;
- lister, créer, modifier, supprimer et définir les endpoints IA.

Les **outils d'écriture ne sont jamais exécutés directement** : Guard affiche
une carte d'approbation avec le résumé de l'action et les arguments masqués. Il
faut cliquer sur **Approuver** ou **Refuser**.

Les secrets (`api_key`, `token`, `password`, `secret`) sont masqués dans la
carte d'approbation.

## Diagnostic de régression

Le diagnostic automatique après un Test & Update utilise l'endpoint et le
modèle **par défaut**. Le backend transmet l'URL, la clé et le modèle au worker
au moment de la requête.

## Bootstrap par variables d'environnement

Les variables `AI_BASE_URL`, `AI_API_KEY` et `AI_MODEL` ne servent plus qu'à
créer un endpoint initial au premier démarrage. Une fois l'endpoint créé depuis
l'interface, la configuration en base est la source de vérité.

## Sécurité

- Les clés API sont stockées chiffrées avec la `MASTER_KEY`.
- Les endpoints ne sont jamais renvoyés avec leur clé API.
- La gestion des endpoints est réservée aux administrateurs OIDC lorsque
  l'authentification est active.
- Utilisez un endpoint interne ou un reverse proxy TLS pour éviter de transmettre
  les clés en clair sur le réseau.
