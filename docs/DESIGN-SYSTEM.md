# 🎨 Homelab Guard - Système de design v0.3.0
## « Vigilance industrielle »

Une charte graphique optimisée pour une surveillance prolongée d'interface avec un confort visuel amélioré.

---

## Palette de couleurs

### Fond & Surfaces

| Rôle | Nom | Code hexadécimal | Tailwind | Usage |
|------|-----|----------|----------|-------|
| Fond principal | **Obsidienne chaude** | `#121110` | `stone-950` | Arrière-plan global interface web |
| Surface / Cartes | **Charbon de baie** | `#1C1A18` | `stone-900` | Barre latérale, cartes VM, tableaux |
| Bordures / Survols | **Taupe anodisé** | `#2E2A27` | `stone-800` | Séparateurs, contours survol |
| Texte principal | **Albâtre chaud** | `#F5F2EF` | `stone-100` | Titres, noms conteneurs |
| Texte secondaire | **Cendre atténuée** | `#A8A29E` | `stone-400` | Étiquettes, métadonnées |

### Accents

| Rôle | Nom | Code hexadécimal | Tailwind | Usage |
|------|-----|----------|----------|-------|
| Accent primaire | **Ambre Guard** | `#F97316` | `orange-500` | Boutons actions, onglet actif, curseur SSH |
| Accent intense | **Braise signal** | `#EA580C` | `orange-600` | États de survol, badges d'alerte du bac à sable |
| Accent doux | **Lueur de braise** | Orange 500/15 | `orange-500/15` | Fond éléments actifs navigation |

### Sémantique

| État | Nom | Code hexadécimal | Tailwind | Usage |
|------|-----|----------|----------|-------|
| ✅ Sain | **Émeraude matricielle** | `#10B981` | `emerald-500` | Conteneur en cours d'exécution, test validé (promu) |
| ❌ Échec | **Alerte cramoisie** | `#EF4444` | `red-500` | Retour arrière, erreur SSH, santé critique |
| ⚠️ Attention | **Avertissement ambre** | `#F97316` | `amber-500` | Mises à jour disponibles, instantanés |

---

## 🌗 Thèmes : Jour / Nuit / Système

Le sélecteur est disponible dans le pied de la barre latérale et sur la page de
connexion, avec trois boutons : ☀️ **Jour**, 🌙 **Nuit**, 🖥️ **Système**.

| Mode | Rendu |
|------|-------|
| **Jour** | Fond de page blanc (`#FFFFFF`), surfaces claires, texte neutre foncé. Les accents orange / émeraude / rouge / sky sont conservés. |
| **Nuit** | Palette actuelle « Vigilance industrielle » (fond `#121110`). |
| **Système** | Suit `prefers-color-scheme` et se met à jour en direct. |

La préférence est mémorisée dans `localStorage` sous la clé `hg.theme`
(`day`, `night`, `system`). Un script inline dans `index.html` l’applique avant
le premier rendu pour éviter un flash de thème.

### Variables neutres

Les classes neutres passent par des variables CSS exposées à Tailwind :

| Variable Tailwind | Variable CSS | Nuit | Jour |
|---|---|---|---|
| `bg-app` | `--app-bg` | `#121110` | `#FFFFFF` |
| `bg-panel` | `--panel-bg` | `#1C1A18` | `#F5F5F4` |
| `bg-control` | `--control-bg` | `#2E2A27` | `#E7E5E4` |
| `hover:bg-control-hover` | `--control-hover` | `#3A3531` | `#D6D3D1` |
| `border-line` / `divide-line` | `--line` | `#2E2A27` | `#D6D3D1` |
| `text-ink` | `--ink` | `#F5F2EF` | `#1C1917` |
| `text-ink-soft` | `--ink-soft` | `#D6D3D1` | `#44403C` |
| `text-muted` | `--muted` | `#A8A29E` | `#57534E` |
| `text-faint` | `--faint` | `#78716C` | `#78716C` |

Les teintes d’accent (`orange`, `emerald`, `red`, `sky`) ne sont pas
rethémées. Seules quelques variantes de texte très claires
(`text-orange-200`, `text-red-300`, etc.) sont assombries en mode Jour pour
rester lisibles.

### Implémentation

```tsx
// Sélecteur (barre latérale et page de connexion)
<ThemeSwitcher />

// Application du thème résolu
document.documentElement.dataset.theme = 'light'; // ou 'dark'
```

- `frontend/src/components/ThemeSwitcher.tsx` : sélecteur et persistance
- `frontend/src/index.css` : variables et tokens Tailwind
- `frontend/index.html` : script de pré-rendu `hg.theme`

---

## Typographie

### Interface et titres
- **Police**: Inter ou Plus Jakarta Sans
- **Graisses**: 500 (medium), 600 (semibold), 700 (bold)
- **Tracking**: `tracking-tight` sur le nom de marque pour compacité

### Code, étiquettes et terminal
- **Police**: JetBrains Mono
- **Usage**: Affichage des labels guard.*, hashes de conteneurs, YAML généré par IA
- **Taille**: 13px minimum pour lisibilité prolongée

---

## Composants clés

### Logo - "Le Bouclier Modulaire"

**Concept**: Synthèse des 4 piliers (Docker, Proxmox, Bastion SSH, Agent IA)

**Éléments**:
- **Hexagone/Bouclier** (`#D6D3D1`) → Périmètre Zero-Trust, coffre-fort AES-256-GCM
- **Chevrons empilés** (`#78716C`) → Rack serveur, empilement conteneurs/VM
- **Noyau losange** (`#F97316`) → Cœur orchestrateur Go + œil agent IA

**Variante Horzontale**: Icône 28x28px + texte HOMELAB (bold #F5F2EF) + GUARD (orange)

**Variante Monochrome**: Version grise (#A8A29E) pour CLI/Terminal SSH

### Icône d'onglet (favicon)

Design simplifié pour 16x16px:
- Silhouette bouclier pleine `#292524` bordure claire
- Noyau orange saturé (#F97316) occupant 50% centre
- Contraste fort pour identification instantanée

**UX Dynamique** (React):
- Normal: Noyau fixe orange
- Test Sandbox: Point lumineux pulsant en haut-droit
- Rollback: Pastille rouge tant que non-acquitte

---

## Applications directes

### Dans App.tsx

```tsx
// Backgrounds & Surfaces
<div className="min-h-screen bg-app text-ink">
  <aside className="bg-panel/70 border-line">
    // Actif
    {tab === 'docker' ? 'bg-orange-500/15 text-orange-500' : 'text-muted'}
    // Hover
    'hover:bg-control'
  </aside>
  
  // Tableaux
  <div className="border-line bg-panel/40">
    <thead className="border-b border-line text-muted">
    <tbody className="divide-y divide-line/60">
    
  // Badges état
  <span className={state === 'running' 
    ? 'bg-emerald-500/15 text-emerald-500' 
    : 'bg-control text-ink-soft'}>
    {state}
  </span>
  
  // Boutons actions
  <button className="bg-orange-600 hover:bg-orange-500 transition-colors">
    Test & Update
  </button>
  
  // Mise à jour badge
  {hasUpdate && (
    <span className="bg-orange-500/15 text-orange-500">
      Nouvelle version
    </span>
  )}
</div>
```

### Dans SshTerminal.tsx

```tsx
const term = new Terminal({
  theme: {
    background: '#121110',
    foreground: '#f5f2ef',
    cursor: '#f97316',
    selectionBackground: '#f9731640',
  },
});
```

### Ressources

- **Logo**: `frontend/public/logo.svg` (48x48px, horizontal)
- **Favicon**: `frontend/public/favicon.svg` (32x32px, carré)
- **Index.html**: `<link rel="icon" type="image/svg+xml" href="/favicon.svg" />`

---

## Principes

1. **Confort Visuel Prolongé**: Gris chauds réduisent la fatigue oculaire vs gris bleutés froids
2. **Hiérarchie Claire**: Orange attire immédiatement l'œil sur actions critiques
3. **Isolation Sécurité**: Bordures distinctes, surfaces contrastées pour séparation logique
4. **Performance Perçue**: Transitions douces, états clairs, feedback immédiat
5. **Accessibilité**: Contraste 4.5:1 minimum, couleurs sensibles daltonisme évitées

---

*Développé avec ❤️ pour la communauté Homelab*
