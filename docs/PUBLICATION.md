# Pages publiques (publication d’application)

Trois URLs sont exposées **sans authentification** pour satisfaire les
plateformes de publication (écran de consentement OAuth, annuaires
d’applications, vérification de domaine) :

| Page | URL | Contenu |
|------|-----|---------|
| Accueil | `https://guard.lebas.me/` | Page de connexion de l’application (avec liens légaux en pied de carte) |
| Confidentialité | `https://guard.lebas.me/privacy` | Politique de confidentialité (RGPD) |
| Conditions | `https://guard.lebas.me/terms` | Conditions d’utilisation |

## Comportement

- `/` sert le SPA habituel. Sans session, l’utilisateur voit la page de
  connexion OIDC ; avec une session valide, il accède à la console.
- `/privacy` et `/terms` sont servies en HTML statique, sans JavaScript et sans
  session, donc accessibles aux robots de vérification.
- La page de connexion contient en pied de carte les liens **Confidentialité** et
  **Conditions**.
- Les pages légales sont en français avec un résumé anglais en bas de page.
- `/privacy` et `/terms` utilisent `Cache-Control: public, max-age=3600`.

## Logo

Le logo affiché sur la page de connexion et dans l’en-tête des pages légales est
`frontend/public/logo-robot.png` (emblème robotique au halo orange, détouré avec
fond transparent). Il sert aussi de favicon. Pour le remplacer, déposez un PNG
carré avec transparence à cet emplacement.

## Modifier le contenu

Le contenu se trouve dans
[`backend/cmd/server/public_pages.go`](../backend/cmd/server/public_pages.go).
Les deux constantes `privacyContent` et `termsContent` sont des gabarits HTML.
Le layout commun (en-tête, navigation, pied de page) est `publicLayout`.

Après modification : rebuild de l’image et redéploiement. Aucun réglage NPM
n’est nécessaire, `guard.lebas.me` route déjà vers Guard.

## Vérification

```bash
curl -sS -o /dev/null -w '%{http_code}\n' https://guard.lebas.me/
curl -sS -o /dev/null -w '%{http_code}\n' https://guard.lebas.me/privacy
curl -sS -o /dev/null -w '%{http_code}\n' https://guard.lebas.me/terms
```

Les trois doivent renvoyer `200` sans cookie.
