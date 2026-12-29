# Cloudflare Tunnel, NPM et WARP

> **Portée.** Guide produit. Les adresses `192.0.2.x`, le domaine `example.com`
> et le sous-réseau `192.0.2.0/24` sont des exemples RFC 5737. Les valeurs de
> l’installation de référence sont dans [`INSTANCE-NOTES.md`](INSTANCE-NOTES.md).
> Voir aussi [`DOCUMENTATION.md`](DOCUMENTATION.md).

L'onglet **Cloudflare** de Guard pilote le tunnel et les publications Nginx
Proxy Manager (NPM). Les **connexions** Cloudflare/NPM et les **profils WARP**
sont dans **Réglages → Cloudflare & WARP** (icône engrenage).

## Variables d’exemple

```bash
export NPM_URL=http://192.0.2.10:81
export ADGUARD_URL=http://192.0.2.10:3000
export EXAMPLE_DOMAIN=example.com
export LAN_SUBNET=192.0.2.0/24
```

## Prérequis

- Un tunnel Cloudflare **géré à distance** (token, pas de `config.yml` local).
- L'API NPM accessible depuis Guard (ex. `$NPM_URL`).
- Un jeton API Cloudflare avec :
  - **Cloudflare Tunnel : Edit** (tunnel et routes réseau privé) ;
  - **Zone : Read** ;
  - **DNS : Edit** sur la zone ;
  - **Zero Trust : Write** pour modifier les profils WARP.
- Un utilisateur NPM dédié (admin) pour l'API.

Les secrets sont stockés chiffrés dans la base Guard avec la `MASTER_KEY`. Ils
peuvent aussi être fournis au premier démarrage via les variables
`CLOUDFLARE_*` et `NPM_*`, puis enregistrés depuis l'interface.

## Publications NPM → tunnel

Dans NPM, créez le proxy host comme d'habitude. Dans Guard, ouvrez
**Cloudflare → Publications NPM → tunnel** :

- Guard vérifie le CNAME `service.example.com` → `<tunnel-id>.cfargotunnel.com`
  (proxifié) ;
- Guard ajoute la règle ingress `service.example.com` → `https://nginx-proxy-manager`
  avec `noTLSVerify` et `originServerName` ;
- les règles existantes, le catch-all `http_status:404` et `warp-routing` sont
  conservés ;
- **Publier** crée/met à jour le CNAME et la règle tunnel ;
- **Dépublier** retire la règle tunnel et le CNAME qui pointe vers ce tunnel.

> Les proxy hosts protégés par une liste d’accès NPM (par exemple « Local Only »)
> restent réservés au LAN et à WARP. Guard refuse de les publier publiquement.
> Retirez la liste d’accès dans NPM si le service doit être exposé sur Internet.

## Créer un service depuis Guard

Le bouton **Nouveau service** de la page de publication crée directement le
proxy host NPM :

- nom du service → `service.example.com` ;
- hôte cible (conteneur ou IP) et port ;
- HTTP/HTTPS, websockets ;
- mode **Public** ou **Local Only (WARP/LAN)** ;
- publication immédiate dans le tunnel pour un service public.

Le certificat joker de la zone est sélectionné automatiquement. En mode
Local Only, aucun DNS/tunnel public n'est créé ; il faut ajouter la réécriture DNS
interne dans AdGuard si nécessaire.

## Changer le mode d'accès

Dans la colonne **Accès** de la page de publication :

- **Public** : retire la liste d’accès NPM. Le bouton **Publier** crée ensuite le
  CNAME et la règle tunnel.
- **Local Only (WARP/LAN)** : applique la liste d’accès « Local Only », ajoute les
  réseaux WARP si besoin et **retire le service du tunnel public** (règle
  ingress + CNAME). Le service reste accessible via le LAN et WARP.

## DNS interne AdGuard

Guard peut pousser les réécritures DNS du **AdGuard principal** lors de la
création/publication d'un service. Le réplica est synchronisé par
AdGuardHome-sync : Guard ne modifie que le main.

- URL API : `$ADGUARD_URL` ;
- utilisateur/mot de passe AdGuard stockés chiffrés ;
- réponse des réécritures : `192.0.2.10` (adresse de NPM dans l’exemple) ;
- mode **par service**, pour reproduire une configuration de référence.

Dans **Réglages → Cloudflare & WARP**, la section **DNS interne (AdGuard main)**
permet de saisir l'URL, l'utilisateur, le mot de passe et la réponse. Le bouton
**Tester** affiche le nombre de réécritures.

Sur la page de publication, une colonne **DNS interne** affiche `ok`,
`manquant`, `désactivé`, `différent` ou `non configuré` :

- **Créer** ajoute `service.example.com → 192.0.2.10` ;
- **Activer** réactive une réécriture existante désactivée ;
- **Désactiver** conserve la réécriture mais la passe en `enabled: false` ;
- **Remplacer** remplace une réponse différente après confirmation.

Le formulaire **Nouveau service** propose **Créer la réécriture DNS interne
AdGuard**, coché par défaut. Le passage en **Local Only** garantit la réécriture ;
la publication publique l'ajoute aussi par défaut, ce qui permet aux clients
internes de joindre NPM directement.

## Reverse proxy NPM pour Guard

Le proxy host NPM `guard.example.com` doit pointer vers `http://homelab-guard:9015`
et activer les **WebSockets** avec un timeout long pour les sessions SSH
interactives. Guard doit être attaché au réseau Docker `proxy` de NPM, sans
publication du port `9015` sur l'hôte.

Depuis 0.9.79, Guard borne lui-même les corps de requête (jusqu'à 8 Mio pour
l'import/export). Le proxy doit donc autoriser au moins cette taille et laisser
passer les en-têtes d'origine :

```nginx
client_max_body_size 10m;
proxy_connect_timeout 60s;
proxy_read_timeout 3600s;
proxy_send_timeout 3600s;
proxy_set_header Host $host;
proxy_set_header X-Forwarded-Host $host;
proxy_set_header X-Forwarded-Proto $scheme;
```

Sans `client_max_body_size`, nginx refuse à 1 Mio les composes un peu gros.
Conserver `X-Forwarded-Proto` correct : Guard s'en sert pour marquer les cookies
`Secure` et émettre HSTS. Le proxy doit également **écraser**
`X-Forwarded-For` (ou transmettre une chaîne de confiance) pour que la
limitation de débit par IP ne soit pas contournable.

Les agents utilisent l'URL publique `https://guard.example.com` : Guard la convertit
en `wss://guard.example.com`, et NPM relaie vers le réseau Docker privé. Ne jamais
configurer un agent avec `http://<ip-lan>:9015`.

La validation TLS reste active par défaut ; ne pas désactiver
`InsecureSkipVerify` pour faire fonctionner NPM ou le tunnel. Utiliser un
certificat valide ou une autorité interne correctement installée.

## Agents distants et Bot Fight Mode

Un `curl` lancé depuis une IP de datacenter (Azure, VPS…) peut recevoir un
**403 Cloudflare** lors de l'installation d'un agent, même si
`/install/linux-agent.sh` répond 200 depuis le LAN. Dans les événements
Cloudflare, la requête apparaît alors en `managed_challenge` avec la source
`botFight` et `ruleId: bot_fight_mode`.

Bot Fight Mode ne peut **pas** être contourné par une règle WAF `Skip`, une Page
Rule ou une expression de chemin : il s'exécute hors du Ruleset Engine. Les
options sont :

1. **Règle IP Access « Allow »** pour l'IP publique de l'agent
   (Cloudflare → Security → WAF → Tools → IP Access Rules). C'est la méthode
   ciblée ; l'IP doit être stable.
2. Désactiver Bot Fight Mode pour la zone si les agents viennent d'IP variables.
3. Passer à Super Bot Fight Mode (offre payante), qui accepte les règles WAF
   `Skip`.

La règle géographique « France uniquement » bloque aussi les agents hors
France ; une règle IP Access `Allow` pour l'IP de l'agent couvre ce cas.

Vérification :

```bash
# depuis l'hôte de l'agent
curl -sS -o /dev/null -w '%{http_code}\n' \
  https://guard.example.com/install/linux-agent.sh
# puis suivre le WebSocket
journalctl -u homelab-guard-agent -f
```

L'agent doit se connecter à `wss://<url-publique>/ws/agent` et apparaître dans
**Agents** avec sa version.

## Liste d'accès NPM et WARP

Pour que les clients WARP accèdent aux services internes via le tunnel, NPM doit
autoriser les réseaux Docker utilisés par `cloudflared` et le proxy :

- le **CIDR du réseau Docker `cloudflared`** ;
- le **CIDR du réseau Docker `proxy`**.

Guard inspecte les réseaux Docker et affiche une alerte si la liste d’accès NPM ne
les autorise pas. Le bouton **Autoriser WARP** ajoute les CIDR manquants.

Sans cela, NPM renvoie **403 Forbidden** aux requêtes venant de WARP, alors que
les services publics fonctionnent.

## Profils WARP Zéro confiance

Guard liste les profils WARP (par défaut et personnalisés) et affiche :

- la précédence : **le plus petit nombre gagne** ;
- les profils activés et leurs `match` ;
- les réseaux inclus/exclus ;
- les DNS de secours.

Le profil effectif est le profil activé de plus faible précédence. Guard
signale les profils qui se chevauchent.

### SSO WARP

Dans **Réglages → Cloudflare & WARP**, Guard affiche l’état du SSO WARP :

- fournisseur Cloudflare Access utilisé (Authentik, type OIDC) ;
- URL de connexion WARP ;
- redirection directe vers l’IdP ;
- durée de session ;
- IdP du compte ;
- activation éventuelle de **WARP auth Access**.

La **Warp Login App** Cloudflare Access est forcée sur Authentik avec
`auto_redirect_to_identity: true`. Le profil WARP actif accepte les emails
`@example.com` en plus du compte historique, afin que le changement d’identité ne
désactive pas le tunnel sélectif ni le DNS de secours.

> Le client WARP doit être reconnecté pour utiliser Authentik. L’utilisateur
> Authentik doit être autorisé par les politiques de la Warp Login App.

### Tunnel sélectif

- **Include** : seuls les réseaux listés passent par WARP (mode LAN-only).
- **Exclude** : tout passe par WARP sauf les réseaux listés.
- Remplissez **include ou exclude**, pas les deux.
- Pour un accès LAN + Internet via le tunnel, utilisez `include` avec
  `192.0.2.0/24` (et les autres CIDR privés utiles).
- Pour un plein tunnel, utilisez `exclude` avec les plages que vous ne voulez
  pas router (attention à ne pas exclure `192.0.2.0/24`).

> Cloudflare applique les listes **include/exclude** de façon asynchrone. Guard
garde les valeurs enregistrées dans le formulaire ; un rafraîchissement
immédiat peut encore afficher l’ancienne liste pendant quelques secondes.

### DNS de secours

WARP ne permet pas de remplacer **tout** le DNS par un serveur unique via Local
Repli de domaine (Domain Fallback). Il faut lister les suffixes :

```text
example.com=192.0.2.20
```

Ainsi, tous les noms `*.example.com` sont résolus par AdGuard, qu'ils soient
internes ou publiés. Les autres domaines utilisent le DNS Cloudflare.

### TLS et sites internes

Gateway a la **déchiffrement TLS** activé (`tls_decrypt`). Sans exception, WARP
présente aux navigateurs le certificat Cloudflare Gateway à la place du
certificat Let's Encrypt de NPM, ce qui provoque une erreur `unknown issuer`
dans Firefox si le certificat racine Cloudflare n'est pas installé dans son
magasin.

Une règle HTTP **Do Not Inspect** contourne la déchiffrement pour le domaine
interne :

```json
{
  "name": "Do Not Inspect example.com",
  "action": "off",
  "filters": ["http"],
  "traffic": "any(http.conn.domains[*] in {\"example.com\"})"
}
```

La règle DNS `Local DNS on CZT connexions` utilise également
`192.0.2.20` comme serveur de résolution pour `example.com`.

> Le client WARP doit être reconnecté pour appliquer un profil. Sur Android,
> désactivez **DNS privé** (ou mettez-le sur Automatique) et évitez le DNS-over-
> HTTPS de Firefox, qui contournent le DNS de WARP.

## Limitations actuelles

- Pas de gestion Cloudflare Access.
- Pas de haute disponibilité du connecteur.
- Pas de création de proxy hosts NPM depuis Guard : les services sont déclarés
  dans NPM, puis publiés par Guard.
- `Local Domain Fallback` (repli de domaine local) ne gère pas un joker global ; ajoutez chaque
  suffixe interne nécessaire.
