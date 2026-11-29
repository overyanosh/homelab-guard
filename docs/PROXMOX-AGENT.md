# Proxmox VE via agent (WSS sortant)

Dans Homelab Guard, un cluster Proxmox est toujours joint **par un agent**.
L'agent initie une connexion WebSocket sortante vers Guard, puis exécute les
appels à l'API Proxmox depuis son réseau local. Aucun port entrant n'est requis
ni côté Guard ni côté Proxmox.

```
Guard (NAS / datacenter)
   ▲  WSS établi par l'agent (aucun port entrant)
   │
Agent (nœud Proxmox)
   │  HTTPS local
   ▼
API Proxmox (8006)
```

## Aucun Docker/Podman sur Proxmox

Proxmox VE n'inclut ni Docker ni Podman. L'onglet Proxmox installe donc un
**binaire autonome** et un **service systemd** directement sur le nœud Proxmox :

- binaire statique `linux/amd64` ou `linux/arm64`, téléchargé depuis Guard ;
- vérification SHA-256 ;
- utilisateur système `homelab-guard` ;
- fichier d'environnement `/etc/homelab-guard/agent.env` ;
- unité `homelab-guard-agent.service`.

Aucun runtime de conteneur n'est nécessaire.

## Modèle de sécurité

- **Le secret Proxmox n'est jamais transmis à Guard.** Il est saisi dans le
  navigateur et intégré directement à la commande d'installation ; Guard ne le
  reçoit ni ne le stocke.
- Guard envoie à l'agent la méthode, le chemin, les en-têtes et le corps de la
  requête. L'agent **injecte lui-même** l'en-tête
  `Authorization: PVEAPIToken=<token_id>=<secret>`.
- L'agent ne contacte **que** son `GUARD_PROXMOX_URL` configuré. Guard ne
  transmet qu'un suffixe `/api2/json/...` ; il ne peut pas modifier l'hôte, le
  schéma, le port ni le préfixe de chemin.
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
4. **URL du serveur Guard** (ex. `https://guard.example.com`) ;
5. éventuellement **Ignorer la vérification TLS** pour un certificat auto-signé.

Cliquer sur **Enregistrer la connexion**. Guard crée un agent dédié
(`kind=proxmox`) et affiche **une seule fois** la commande d'installation :

```sh
curl -fsSL 'https://guard.example.com/install/proxmox-agent.sh' | sh -s -- \
  --server 'https://guard.example.com' \
  --enroll-token 'hlg_...' \
  --proxmox-url 'https://pve.local:8006' \
  --proxmox-token-id 'user@pve!guard' \
  --proxmox-token-secret 'xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx' \
  --insecure-tls
```

Exécuter cette commande **en root dans le shell du nœud Proxmox**. Le script :

1. détecte l'architecture (`x86_64`/`amd64` ou `aarch64`/`arm64`) ;
2. télécharge le binaire correspondant depuis Guard et vérifie son SHA-256 ;
3. installe `/usr/local/bin/homelab-guard-agent` ;
4. écrit `/etc/homelab-guard/agent.env` (lisible uniquement par root et
   `homelab-guard`) ;
5. installe et démarre `homelab-guard-agent.service`.

L'agent apparaît ensuite en ligne dans le tableau des connexions Guard.

> Le jeton d'enrôlement et le Token Secret ne sont plus affichés après
> rechargement de la page. En cas de perte, supprimer la connexion et la
> recréer : un nouvel agent et un nouveau jeton seront générés.

## Métriques des VM et LXC

L'onglet **Proxmox VE** affiche pour chaque VM/LXC :

- **CPU** et **RAM** sous forme de sparklines **historisées côté serveur** sur
  60 minutes, avec un échantillon toutes les 60 secondes ;
- l'**occupation du disque** (utilisé / taille allouée), complétée pour les
  VM QEMU par `get-fsinfo` de l'agent invité quand PVE ne fournit pas la taille
  utilisée ;
- les **tags Proxmox** colorés : les mots-clés constructeur utilisent leur
  couleur de marque — `nvidia` → vert **#76B900**, `amd`/`radeon` → rouge
  **#ED1C24**, `intel`/`iris`/`igfx` → bleu **#0071C5**. Les autres tags
  reçoivent une couleur déterministe de la palette Guard, proche des tags
  Proxmox ;
- les **adresses IP** remontées par l'agent invité QEMU
  (`network-get-interfaces`) ou par les interfaces LXC. Les adresses loopback et
  link-local sont filtrées ; un invité sans agent affiche « IP non reportée ».

Les IP et l'occupation disque des VM QEMU sont rafraîchies toutes les
60 secondes ; les appels au guest agent sont parallélisés (4 maximum) avec un
timeout de 6 secondes par VM pour ne pas bloquer le tableau.

Le serveur échantillonne lui-même `/cluster/resources` toutes les 60 secondes et
conserve 60 échantillons en mémoire (1 heure). Le navigateur interroge Guard une
fois par minute seulement, ce qui évite le polling toutes les 5 secondes et
réduit la charge sur le WSS de l'agent et l'API Proxmox.

## Fiabilité des appels

- L'agent sérialise toutes ses écritures WebSocket : heartbeats, réponses et
  commandes concurrentes ne peuvent plus s'entrelacer.
- Le client HTTP Proxmox de l'agent est partagé et réutilise les connexions
  (keep-alive), ce qui évite une poignée de main TLS à chaque requête.
- Guard transmet un timeout par requête à l'agent : 20 s maximum pour les
  ressources, 6 s pour les détails invité. Une API Proxmox lente renvoie donc
  une erreur explicite avant le timeout global de Guard.

> Ces améliorations sont dans le binaire agent **0.9.51** servi par Guard.
> Réexécutez la commande d'installation sur le nœud Proxmox pour mettre à jour
> le service.

## Test et exploitation

- Le bouton **Tester** interroge `GET /api2/json/cluster/resources?type=node`
  via l'agent et affiche le nombre de nœuds Proxmox joignables.
- Si l'agent est hors ligne, les appels Proxmox échouent avec une erreur
  explicite ; les autres nœuds et clusters ne sont pas affectés.
- Logs de l'agent : `journalctl -u homelab-guard-agent -f`.
- Redémarrer : `systemctl restart homelab-guard-agent`.
- Supprimer la connexion dans Guard supprime l'agent côté Guard. Pour retirer
  complètement le service du nœud Proxmox :

```sh
curl -fsSL 'https://guard.example.com/install/proxmox-agent.sh' \
  | sh -s -- --uninstall
```

## Mettre à jour le binaire de l'agent

L'installateur peut mettre à jour uniquement le binaire en conservant la
configuration existante dans `/etc/homelab-guard/agent.env` :

```sh
curl -fsSL 'https://guard.example.com/install/proxmox-agent.sh' \
  | sh -s -- --upgrade
```

Le service est redémarré automatiquement. Aucun jeton ni secret n'est à
ressaisir.

## Variables d'environnement de l'agent

| Variable | Rôle |
|---|---|
| `GUARD_SERVER_URL` | URL de Guard (obligatoire) |
| `GUARD_ENROLL_TOKEN` | Jeton d'enrôlement (obligatoire) |
| `GUARD_PROXMOX_URL` | URL de base de l'API Proxmox (ex. `https://pve:8006`) |
| `GUARD_PROXMOX_TOKEN_ID` | Token ID Proxmox |
| `GUARD_PROXMOX_TOKEN_SECRET` | Token Secret Proxmox |
| `GUARD_PROXMOX_INSECURE_TLS` | `true` pour ignorer le certificat Proxmox |

Ces variables sont écrites par l'installateur dans
`/etc/homelab-guard/agent.env`.

Un agent Docker/Podman existant ne devient **pas** un agent Proxmox : il faut
créer une connexion dans l'onglet Proxmox pour installer l'agent dédié sur le
nœud Proxmox.

## Compatibilité

- Agent **≥ 0.9.51** requis.
- Les clusters créés avant 0.9.51 avec `node_id=0` (accès direct) ne sont plus
  utilisables : les recréer depuis **Réglages → Proxmox VE**.
