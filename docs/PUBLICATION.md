# Pages publiques (publication d’application)

> **Portée.** Guide produit. Les URL ci-dessous utilisent la variable
> `GUARD_PUBLIC_URL` avec l’exemple `https://guard.example.com`. Les valeurs de
> l’exemple générique sont dans [`INSTANCE-NOTES.md`](INSTANCE-NOTES.md).
> Voir aussi [`DOCUMENTATION.md`](DOCUMENTATION.md).

## Variables d’exemple

```bash
export GUARD_PUBLIC_URL=https://guard.example.com
export GUARD_CONTACT_EMAIL=contact@example.com
export EXAMPLE_DOMAIN=example.com
```

## URLs

| Page | URL | Contenu |
|------|-----|---------|
| Accueil | `${GUARD_PUBLIC_URL}/` | Mire de connexion (logo + bouton **Se connecter avec OIDC**), avec liens légaux en pied de carte |
| Confidentialité | `${GUARD_PUBLIC_URL}/privacy` | Politique de confidentialité détaillée (RGPD) |
| Conditions | `${GUARD_PUBLIC_URL}/terms` | Conditions d’utilisation |

Le contact affiché dans les pages légales est configurable avec
`GUARD_CONTACT_EMAIL` (par défaut `contact@example.com`).

## Comportement

- `/` sert le SPA habituel. Sans session, l’utilisateur voit la **page de
  connexion** ; avec une session valide, il accède à la console.
- La page de connexion affiche le logo `logo-robot.png`, le bouton OIDC et, en
  pied de carte, les liens **Confidentialité** et **Conditions**.
- `/privacy` et `/terms` sont servies en HTML statique, sans JavaScript et sans
  session, donc accessibles aux robots de vérification.
- Les pages légales sont en français avec un résumé anglais en bas de page.
- `robots.txt` et `sitemap.xml` sont publics et référencent les pages.
- `Cache-Control`: `no-cache` sur le SPA ; `public, max-age=3600` sur les pages
  légales, `robots.txt` et `sitemap.xml`.

> Certaines plateformes de publication exigent une page d’accueil informative
> accessible sans connexion. Ici, l’accueil est volontairement la mire de
> connexion ; si un validateur le refuse, il faut soit rétablir une page
> publique, soit accepter que la validation échoue.

## Vérification de propriété (Google Search Console)

La vérification du domaine se fait dans **Google Search Console**, avec le
compte Google utilisé pour la publication :

1. ouvrir [Google Search Console](https://search.google.com/search-console) ;
2. ajouter une propriété **Domaine** `example.com` (recommandé) et copier
   l’enregistrement **TXT** fourni dans Cloudflare → DNS ;
3. ou ajouter une propriété **Préfixe d’URL** `${GUARD_PUBLIC_URL}/` et
   utiliser la vérification par fichier HTML ou balise meta ;
4. attendre la validation, puis jusqu’à **24 h** avant de relancer la
   vérification de marque.

### Vérification par fichier HTML

Déposer le fichier fourni par Google dans `frontend/public/` : il sera servi à la
racine après rebuild (`${GUARD_PUBLIC_URL}/googleXXXX.html`).

### Vérification par balise meta

La balise est injectée sur les pages légales via la variable :

```bash
GOOGLE_SITE_VERIFICATION=<contenu-de-la-balise-meta>
```

Pour la page d’accueil (SPA), préférer la vérification **DNS** ou par **fichier
HTML** : la balise n’est pas injectée dans `index.html`.

## Logo

`frontend/public/logo-robot.png` (emblème robotique au halo orange, fond
transparent) est utilisé sur la page de connexion, dans l’en-tête des pages
légales et comme favicon.

## Modifier le contenu

Le contenu des pages légales se trouve dans
[`backend/cmd/server/public_pages.go`](../backend/cmd/server/public_pages.go)
(constantes `privacyContent`, `termsContent`, layout `publicLayout`).

La page de connexion est dans
[`frontend/src/components/LoginPage.tsx`](../frontend/src/components/LoginPage.tsx).

## Vérification

```bash
for path in / /privacy /terms /robots.txt /sitemap.xml; do
  curl -sS -o /dev/null -w "%{http_code} ${GUARD_PUBLIC_URL}${path}\n" \
    "${GUARD_PUBLIC_URL}${path}"
done
```

Les cinq doivent renvoyer `200` sans cookie.

## Documents liés

- [`DOCUMENTATION.md`](DOCUMENTATION.md) — conventions de chemins et de domaines.
- [`INSTANCE-NOTES.md`](INSTANCE-NOTES.md) — valeurs de l’installation de référence.
- [`CLOUDFLARE.md`](CLOUDFLARE.md) — exposition via tunnel et NPM.
