# Proxmox VE via agent (WSS sortant)

Dans Homelab Guard, un cluster Proxmox est toujours joint **par un agent**.
L'agent initie une connexion WebSocket sortante vers Guard, puis exécute les
appels à l'API Proxmox depuis son réseau local. Aucun port entrant n'est requis
ni côté Guard ni côté Proxmox.

```
Guard (NAS / datacenter)
   ▲  WSS établi par l'agent (aucun port entrant)
   │
Agent (site distant)
   │  HTTPS local
   ▼
API Proxmox (8006)
```

## Modèle de sécurité

- **Le secret Proxmox n'est jamais transmis à Guard.** Il est saisi dans le
  navigateur et intégré directement à la commande de déploiement ; Guard ne le
  reçoit ni ne le stocke.
- Guard envoie à l'agent la méthode, le chemin, les en-têtes et le corps de la
  requête. L'agent **injecte lui-même** l'en-tête
  `Authorization: PVEAPIToken=<token_id>=<secret>`.
- L'agent refuse toute cible qui ne correspond pas exactement à son
  `GUARD_PROXMOX_URL` configuré (schéma, hôte, port et préfixe de chemin).
- L'agent refuse :
  - les schémas autres que `http`/`https` ;
  - les URL avec identifiants, fragment ou partie opaque ;
  - les chemins hors `/api2/json/` (y compris `..`) ;
  - les méthodes autres que GET/POST/PUT/DELETE ;
  - les redirections HTTP ;
  - les réponses de plus de 16 Mio.
- Limite de temps : 20 s par requête.
- L'agent utilise TLS pour joindre Proxmox ; `GUARD_PROXMOX_INSECURE_TLS=true`
  n'est à activer que pour un certificat auto-signé.
- Le WSS doit être chiffré (`https://`/`wss://`) hors réseau local.

## Configuration dans Guard

Dans **Réglages → Proxmox VE**, renseigner :

1. **Nom du cluster Proxmox** (ex. `pve-prod`) ;
2. **URL Proxmox** (ex. `https://pve.local:8006`) ;
3. **Token ID** et **Token Secret** créés dans Proxmox
   (`Datacenter → Permissions → API Tokens`) ;
4. **Runtime de l'agent** (Docker ou Podman) ;
5. **URL du serveur Guard** (ex. `https://guard.example.com`) ;
6. éventuellement **Ignorer la vérification TLS** pour un certificat auto-signé.

Cliquer sur **Enregistrer la connexion**. Guard crée un agent dédié
(`kind=proxmox`) et affiche **une seule fois** la commande de déploiement :

```sh
docker run -d --name homelab-guard-agent-pve-prod \
  --restart unless-stopped \
  -e GUARD_SERVER_URL='https://guard.example.com' \
  -e GUARD_ENROLL_TOKEN='hlg_...' \
  -e GUARD_PROXMOX_URL='https://pve.local:8006' \
  -e GUARD_PROXMOX_TOKEN_ID='user@pve!guard' \
  -e GUARD_PROXMOX_TOKEN_SECRET='xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx' \
  -e GUARD_PROXMOX_INSECURE_TLS=true \
  ghcr.io/overyanosh/homelab-guard-agent:0.9.51
```

Exécuter cette commande sur une machine pouvant joindre l'API Proxmox. L'agent
se connecte à Guard et apparaît en ligne dans le tableau des connexions.

> Pendant la phase de validation, la commande utilise le tag versionné
> `:0.9.51`. Après publication, elle utilisera `:latest`.

> Le jeton d'enrôlement et le Token Secret ne sont plus affichés après
> rechargement de la page. En cas de perte, supprimer la connexion et la
> recréer : un nouvel agent et un nouveau jeton seront générés.

## Test et exploitation

- Le bouton **Tester** interroge `GET /api2/json/cluster/resources?type=node`
  via l'agent et affiche le nombre de nœuds Proxmox joignables.
- Si l'agent est hors ligne, les appels Proxmox échouent avec une erreur
  explicite ; les autres nœuds et clusters ne sont pas affectés.
- Supprimer la connexion supprime aussi l'agent associé. Le conteneur de
  l'agent doit être arrêté manuellement sur le site distant.

## Variables d'environnement de l'agent

| Variable | Rôle |
|---|---|
| `GUARD_SERVER_URL` | URL de Guard (obligatoire) |
| `GUARD_ENROLL_TOKEN` | Jeton d'enrôlement (obligatoire) |
| `GUARD_PROXMOX_URL` | URL de base de l'API Proxmox (ex. `https://pve:8006`) |
| `GUARD_PROXMOX_TOKEN_ID` | Token ID Proxmox |
| `GUARD_PROXMOX_TOKEN_SECRET` | Token Secret Proxmox |
| `GUARD_PROXMOX_INSECURE_TLS` | `true` pour ignorer le certificat Proxmox |

Un même agent peut aussi servir Docker/Podman s'il a accès au socket Docker.
Inversement, un agent Docker existant ne devient **pas** un agent Proxmox : il
faut créer une connexion dans l'onglet Proxmox pour générer un agent dédié.

## Compatibilité

- Agent **≥ 0.9.51** requis.
- Les clusters créés avant 0.9.51 avec `node_id=0` (accès direct) ne sont plus
  utilisables : les recréer depuis **Réglages → Proxmox VE**.
