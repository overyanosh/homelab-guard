# Spécification des Labels `guard.*`

| Label | Valeurs / Format | Défaut | Description |
| :--- | :--- | :--- | :--- |
| `guard.enable` | `true` \| `false` | `false` | Active la prise en charge par Homelab Guard. |
| `guard.critical` | `true` \| `false` | `false` | Service critique : confirmation explicite obligatoire avant toute action destructive, jamais de mise à jour automatique. |
| `guard.group` | Chaîne | `default` | Regroupe les services dans l'interface. |
| `guard.update.mode` | `manual` \| `notify` \| `auto` | `notify` | Politique de mise à jour. |
| `guard.update.schedule` | Cron | `0 3 * * *` | Fenêtre temporelle autorisée. |
| `guard.test.strategy` | `healthcheck` \| `http` \| `tcp` \| `exec` | `healthcheck` | Stratégie de validation sandbox. |
| `guard.test.endpoint` | URL ou `host:port` | — | Cible HTTP (2xx) ou TCP. |
| `guard.test.cmd` | Commande shell | — | Commande exécutée dans le sandbox (`exec`). |
| `guard.test.timeout` | Durée (`60s`) | `60s` | Timeout maximum du test. |
| `guard.ai.context` | Texte libre | — | Contexte métier transmis à l'agent IA. |
| `guard.backup.pre-update` | `true` \| `false` | `false` | Déclenche un snapshot Proxmox avant mise à jour. |

## `guard.critical` — protéger les services vitaux

Certains services ont un rayon d'impact qui dépasse leur propre conteneur : un
résolveur DNS (AdGuard/Pi-hole), un reverse proxy, un fournisseur d'identité…
Les arrêter coupe potentiellement **toute** l'infrastructure. Le label
`guard.critical` les déclare comme tels :

```yaml
services:
  adguard:
    image: adguard/adguardhome:v0.107.77
    labels:
      guard.enable: "true"
      guard.critical: "true"
```

### Comportement de Homelab Guard

| Opération | Service normal | Service `guard.critical=true` |
| :--- | :--- | :--- |
| Démarrer / reprendre | direct | direct |
| Arrêter / suspendre / redémarrer | confirmation simple | **double confirmation** (UI) + en-tête `X-Guard-Critical-Confirm: true` exigé côté API |
| Supprimer le conteneur | confirmation simple | **saisie du nom exact** + confirmation API |
| Test & Update | direct | **confirmation renforcée** + confirmation API |
| Appliquer un compose / redéployer une stack | confirmation simple | **confirmation renforcée** ; l'API renvoie `409` avec la liste des services critiques |
| Mise à jour automatique (fleet reconcile, cron, mode `auto`) | autorisée | **toujours bloquée** (`critical-hold`) |

Le garde-fou est appliqué **côté serveur et côté agent**, pas seulement dans
l'interface : un appel direct à l'API sans l'en-tête de confirmation est refusé
(`409`, ou erreur explicite pour un agent distant). Les stacks protègent aussi
les conteneurs critiques déployés hors Homelab Guard, via le label compose natif
`com.docker.compose.project`.

> Un service critique peut rester `guard.enable=false` : le label protège alors
> les actions manuelles sans l'inclure dans le cycle de mise à jour.

