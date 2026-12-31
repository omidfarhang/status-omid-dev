# Feature List — Status

Features are split into **1.8.3** and **Later**. The 1.8.3 set is implemented in this repository unless noted otherwise.

## 1.8.3

### Core and agents

| Feature | Description |
|---------|-------------|
| Main control plane | HTTP API + web UI for configuration and monitoring |
| Define then assign | Create a monitor/check on main, then assign it to one or more agents (including local) |
| Agent binary | Enroll, heartbeat, run assigned checks, report results |
| Agent local database | Durable SQLite store for assigned config cache + results; survives main outages for hours |
| Result replay | When disconnected, keep running checks; on reconnect, upload queued results in order |
| Hybrid protocol | WebSocket preferred; HTTP poll/push fallback |
| Control direction | Per-agent: **main→agent** (default for new) or **agent→main** (NAT-friendly); separate `control_address` for inbound control |
| Local checker | Main runs checks locally as a built-in agent |
| Agent inventory | Online/offline, last seen, version (outdated vs main), labels/tags; optional probe address for agent-to-agent checks; Update snippet for Docker recreate |

### Check types

| Type | Capabilities |
|------|----------------|
| **HTTP/HTTPS** | Method, URL, expected status code, timeout, optional body keyword or JSON path, follow-redirects toggle |
| **HTTP chain** | Ordered multi-step HTTP requests (assert status/body/JSON path; extract JSON path or header into `{{vars}}` for later steps); shared runner on local checker and agents; sandboxed (max 10 steps, body size caps, http(s) only, no arbitrary code) |
| **ICMP ping** | Host, packet count, timeout (may need `setcap` / `CAP_NET_RAW` on Linux) |
| **TCP** | Host:port connect success/failure and latency |
| **DNS** | Resolve name; optional expected / unexpected value lists (allow: any answer may match any listed value; deny: fail if any answer matches); labels follow record type (A/AAAA → IPs, CNAME/MX → hostnames, TXT → strings); optional custom resolver (`server`, e.g. `1.1.1.1` — default is the agent’s system resolver via Go `net.Resolver`) |
| **SSL expiry** | Days until certificate expiry; warning and critical thresholds (warn surfaces as degraded) |
| **Agent reachability** | Source agent(s) probe a **target agent** (ICMP, TCP, or HTTP to the target’s registered probe address); reports whether agent A can see agent B |

### Scheduling and evaluation

- Per-check interval, timeout, retries
- Fail threshold: N consecutive failures → DOWN
- Assign a check to one or more agents (multi-location); edit assignees from check or agent detail; bulk assign/detach from checks and agents lists
- Agent-to-agent checks: pick source agent(s) and target agent on main; sources execute and report
- Labels for grouping agents (reported on hello/heartbeat)

### Dashboard and history

- Admin under `/admin`; dense **Overview** with live counts, compact metrics strip, top problems, recent incidents, history charts, and an at-a-glance checks table (polls every few seconds; see [ui-sitemap.md](ui-sitemap.md))
- Monitoring compares uptime and latency across locations grouped by check. Select one, several or all checks and locations, filter by problems, offline agents or missing samples, and choose a preset or custom time range. Only Live mode polls every five seconds.
- Checks list is live-reactive (same polling cadence) with compact state pills and **limit/offset pagination** (50 per page)
- Agents list is live-reactive (same polling cadence) for online/offline and last seen, with **limit/offset pagination** (50 per page)
- Per-check detail: current state, overall uptime history + averaged latency (warn/down bands), per-location (agent) uptime + latency chart pairs and outcomes, incident links
- Public pages use the visitor’s browser timezone. Signed-in users can choose a timezone in Account → Preferences, defaulting to their browser. Maintenance schedules retain their own recurrence timezone.
- Overview defaults to **30d** and check details to **24h**. History groups results by minute for **1h / 3h / 6h**, by hour for **24h**, and by local calendar day for **7d / 30d / 90d / 1y**. Longer ranges need matching result retention; checks list mini strips stay aggregated across agents.
- Incident list + dedicated incident detail routes (paginated). A confirmed partial failure opens a Minor incident; an overall Down check opens or escalates to Major. Titles show the latest confirmed failing locations, or all monitored locations when every assignee confirms failure. Resolved incidents show the last recorded scope at their peak severity.
- **Log incidents** on the check form defaults to on. Turning it off prevents new incident records for the check; existing incidents can still resolve, and probes and Down/Recovery alerts keep running.
- Other admin lists (alerts, delivery, status pages, users, teams) use the same page envelope; maintenance calendar still loads the full window set
- Agent health view (connectivity and version)
- Per-check **mute** with end time (suppresses alert paging while muted; UI can show maintenance-style state)
- **Maintenance windows calendar** (`/admin/maintenance`): one-shot or recurring (daily/weekly/monthly) windows with timezone and check selection; auto mute/unmute; coexists with ad-hoc mute; public status shows scheduled maintenance for affected components
- Theme preference (system / light / dark) in admin (synced with account settings)
- Self-service **Account** profile: display name and email (email managed by IdP for SSO users)
- **i18n:** English + Persian (`fa`, RTL); locale switcher on admin chrome and public status page

### Alerts

| Channel | Notes |
|---------|--------|
| Email | SMTP settings on main |
| Webhook | Generic JSON POST with custom headers (also covers Google Chat and similar) |
| Telegram | Bot API `sendMessage`; chat ID, optional topic thread, silent mode |
| Slack | Incoming webhook URL, optional channel override |
| Discord | Channel webhook URL |
| Microsoft Teams | Workflows / incoming webhook (Adaptive Card) |
| PagerDuty | Events API v2 (US/EU); triggers on down/SSL, resolves on recovery |
| Opsgenie | Alerts API (US/EU); creates on down/SSL, closes on recovery |
| Pushover | Application token + user/group key; priority and sound |
| ntfy | ntfy.sh or self-hosted server; topic, optional access token, priority, tags |

Rules:

- Notify on DOWN
- Notify on recovery
- Optional notification when a Minor incident opens
- Down and Minor notifications identify the failing locations. Recovery notifications name any locations still confirmed down. Generic webhooks include the location list and assigned count in `failure_scope` when there are confirmed failures.
- Optional SSL warning/critical
- Deduplication and cooldown so one outage does not flood channels

### Public status pages

**Main (control plane)** — one or more pages; default at `/`, others at `/s/{slug}` (admin is `/admin`)

- Multiple named pages, each with its own title, blurb, check selection, groups, and history allowlists
- Public URLs by **slug** (`/s/{slug}`) and optional **custom Host** mapping (`Host` / `X-Forwarded-Host` → page); default page also at `/`
- Optional per-page **logo** and **favicon** URLs
- **GitHub Status–like:** overall summary, history strips, past incidents with updates
- Public layout: aggregated **component** strips first, then **locations** (each assigned agent) with per-location status and history strips (always, including a single assignee)
- Multi-agent rollup: failing at every online location → down; failing at some locations → degraded/warn (yellow)
- Admin controls **refresh interval** and **default + allowed** history windows. Interval settings still apply to API requests with an explicit `interval` parameter.
- Public history picks the aggregation interval from the window: `1h` → `1m`, `3h` → `3m`, `6h` → `5m`, `12h` → `10m`, `24h` → `15m`, `7d` → `3h`, `30d` → `6h`, `90d` → `1d`.
- Admin-defined **groups** (optional) act as a visitor filter over which checks appear; they are not the primary visual sections
- Visitors get a quiet toolbar: filter by group, switch between allowed windows, seek earlier/later by one window page (including `90d`), sync to URL query; history strips are full-width with no horizontal scroll
- Defaults remain daily / 90 days / 30s refresh so existing pages stay uncluttered
- No admin chrome; no login required

**Per-agent (optional)**

- Disabled by default; configured under agent settings in admin
- When enabled, agent serves a read-only status page from its local database (same general pattern, scaled down; one local location wrapping published checks)
- Uses the same automatic history intervals, refresh setting, and window defaults/allowlist (no admin groups)
- Not a substitute for main’s global view; useful when main is unreachable or for site-local visibility
- Does not accept configuration or control from the network—status read-only only
- Bind address/port configurable; document exposing it only where intended

### Auth and security

- First admin bootstrapped on first run (`/admin/setup`, atomic single-admin; optional `SETUP_TOKEN`); additional users under **Users**
- Roles: **admin** (full) and **viewer** (read-only dashboard); mutations require admin
- Optional **teams** with membership; checks/agents may be owned by a team (unowned = visible to all signed-in users)
- SSO via **OIDC** and/or **SAML** (Settings → SSO); JIT user provisioning; OIDC email-link / email persist only when `email_verified`; optional disable of local password login
- Password change from Account (local accounts) rotates the session and revokes other sessions; admin password reset also clears sessions; passwords require 12+ characters with a letter and a number; login is rate-limited per IP and locked out per account after repeated failures; cookie-authenticated API mutations require CSRF; public status, main `/agent`, and inbound agent-control rate limits
- Self-service profile update via `PATCH /api/me` (display name; email for local accounts with uniqueness check)
- Local **2FA** for password users: **TOTP** (Google Authenticator / Authy) and **passkeys** (WebAuthn); recovery codes; required after password at login when enrolled (SSO path relies on IdP MFA)
- Agent enrollment tokens (shown at create/rotate; hashed at rest)
- TLS at **host nginx** (see [deploy.md](deploy.md))
- Secrets never written to application logs

### Build and deploy (ops)

- GitHub Actions builds `server` and `agent` images to GHCR (`master` → `beta`, `v*` → `latest` + version)
- Main: Docker Compose pulls images; binds `127.0.0.1:${APP_PORT:-8080}`; no production `--build` on the VPS
- Host nginx terminates HTTPS for `status.omid.dev` (WebSocket-capable)
- Agents: GHCR image via `docker run` (optional Compose / binary) on remote hosts with persistent local DB volume
- Main retention prune job (`RETENTION_DAYS`) for results, `alert_events`, and resolved incidents; agent retention via `STATUS_RETENTION`
- SQLite WAL mode; `/healthz` readiness includes a DB ping
- Main store: **SQLite by default**; optional **Postgres** via `DATABASE_URL` / Compose `--profile postgres`
- **HA / clustering** — multiple main replicas on shared Postgres (`HA_ENABLED`); leader election for local checker + sweepers; sessions and OIDC login state in DB; agent WS config fan-out via `NOTIFY` (`deploy/docker-compose.ha.yml`)

## Later (deferred)

These remain intentionally out of scope for now:

| Feature | Reason deferred |
|---------|-----------------|
| Interactive Slack/Discord/Telegram bots | Channels are send-only; no commands or acknowledgements |
| Mobile push notifications | Extra mobile/infra surface |
| Billing / multi-tenant | Product is self-hosted single deployment |
| Main multi-row batch result ingest | Per-result ingest is fine at current scale |

## Known operator caveats

- **ICMP privileges:** Often needs `CAP_NET_RAW` or root. Install docs cover `setcap` / Docker `--cap-add=NET_RAW`. HTTP, TCP, DNS, and SSL remain usable without elevated privileges.
- **WebSocket proxies:** Reverse proxies need explicit WS support for `/agent/ws`; HTTP fallback keeps agents functional when WS is unavailable.
- **HA + connection poolers:** Leader election uses session-scoped Postgres advisory locks. Point `DATABASE_URL` at Postgres directly (or session pooling). Transaction-mode PgBouncer is unsafe for `HA_ENABLED`.

## Related docs

- [PRD](prd.md)
- [Architecture](architecture.md)
- [User stories](user-stories.md)
- [UI sitemap](ui-sitemap.md)
- [Build and deploy](deploy.md)
