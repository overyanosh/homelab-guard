# Proxmox VE via agent (WSS sortant)

Dans Homelab Guard, un cluster Proxmox est toujours joint **par un agent**.
L'agent Linux natif installé sur le nœud reçoit la capacité **Proxmox**,
initie une connexion WebSocket sortante vers Guard, puis exécute les appels à
l'API Proxmox depuis son réseau local. Aucun port entrant n'est requis ni côté
Guard ni côté Proxmox. L'agent reste visible dans la page **Agents** ; l'onglet
Proxmox VE conserve la configuration de l'endpoint et du token.

```
Guard (hôte local / datacenter)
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
- vérification SHA-256 (voir
  [Vérification de la provenance](#vérification-de-la-provenance)) ;
- utilisateur système `homelab-guard` ;
- fichier d'environnement `/etc/homelab-guard/agent.env` ;
- unité `homelab-guard-agent.service`.

Aucun exécution de conteneur n'est nécessaire.

Le même binaire peut aussi être installé avec l'installateur Linux natif
(`install-linux-agent.sh`) en ajoutant les options `--proxmox-url`,
`--proxmox-token-id` et `--proxmox-token-secret`. L'installateur Proxmox dédié
reste supporté pour les installations existantes.

## Modèle de sécurité

- **Le secret Proxmox n'est jamais transmis à Guard.** Il est saisi dans le
  navigateur et intégré directement à la commande d'installation ; Guard ne le
  reçoit ni ne le stocke. Dans la méthode rapide, il est ensuite présent dans la
  commande (historique, `ps`) jusqu'à son exécution ; la méthode recommandée le
  lit silencieusement et ne le met jamais dans `argv`.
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
(`kind=proxmox`) et affiche **une seule fois** une commande d'installation.

### Méthode rapide — pratique, mais à éviter en production exposée

> [!WARNING]
> **`curl | sh` exécute en root du code servi par Guard.**
>
> - Le jeton d'enrôlement et le Token Secret Proxmox sont passés **en
>   arguments** : ils peuvent apparaître dans l'historique du shell, dans `ps`
>   et dans les journaux de session.
> - Le script, le binaire et son SHA-256 sont servis par le **même** serveur
>   Guard : un Guard compromis peut fournir un binaire malveillant et une
>   empreinte correspondante.
>
> Pour un nœud exposé ou un contexte de production, utiliser la section
> **Méthode recommandée** ci-dessous.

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

### Si vous utilisez quand même la méthode rapide

- Téléchargez le script dans un fichier et inspectez-le avant de l'exécuter :

  ```sh
  curl -fsSL 'https://guard.example.com/install/proxmox-agent.sh' -o /root/proxmox-agent.sh
  less /root/proxmox-agent.sh
  ```

- Désactivez l'historique avant de coller la commande : `set +o history`.
- Comparez si possible le script avec la version du dépôt au même tag.
- En cas de doute, recréez la connexion Proxmox et le jeton Proxmox après
  l'installation, puis réinstallez avec les nouveaux secrets.

Ces précautions réduisent l'exposition, mais **ne suppriment pas** le secret de
`argv` pendant l'exécution. Utilisez la méthode suivante pour l'éviter.

### Méthode recommandée : binaire vérifié et secrets hors argv

Cette méthode n'utilise pas `curl | sh` et ne met **aucun secret dans les
arguments de commande**. Elle télécharge le binaire, le vérifie, puis écrit
`/etc/homelab-guard/agent.env` avec des valeurs lues silencieusement.

> [!NOTE]
> Le SHA-256 est servi par le même Guard que le binaire : il protège contre une
> altération réseau ou un téléchargement partiel, **pas** contre un Guard
> compromis. Si vous disposez d'une empreinte obtenue par un canal indépendant
> (publication signée, compilation locale), utilisez-la à la place.

Exécuter dans un shell **root** sur le nœud Proxmox :

```bash
set -eu
set +o history

BASE='https://guard.example.com'
PVE_URL='https://pve.local:8006'
PVE_TOKEN_ID='user@pve!guard'
PVE_INSECURE_TLS='false'

case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) echo "architecture non supportée"; exit 1 ;;
esac

TMP="$(mktemp -d)"
curl -fsSL "$BASE/install/agent/$ARCH" -o "$TMP/homelab-guard-agent"
curl -fsSL "$BASE/install/agent/$ARCH/sha256" -o "$TMP/agent.sha256"

EXPECTED="$(awk 'NR==1 {print $1}' "$TMP/agent.sha256")"
# Optionnel : empreinte obtenue hors Guard (publication signée, compilation locale)
EXPECTED_OVERRIDE=''
if [ -n "$EXPECTED_OVERRIDE" ]; then
  EXPECTED="$EXPECTED_OVERRIDE"
fi
ACTUAL="$(sha256sum "$TMP/homelab-guard-agent" | awk '{print $1}')"
[ -n "$EXPECTED" ] && [ "$EXPECTED" = "$ACTUAL" ] || {
  echo "SHA-256 invalide"; exit 1
}

getent group homelab-guard >/dev/null || groupadd --system homelab-guard
id homelab-guard >/dev/null 2>&1 || \
  useradd --system --gid homelab-guard --no-create-home --shell /usr/sbin/nologin homelab-guard

install -m 0755 "$TMP/homelab-guard-agent" /usr/local/bin/homelab-guard-agent
install -d -m 0750 -o root -g homelab-guard /etc/homelab-guard

read -r -s -p "Jeton d'enrôlement Guard : " ENROLL_TOKEN; echo
read -r -s -p "Token Secret Proxmox : " PVE_SECRET; echo

umask 027
{
  printf 'GUARD_SERVER_URL="%s"\n' "$BASE"
  printf 'GUARD_ENROLL_TOKEN="%s"\n' "$ENROLL_TOKEN"
  printf 'GUARD_PROXMOX_URL="%s"\n' "$PVE_URL"
  printf 'GUARD_PROXMOX_TOKEN_ID="%s"\n' "$PVE_TOKEN_ID"
  printf 'GUARD_PROXMOX_TOKEN_SECRET="%s"\n' "$PVE_SECRET"
  printf 'GUARD_PROXMOX_INSECURE_TLS="%s"\n' "$PVE_INSECURE_TLS"
} > /etc/homelab-guard/agent.env
chown root:homelab-guard /etc/homelab-guard/agent.env
chmod 0640 /etc/homelab-guard/agent.env
unset ENROLL_TOKEN PVE_SECRET

cat > /etc/systemd/system/homelab-guard-agent.service <<'UNIT'
[Unit]
Description=Homelab Guard Proxmox agent
Documentation=https://github.com/overyanosh/homelab-guard
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=homelab-guard
Group=homelab-guard
EnvironmentFile=/etc/homelab-guard/agent.env
ExecStart=/usr/local/bin/homelab-guard-agent
Restart=always
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true
ProtectHome=true
ProtectSystem=strict
ProtectKernelTunables=true
ProtectControlGroups=true
RestrictSUIDSGID=true

[Install]
WantedBy=multi-user.target
UNIT
chmod 0644 /etc/systemd/system/homelab-guard-agent.service

systemctl daemon-reload
systemctl enable --now homelab-guard-agent
systemctl status --no-pager homelab-guard-agent || true

rm -rf "$TMP"
set -o history
```

Notes :

- Les jetons Guard (`hlg_...`) et Proxmox (UUID) ne contiennent normalement ni
  espace ni guillemet. Si vos valeurs contiennent des caractères spéciaux,
  échappez-les avant de les écrire dans `agent.env`.
- Le bloc systemd est identique à celui de l'installateur ; si le script évolue,
  le script fait foi.
- Pour une assurance maximale, remplacez le téléchargement par un binaire
  construit depuis un tag/commit vérifié du dépôt et comparez son SHA-256 à une
  valeur publiée hors Guard.

### Vérification de la provenance

Le SHA-256 téléchargé depuis Guard est une vérification d'**intégrité**, pas une
preuve d'**origine** : un Guard compromis peut servir le binaire et son empreinte.
Pour un niveau de garantie supérieur :

- comparer l'empreinte à une valeur obtenue par un canal indépendant ;
- construire le binaire depuis un tag/commit vérifié du dépôt ;
- à terme, publier des **signatures détachées** (cosign, minisign ou GPG) et des
  **attestations de provenance** (SLSA), puis faire vérifier la signature par
  l'installateur.

En attendant, l'installation de l'agent fait confiance au serveur Guard : il doit
être protégé (OIDC, réseau restreint, mises à jour). Voir le
[README — Mode sans OIDC](../README.md) et [`SECURITY.md`](SECURITY.md).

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
fois par minute seulement, ce qui évite l'interrogation périodique toutes les 5 secondes et
réduit la charge sur le WSS de l'agent et l'API Proxmox.

## Fiabilité des appels

- L'agent sérialise toutes ses écritures WebSocket : heartbeats, réponses et
  commandes concurrentes ne peuvent plus s'entrelacer.
- Le client HTTP Proxmox de l'agent est partagé et réutilise les connexions
  (keep-alive), ce qui évite une poignée de main TLS à chaque requête.
- Guard transmet un timeout par requête à l'agent : 20 s maximum pour les
  ressources, 6 s pour les détails invité. Une API Proxmox lente renvoie donc
  une erreur explicite avant le timeout global de Guard.

> Ces améliorations sont dans le binaire agent servi par Guard.
> Réexécutez la commande d'installation sur le nœud Proxmox pour mettre à jour
> le service.

## Test et exploitation

- Le bouton **Tester** interroge `GET /api2/json/cluster/resources?type=node`
  via l'agent et affiche le nombre de nœuds Proxmox joignables.
- Si l'agent est hors ligne, les appels Proxmox échouent avec une erreur
  explicite ; les autres nœuds et clusters ne sont pas affectés.
- Journaux de l'agent : `journalctl -u homelab-guard-agent -f`.
- Redémarrer : `systemctl restart homelab-guard-agent`.
- Supprimer la connexion dans Guard supprime l'agent côté Guard. Pour retirer
  complètement le service du nœud Proxmox, exécutez en root :

```sh
systemctl disable --now homelab-guard-agent
rm -f /etc/systemd/system/homelab-guard-agent.service
rm -f /usr/local/bin/homelab-guard-agent
rm -f /etc/homelab-guard/agent.env
rmdir /etc/homelab-guard 2>/dev/null || true
systemctl daemon-reload
```

> Le script propose aussi `--uninstall` ; téléchargez-le et inspectez-le avant
> de l'exécuter (voir la section « Méthode rapide »).

## Mettre à jour le binaire de l'agent

L'installateur peut mettre à jour uniquement le binaire en conservant la
configuration existante dans `/etc/homelab-guard/agent.env`.

> Même précaution que pour l'installation : téléchargez le script, inspectez-le,
> puis exécutez-le localement. Évitez `curl | sh`.

```sh
curl -fsSL 'https://guard.example.com/install/proxmox-agent.sh' -o /root/proxmox-agent.sh
less /root/proxmox-agent.sh
sh /root/proxmox-agent.sh --upgrade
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

- Agent à jour requis (version alignée sur le serveur).
- Les clusters créés avant l'introduction de l'agent Proxmox avec `node_id=0`
  (accès direct) ne sont plus utilisables : les recréer depuis **Réglages → Proxmox VE**.
