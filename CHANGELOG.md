# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [1.8.3] - 2026-12-31

### Changed

- The Incidents list now shows a Monitoring icon before each incident title, matching Checks and Agents.
- Incidents shows open incidents above resolved ones in separate tables with live counts and independent pagination. Search checks and agents, and see update times, ongoing durations and resolution times.

## [1.8.2] - 2026-12-31

### Added

- Open Monitoring from the Checks, Agents and Incidents lists and detail pages. Incident links select the affected check and a history window based on the incident duration.

## [1.8.1] - 2026-12-31

### Changed

- Monitoring supports searchable selections of checks and locations, offline and missing sample filters, and independent uptime and latency chart toggles. Share the view through its URL.
- Monitoring groups locations by check, aligns chart scales and hover markers, and keeps rows steady during inspection. Problems show failed probe counts and the toolbar shows the last successful refresh.

## [1.8.0] - 2026-12-31

### Added

- Monitoring compares status, uptime and latency across check locations, with filters, sorting and a single control to hide or show all history charts.
- Monitoring shows the last probe time, distinguishes offline agents from missing samples and keeps history controls visible while scrolling. Problems only includes failures that recovered within the selected window.
- Choose a custom date and time range in Monitoring and share it through the URL.

### Changed

- Monitoring refreshes the table and visible charts every five seconds only in Live mode. Fixed historical ranges load on selection.
- Removed the state, fail threshold and uptime cards from check details. Use the history controls to select a time range and see its uptime.

## [1.7.8] - 2026-12-29

### Fixed

- Uptime and latency charts align time labels and grid lines on check details, overall and per location.

## [1.7.7] - 2026-12-28

### Added

- Set a dashboard timezone in Account → Preferences or use the browser timezone.

### Changed

- Public status and history use the visitor’s timezone. The status page shows it beside the last update time.
- Dashboard charts, dates and filters follow the account timezone, including daily history grouped by local midnight.

## [1.7.6] - 2026-12-26

### Changed

- The admin incident table and detail page use matching color badges for status, severity and update stages.
- The live admin incident list shows open incidents first, affected locations and the latest update. Share links with filters for status, severity, check, agent involvement and UTC opening dates, including the current page.

## [1.7.5] - 2026-12-26

### Added

- The dashboard shows failing locations, recent probe details, offline agent coverage, and incident severity and duration. Select a count or incident bar to open the matching list.

### Changed

- Dashboard history now defaults to 30 days and uses the same time windows and intervals as check details.

### Fixed

- Dashboard count links now highlight the cell without underlining the text on hover or keyboard focus.
- The admin overview prioritizes open incidents, shows gaps for missing probe data, and flags delayed updates with the last successful refresh time.
- The overview distinguishes loading from empty results, translates the empty incident message, and labels the limited checks preview.

## [1.7.4] - 2026-12-26

### Added

- Navigate check history with Earlier, Later and Live, and select a 3-hour window on check details and public status pages.

### Changed

- Check details now open on the last 24 hours.
- Updated Go and npm dependencies.

### Fixed

- Passkey registration now requires discoverable credentials for compatibility with Google Password Manager.

## [1.7.3] - 2026-12-17

### Added

- Rename the built-in Local agent to identify its location in status pages, incidents, and alerts.

### Changed

- Name the confirmed failing locations in incident titles and check alerts, and say when all monitored locations are down.

## [1.7.2] - 2026-12-16

### Added

- Show configured host DNS servers in agent health when the host resolver file is available, alongside the existing container resolver details.

## [1.7.1] - 2026-12-16

### Fixed

- Show Docker’s upstream DNS servers in agent health when Docker exposes them in the container’s resolver file.
- Remove direct host route mounts from agent Docker configurations so a route mount failure cannot prevent startup.

## [1.7.0] - 2026-12-16

### Added

- Separate agent resource charts from connectivity status timelines, with independent time ranges up to 24 hours and recent connectivity failure reasons.
- Show DNS, HTTPS, and gateway latency in the agent health summary and connectivity timeline details.
- Detect and report IPv6 default gateways alongside IPv4, and accept IPv6 addresses in agent health settings.

### Fixed

- Detect the Linux host’s default gateway in agent containers with the host route file mounted, and leave automatic detection unavailable without it.

## [1.6.10] - 2026-12-15

### Added

- Preview and download Docker Compose and environment files when adding an agent, rotating its token, or upgrading it. The Docker Run tab offers the copyable command.

### Changed

- Group remote agent deployment files under `deploy/agent/`, with standard Compose and environment filenames.

## [1.6.9] - 2026-12-15

### Fixed

- Show partial outages, degraded checks, and missing monitoring data separately in public location summaries. Reserve major outages for locations where every displayed check is down.

## [1.6.8] - 2026-12-14

### Added

- Give public incidents shareable links that stay valid after resolution.

### Changed

- Keep the last known public status visible during refresh failures and retry automatically.
- Make active incidents easier to scan, show per-location history on demand, and improve touch, keyboard, and Persian support for uptime history.

### Removed

- Remove the Admin link from public status pages. Operators can open `/admin` on the control-plane URL.

## [1.6.7] - 2026-12-14

### Changed

- Refresh the main admin and public UI with flat graphite surfaces, muted blue controls, shared status and table styles, and locally served English and Persian fonts.
- Bring recent incidents and problem checks above charts in Overview, and place public status before history filters.
- Share filter and action styles across admin screens, and improve keyboard behavior in the account menu and bulk assignment dialog.
- Standardize form fields and list feedback, and use accessible in-app confirmations and mobile navigation.

## [1.6.6] - 2026-12-12

### Added

- Add editable public descriptions above incident timelines for active and resolved incidents.
- Let admins edit or delete posted incident updates.

## [1.6.5] - 2026-12-12

### Fixed

- Scale agent CPU charts to 100% or higher when needed, and scale RAM, swap, and disk charts to their reported capacities. Add gridlines, scale labels, and gradient fills colored by resource health.

## [1.6.4] - 2026-12-12

### Added

- Add public status history at `/history` and `/s/{slug}/history`, with calendar pagination and shareable date links.

### Changed

- Show resolved incidents and completed maintenance together for the last seven days on public status pages, independently of graph filters.
- Add event type badges to public history and stage icons to public incidents and maintenance.

## [1.6.3] - 2026-12-12

### Changed

- Add status emoji to Telegram, Slack, Discord, Teams, Pushover, and ntfy notifications.

## [1.6.2] - 2026-12-12

### Added

- Configure the number of consecutive DNS and outbound HTTPS failures required before an agent health alert.

### Changed

- Use manual DNS resolver and gateway targets when set; use the system defaults when blank.

## [1.6.1] - 2026-12-12

### Added

- Configure private agent health and resource sampling in the admin UI, with automatic DNS resolver, outbound HTTPS, and gateway targets.
- Route agent health failures and recoveries through Alert Rules, with a shortcut from each agent's Health settings.

### Changed

- Remove legacy health settings from the agent Compose file and example environment files.

## [1.6.0] - 2026-12-12

### Added

- Private agent health alerts for missed heartbeats, DNS and outbound HTTPS failures, low filesystem space, and sustained memory and CPU pressure, with deduplicated recovery notifications through existing alert channels.
- Health summaries in the agent inventory and one hour of CPU, RAM, swap, and filesystem trends on each agent detail page.

## [1.5.17] - 2026-12-11

### Changed

- Update the Go toolchain and backend dependencies, including the embedded SQLite engine, and align the Docker builders with the Go version in `go.mod`.
- Update web dependencies.

## [1.5.16] - 2026-12-11

### Added

- Minor and Major check incidents with severity changes in a single timeline, optional Minor alerts, and a per-check incident logging checkbox.

### Changed

- Public status pages separate active incidents from resolved history and show completed maintenance, including recurring windows, for the selected period and group.

### Fixed

- Record check incidents when the offline sweep moves a check to Down.

## [1.5.15] - 2026-12-11

### Changed

- Public status pages use a single history window filter and choose the aggregation interval automatically. The page editor only asks for allowed and default windows.

## [1.5.14] - 2026-12-10

### Fixed

- Fresh Docker agent installs initialize the data volume before starting the agent, preventing SQLite permission errors.

## [1.5.13] - 2026-12-10

### Fixed

- Agents redirect visitors to the configured main public status page when the local page is disabled.

## [1.5.12] - 2026-12-09

### Added

- Alert channels: Telegram, Slack, Discord, Microsoft Teams, PagerDuty, Opsgenie, Pushover, and ntfy alongside SMTP and generic webhook (10 types total), each with a typed admin form, a working **Send test**, and EN/FA copy
- PagerDuty and Opsgenie open an incident on down/SSL triggers and resolve/close it on recovery (keyed per check)

### Security

- Provider secrets (Telegram bot token, Slack/Discord/Teams webhook URLs, PagerDuty routing key, Opsgenie API key, Pushover token and user key, ntfy token) are redacted in the API, preserved on blank edit, and envelope-encrypted at rest; delivery errors never include request URLs

## [1.5.11] - 2026-12-09

### Fixed

- Check detail stats (`GET /api/checks/{id}`) return 500 on PostgreSQL for 7d+ windows; sample thinning now uses portable integer arithmetic instead of SQLite-only two-argument `MAX`

## [1.5.10] - 2026-12-09

### Fixed

- Check detail per-location latency for 7d+ windows no longer stops after the first 2,000 samples; samples are thinned evenly across the full range

## [1.5.9] - 2026-12-09

### Changed

- Admin check detail: Assigned agents card is now a top summary, with a state pill and last latency per assigned agent

## [1.5.8] - 2026-12-06

### Changed

- Check detail location groups: bordered panels with location eyebrow, status pill, last latency, and labeled uptime/latency blocks

### Fixed

- Check detail latency charts pin their x-axis to `stats.range_start`/`range_end` (same window as uptime history) instead of auto-fitting to the first/last sample
- Check detail window presets drop redundant `1d` (same span as `24h`)
- Light-theme `--warn` shifted to amber (`#ca8a04`) so it separates more clearly from `--danger` red

## [1.5.7] - 2026-12-06

### Added

- Check detail: overall averaged latency chart under uptime history, with filled warn/danger bands (including SSL warn while latency still plots)
- Check detail: per-location latency charts alongside each location’s uptime history; downs gap the line; `ssl_warn` paints yellow behind live ms
- Demo seed (`demo_seeded=6`): SSL check left in `warn` with `ssl_warn` history samples for band demos

### Changed

- Check detail latency API: `stats.latency` is bucketed ok-only average; each `stats.locations[]` includes its own `latency` samples (with `message`) instead of a flat mixed series

## [1.5.6] - 2026-12-05

### Added

- Self-service Account profile: display name and email via `PATCH /api/me` (email read-only for SSO; uniqueness check for local accounts)
- Account page en/fa localization; copy recovery codes in the MFA setup flow
- `/admin/settings` en/fa localization; copy buttons for SSO redirect / ACS / metadata URLs

### Changed

- `/admin/account` extracted to a dedicated page with shared `PageHeader`, clearer MFA confirm-password UX next to destructive actions, and MFA loading state
- `/admin/settings` extracted to a dedicated page: shared `PageHeader`, progressive OIDC/SAML disclosure, live Public URL for callback URIs, client validation, dirty/saved state
- SSO callback base URL prefers Settings `public_url` (DB) then `PUBLIC_URL` env, matching branding absolutization

### Fixed

- `PATCH /api/settings` rejects non-absolute / non-http(s) `public_url` values

## [1.5.5] - 2026-12-05

### Added

- Agents list live polling (~5s) for online/offline and last seen (same cadence as overview/checks)
- Agents list summary strip: online / offline / outdated / total for the current page

### Changed

- Agents admin UX: richer list/detail/form/status-page layout with full en/fa localization for agent copy

## [1.5.4] - 2026-12-05

### Added

- Admin overview check table: mini status strips with the same window selector as the checks list; shared `MiniStatusStrip` component

### Fixed

- Multi-agent history strip buckets: some agents up / some down → `degraded` (warn) instead of treating any failure as a full incident; public and agent-local status pages render the warn color

## [1.5.3] - 2026-12-05

### Added

- Admin list pagination: shared `{ items, total, limit, offset }` envelope on checks, agents, incidents, alerts (channels/rules/events), status pages, users, teams, and maintenance windows; UI prev/next controls (50/page); team ACL applied in SQL before `LIMIT`
- Agent outdated detection (`outdated` / `expected_version` on agent API); Update button with copy-paste Docker pull/recreate snippet that keeps `STATUS_TOKEN`

### Changed

- Store hot paths note: admin list pagination is no longer deferred (batch result ingest remains deferred)
- Agent token-rotate UI snippet includes `docker stop` / `docker rm` before `docker run` so the named container can be replaced
- Shared `internal/version` for server/agent build version; server image ldflags set it; `/healthz` includes `version`

## [1.5.2] - 2026-12-05

### Added

- Lightweight assign/detach APIs (`PUT /api/checks/{id}/assignments`, `PUT /api/agents/{id}/assignments`, `POST /api/assignments`) plus admin UI: edit assignees on check/agent detail; multi-select bulk assign/detach on both lists
- Public status payload `locations[]`: checks grouped by agent (location), each with a per-location history strip (including single-agent assignments)
- Check detail `stats.locations`: standalone per-location uptime history charts alongside the aggregated series

### Changed

- Public status page shows aggregated **Components** strips above **Locations** (per-agent) sections; admin groups remain an optional filter only
- Drop the status-page “Compare agents” toggle; per-location history is always included when a check has assignees (`compare_agents` in saved JSON is ignored)
- Multi-agent check rollup: all online locations failing → `down`; some locations failing → `warn` / degraded (yellow); incidents and down alerts open only on full outage

## [1.5.1] - 2026-12-05

### Fixed

- Agent Docker status-page listen defaults to `0.0.0.0:8090` so host publish `127.0.0.1:8090:8090` works; install/Compose docs and SECURITY guidance match main→agent control bind patterns

### Changed

- Document agent-control nginx TLS reverse-proxy example and tighten reverse-proxy / HA snippets

## [1.5.0] - 2026-12-04

### Added

- `/admin/alerts` ops UX: Delivery history tab (`GET /api/alerts/events`), channel test-send (`POST /api/alerts/channels/{id}/test`), webhook custom headers and SMTP TLS in the channel form, rule enable toggles with channel names / trigger chips, viewer-safe actions, and en/fa localization
- Demo seed (`make seed`, `demo_seeded=5`) includes sample alert channels, rules, and delivery events (also repaired onto older seeds)

### Fixed

- Maintenance form treats start/end as wall-clock times in the window IANA timezone (no longer silently shifts via the browser zone)
- Calendar day highlighting follows occurrence duration in the window timezone; disabled windows are visually demoted
- Updating a webhook channel no longer overwrites sealed secrets when the UI posts redacted `***` header values

### Changed

- `/admin/maintenance`: richer day panel and schedule-from-day flow, sorted active/upcoming vs past list with enable/disable toggles, check search with select-all/clear and team grouping, timezone combobox with UTC/browser shortcuts, and en/fa localization

## [1.4.2] - 2026-12-04

### Security

- Emit stable `auth_fail ip=… path=… reason=…` log lines (no username) on password, setup-token, and MFA login failures for optional host fail2ban
- Optional nginx `limit_req` on `/api/login` and `/api/setup` (zone `status_auth`) in reverse-proxy examples; ship `docs/fail2ban/` filter/jail samples (prefer nginx access logs; stock bot/scanner jails for probe noise)
- Close high ACL gaps: team-scope overview TopProblems / `config_json`, incidents, agent status-page GET, and maintenance listing; extend RBAC tests

### Changed

- Focused agent client/runner and WS reconnect/replay tests; optional SPA smoke in CI

## [1.4.1] - 2026-12-04

### Changed

- Bump `github.com/jackc/pgx/v5` from 5.9.2 to 5.13.0
- Bump `github.com/ncruces/go-sqlite3` from 0.38.1 to 0.38.2
- Bump `github.com/coreos/go-oidc/v3` from 3.21.0 to 3.22.0
- Refresh related Go module indirects (`go-jose`, `golang-jwt`, `puddle`, `cbor`, and others)

## [1.4.0] - 2026-12-04

### Security

- `SECRETS_ENCRYPTION_KEY` also envelope-encrypts SSO credentials (OIDC `client_secret`, SAML SP private key) and alert channel secrets (SMTP password, sensitive webhook headers); plaintext rows are re-sealed on startup when the key is set
- `SECRETS_ENCRYPTION_KEY` fail-closed when `PUBLIC_URL` is `https` or `PRODUCTION=true`: empty key refuses to start (local `http` may still omit it)
- `TRUSTED_PROXIES` CIDR allowlist for `X-Forwarded-*` / `X-Real-IP` (replaces unconditional chi `RealIP`): client IP for rate limits/logs, HSTS via `X-Forwarded-Proto`, and custom host via `X-Forwarded-Host` are honored only from listed peers; default loopback + RFC1918; set `none` to ignore forwarded headers
- Per-account login lockout after 5 failed password attempts within 15 minutes (in addition to per-IP login rate limits)
- Stricter local password policy: minimum 12 characters with at least one letter and one number (bcrypt 72-byte max)
- Double-submit CSRF (`status_csrf` cookie + `X-CSRF-Token` header) on cookie-authenticated `/api` mutations; SPA sends the header automatically
- Tighter CSP: `style-src-attr 'unsafe-inline'` instead of blanket `style-src 'unsafe-inline'`; add `worker-src` / `frame-src` / `media-src` `none` and `upgrade-insecure-requests` (Go + nginx examples)

### Changed

- Ops: Compose `server` `/healthz` healthchecks; HA stack shares `status-data` for branding media; drop weak Compose `POSTGRES_PASSWORD` default (must set in `.env`); `deploy/backup-postgres.sh` + Postgres backup/restore and image rollback notes in `docs/deploy.md`; prefer `sslmode=require` for external Postgres DSNs
- Ops: go-live checklist helpers — `deploy/check-prod-ready.sh` (pin `IMAGE_TAG`, KEK, `SETUP_TOKEN`, https `PUBLIC_URL`, loopback publish) and `deploy/backup-status-data.sh` (scheduled `status-data` backups); docs cover cron + external `/healthz` verification

## [1.3.0] - 2026-12-04

### Security

- Per-IP rate limit on `GET /api/public/status` and `GET /api/public/status/{slug}`; optional nginx `limit_req` on `/api/public/` in reverse-proxy examples

### Changed

- CI publishes GHCR images on `master` as `beta` and on `v*` tags as `latest` (+ version tag)
- Ops: production env checklist, SQLite/`status-data` backup-restore runbook, and external `/healthz` + public URL monitoring notes in `docs/deploy.md`; pin `IMAGE_TAG` and require `SECRETS_ENCRYPTION_KEY` guidance in `deploy/.env.example`; add `deploy/.env.agent.example`
- `http.Server` sets `ReadTimeout` / `WriteTimeout` / `IdleTimeout` (in addition to existing `ReadHeaderTimeout`)
- Public status JSON (`GET /api/public/status`) sends `Cache-Control: public, max-age=10`; Vite hashed `/assets/*` use long-lived `immutable` cache headers (HTML shell stays `no-cache`)
- SQLite opens with `journal_mode=WAL`; retention prune batches deletes and also removes old `alert_events` / resolved incidents; migration adds `results(checked_at)` and `incidents(status, resolved_at)` indexes
- `/healthz` (and `/api/health`) pings the database and returns `503` with `"db":"unavailable"` when the store is unreachable
- Store hot paths batch queries: check assignees, incident confirming agents, maintenance window checks, and public-status maintenance + compare-agent strips (batch ingest still deferred)

## [1.2.0] - 2026-12-04

### Added

- `make dev` — concurrent air (Go live-reload) + Vite HMR for local full-stack iteration
- Optional `SETUP_TOKEN` env to gate first-admin bootstrap (`POST /api/setup` / setup UI)

### Security

- JSON API / agent control request bodies capped at 1 MiB via `MaxBytesReader`
- CI: `govulncheck`, `npm audit --audit-level=high`; Dependabot for Go, npm, and GitHub Actions
- Bump `github.com/jackc/pgx/v5` to v5.9.2 (GO-2026-5004 SQL placeholder / dollar-quote issue)
- First-admin bootstrap is atomic under concurrent requests (process mutex; Postgres transaction advisory lock)
- `COOKIE_SECURE` fail-closed when `PUBLIC_URL` is `https`: Secure cookies are forced if unset; explicit `false` refuses to start
- Password change (and admin password reset) invalidates existing sessions; the changing user gets a fresh session cookie
- HSTS, CSP, `X-Frame-Options`, and related headers in nginx examples; Go `SecurityHeaders` middleware for defense in depth
- Optional `SECRETS_ENCRYPTION_KEY` envelope-encrypts TOTP secrets and agent `token_secret` at rest (AES-256-GCM); plaintext rows are re-sealed on startup when the key is set
- Agent control plane (main→agent): per-IP rate limit on control HTTP; docs/UI default to loopback publish and prefer `https://` control addresses behind TLS
- OIDC login state/nonce stored in the shared DB (`oidc_login_states`) so HA replicas do not need sticky sessions for the OIDC callback
- OIDC email-link and email persist require IdP `email_verified` (blocks account takeover via unverified emails)
- `GET /api/settings` omits secret keys (`sso_config`); admins use dedicated SSO settings endpoints instead

## [1.1.0] - 2026-12-04

### Added

- DNS checks: multi-value expected allowlist and optional unexpected denylist (fail if any answer matches)
- Per-agent control direction: **main→agent** (default for new agents; main dials WS/HTTP to `control_address`) or **agent→main** (existing NAT-friendly outbound); enrollment-token auth; leader-only dialer under HA
- Local 2FA for password users: TOTP (authenticator apps) and WebAuthn/passkeys, with recovery codes and MFA step on login
- Multiple public status pages: slug and custom-domain mapping, per-page branding, and check selection
- Status page settings: layout, visibility, and refresh/interval controls for public and agent-local pages
- Demo seed (`cmd/seed`) for sample checks, agents, incidents, and status pages
- Admin branding: logo/favicon upload and site identity in settings, shell, and public pages
- i18n (English and Persian) with locale switcher; RTL layout fixes
- Rebuilt admin shell: split nav menu, theme cycle, user menu, breadcrumbs, and page headers
- Check list mini uptime strips and richer time-window filters / longer uptime windows
- Theme toggle on public status pages
- Improved admin users/teams page

### Changed

- DNS check admin UX: add/remove value lists with record-type-specific labels (IPs, hostnames, TXT, MX)
- Public status page polling/interval defaults and settings UX
- Web frontend dependencies and Vite/TypeScript tooling
- Seed/mock data coverage for demos and tests

### Fixed

- Admin check-list status strips for **6h** / **7d** (15m and 6h buckets so the mini graph stays readable)
- DNS check configuration in the admin Checks UI
- Dropdown and minor admin UI layout issues
- RTL alignment in shell and user menu

## [1.0.0] - 2026-11-30

Initial release.

### Added

- Control plane with SQLite (default) or optional Postgres (`DATABASE_URL`), admin auth bootstrap, embedded React SPA
- HTTP/TCP/ICMP/DNS/SSL probes, local checker, remote agents (WebSocket + HTTP replay)
- `http_chain` check type: ordered multi-step HTTP with assert + extract (`{{vars}}`), shared sandboxed runner on main and agents, chain editor and per-step results in admin UI
- Agent-to-agent reachability, JSON path HTTP checks, SSL warn as degraded
- Incidents, SMTP/webhook alerts, mute, maintenance windows, overview charts, public status page
- Agent-local status page, Docker/Compose for main and agents (`docker-compose.agent.yml`), GHCR CI, nginx examples
- Password change, settings, retention prune, rate limits
- Distributed main HA: `HA_ENABLED` + Postgres advisory-lock leader election, config `NOTIFY` fan-out, `/healthz`, `deploy/docker-compose.ha.yml`
- Repository community docs: CONTRIBUTING, SECURITY, CODE_OF_CONDUCT, SUPPORT, LICENSE (MIT), issue/PR templates
- Product docs under `docs/` (PRD, features, architecture, user stories, UI sitemap, deploy)
