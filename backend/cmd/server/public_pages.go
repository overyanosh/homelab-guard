package main

import (
	"html/template"
	"net/http"
	"time"

	"github.com/overyanosh/homelab-guard/backend/internal/oidc"
)

// The public pages are deliberately served as plain HTML: they must stay
// reachable without a session (and without JavaScript) for users, app-review
// crawlers and search engines.
var publicLayout = template.Must(template.New("public").Parse(`<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<meta name="description" content="Homelab Guard — console d'administration auto-hébergée pour un homelab Docker et Proxmox.">
<meta name="robots" content="index,follow">
<style>
  :root { color-scheme: dark; --bg:#121110; --panel:#1c1a18; --line:#2e2a27; --text:#e7e5e4; --muted:#a8a29e; --accent:#f97316; }
  * { box-sizing: border-box; }
  body { margin:0; background:var(--bg); color:var(--text); font:16px/1.65 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,Helvetica,Arial,sans-serif; }
  a { color:var(--accent); text-decoration:none; }
  a:hover { text-decoration:underline; }
  header { border-bottom:1px solid var(--line); background:rgba(28,26,24,.7); }
  .wrap { max-width:900px; margin:0 auto; padding:0 24px; }
  .nav { display:flex; flex-wrap:wrap; align-items:center; justify-content:space-between; gap:12px; min-height:68px; }
  .brand { font-weight:800; letter-spacing:.02em; color:var(--text); font-size:18px; }
  .brand span { color:var(--accent); }
  nav { display:flex; flex-wrap:wrap; align-items:center; gap:18px; font-size:14px; }
  nav a { color:var(--muted); }
  nav a:hover { color:var(--text); }
  .cta { display:inline-block; background:var(--accent); color:#1b1206 !important; font-weight:700; padding:8px 14px; border-radius:8px; }
  .cta:hover { text-decoration:none; filter:brightness(1.08); }
  main { padding:56px 0 24px; }
  h1 { font-size:clamp(28px,4vw,40px); line-height:1.15; margin:0 0 16px; letter-spacing:-.02em; }
  h2 { font-size:21px; margin:38px 0 10px; }
  h3 { font-size:16px; margin:24px 0 6px; color:var(--text); }
  p, li { color:var(--muted); }
  ul { padding-left:22px; }
  li { margin:6px 0; }
  .lede { font-size:18px; color:var(--text); max-width:720px; }
  .grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(230px,1fr)); gap:16px; margin:28px 0; }
  .card { border:1px solid var(--line); background:var(--panel); border-radius:14px; padding:18px; }
  .card h3 { margin:0 0 6px; }
  .card p { margin:0; font-size:14px; }
  .actions { display:flex; flex-wrap:wrap; gap:12px; margin:30px 0; }
  .btn { display:inline-block; border:1px solid var(--line); background:var(--panel); color:var(--text); padding:10px 16px; border-radius:9px; font-size:14px; }
  .btn:hover { border-color:var(--accent); text-decoration:none; }
  .btn.primary { background:var(--accent); border-color:var(--accent); color:#1b1206; font-weight:700; }
  .muted { color:var(--muted); font-size:13px; }
  .en { border-top:1px dashed var(--line); margin-top:40px; padding-top:22px; }
  .en h2 { font-size:16px; margin-top:0; }
  footer { border-top:1px solid var(--line); margin-top:48px; padding:26px 0 40px; font-size:13px; color:var(--muted); }
  footer a { color:var(--muted); }
  code { background:#26221f; border:1px solid var(--line); border-radius:5px; padding:1px 5px; font-size:.9em; }
  @media (prefers-color-scheme: light) { :root { color-scheme: dark; } }
</style>
</head>
<body>
<header><div class="wrap nav">
  <a class="brand" href="/">HOMELAB <span>GUARD</span></a>
  <nav>
    <a href="/">Accueil</a>
    <a href="/privacy">Confidentialité</a>
    <a href="/terms">Conditions</a>
    {{if .LoginEnabled}}<a class="cta" href="/auth/login">Se connecter</a>{{end}}
  </nav>
</div></header>
<main><div class="wrap">
{{.Content}}
</div></main>
<footer><div class="wrap">
  <p>© {{.Year}} Homelab Guard — logiciel auto-hébergé distribué sous licence Apache-2.0.</p>
  <p><a href="/privacy">Politique de confidentialité</a> · <a href="/terms">Conditions d’utilisation</a> · <a href="https://github.com/overyanosh/homelab-guard" rel="noreferrer">Code source</a></p>
</div></footer>
</body>
</html>
`))

type publicPageData struct {
	Title        string
	Content      template.HTML
	Year         int
	LoginEnabled bool
}

func servePublicPage(w http.ResponseWriter, status int, title string, content template.HTML, loginEnabled bool, cacheControl string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = publicLayout.Execute(w, publicPageData{
		Title:        title,
		Content:      content,
		Year:         time.Now().Year(),
		LoginEnabled: loginEnabled,
	})
}

// registerPublicPages exposes the three URLs required by application publishers:
// the home page, the privacy policy and the terms of use. They do not require a
// session; the private console stays behind OIDC.
func registerPublicPages(mux *http.ServeMux, provider *oidc.Provider, spa http.Handler) {
	mux.HandleFunc("GET /privacy", func(w http.ResponseWriter, r *http.Request) {
		servePublicPage(w, http.StatusOK, "Politique de confidentialité — Homelab Guard", privacyContent, provider.Enabled(), "public, max-age=3600")
	})
	mux.HandleFunc("GET /terms", func(w http.ResponseWriter, r *http.Request) {
		servePublicPage(w, http.StatusOK, "Conditions d’utilisation — Homelab Guard", termsContent, provider.Enabled(), "public, max-age=3600")
	})

	// Exact root only: /assets/* and unknown paths must keep falling through to
	// the SPA handler.
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if !provider.Enabled() {
			spa.ServeHTTP(w, r)
			return
		}
		if _, ok := provider.SessionFromRequest(r); ok {
			spa.ServeHTTP(w, r)
			return
		}
		// Never cache the root: the same URL serves the landing or the console
		// depending on the session cookie.
		servePublicPage(w, http.StatusOK, "Homelab Guard — console d’administration homelab", homeContent, true, "no-store")
	})
}

const homeContent = template.HTML(`
<h1>Homelab Guard</h1>
<p class="lede">Console d’administration auto-hébergée pour piloter un homelab Docker et Proxmox : conteneurs, stacks, mises à jour testées, sauvegardes, nœuds distants, réseau et assistants IA.</p>

<div class="actions">
  <a class="btn primary" href="/auth/login">Se connecter</a>
  <a class="btn" href="/privacy">Politique de confidentialité</a>
  <a class="btn" href="/terms">Conditions d’utilisation</a>
</div>

<h2>À quoi sert Homelab Guard ?</h2>
<div class="grid">
  <div class="card">
    <h3>Conteneurs &amp; stacks</h3>
    <p>Liste des conteneurs locaux et distants, édition des composes, déploiement de stacks multi-services et gestion des réseaux, images et volumes.</p>
  </div>
  <div class="card">
    <h3>Mises à jour testées</h3>
    <p>Détection des nouvelles versions d’images, test dans une sandbox puis promotion ou rollback. Les services critiques demandent toujours une confirmation explicite.</p>
  </div>
  <div class="card">
    <h3>Infrastructure</h3>
    <p>Agents multi-nœuds, Proxmox VE, Cloudflare, Tailscale, sauvegardes et espace disque, réunis dans une seule interface.</p>
  </div>
  <div class="card">
    <h3>Assistant IA</h3>
    <p>Console d’opérations assistée, avec approbation des actions d’écriture et masquage des secrets.</p>
  </div>
</div>

<h2>Accès</h2>
<p>Homelab Guard est une application <strong>personnelle et auto-hébergée</strong>. Il n’existe pas d’inscription publique : l’accès est réservé aux comptes autorisés par l’exploitant de l’instance, via un fournisseur d’identité OpenID Connect (SSO). Sans session valide, seules cette page d’accueil et les pages légales sont accessibles.</p>

<h2>Données &amp; vie privée</h2>
<p>Les données restent sur l’infrastructure de l’exploitant. Aucune donnée n’est revendue et aucun outil de suivi publicitaire n’est utilisé. Le détail figure dans la <a href="/privacy">politique de confidentialité</a>.</p>

<div class="en">
  <h2>English summary</h2>
  <p>Homelab Guard is a self-hosted administration console for a personal Docker/Proxmox homelab. Access is restricted to accounts authorized by the instance operator through OpenID Connect (SSO); there is no public sign-up. Data stays on the operator’s infrastructure and is never sold. See the <a href="/privacy">privacy policy</a> and <a href="/terms">terms of use</a>.</p>
</div>
`)

const privacyContent = template.HTML(`
<h1>Politique de confidentialité</h1>
<p class="muted">Dernière mise à jour : 1<sup>er</sup> décembre 2026</p>

<p>La présente politique décrit les données traitées par l’instance <strong>Homelab Guard</strong> accessible à l’adresse <code>guard.lebas.me</code>. Homelab Guard est un logiciel auto-hébergé : l’exploitant de l’instance est responsable du traitement.</p>

<h2>1. Responsable du traitement &amp; contact</h2>
<p>Le responsable est l’exploitant de l’instance, qui héberge le service sur sa propre infrastructure. Pour toute question relative à vos données, utilisez le canal public du projet : <a href="https://github.com/overyanosh/homelab-guard/issues" rel="noreferrer">github.com/overyanosh/homelab-guard/issues</a>.</p>

<h2>2. Données traitées</h2>
<ul>
  <li><strong>Identité de connexion</strong> : identifiant, adresse e-mail, nom et groupes fournis par le fournisseur d’identité OpenID Connect (OIDC) au moment de la connexion.</li>
  <li><strong>Session</strong> : un cookie de session signé, nécessaire pour maintenir la connexion. Il ne sert à aucun suivi publicitaire.</li>
  <li><strong>Journaux techniques</strong> : horodatage, adresse IP, agent utilisateur et actions administratives, pour la sécurité et le diagnostic.</li>
  <li><strong>Métadonnées d’infrastructure</strong> : conteneurs, stacks, images, nœuds, sauvegardes, configurations Cloudflare/Tailscale/Proxmox et paramètres de l’application, dans la mesure où l’exploitant les connecte.</li>
  <li><strong>Secrets</strong> : clés et jetons configurés par l’exploitant, chiffrés au repos et masqués dans l’interface.</li>
</ul>

<h2>3. Finalités et bases légales</h2>
<ul>
  <li>authentifier les utilisateurs autorisés et protéger l’accès au service ;</li>
  <li>exploiter, superviser et dépanner l’infrastructure de l’exploitant ;</li>
  <li>assurer la sécurité du service (détection d’abus, audit des actions).</li>
</ul>
<p>Ces traitements reposent sur l’intérêt légitime de l’exploitant à administrer son infrastructure et, le cas échéant, sur l’exécution du service rendu aux utilisateurs autorisés.</p>

<h2>4. Destinataires</h2>
<p>Les données ne sont ni vendues ni louées. Elles restent sur l’infrastructure de l’exploitant. Le fournisseur d’identité reçoit uniquement les informations nécessaires à l’authentification. Aucun outil d’analyse publicitaire ou de suivi tiers n’est intégré.</p>

<h2>5. Cookies</h2>
<p>Seul un cookie de session strictement nécessaire est utilisé. Il est signé, limité au domaine du service et sert exclusivement à maintenir l’authentification. Aucun cookie publicitaire ou de mesure d’audience n’est déposé.</p>

<h2>6. Durée de conservation</h2>
<p>La session expire automatiquement. Les journaux techniques sont conservés pour une durée limitée, proportionnée aux besoins de sécurité et de diagnostic. Les données d’administration sont conservées tant que l’instance est exploitée, puis supprimées par l’exploitant.</p>

<h2>7. Sécurité</h2>
<p>Le service est publié en HTTPS via un reverse proxy. Les sessions sont signées, les secrets sont chiffrés au repos et l’accès est restreint aux comptes autorisés par l’exploitant.</p>

<h2>8. Vos droits</h2>
<p>Vous pouvez demander l’accès, la rectification ou l’effacement de vos données, ou vous opposer à leur traitement, en contactant l’exploitant via le canal indiqué ci-dessus. Vous pouvez également introduire une réclamation auprès de votre autorité de protection des données.</p>

<h2>9. Mineurs</h2>
<p>Le service n’est pas destiné aux mineurs et ne collecte pas sciemment de données les concernant.</p>

<h2>10. Modifications</h2>
<p>Cette politique peut être mise à jour pour refléter l’évolution du service. La date de dernière mise à jour figure en tête de page.</p>

<div class="en">
  <h2>English summary</h2>
  <p>This privacy policy covers the self-hosted Homelab Guard instance at <code>guard.lebas.me</code>. The instance operator is the data controller. We process the OIDC identity (ID, email, name, groups), a signed session cookie, technical logs and the infrastructure metadata the operator connects. Data is never sold, stays on the operator’s infrastructure, and no advertising or third-party analytics are used. Only a strictly necessary session cookie is set. Contact the operator through <a href="https://github.com/overyanosh/homelab-guard/issues" rel="noreferrer">the project issue tracker</a> to exercise your access, rectification or deletion rights.</p>
</div>
`)

const termsContent = template.HTML(`
<h1>Conditions d’utilisation</h1>
<p class="muted">Dernière mise à jour : 1<sup>er</sup> décembre 2026</p>

<p>Les présentes conditions régissent l’utilisation de l’instance <strong>Homelab Guard</strong> accessible à l’adresse <code>guard.lebas.me</code>. En vous connectant, vous acceptez ces conditions.</p>

<h2>1. Objet</h2>
<p>Homelab Guard est une console d’administration auto-hébergée permettant à l’exploitant de gérer des conteneurs, des stacks, des mises à jour d’images, des nœuds distants et divers services d’infrastructure. Le service est fourni à titre personnel et privé.</p>

<h2>2. Accès</h2>
<p>L’accès est réservé aux comptes autorisés par l’exploitant via un fournisseur d’identité OpenID Connect. Il n’existe pas d’inscription publique. L’exploitant peut suspendre ou révoquer un accès à tout moment, notamment en cas d’usage non conforme.</p>

<h2>3. Usage acceptable</h2>
<ul>
  <li>ne pas tenter d’accéder à des comptes, données ou systèmes sans autorisation ;</li>
  <li>ne pas perturber le service, contourner les mécanismes de sécurité ou introduire du code malveillant ;</li>
  <li>respecter les lois applicables et les droits des tiers ;</li>
  <li>ne pas utiliser le service pour héberger ou diffuser des contenus illicites.</li>
</ul>

<h2>4. Disponibilité</h2>
<p>Le service est fourni « en l’état », sans engagement de disponibilité. Des interruptions peuvent survenir pour maintenance, mise à jour ou en cas d’incident. L’exploitant s’efforce de rétablir le service dans les meilleurs délais, sans garantie de délai.</p>

<h2>5. Garanties et responsabilité</h2>
<p>Dans les limites permises par la loi, le service est fourni sans garantie expresse ou implicite. L’exploitant ne saurait être responsable des pertes de données, interruptions, erreurs de configuration ou dommages indirects résultant de l’utilisation du service. Vous êtes responsable des actions effectuées depuis votre compte et de la sauvegarde de vos données.</p>

<h2>6. Propriété intellectuelle</h2>
<p>Homelab Guard est distribué sous licence Apache-2.0. Le code source est disponible à l’adresse <a href="https://github.com/overyanosh/homelab-guard" rel="noreferrer">github.com/overyanosh/homelab-guard</a>. Les marques et logos de tiers appartiennent à leurs titulaires respectifs.</p>

<h2>7. Données personnelles</h2>
<p>Le traitement des données est décrit dans la <a href="/privacy">politique de confidentialité</a>, qui fait partie intégrante des présentes conditions.</p>

<h2>8. Résiliation</h2>
<p>L’exploitant peut suspendre ou supprimer l’accès en cas de violation de ces conditions ou pour des raisons de sécurité. Vous pouvez cesser d’utiliser le service à tout moment.</p>

<h2>9. Droit applicable</h2>
<p>Les présentes conditions sont soumises au droit français, sous réserve des dispositions impératives applicables aux utilisateurs consommateurs. Tout litige relève des juridictions compétentes du lieu de résidence de l’exploitant, sauf disposition légale contraire.</p>

<h2>10. Modifications</h2>
<p>Ces conditions peuvent être mises à jour. La date de dernière mise à jour figure en tête de page. L’utilisation du service après une modification vaut acceptation des nouvelles conditions.</p>

<h2>11. Contact</h2>
<p>Pour toute question : <a href="https://github.com/overyanosh/homelab-guard/issues" rel="noreferrer">github.com/overyanosh/homelab-guard/issues</a>.</p>

<div class="en">
  <h2>English summary</h2>
  <p>Homelab Guard is a private, self-hosted administration console. Access is limited to accounts authorized by the operator through OpenID Connect; there is no public sign-up. You must not attempt unauthorized access, disrupt the service or use it for unlawful content. The service is provided “as is”, without availability guarantee, and the operator is not liable for data loss or indirect damages to the extent permitted by law. The software is licensed under Apache-2.0. These terms are governed by French law. See the <a href="/privacy">privacy policy</a> for data processing details.</p>
</div>
`)
