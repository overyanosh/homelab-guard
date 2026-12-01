package main

import (
	"fmt"
	"html/template"
	"net/http"
	"os"
	"strings"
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
<meta name="description" content="Homelab Guard — application auto-hébergée d’administration pour un homelab Docker et Proxmox.">
<meta name="robots" content="index,follow">
{{if .Verification}}<meta name="google-site-verification" content="{{.Verification}}">{{end}}
<style>
  :root { color-scheme: dark; --bg:#121110; --panel:#1c1a18; --line:#2e2a27; --text:#e7e5e4; --muted:#a8a29e; --accent:#f97316; }
  * { box-sizing: border-box; }
  body { margin:0; background:var(--bg); color:var(--text); font:16px/1.65 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,Helvetica,Arial,sans-serif; }
  a { color:var(--accent); text-decoration:none; }
  a:hover { text-decoration:underline; }
  header { border-bottom:1px solid var(--line); background:rgba(28,26,24,.7); }
  .wrap { max-width:900px; margin:0 auto; padding:0 24px; }
  .nav { display:flex; flex-wrap:wrap; align-items:center; justify-content:space-between; gap:12px; min-height:68px; }
  .brand { display:inline-flex; align-items:center; gap:10px; font-weight:800; letter-spacing:.02em; color:var(--text); font-size:18px; }
  .brand img { width:38px; height:38px; object-fit:contain; }
  .brand em { color:var(--accent); font-style:normal; }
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
  .lede { font-size:18px; color:var(--text); max-width:760px; }
  .grid { display:grid; grid-template-columns:repeat(auto-fit,minmax(230px,1fr)); gap:16px; margin:28px 0; }
  .card { border:1px solid var(--line); background:var(--panel); border-radius:14px; padding:18px; }
  .card h3 { margin:0 0 6px; }
  .card p { margin:0; font-size:14px; }
  .actions { display:flex; flex-wrap:wrap; gap:12px; margin:30px 0; }
  .btn { display:inline-block; border:1px solid var(--line); background:var(--panel); color:var(--text); padding:10px 16px; border-radius:9px; font-size:14px; }
  .btn:hover { border-color:var(--accent); text-decoration:none; }
  .btn.primary { background:var(--accent); border-color:var(--accent); color:#1b1206; font-weight:700; }
  .muted { color:var(--muted); font-size:13px; }
  .table-wrap { overflow-x:auto; margin:18px 0; }
  table { width:100%; border-collapse:collapse; font-size:14px; }
  th, td { border:1px solid var(--line); padding:9px 10px; text-align:left; vertical-align:top; color:var(--muted); }
  th { background:var(--panel); color:var(--text); font-weight:600; }
  .en { border-top:1px dashed var(--line); margin-top:44px; padding-top:22px; }
  .en h2 { font-size:18px; margin-top:0; }
  footer { border-top:1px solid var(--line); margin-top:48px; padding:26px 0 40px; font-size:13px; color:var(--muted); }
  footer a { color:var(--muted); }
  code { background:#26221f; border:1px solid var(--line); border-radius:5px; padding:1px 5px; font-size:.9em; }
</style>
</head>
<body>
<header><div class="wrap nav">
  <a class="brand" href="/"><img src="/logo-robot.png" alt="" width="38" height="38"><span>HOMELAB <em>GUARD</em></span></a>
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
	Verification string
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
		Verification: strings.TrimSpace(os.Getenv("GOOGLE_SITE_VERIFICATION")),
	})
}

// requestOrigin rebuilds the public origin from the reverse-proxy headers so
// robots.txt and sitemap.xml point at the right host without hardcoding it.
func requestOrigin(r *http.Request) string {
	scheme := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])
	if scheme == "" {
		if r.TLS != nil {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}
	host := r.Host
	if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0]); forwarded != "" {
		host = forwarded
	}
	return scheme + "://" + host
}

// registerPublicPages exposes the URLs required by application publishers: a
// public home page (reachable without login), the privacy policy and the terms
// of use. The private console stays behind OIDC.
func registerPublicPages(mux *http.ServeMux, provider *oidc.Provider, spa http.Handler) {
	mux.HandleFunc("GET /privacy", func(w http.ResponseWriter, r *http.Request) {
		servePublicPage(w, http.StatusOK, "Politique de confidentialité — Homelab Guard", privacyContent, provider.Enabled(), "public, max-age=3600")
	})
	mux.HandleFunc("GET /terms", func(w http.ResponseWriter, r *http.Request) {
		servePublicPage(w, http.StatusOK, "Conditions d’utilisation — Homelab Guard", termsContent, provider.Enabled(), "public, max-age=3600")
	})
	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		fmt.Fprintf(w, "User-agent: *\nAllow: /\n\nSitemap: %s/sitemap.xml\n", requestOrigin(r))
	})
	mux.HandleFunc("GET /sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		origin := requestOrigin(r)
		lastmod := time.Now().UTC().Format("2006-01-02")
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>%s/</loc><lastmod>%s</lastmod><changefreq>monthly</changefreq><priority>1.0</priority></url>
  <url><loc>%s/privacy</loc><lastmod>%s</lastmod><changefreq>yearly</changefreq><priority>0.5</priority></url>
  <url><loc>%s/terms</loc><lastmod>%s</lastmod><changefreq>yearly</changefreq><priority>0.5</priority></url>
</urlset>
`, origin, lastmod, origin, lastmod, origin, lastmod)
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
		servePublicPage(w, http.StatusOK, "Homelab Guard — administration de conteneurs Docker et Proxmox", homeContent, true, "no-store")
	})
}

const homeContent = template.HTML(`
<h1>Homelab Guard</h1>
<p class="lede">Application auto-hébergée d’administration pour un homelab Docker et Proxmox : conteneurs, stacks multi-services, mises à jour testées, sauvegardes, nœuds distants et réseau.</p>

<div class="actions">
  <a class="btn primary" href="/auth/login">Se connecter</a>
  <a class="btn" href="/privacy">Politique de confidentialité</a>
  <a class="btn" href="/terms">Conditions d’utilisation</a>
</div>

<h2>Objectif de l’application</h2>
<p>Homelab Guard est une console d’administration destinée aux personnes qui exploitent leur propre infrastructure (serveur NAS, machine dédiée ou nœuds Proxmox). Elle rassemble dans une interface unique les tâches quotidiennes d’un homelab : déployer et suivre des conteneurs, mettre à jour des images sans casser un service, gérer plusieurs machines et surveiller les ressources. L’application ne fournit pas de contenu grand public : c’est un outil d’exploitation pour son propriétaire et les comptes qu’il autorise.</p>

<h2>Fonctionnalités principales</h2>
<div class="grid">
  <div class="card">
    <h3>Conteneurs &amp; stacks</h3>
    <p>Inventaire des conteneurs locaux et distants, journaux, console, édition des composes et déploiement de stacks multi-services avec leurs réseaux, volumes et variables d’environnement.</p>
  </div>
  <div class="card">
    <h3>Mises à jour testées</h3>
    <p>Détection des nouvelles versions d’images OCI, test dans une sandbox, puis promotion ou rollback. Les services critiques exigent toujours une confirmation explicite de l’opérateur.</p>
  </div>
  <div class="card">
    <h3>Infrastructure multi-nœuds</h3>
    <p>Agents pour les machines distantes, intégration Proxmox VE, gestion des réseaux, images, volumes, sauvegardes et espace disque.</p>
  </div>
  <div class="card">
    <h3>Réseau &amp; accès</h3>
    <p>Intégrations Cloudflare, Tailscale et reverse proxy, avec authentification unique (OIDC) et rôles administrateur/utilisateur.</p>
  </div>
  <div class="card">
    <h3>Assistant IA</h3>
    <p>Console d’opérations assistée par un modèle configuré par l’exploitant, avec approbation des actions d’écriture et masquage des secrets.</p>
  </div>
  <div class="card">
    <h3>Auto-hébergement</h3>
    <p>Les données restent sur l’infrastructure de l’exploitant. Aucun service public d’analyse, aucune revente de données, aucun compte tiers obligatoire.</p>
  </div>
</div>

<h2>Qui peut utiliser l’application ?</h2>
<p>L’accès est <strong>privé</strong>. Il n’existe pas d’inscription publique : seuls les comptes autorisés par l’exploitant peuvent se connecter, via son fournisseur d’identité OpenID Connect. Sans session valide, un visiteur peut consulter cette page d’accueil, la politique de confidentialité et les conditions d’utilisation ; toutes les fonctions d’administration restent protégées.</p>

<h2>Données et vie privée</h2>
<p>Homelab Guard traite l’identité de connexion (fournie par le fournisseur OIDC), un cookie de session, des journaux techniques et les métadonnées d’infrastructure que l’exploitant connecte. Ces données servent exclusivement à l’authentification, à l’exploitation et à la sécurité du service. Le détail des catégories, des finalités, des durées de conservation et de vos droits figure dans la <a href="/privacy">politique de confidentialité</a>.</p>

<div class="en">
  <h2>English — application purpose</h2>
  <p><strong>Homelab Guard is a self-hosted administration console for a personal Docker and Proxmox homelab.</strong> It lets its owner deploy and monitor containers, manage multi-service stacks, test image updates in a sandbox before promotion, operate several machines and watch infrastructure resources. It is not a public consumer service and does not publish content to end users.</p>
  <p><strong>Access.</strong> The application is private. There is no public sign-up: only accounts authorized by the instance operator can sign in through OpenID Connect. Without a valid session, visitors can read this home page, the privacy policy and the terms of use; all administrative features remain protected.</p>
  <p><strong>Data.</strong> Homelab Guard processes the OIDC identity (subject, email, name, groups), a signed session cookie, technical logs and the infrastructure metadata the operator connects. Data is used solely for authentication, operation and security. It stays on the operator’s infrastructure and is never sold. See the <a href="/privacy">privacy policy</a> and <a href="/terms">terms of use</a>.</p>
</div>
`)

const privacyContent = template.HTML(`
<h1>Politique de confidentialité</h1>
<p class="muted">Dernière mise à jour : 1<sup>er</sup> décembre 2026 — version 1.0</p>

<p>La présente politique décrit de manière détaillée les données traitées par l’instance <strong>Homelab Guard</strong> accessible à l’adresse <code>guard.lebas.me</code>, la manière dont elles sont collectées, utilisées, conservées et protégées, ainsi que les droits dont vous disposez. Homelab Guard est un logiciel auto-hébergé : l’exploitant de l’instance est responsable du traitement.</p>

<h2>1. Responsable du traitement et contact</h2>
<p>Le responsable du traitement est l’exploitant de l’instance, qui héberge le service sur sa propre infrastructure et détermine les finalités et les moyens du traitement. Pour toute question, demande d’accès ou exercice de vos droits :</p>
<ul>
  <li>par e-mail : <a href="mailto:privacy@lebas.me">privacy@lebas.me</a> ;</li>
  <li>via le canal public du projet : <a href="https://github.com/overyanosh/homelab-guard/issues" rel="noreferrer">github.com/overyanosh/homelab-guard/issues</a>.</li>
</ul>

<h2>2. Champ d’application</h2>
<p>Cette politique couvre le site <code>guard.lebas.me</code> et l’application Homelab Guard qui y est servie, y compris ses pages publiques (accueil, confidentialité, conditions) et sa console d’administration protégée par authentification. Elle ne couvre pas les sites tiers vers lesquels des liens peuvent pointer.</p>

<h2>3. Données collectées</h2>
<p>Homelab Guard ne collecte que les données nécessaires à l’authentification, à l’exploitation et à la sécurité de l’infrastructure de l’exploitant. Les catégories sont les suivantes :</p>
<div class="table-wrap">
<table>
  <thead><tr><th>Catégorie</th><th>Exemples</th><th>Finalité</th><th>Base légale</th><th>Conservation</th></tr></thead>
  <tbody>
    <tr>
      <td>Identité de connexion (OIDC)</td>
      <td>Identifiant technique (sub), adresse e-mail, nom affiché, groupes</td>
      <td>Authentifier l’utilisateur, appliquer les rôles admin/utilisateur, journaliser les accès</td>
      <td>Intérêt légitime de l’exploitant à sécuriser son service ; exécution du service rendu à l’utilisateur autorisé</td>
      <td>Pendant la durée de la relation d’accès, puis suppression par l’exploitant</td>
    </tr>
    <tr>
      <td>Session</td>
      <td>Cookie de session signé (identifiant, expiration)</td>
      <td>Maintenir la connexion et protéger les requêtes</td>
      <td>Nécessaire au service</td>
      <td>Jusqu’à expiration de la session (12 heures par défaut) ou déconnexion</td>
    </tr>
    <tr>
      <td>Journaux techniques</td>
      <td>Horodatage, adresse IP, agent utilisateur, action administrative, résultat</td>
      <td>Sécurité, diagnostic, audit des opérations</td>
      <td>Intérêt légitime à la sécurité du service</td>
      <td>Durée limitée, proportionnée aux besoins de sécurité et de diagnostic</td>
    </tr>
    <tr>
      <td>Métadonnées d’infrastructure</td>
      <td>Conteneurs, stacks, images, volumes, réseaux, nœuds, sauvegardes, espace disque, configurations Cloudflare/Tailscale/Proxmox</td>
      <td>Afficher l’état de l’infrastructure et permettre à l’exploitant de l’administrer</td>
      <td>Exécution du service ; intérêt légitime à l’administration de l’infrastructure</td>
      <td>Tant que l’instance est exploitée, puis suppression par l’exploitant</td>
    </tr>
    <tr>
      <td>Paramètres et secrets</td>
      <td>Endpoints et modèles IA, clés et jetons configurés par l’exploitant</td>
      <td>Permettre les intégrations choisies par l’exploitant</td>
      <td>Exécution du service</td>
      <td>Tant que l’intégration est configurée ; secrets chiffrés au repos</td>
    </tr>
  </tbody>
</table>
</div>

<h2>4. Comment les données sont utilisées</h2>
<ul>
  <li><strong>Authentification et contrôle d’accès</strong> : vérifier l’identité fournie par le fournisseur OIDC et appliquer les droits associés.</li>
  <li><strong>Exploitation de l’infrastructure</strong> : afficher les conteneurs, stacks, nœuds et ressources, et exécuter les actions demandées par l’exploitant.</li>
  <li><strong>Sécurité et diagnostic</strong> : détecter les accès anormaux, comprendre les erreurs et conserver une trace des opérations sensibles.</li>
  <li><strong>Intégrations configurées</strong> : contacter les services que l’exploitant a explicitement configurés (fournisseur OIDC, Cloudflare, Tailscale, Proxmox, endpoint IA).</li>
</ul>

<h2>5. Ce que nous ne faisons pas</h2>
<ul>
  <li>aucune vente, location ou cession de données à des tiers ;</li>
  <li>aucun profilage publicitaire, aucune régie et aucun cookie de suivi ;</li>
  <li>aucune mesure d’audience tierce (pas de Google Analytics, pas de pixel) ;</li>
  <li>aucune création de compte public : les accès sont créés et révoqués par l’exploitant.</li>
</ul>

<h2>6. Destinataires et services tiers</h2>
<p>Les données restent principalement sur l’infrastructure de l’exploitant. Elles peuvent transiter par les services strictement nécessaires au fonctionnement :</p>
<ul>
  <li><strong>fournisseur d’identité OpenID Connect</strong> choisi par l’exploitant, qui reçoit la demande d’authentification et renvoie l’identité de l’utilisateur ;</li>
  <li><strong>reverse proxy et tunnel</strong> (par exemple Nginx Proxy Manager, Cloudflare) qui assurent la publication HTTPS du service ;</li>
  <li><strong>services d’infrastructure</strong> que l’exploitant connecte explicitement (Proxmox, Tailscale, Cloudflare) pour l’administration ;</li>
  <li><strong>endpoint IA</strong> configuré par l’exploitant, lorsqu’une fonction d’assistance est utilisée : le contenu envoyé est alors limité au contexte nécessaire à la demande.</li>
</ul>
<p>Aucun de ces services n’est utilisé pour revendre vos données. Les éventuels transferts hors de l’Union européenne dépendent des services choisis par l’exploitant et des garanties que ceux-ci proposent.</p>

<h2>7. Cookies et stockage local</h2>
<p>Seul un cookie de session strictement nécessaire est déposé par Homelab Guard. Il est <code>HttpOnly</code>, <code>SameSite=Lax</code>, limité au domaine du service et signé cryptographiquement. Il sert uniquement à maintenir l’authentification et expire avec la session. Aucun cookie publicitaire, de mesure d’audience ou de réseau social n’est utilisé. L’interface peut conserver quelques préférences locales (langue, tri des tableaux) dans le stockage du navigateur ; elles ne sont pas transmises au serveur.</p>

<h2>8. Durées de conservation</h2>
<p>Les durées sont limitées au strict nécessaire : la session expire automatiquement (12 heures par défaut) ou à la déconnexion ; les journaux techniques sont conservés pour une durée courte et proportionnée aux besoins de sécurité et de diagnostic ; les données d’administration et les paramètres sont conservés tant que l’instance est exploitée, puis supprimés par l’exploitant. L’exploitant peut supprimer une définition de stack, un conteneur ou une intégration à tout moment.</p>

<h2>9. Sécurité</h2>
<p>Le service est publié en HTTPS via un reverse proxy. Les sessions sont signées et <code>HttpOnly</code>, les secrets sont chiffrés au repos et masqués dans l’interface, et l’accès est restreint aux comptes autorisés par l’exploitant. Les actions sensibles (recréation de conteneurs, suppression de stacks, services critiques) demandent une confirmation explicite. Aucun système n’étant infaillible, l’exploitant applique les mises à jour de sécurité et sauvegarde ses données.</p>

<h2>10. Vos droits</h2>
<p>Conformément au RGPD, vous disposez des droits suivants : accès à vos données, rectification, effacement, limitation du traitement, opposition, portabilité lorsque applicable, et retrait d’un consentement éventuel. Pour les exercer, contactez l’exploitant à <a href="mailto:privacy@lebas.me">privacy@lebas.me</a> ou via le canal public du projet. Une réponse est apportée dans les délais prévus par la réglementation. Vous pouvez également introduire une réclamation auprès de la CNIL (<a href="https://www.cnil.fr" rel="noreferrer">cnil.fr</a>) ou de votre autorité de protection des données.</p>

<h2>11. Mineurs</h2>
<p>Le service n’est pas destiné aux mineurs et ne collecte pas sciemment de données les concernant. Si une telle donnée était portée à la connaissance de l’exploitant, elle serait supprimée.</p>

<h2>12. Modifications de cette politique</h2>
<p>Cette politique peut être mise à jour pour refléter l’évolution du service ou de la réglementation. La date de dernière mise à jour et le numéro de version figurent en tête de page. Les changements substantiels sont signalés aux utilisateurs autorisés.</p>

<h2>13. Contact</h2>
<p>Pour toute question relative à cette politique ou à vos données : <a href="mailto:privacy@lebas.me">privacy@lebas.me</a> — ou <a href="https://github.com/overyanosh/homelab-guard/issues" rel="noreferrer">le suivi public du projet</a>.</p>

<div class="en">
  <h2>English summary</h2>
  <p><strong>Data controller.</strong> The operator of this self-hosted Homelab Guard instance is the data controller and can be reached at <a href="mailto:privacy@lebas.me">privacy@lebas.me</a>.</p>
  <p><strong>Data we process.</strong> (1) OIDC identity: subject identifier, email, display name and groups, to authenticate users and apply roles. (2) A signed, HttpOnly session cookie, to keep users signed in (12-hour default). (3) Technical logs: timestamp, IP address, user agent and administrative actions, for security and diagnostics. (4) Infrastructure metadata the operator connects: containers, stacks, images, volumes, networks, nodes, backups, disk usage and Cloudflare/Tailscale/Proxmox settings. (5) Operator-configured parameters and secrets, encrypted at rest.</p>
  <p><strong>How we use it.</strong> Only to authenticate users, operate and secure the operator’s infrastructure, diagnose errors and honour integrations the operator explicitly configures (identity provider, reverse proxy/tunnel, Proxmox, Tailscale, Cloudflare, AI endpoint).</p>
  <p><strong>What we never do.</strong> We do not sell, rent or share personal data with advertisers, we do not run advertising or third-party analytics, and there is no public sign-up.</p>
  <p><strong>Cookies.</strong> Only a strictly necessary signed session cookie is set. No tracking or advertising cookies are used.</p>
  <p><strong>Retention.</strong> Sessions expire automatically; technical logs are kept for a short, proportionate period; administrative data is kept while the instance is operated and can be deleted by the operator at any time.</p>
  <p><strong>Your rights.</strong> You may request access, rectification, erasure, restriction, objection or portability, and withdraw consent where applicable, by contacting <a href="mailto:privacy@lebas.me">privacy@lebas.me</a>. You may also lodge a complaint with your data protection authority (CNIL in France).</p>
  <p><strong>Security.</strong> HTTPS via a reverse proxy, signed HttpOnly sessions, encrypted secrets, restricted access and explicit confirmation for sensitive operations.</p>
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
<p>Pour toute question : <a href="mailto:privacy@lebas.me">privacy@lebas.me</a> — ou <a href="https://github.com/overyanosh/homelab-guard/issues" rel="noreferrer">le suivi public du projet</a>.</p>

<div class="en">
  <h2>English summary</h2>
  <p>Homelab Guard is a private, self-hosted administration console. Access is limited to accounts authorized by the operator through OpenID Connect; there is no public sign-up. You must not attempt unauthorized access, disrupt the service or use it for unlawful content. The service is provided “as is”, without availability guarantee, and the operator is not liable for data loss or indirect damages to the extent permitted by law. The software is licensed under Apache-2.0. These terms are governed by French law. See the <a href="/privacy">privacy policy</a> for data processing details.</p>
</div>
`)
