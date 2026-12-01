# Pages publiques (publication d’application)

Trois pages sont exposées **sans authentification** pour satisfaire les
plateformes de publication (écran de consentement OAuth, annuaires
d’applications, vérification de domaine) :

| Page | URL | Contenu |
|------|-----|---------|
| Accueil | `https://guard.lebas.me/` | Présentation de l’application et bouton de connexion |
| Confidentialité | `https://guard.lebas.me/privacy` | Politique de confidentialité (RGPD) |
| Conditions | `https://guard.lebas.me/terms` | Conditions d’utilisation |

## Comportement

- Ces trois pages sont servies en HTML statique, sans JavaScript et sans
  session, donc accessibles aux robots de vérification.
- `/` affiche la page d’accueil publique **uniquement** si OIDC est activé et
  qu’aucune session valide n’est présente. Avec une session, `/` sert la console
  habituelle.
- Si OIDC est désactivé, `/` sert directement la console.
- Les autres chemins (`/assets/…`, routes inconnues) continuent d’être servis par
  le SPA.
- Les pages légales sont en français avec un résumé anglais en bas de page.
- `Cache-Control: no-store` sur `/` (landing ou console selon le cookie),
  `public, max-age=3600` sur `/privacy` et `/terms`.

## Modifier le contenu

Le contenu se trouve dans
[`backend/cmd/server/public_pages.go`](../backend/cmd/server/public_pages.go).
Les trois constantes `homeContent`, `privacyContent` et `termsContent` sont des
gabarits HTML. Le layout commun (en-tête, navigation, pied de page) est
`publicLayout`.

Après modification : rebuild de l’image et redéploiement. Aucun réglage NPM
n’est nécessaire, `guard.lebas.me` route déjà vers Guard.

## Vérification

```bash
curl -sS -o /dev/null -w '%{http_code}\n' https://guard.lebas.me/
curl -sS -o /dev/null -w '%{http_code}\n' https://guard.lebas.me/privacy
curl -sS -o /dev/null -w '%{http_code}\n' https://guard.lebas.me/terms
```

Les trois doivent renvoyer `200` sans cookie. Avec une session valide, `/`
renvoie la console (`<div id="root">`).

## Liens dans l’application

La page de connexion (`frontend/src/components/LoginPage.tsx`) affiche aussi les
liens **Confidentialité** et **Conditions** en pied de carte.
