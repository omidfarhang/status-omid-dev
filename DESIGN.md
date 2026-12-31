# DESIGN.md — Status

Visual and interaction contract for the React SPA in `web/`. Source of truth for tokens: `web/src/index.css`. Product intent: [`PRODUCT.md`](PRODUCT.md). IA: [`docs/ui-sitemap.md`](docs/ui-sitemap.md).

## Direction

Flat graphite neutrals, muted blue controls, and a recurring uptime strip. Put incidents, failing locations, and the latest readings in the operator's scan path. Public pages use the same visual language with fewer controls and more space between sections.

## Tokens

Use these CSS variables (inline `style` or Tailwind arbitrary values). Do not hardcode palette hex in components.

### Color

| Token | Light | Dark | Role |
|-------|-------|------|------|
| `--bg` | `#f3f4f6` | `#14171c` | Canvas, table headings |
| `--bg-elevated` | `#ffffff` | `#1c2026` | Panels and shell |
| `--fg` | `#20252d` | `#e8ebf0` | Primary text |
| `--fg-muted` | `#555e6c` | `#aeb7c4` | Secondary text, hints |
| `--border` | `#d7dbe1` | `#373e49` | Borders, dividers |
| `--border-control` | `#838c9a` | `#6e7887` | Field boundaries |
| `--accent` | `#365c8d` | `#8fb2df` | Primary actions, links, focus |
| `--accent-fg` | `#ffffff` | `#14171c` | Text on accent |
| `--selected` | `#e5ebf4` | `#28384e` | Selected navigation and controls |
| `--row-hover` | `#f7f8fa` | `#232831` | Table row hover |
| `--history-empty` | `#a5adb8` | `#67717e` | Unknown history segments |
| `--ok` | `#067647` | `#47cd89` | Up / healthy / live pulse |
| `--warn` | `#8a5500` | `#fdb022` | Degraded / SSL warn / partial failure |
| `--danger` | `#b42318` | `#f97066` | Down / destructive |
| `--maintenance-badge` | `#6b4b91` | `#bd9bd9` | Maintenance event type in public history |

Accent is for primary CTA, active nav, and selected controls—**not** success. Success/up is always `--ok`.

### Typography

| Token | Stack | Use |
|-------|-------|-----|
| `--font-sans` | IBM Plex Sans (English), Vazirmatn (Persian) | Titles, body, forms, tables, nav |
| `--font-wordmark` | Fraunces (English), Vazirmatn (Persian) | Default wordmark |

Fonts ship with the SPA. Use `text-page` (28px) for page titles, `text-base font-semibold` (16px) for sections, and `text-sm` (14px) for body, forms and tables. `ui-reading` uses tabular digits and aligns numerical table columns to the logical end. Use monospace for technical literals and output.

### Radius & density

| Pattern | Typical classes |
|---------|-----------------|
| Controls | 4px (`rounded-md`) |
| Tables, toolbars and panels | 6px (`rounded-xl`) |
| Indicators | `rounded-full` for dots; 1px for history marks |

Use an 8–16px gap within groups and 16–24px between sections. Group rows inside a single panel using neutral dividers. Reserve shadows for menus and drawers. Keep surfaces flat, without decorative gradients or highlighted borders.

### Motion

| Class / hook | Behavior |
|--------------|----------|
| `LiveBadge` ping | Soft `--ok` pulse for live polling |
| Nav collapse | `transition` on max-width/opacity (~200ms) |

Motion signals presence and hierarchy. Menus, confirmations, the assignment dialog, and the mobile navigation drawer use unstyled Radix primitives for keyboard, focus, and dismissal. Use the shared menu and dialog styles with app tokens.

## Layout surfaces

### Admin (`AdminShell`)

- Sticky solid header (`h-14`), collapsible sidebar (desktop) / drawer (mobile).
- Brand: optional logo or name, otherwise the default wordmark.
- Chrome actions: locale switcher, theme cycle, user menu.
- Page body: `PageHeader` (optional breadcrumbs + title + subtitle + action) then content.
- On Checks and Agents, place the live indicator beside the title and the primary action at the far edge of the header. Let the action wrap below the title when space is tight.
- Monitoring uses searchable checkbox menus for checks and locations. Show the selected name or count and offer an All option. Use independent pressed buttons for uptime and latency. Keep row order steady during chart hover and mark the same time across locations for each check.
- Overview places recent incidents and problem checks before history charts. Open incidents sort first, with confirming agents shown when available.

### Public status

- No admin chrome or sign-in links. Branding from settings (logo/favicon/title).
- Quiet controls: locale/theme in the header; group, window and seek beside the history they affect.
- Order: overall summary → active incidents and scheduled maintenance → component strips → locations (agents) → status history. The last seven local dates show a shared timeline of resolved incidents and completed maintenance, with links to the full history and individual dates. The chart toolbar does not filter this timeline.
- History strips stay full-width. A shared legend explains each color; segments show localized details on hover, tap, or focus. Each strip has one tab stop, with arrow keys moving between segments.
- Locations summarize the checks shown for the selected group. Use Major outage when all are down, Partial outage when some are down, and Degraded for warnings. When no problems are confirmed, use No data if every result is missing or stale, and Limited monitoring data if only some results are missing or stale. Expand a location to see its checks and strips.
- Keep the last successful public snapshot visible when a refresh fails. Show when it was generated and flag delayed status or event updates where visitors look for them.
- Lead active incidents with the service, the confirmed failing locations, and the latest update. Use “all monitored locations” when every assignee confirms failure. Link the incident title to the public incident timeline.
- History events use labeled, tinted type badges: red with a warning triangle for incidents, muted purple with a wrench for maintenance. Stage icons sit next to their text labels: investigating follows incident severity, monitoring uses amber, resolved and completed use green, and scheduled or active maintenance stays muted.

### Forms & lists

- Use `ui-button` for secondary actions, with `ui-button-primary` for the primary action or `ui-button-quiet` for a low-priority action.
- Use `ui-field` on native text inputs, textareas, and selects. Use `FilterBar` and `FilterSelect` for list filters.
- Use `FormField` to associate a label, required marker, hint, or inline error with the control. Send server and form-level errors to `Feedback`.
- Shared collection tables: `ui-table-frame` and `ui-table`; use logical alignment and move horizontal overflow to the table frame.
- Use `EmptyState` with a dashed border and optional CTA for empty collections. Filtered results use a solid border and preserve the filters so the user can clear them.
- Use `Feedback` for loading, errors, and save confirmations.
- Paginated admin lists: 50/page via `Pagination`; live lists include `LiveBadge`.

## Shared components (reuse first)

| Component | When |
|-----------|------|
| `PageHeader` | Every admin page title block |
| `Breadcrumb` | Nested admin routes (via `PageHeader` crumbs) |
| `LiveBadge` | Live-polling lists/overview |
| `CheckStateLabel` | Localized status in check tables and details |
| `MiniStatusStrip` | Compact history in tables / public strips |
| `Pagination` | Admin collection lists |
| `AssignmentBulkModal` | Bulk assign/detach checks ↔ agents |
| `ConfirmDialog` / `useConfirm` | Confirm existing destructive or disruptive actions; focus Cancel first |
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

Agent connectivity charts use the status history strip for passed, failed, and unavailable intervals. Show a shared legend and let operators inspect the time and status of each segment.

## i18n & a11y

- User-facing strings through `react-i18next`; add **en** and **fa** together. Persian sets RTL on the document.
- Interactive elements need visible labels / `aria-label` (icon-only chrome buttons already do).
- Keep the 2px keyboard focus outline visible. Respect reduced motion for the shell, menus and live indicator.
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
