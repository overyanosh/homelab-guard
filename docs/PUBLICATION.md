# Pages publiques (publication d’application)

Trois URLs sont exposées **sans authentification** pour satisfaire les
plateformes de publication (écran de consentement OAuth, annuaires
d’applications, vérification de marque) :

| Page | URL | Contenu |
|------|-----|---------|
| Accueil | `https://guard.lebas.me/` | Page publique : objectif, fonctionnalités, accès, résumé des données, bouton **Se connecter** |
| Confidentialité | `https://guard.lebas.me/privacy` | Politique de confidentialité détaillée (RGPD) |
| Conditions | `https://guard.lebas.me/terms` | Conditions d’utilisation |

## Comportement

- `/` affiche la **page publique** tant qu’aucune session valide n’est présente.
  Elle explique l’objectif de l’application et propose le bouton **Se connecter**
  (`/auth/login`).
- Avec une session valide, `/` sert la console habituelle.
- Si OIDC est désactivé, `/` sert directement la console.
- `/privacy` et `/terms` sont servies en HTML statique, sans JavaScript et sans
  session, donc accessibles aux robots de vérification.
- La page de connexion (SPA) contient aussi les liens **Confidentialité** et
  **Conditions** en pied de carte.
- `robots.txt` et `sitemap.xml` sont publics et référencent les trois pages.
- `Cache-Control: no-store` sur `/` (landing ou console selon le cookie),
  `public, max-age=3600` sur les pages légales, `robots.txt` et `sitemap.xml`.

## Vérification de propriété (Google Search Console)

La plateforme de publication exige que le domaine de la page d’accueil soit
vérifié au nom du compte qui publie. C’est une opération à faire dans **Google
Search Console**, pas dans Guard :

1. ouvrir [Google Search Console](https://search.google.com/search-console) avec
   le compte Google utilisé pour la publication ;
2. ajouter une propriété **Domaine** `lebas.me` (recommandé) et copier
   l’enregistrement **TXT** fourni dans Cloudflare → DNS ;
3. ou ajouter une propriété **Préfixe d’URL** `https://guard.lebas.me/` et
   utiliser la vérification par fichier HTML ou balise meta ;
4. attendre la validation, puis jusqu’à **24 h** avant de relancer la
   vérification de marque.

### Balise meta Google

Guard sait injecter automatiquement la balise de vérification sur la page
d’accueil. Il suffit de définir la variable d’environnement :

```bash
GOOGLE_SITE_VERIFICATION=<contenu-de-la-balise-meta>
```

sur le conteneur `homelab-guard`, puis de le recréer. La balise
`<meta name="google-site-verification" ...>` est alors ajoutée dans le `<head>`
des pages publiques.

Pour la vérification par fichier HTML, déposer le fichier fourni dans
`frontend/public/` (il sera servi à la racine après rebuild) ou utiliser la
vérification DNS, plus simple.

## Logo

Le logo affiché sur la page publique, la page de connexion et l’en-tête des pages
légales est `frontend/public/logo-robot.png` (emblème robotique au halo orange,
fond transparent). Il sert aussi de favicon.

## Modifier le contenu

Le contenu se trouve dans
[`backend/cmd/server/public_pages.go`](../backend/cmd/server/public_pages.go).
Les constantes `homeContent`, `privacyContent` et `termsContent` sont des
gabarits HTML. Le layout commun est `publicLayout`.

Après modification : rebuild de l’image et redéploiement. Aucun réglage NPM
n’est nécessaire, `guard.lebas.me` route déjà vers Guard.

## Vérification

```bash
curl -sS -o /dev/null -w '%{http_code}\n' https://guard.lebas.me/
curl -sS -o /dev/null -w '%{http_code}\n' https://guard.lebas.me/privacy
curl -sS -o /dev/null -w '%{http_code}\n' https://guard.lebas.me/terms
curl -sS -o /dev/null -w '%{http_code}\n' https://guard.lebas.me/robots.txt
curl -sS -o /dev/null -w '%{http_code}\n' https://guard.lebas.me/sitemap.xml
```

Les cinq doivent renvoyer `200` sans cookie.
