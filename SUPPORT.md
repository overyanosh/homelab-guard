# Support

## Documentation

Commencez par les documents suivants :

| Sujet | Document |
|---|---|
| Installation et premier nœud | [`docs/INSTALLATION.md`](docs/INSTALLATION.md) |
| Dépannage | [`docs/TROUBLESHOOTING.md`](docs/TROUBLESHOOTING.md) |
| Compatibilité | [`docs/COMPATIBILITY.md`](docs/COMPATIBILITY.md) |
| Nœuds et agents | [`docs/NODES.md`](docs/NODES.md) |
| Protocole agent | [`docs/AGENT-PROTOCOL.md`](docs/AGENT-PROTOCOL.md) |
| Tests | [`docs/TESTING.md`](docs/TESTING.md) |
| Sauvegarde et restauration | [`docs/BACKUP-RESTORE.md`](docs/BACKUP-RESTORE.md) |

## Obtenir de l’aide

- **Bug reproductible** : ouvrez une issue avec le modèle « Rapport de bug ».
- **Proposition de fonctionnalité** : ouvrez une issue avec le modèle
  « Proposition de fonctionnalité ».
- **Question générale ou idée** : utilisez les Discussions GitHub lorsqu’elles
  sont activées, sinon une issue avec le label `question`.
- **Vulnérabilité** : n’ouvrez **jamais** d’issue publique. Utilisez GitHub
  Private Vulnerability Reporting, conformément à [`SECURITY.md`](SECURITY.md).

## Informations à fournir

Pour faciliter le diagnostic, joignez :

- la version de Guard (`/api/version`) et des agents ;
- le système d’exploitation et l’architecture ;
- le moteur (`docker`/`podman`) et sa version ;
- les étapes de reproduction ;
- les journaux pertinents, **expurgés** de tout secret, jeton, clé privée,
  nom de domaine privé ou adresse IP publique ;
- la configuration Compose minimale si elle est nécessaire.

## Périmètre

Le support communautaire est assuré **au mieux**, sans garantie de délai. Les
versions déployées et testées sont décrites dans
[`docs/COMPATIBILITY.md`](docs/COMPATIBILITY.md). Les versions anciennes peuvent
recevoir des correctifs de sécurité sans support fonctionnel complet.

## Sécurité

Ne publiez jamais :

- un `MASTER_KEY`, un jeton d’enrôlement ou une clé privée SSH ;
- une archive `.env` non expurgée ;
- une capture d’écran contenant des secrets ;
- les détails d’une vulnérabilité non corrigée.

Voir [`SECURITY.md`](SECURITY.md).
