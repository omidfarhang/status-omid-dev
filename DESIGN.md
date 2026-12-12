# DESIGN.md — Status

Visual and interaction contract for the React SPA in `web/`. Source of truth for tokens: `web/src/index.css`. Product intent: [`PRODUCT.md`](PRODUCT.md). IA: [`docs/ui-sitemap.md`](docs/ui-sitemap.md).

## Direction

Cool neutral surfaces, **teal accent**, semantic status colors (ok / warn / danger). **IBM Plex Sans** for UI; **Fraunces** for page titles and brand wordmark only. Soft dual radial washes on `--bg`—not flat white, not neon glow. Light and dark themes via CSS variables on `:root` / `html.dark`.

Feel: calm ops console + quiet public status page. Not purple SaaS, not warm cream editorial, not broadsheet newspaper.

## Tokens

Use these CSS variables (inline `style` or Tailwind arbitrary values). Do not hardcode palette hex in components.

### Color

| Token | Light | Dark | Role |
|-------|-------|------|------|
| `--bg` | `#f4f6f8` | `#0f1419` | Page background |
| `--bg-elevated` | `#ffffff` | `#1a222c` | Panels / elevated surfaces |
| `--fg` | `#14212b` | `#e8eef3` | Primary text |
| `--fg-muted` | `#5b6b78` | `#9aabba` | Secondary text, hints |
| `--border` | `#d7dee5` | `#2c3845` | Borders, dividers |
| `--accent` | `#0f6e56` | `#3d9b7e` | Primary actions, focus, selection |
| `--accent-fg` | `#f3faf7` | `#061510` | Text on accent |
| `--ok` | `#067647` | `#47cd89` | Up / healthy / live pulse |
| `--warn` | `#ca8a04` | `#fdb022` | Degraded / SSL warn / partial failure (amber; keep distinct from danger red) |
| `--danger` | `#b42318` | `#f97066` | Down / destructive |
| `--maintenance-badge` | `#6b4b91` | `#bd9bd9` | Maintenance event type in public history |

Accent is for primary CTA, active nav, and selected controls—**not** success. Success/up is always `--ok`.

### Typography

| Token | Stack | Use |
|-------|-------|-----|
| `--font-sans` | `"IBM Plex Sans", "Segoe UI", sans-serif` | Body, forms, tables, nav |
| `--font-display` | `"Fraunces", "Georgia", serif` | `h1` page titles, brand label when no logo |

Page titles: `text-3xl font-semibold` + `fontFamily: var(--font-display)` via `PageHeader`. Section titles inside panels: display or sans `font-semibold` at `text-lg` / `text-base`—match nearby pages.

### Radius & density

| Pattern | Typical classes |
|---------|-----------------|
| Controls / pills | `rounded-md` |
| Tables / toolbars / inset panels | `rounded-xl` |
| Primary forms / major panels | `rounded-2xl` |
| Live/status micro-badge | `rounded-md` or `rounded-full` for dots only |

Prefer compact ops density: `text-sm` forms, tight gaps (`gap-2`–`gap-4`), `space-y-3` / `space-y-6` page rhythm. Avoid oversized marketing padding.

### Motion

| Class / hook | Behavior |
|--------------|----------|
| `.ui-menu` + `usePresence` | 160ms opacity/transform open-close |
| `.ui-drawer-*` | 200–220ms backdrop/panel |
| `LiveBadge` ping | Soft `--ok` pulse for live polling |
| Nav collapse | `transition` on max-width/opacity (~200ms) |

Motion signals presence and hierarchy—not decoration. Prefer the shared `usePresence` helper for menus/drawers.

## Layout surfaces

### Admin (`AdminShell`)

- Sticky blurred header (`h-14`), collapsible sidebar (desktop) / drawer (mobile).
- Brand: optional logo, else display-font wordmark; role eyebrow in uppercase tracking.
- Chrome actions: locale switcher, theme cycle, user menu.
- Page body: `PageHeader` (optional breadcrumbs + title + subtitle + action) then content.

### Public status

- No admin chrome. Branding from settings (logo/favicon/title).
- Quiet toolbar: group filter, history window with automatic aggregation, seek, locale/theme.
- Order: overall summary → active incidents and scheduled maintenance → component strips → locations (agents) → status history. The last seven UTC dates show a shared timeline of resolved incidents and completed maintenance, with links to the full history and individual dates. The chart toolbar does not filter this timeline.
- History strips full-width; no horizontal scroll gimmicks.
- History events use labeled, tinted type badges: red with a warning triangle for incidents, muted purple with a wrench for maintenance. Stage icons sit next to their text labels: investigating follows incident severity, monitoring uses amber, resolved and completed use green, and scheduled or active maintenance stays muted.

### Forms & lists

- Primary button: `rounded-md` fill `--accent` / `--accent-fg`.
- Secondary: bordered `rounded-md` with `--border`.
- Fields: `rounded-md border px-2.5/3 py-1/2`.
- Empty states: dashed `rounded-xl` border + one CTA.
- Paginated admin lists: 50/page via `Pagination`; live lists include `LiveBadge`.

## Shared components (reuse first)

| Component | When |
|-----------|------|
| `PageHeader` | Every admin page title block |
| `Breadcrumb` | Nested admin routes (via `PageHeader` crumbs) |
| `LiveBadge` | Live-polling lists/overview |
| `MiniStatusStrip` | Compact history in tables / public strips |
| `Pagination` | Admin collection lists |
| `AssignmentBulkModal` | Bulk assign/detach checks ↔ agents |
| `BrandAssetField` | Logo/favicon URL fields |
| `LocaleSwitcher` / `ThemeCycleButton` / `UserMenu` | Chrome only (or public toolbar equivalents) |
| `icons.tsx` | Nav and chrome icons — extend here, don’t invent ad-hoc icon sets |

## Status semantics

| State | Color token | Notes |
|-------|-------------|-------|
| Up / healthy | `--ok` | Live badge pulse |
| Degraded / warn | `--warn` | Some agents down, SSL warn, partial rollup |
| Down | `--danger` | Sustained failure / all locations down |
| Unknown / muted / maintenance | muted fg or border treatment | Don’t invent a fourth brand color |

Multi-agent rollup: failing everywhere online → down; failing at some locations → degraded (`--warn`). Label Minor incidents with `--warn` and Major incidents with `--danger` where severity uses color.

Agent resource charts use these status colors for the current reading, line, and fill, with a text label for the state. Use a neutral grid with visible scale limits. Stale or unknown states stay muted.

## i18n & a11y

- User-facing strings through `react-i18next`; add **en** and **fa** together. Persian sets RTL on the document.
- Interactive elements need visible labels / `aria-label` (icon-only chrome buttons already do).
- Don’t rely on color alone for state—pair with text (`up`/`down`/`degraded`) or labeled pills.
- Destructive actions stay clearly labeled; confirm where the existing page already confirms.

## Do

- Compose with existing tokens and shared components.
- Keep admin pages one job: header + primary content; progressive disclosure for advanced fields (see Settings SSO).
- Match light/dark by using variables only.
- Mirror patterns from the nearest similar page (`Checks` ↔ `Agents`, `Settings` ↔ `Account`).

## Don’t

- Introduce Inter/Roboto/Arial as the brand stack, purple/indigo accents, glow stacks, or cream+terracotta editorial themes.
- Put cards in the hero of a public/marketing-like surface; admin “cards” are bordered panels for interaction—omit border/shadow/radius when they add nothing.
- Hardcode hex colors or new radius scales without updating this file.
- Add emoji ornamentation or pill-stat marketing strips to admin overview.
- Duplicate `PageHeader` / pagination / live badge with one-offs.
- Invent a new component when an existing one in `web/src/components/` fits—ask first if nothing fits.
