# Proxmox VE via agent (WSS sortant)

Par défaut, Homelab Guard se connecte **directement** à l’API Proxmox
(`https://pve:8006`). Si Proxmox est sur un site distant sans port entrant, le
cluster peut être joint **via un agent** : c’est l’agent qui exécute la requête
HTTP, à travers son WebSocket sortant déjà établi.

## Architecture

```
Guard (NAS / datacenter)
   │  WSS établi par l'agent (aucun port entrant)
   ▼
Agent (site distant)
   │  HTTPS local
   ▼
API Proxmox (8006)
```

L’agent n’a pas besoin d’être exposé : il initie toujours la connexion vers
Guard, comme pour Docker. Seul l’agent doit pouvoir joindre l’API Proxmox.

## Configuration

Dans **Réglages → Proxmox VE** :

1. renseigner nom, endpoint, Token ID et Token Secret ;
2. choisir **Accès** :
   - **Direct depuis Guard** : comportement historique ;
   - **Via agent X** : Guard envoie les requêtes à cet agent ;
3. « Tester & enregistrer » exécute le test via le chemin choisi.

L’agent doit être en ligne et en version **≥ 0.9.51**. Le tableau des connexions
affiche le mode d’accès utilisé.

## Sécurité

- Le jeton Proxmox est **envoyé à chaque requête** dans le WSS et n’est **jamais
  stocké par l’agent** (mode sans état).
- Le WSS est chiffré lorsque l’agent utilise `https://`/`wss://` ; pour un site
  distant, utilisez TLS.
- L’agent refuse :
  - les schémas autres que `http`/`https` ;
  - les URL avec identifiants, fragment ou partie opaque ;
  - les chemins hors `/api2/json/` ;
  - les méthodes autres que GET/POST/PUT/DELETE.
- Limites : timeout 20 s, réponse maximale 16 Mio.
- La configuration des clusters reste réservée aux administrateurs OIDC.

## Limites

- Si l’agent est hors ligne, le cluster « via agent » est indisponible.
- L’agent voit le jeton Proxmox en mémoire pendant la requête ; il a déjà un
  accès privilégié au socket Docker, le niveau de confiance est donc équivalent.
- Le proxy est volontairement limité à l’API Proxmox (`/api2/json/`) et ne peut
  pas servir de proxy HTTP générique.
