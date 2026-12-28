# Politique de documentation

Ce document définit les conventions communes à toute la documentation de
Homelab Guard : langue, types de documents, chemins, domaines, versions, liens et
résumés de version. Il s'adresse autant aux mainteneurs qu'aux contributeurs.

## 1. Trois niveaux de documentation

| Niveau | But | Exemples |
|---|---|---|
| **Documentation produit** | Décrire le comportement de Guard, indépendamment d'une installation. | `README.md`, `docs/INSTALLATION.md`, `docs/SECURITY.md`, `docs/ARCHITECTURE.md`, `docs/LABELS.md` |
| **Guide de déploiement de référence** | Montrer une installation complète et reproductible, avec des valeurs d'exemple. | `docs/CLOUDFLARE.md`, `docs/TAILSCALE.md`, `docs/INSTALLATION.md` |
| **Notes d'instance** | Consigner les valeurs et choix d'une installation particulière (la nôtre ou celle d'un utilisateur). | `docs/INSTANCE-NOTES.md` |

> **Règle.** Un document produit ne doit jamais laisser croire qu'une
> architecture réseau, un domaine ou un chemin de fichiers particulier est
> obligatoire. Les valeurs propres à une installation vont dans
> `docs/INSTANCE-NOTES.md` ou dans une section explicitement intitulée
> « Exemple de déploiement de référence ».

## 2. Langue de référence

La **langue de référence est le français** pour toute la documentation
utilisateur :

- `README.md` ;
- `docs/*.md` et `docs/adr/*.md` ;
- les pages d'aide intégrées à l'interface.

Les éléments suivants restent en anglais, pour rester accessibles aux
contributeurs et cohérents avec l'écosystème :

- code source, commentaires de code, noms d'identifiants et messages de log ;
- messages de commit et titres de pull requests ;
- noms de produits, commandes, champs d'API, variables d'environnement et
  termes techniques sans traduction établie.

Les documents communautaires (`CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`,
`GOVERNANCE.md`, `MAINTAINERS.md`, `SUPPORT.md`) suivent la même langue que la
documentation utilisateur : le **français**.

### Traductions

Les traductions sont organisées dans `docs/i18n/<langue>/` en miroir de
l'arborescence française :

```text
docs/
├── INSTALLATION.md
├── SECURITY.md
└── i18n/
    └── en/
        ├── INSTALLATION.md
        └── SECURITY.md
```

Une traduction doit :

1. être reliée depuis la page française et depuis la page traduite ;
2. conserver les liens relatifs vers le code et les autres documents ;
3. être mise à jour lors d'un changement de comportement, pas seulement lors
   d'une relecture ;
4. indiquer la version ou la date de la source traduite.

| Langue | Statut | Emplacement |
|---|---|---|
| **Français** | Référence | `README.md`, `docs/` |
| **Anglais** | Prévu, non publié | `docs/i18n/en/` (à créer) |

Détails et procédure : [`i18n/README.md`](i18n/README.md).

> Tant que la traduction anglaise n'est pas publiée, `README.md` reste la
> référence française et les liens vers une version anglaise sont marqués
> « à venir ».

## 3. Chemins, domaines et valeurs d'exemple

Pour éviter les chemins propres à un NAS ou à une machine, la documentation
produit utilise des variables explicites :

| Variable | Usage | Exemple générique |
|---|---|---|
| `GUARD_DATA_DIR` | Répertoire de données de Guard (bind mount) | `./data` |
| `DOCKER_DATA_DIR` | Répertoire des composes, appdata et données Docker | `/srv/docker` |
| `BACKUP_DIR` | Répertoire des sauvegardes | `/srv/backups` |
| `MEDIA_DIR` | Répertoire des médias, si utilisé | `/srv/media` |
| `GUARD_PUBLIC_URL` | URL publique de Guard | `https://guard.example.com` |
| `GUARD_BIND_ADDR` | Adresse d'écoute du port Compose (défaut `127.0.0.1`) | `127.0.0.1` |
| `GUARD_CONTACT_EMAIL` | Contact affiché dans les pages légales | `contact@example.com` |
| `GUARD_RATE_LIMIT` | `off` désactive la limitation de débit en mémoire | `off` |
| `GUARD_EVENT_RETENTION_DAYS` | Rétention du journal d’événements (`0` = illimitée) | `30` |
| `EXAMPLE_DOMAIN` | Domaine d'exemple | `example.com` |
| `LAN_SUBNET` | Sous-réseau d'exemple (RFC 5737) | `192.0.2.0/24` |
| `GUARD_NODE` | Hôte principal | `node-a` |
| `SECONDARY_NODE` | Hôte secondaire | `node-b` |

Règles :

- utiliser `example.com`, `*.example.com` et les plages `192.0.2.0/24`,
  `198.51.100.0/24`, `203.0.113.0/24` (RFC 5737) dans les exemples ;
- ne jamais mettre un domaine réel, une IP publique ou un chemin personnel dans
  un document produit ;
- dans un bloc shell, exporter les variables en tête de section ou utiliser des
  placeholders `<...>` ;
- les valeurs réelles de l'installation de référence sont centralisées dans
  [`INSTANCE-NOTES.md`](INSTANCE-NOTES.md).

## 4. Versions et dates

- La **version courante** est indiquée dans `README.md`, `COMPATIBILITY.md` et
  `ARCHITECTURE.md`.
- Les versions historiques ne doivent apparaître que dans `CHANGES.md`,
  `RELEASES.md` et les sections « Historique » des ADR.
- À chaque release :
  1. mettre à jour la version de référence dans `README.md`,
     `COMPATIBILITY.md` et `ARCHITECTURE.md` ;
  2. ajouter l'entrée technique dans `CHANGES.md` ;
  3. ajouter le résumé utilisateur dans [`RELEASES.md`](RELEASES.md) ;
  4. vérifier que les mentions `≥ x.y.z` restent exactes.
- Ne pas recopier une version historique dans un guide d'installation sans
  préciser qu'il s'agit d'un exemple.

## 5. Références croisées et liens

- Préférer un lien relatif à un chemin absolu ou à une URL GitHub.
- Vérifier les liens avant chaque commit de documentation :

  ```bash
  python3 scripts/check-docs-links.py
  ```

- Le contrôle vérifie l'existence des fichiers, les ancres internes et les liens
  des blocs Markdown.
- La CI exécute le même contrôle sur `main` et sur les demandes de tirage
  (`.github/workflows/docs.yml`).
- Un lien cassé est une erreur de documentation, pas un détail cosmétique.

## 6. Changelog et résumés utilisateur

`CHANGES.md` reste le journal **technique** : cause, correctif, fichiers,
comportement. Il est destiné aux mainteneurs.

[`RELEASES.md`](RELEASES.md) contient un **résumé utilisateur** par version :
ce qui change concrètement pour une personne qui exploite Guard. Une entrée de
version est considérée complète lorsque les deux existent :

1. le détail technique dans `CHANGES.md` ;
2. le résumé lisible dans `RELEASES.md`.

Le résumé utilisateur répond à trois questions : qu'est-ce qui change, qui est
concerné, faut-il agir (migration, redémarrage, sauvegarde).

## 7. Notes d'instance

[`INSTANCE-NOTES.md`](INSTANCE-NOTES.md) ne contient que des **valeurs
d'exemple génériques** :

- domaine `example.com` et URL `https://guard.example.com` ;
- hôtes `node-a`, `node-b` et plages RFC 5737 ;
- chemins neutres comme `/srv/docker` et `/srv/backups`.

Aucune valeur réelle d'infrastructure ne doit être publiée dans ce document ni
dans un autre document du dépôt. Ces notes servent à illustrer une topologie,
mais **ne sont pas des prérequis**. Un lecteur doit pouvoir installer Guard sans
les lire.

## 8. Liste de vérification avant de publier

- [ ] La page est en français (ou une traduction est explicitement liée).
- [ ] Les chemins, domaines et adresses sont génériques ; aucune valeur réelle d’infrastructure n’est publiée.
- [ ] La version courante est exacte, ou la mention historique est justifiée.
- [ ] Les liens relatifs et les ancres sont valides (`check-docs-links.py`).
- [ ] Une entrée `CHANGES.md` et un résumé `RELEASES.md` existent pour la version.
- [ ] Le document est relié depuis `README.md` ou un document parent.

## Documents liés

- [`README.md`](../README.md) — point d'entrée.
- [`INSTANCE-NOTES.md`](INSTANCE-NOTES.md) — exemple générique, sans valeur d'infrastructure réelle.
- [`RELEASES.md`](RELEASES.md) — résumés utilisateur par version.
- [`ARCHITECTURE.md`](ARCHITECTURE.md) — architecture actuelle et cible.
- [`CONTRIBUTING.md`](../CONTRIBUTING.md) — contribution au code et à la documentation.
