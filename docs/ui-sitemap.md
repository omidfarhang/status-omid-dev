# UI sitemap — Status

Admin and public IA for the Status **1.8.3** web UI (`web/`). Public status is at `/`; admin lives under `/admin`.

## Routing model

| Surface | Base path | Auth |
|---------|-----------|------|
| **Public status** | `/` (default) · `/s/{slug}` | None |
| **Public incident** | `/incident/{id}` · `/s/{slug}/incident/{id}` | None; incident must belong to a check published on that page |
| **Admin app** | `/admin/*` | Session (after bootstrap) |
| **First-run setup** | `/admin/setup` | None until first admin exists |
| **Login** | `/admin/login` | None |
| **Agent-local status** | Agent listen URL (optional, off by default) | None; not on main |

Public visitors hitting `/` see the status page. Admins use `/admin`. Unauthenticated requests to `/admin/*` (except setup/login) redirect to login.

## Admin navigation

Top-level:

**Overview · Checks · Agents · Incidents · Maintenance · Alerts · Status pages · Users (admin) · Teams · Settings**

Responsive layout: usable tables and stacked panels on small screens; no separate mobile IA.

Theme: **light / dark preference** under Account (and a quick toggle in the admin chrome).

Locale: **English / فارسی** switcher in admin chrome and on the public status page (`localStorage`; Persian uses RTL).

---

## Route map

### Auth / bootstrap

| Route | Purpose |
|-------|---------|
| `/admin/setup` | Create first admin (only when no users exist; optional setup token) |
| `/admin/login` | Admin sign-in |
| `/admin/logout` | End session |

### Overview — `/admin`

Dense live summary (Kuma-like at-a-glance, still one composition):

- Overall health and counts linking to filtered checks and agents. Offline agents show last contact and checks without any online assignee.
- Live pulse indicator; polls about every 5s
- Top problems show failing locations, a probe message and last check time. Recent incidents show severity and duration.
- Select an incident bar to list incidents opened in that interval.
- **History charts** with windows **1h / 3h / 6h / 24h / 7d / 30d (default) / 90d / 1y**
- Compact live checks table (link through to full Checks list)
- Empty state CTA when no checks/agents yet

### Monitoring — `/admin/monitoring`

Open Monitoring from a check, agent or incident row or detail page. The Checks list opens Monitoring with its default 24-hour window. Check details preserve the selected history range. Agent links select the location. Incident links select the affected check across locations and choose a window based on the incident duration. Open incidents use Live; resolved incidents use historical data.

The table and visible charts refresh every five seconds in Live mode. Moving back in time or applying a custom range pauses automatic refresh until you return to Live.

Search and select one, several or all checks and locations. Share filters, chart choices and the time range through the URL. Problems only includes down or degraded locations and shows failed probe counts for the selected window. Filter separately for offline agents or assignments without samples in that window.

The sticky history controls show the last successful table refresh and move the table and charts together. Choose a preset or custom range in the dashboard timezone. Toggle uptime and latency independently, or turn both off for a compact table.

Results group locations by check. Sorting uses the first reading in the chosen order for each group, then sorts locations within it. Charts share a timeline and latency scale per check. Hover to mark the same time across locations and hold the row order while readings update. Each row shows the last probe time and links to the check and location.

### Checks

| Route | Purpose |
|-------|---------|
| `/admin/checks` | List monitors (paginated, 50/page); filters by state/type/agent; empty CTA “Create check”; **multi-select + Assign/Detach agents** toolbar for bulk assignment (current page) |
| `/admin/checks/new` | Create check: type, config, interval/thresholds, **multi-select agent assignment on the same form**; agent-to-agent and **HTTP chain** (ordered steps + extracts) are check types here (not their own nav items) |
| `/admin/checks/:id` | Detail: rolled-up state, **editable assigned agents**, overall uptime history + **averaged** latency (with warn/down bands), **per-location** uptime + latency chart pairs + outcomes for each assigned agent (HTTP chain shows per-step outcomes), incident list (with highlight when deep-linked), **mute / maintenance** control (end time) |
| `/admin/checks/:id/edit` | Edit config and assignments |

**Mute:** on check detail, set a mute with an end time; muted checks do not page alerts and can show a maintenance-style state until the mute ends or is cleared.

### Maintenance — `/admin/maintenance`

- Month calendar of scheduled windows plus list/create/edit form
- One-shot or recurring (daily / weekly / monthly); IANA timezone; select checks (empty = all)
- Auto mute/unmute while active; coexists with ad-hoc per-check mute

### Agents

| Route | Purpose |
|-------|---------|
| `/admin/agents` | Inventory (paginated, live ~5s): online/offline, last seen, health summary, version (+ outdated badge); empty CTA “Add agent”; **multi-select + Assign/Detach checks** toolbar for bulk assignment (current page) |
| `/admin/agents/new` | Name/labels, **control direction** (default main→agent) + control address, enrollment token + direction-aware install snippet |
| `/admin/agents/:id` | Health: resource and connectivity charts with independent 2-minute to 24-hour ranges, plus recent probe failure reasons. Control direction/address, probe address, labels, **editable assigned checks**, **Update** (outdated agents → copy-paste Docker recreate), link to agent status-page settings |
| `/admin/agents/:id/edit` | Edit metadata, connectivity, and private health sampling. Health settings link to the applicable rules in Alerts → Rules. The built-in agent supports editing its name and health settings. |
| `/admin/agents/:id/status-page` | Optional agent-local status page: enable (default off), bind, title, refresh/history allowlist, which of this agent’s checks to show |

### Incidents

| Route | Purpose |
|-------|---------|
| `/admin/incidents` | Live timeline with separate tables for open and resolved incidents, each with a count and 50 rows per page. Open incidents appear first. Empty tables are hidden. Search checks and agents (reported failure or currently assigned). Shareable filters include status, displayed severity and inclusive opening dates in the viewer’s timezone. Hover or focus the latest update time for its exact local timestamp. Overview links select a specific interval. |
| `/admin/incidents/:id` | Incident detail (timeline updates, affected check/agents, duration). Admins can edit the public description and post, edit, or delete timeline updates. |
| Deep link | From incident → check detail with that incident **highlighted**; from check → incident route also valid (**both**) |

### Alerts

| Route | Purpose |
|-------|---------|
| `/admin/alerts` | Redirects to channels |
| `/admin/alerts/channels` | Channel endpoints (paginated): SMTP, webhook, Telegram, Slack, Discord, Teams, PagerDuty, Opsgenie, Pushover, ntfy; per-type fields; send test |
| `/admin/alerts/rules` | On down / recovery / SSL (paginated); channel mapping; cooldown; enable toggle |
| `/admin/alerts/delivery` | Alert events (paginated); filters for sent / error / pending, including tests |

### Main status page config

| Route | Purpose |
|-------|---------|
| `/admin/status-page` | List pages (paginated); create new page (slug/title) |
| `/admin/status-page/:id` | Per-page: slug, default flag, custom host, logo/favicon, title, blurb, published checks + order; refresh rate, allowed and default history windows; optional filter groups; preview `/` or `/s/{slug}` |

Not a second top-level “agent status” nav item—agent page config stays under the agent.

### Users — `/admin/users` (admin)

- List (paginated) / create / disable / delete users; set role (admin/viewer)

### Teams — `/admin/teams`

- List teams (paginated); admins create/delete and assign members
- Optional ownership on checks/agents via `team_id`

### Account — `/admin/account`

- Profile: display name + email (email read-only for SSO); username / role / provider shown read-only
- Theme preference (system / light / dark)
- Password change (local accounts)
- Local 2FA: enroll/disable TOTP, manage passkeys, regenerate recovery codes

### Settings — `/admin/settings`

- Public URL / app URL / retention (admin)
- SSO: OIDC and/or SAML; local login toggle; default SSO role

---

## Public status pages — `/` and `/s/{slug}` (GitHub Status–like)

Inspired by [GitHub Status](https://www.githubstatus.com/): clear current state, history strips, past incidents—not a bare badge list. Primary sections are **locations** (agents).

- **Default page** at `/` (and `GET /api/public/status`)
- **Named pages** at `/s/{slug}` (and `GET /api/public/status/{slug}`)
- **Custom host** pages resolve when `Host` / `X-Forwarded-Host` matches

### Layout (main)

1. **Header** — optional logo + product/title from config  
 
2. **Quiet toolbar** — group filter when multiple groups; history window from the allowlist with automatic aggregation; earlier/later/live seek pages by one window within retention; URL query sync (`window`, `end`, `group`)
3. **Current overall status** — single summary (e.g. all operational / degraded / major outage style wording mapped to our states) plus subtle “as of” timestamp  
4. **Active incidents and scheduled maintenance** — open incidents and current or upcoming maintenance for the published page, independent of chart filters (when any exist)
5. **Components** — aggregated check rows (name, rolled-up status, combined history strip). Multi-agent rollup: all online locations down → major outage; some locations down → degraded (yellow).  
6. **Locations** — one section per assigned agent; under each, published checks at that location (name, status, that location’s history strip). Multi-assigned checks appear under every assignee. Admin groups only filter which checks are shown.  
7. **Uptime history** — full-width green / incident / no-data cells at the chosen resolution (no horizontal scroll); hover for bucket detail; seek moves the visible window through time  
8. **Status history** — the last seven local dates, combining resolved incidents and completed maintenance by completion time. The overview shows up to three events per day. Dates link to the complete day.

The full timeline is at `/history` or `/s/{slug}/history`. It pages by seven calendar dates (for example, `?offset=7`). Append `/YYYY-MM-DD` for a shareable day view. Incident links open the individual timeline and continue to work after resolution. The public `/incidents` paths redirect to their history equivalents.

No admin chrome. No login. Charts here are status-history strips + incident narrative, not admin analytics.

### Agent-local public page

Same general idea, **scaled down**: overall summary, a single local location wrapping that agent’s published checks, history from the agent DB with admin-configured refresh and window and automatic aggregation. Enablement and content configured under `/admin/agents/:id/status-page`.

---

## Cross-cutting UX

| Topic | Decision |
|-------|----------|
| Primary object | **Checks**; agents are inventory; assign on check create/edit **and** via check/agent detail + list bulk actions |
| Agent-to-agent | Check type inside New check—no top-level nav |
| Overview density | Compact live summary + charts + problems + checks table |
| Enrollment | Token + install snippet **and** link to full docs |
| Lists | Empty states with one primary CTA |
| Multi-agent checks | Per-location outcomes and history charts on check detail; public page groups by location |
| Responsive | Tables/panels adapt; no separate mobile app IA |

---

## Decisions log

Accepted IA decisions that the current UI follows:

| ID | Decision |
|----|----------|
| S1 | Overview home = summary health, not redirect-only to checks |
| S2 | Checks primary; agents inventory |
| S3 | Agent-to-agent as check type |
| S4 | Incidents top-level; also surface on check |
| S5 | Alerts = Channels + Rules |
| S6 | One Status pages nav (main); agent page under agent |
| S7 | Theme toggle / light-dark supported |
| S8 | Responsive admin, not a separate mobile product |
| S9 | Nav: Overview · Monitoring · Checks · Agents · Incidents · Maintenance · Alerts · Status pages · Users · Teams · Settings |
| S10 | Empty states with primary CTA |
| S11 | Per-location results and history on assigned check detail |
| S12 | Public page GitHub Status–like (locations → checks, day history, past incidents) |
| Q1 | Overview = dense live summary (still one composition, not a full ops wall) |
| Q2 | Incident detail = both `/admin/incidents/:id` and highlight on check |
| Q3 | Assignment on same create form |
| Q8 | Lightweight assign/detach on check + agent detail; bulk assign/detach from both lists |
| Q4 | Enrollment snippet plus docs link |
| Q5 | Public at `/`, admin under `/admin` |
| Q6 | Simple per-check mute with end time (plus scheduled maintenance calendar) |
| Q7 | Fuller history charts on overview too |

---

## Related docs

- [Feature list](features.md)
- [User stories](user-stories.md)
- [Architecture](architecture.md)
- [PRD](prd.md)
