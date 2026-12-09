# User Stories — Status

Acceptance criteria use Given / When / Then. Stories describe **1.5.10** behavior and are useful for regression / QA unless marked **Later**.

## Agents and enrollment

### US-01 — Enroll an agent

**As** an admin, **I want** to enroll an agent with a token and choose control direction **so that** remote hosts can join main either outbound (NAT) or inbound (main dials).

**Acceptance**

- **Given** I create an agent with default **main→agent** direction and a control address  
- **When** I start the agent with `STATUS_CONTROL_LISTEN` and `STATUS_TOKEN` and main can reach that address  
- **Then** the agent appears online after main’s dial/heartbeat cycle  
- **And** last seen and agent version are visible  
- **And** I can instead choose **agent→main** and start with `STATUS_URL` + `STATUS_TOKEN` for NAT-friendly outbound control

### US-02 — Define a monitor and assign to one or more agents

**As** an admin, **I want** to define a monitoring check on main and assign it to one or more agents **so that** those agents execute it without anyone SSHing to them.

**Acceptance**

- **Given** agents A and/or B are online (or the local agent)  
- **When** I create a check on main and assign it to one agent, or to multiple agents, and save  
- **Then** each assigned agent receives the check via WebSocket (&lt; 5s) or HTTP poll (≤ 60s)  
- **And** results and per-location uptime history from each assigned agent appear on the check detail view  
- **And** unassigned agents do not run that check

### US-02a — Agent-to-agent monitoring

**As** an admin, **I want** to define agent-to-agent monitoring on main **so that** agent-1 can report whether it can see/ping agent-2.

**Acceptance**

- **Given** agents A and B are enrolled and B has a probe address configured  
- **When** I create an agent-reachability check with source A and target B (ICMP, TCP, or HTTP)  
- **Then** A receives the check and probes B’s probe address  
- **And** main shows whether A can reach B, with the same UP/DOWN and incident behavior as other checks  
- **And** I can assign multiple source agents to probe the same target agent

### US-03 — Config change propagation

**As** an admin, **I want** interval and threshold edits on main to reach agents quickly **so that** I do not reinstall or restart agents by hand.

**Acceptance**

- **Given** a check is already running on an agent  
- **When** I change the check interval on main  
- **Then** the agent applies the new config within &lt; 5s on WebSocket or ≤ 60s on poll fallback  
- **And** subsequent results reflect the new interval

### US-04 — WebSocket fallback

**As** an operator, **I want** monitoring to keep working if WebSocket fails **so that** proxies or unstable WS do not stop checks.

**Acceptance**

- **Given** WebSocket cannot be maintained on the chosen control direction  
- **When** the dialer falls back to HTTP (agent poll/push, or main push/pull)  
- **Then** heartbeats and results continue to be accepted  
- **And** pending results from the local database are delivered with backoff without permanent loss under normal reconnect

### US-04a — Durable local DB and multi-hour replay

**As** an operator, **I want** each agent to keep a minimal local database **so that** if it cannot reach main for a few hours it still records checks and reports everything once connected again.

**Acceptance**

- **Given** an agent is running with a local data directory  
- **When** main is unreachable for several hours (within the configured retention, default ≥ 24h)  
- **Then** the agent continues executing assigned checks and persists results locally  
- **And** when connectivity returns, the agent uploads all unsent results in chronological batches  
- **And** main accepts them idempotently (no duplicate incidents solely from replay)  
- **And** results older than retention may be pruned per policy

## Checks and state

### US-05 — Sustained failure becomes DOWN

**As** an admin, **I want** a check to flip to DOWN after N failures **so that** transient blips do not page me.

**Acceptance**

- **Given** a check with fail threshold N  
- **When** the assigned agent(s) report N consecutive failures  
- **Then** the check state becomes DOWN  
- **And** an incident is opened with a start time

### US-06 — Recovery closes the incident

**As** an admin, **I want** recovery to clear the incident **so that** the timeline shows outage duration accurately.

**Acceptance**

- **Given** a check is DOWN with an open incident  
- **When** results meet the recovery condition  
- **Then** the check becomes UP  
- **And** the incident is resolved with an end time and duration

### US-07 — SSL expiry warning

**As** an admin, **I want** SSL expiry monitoring **so that** I renew certificates before outages.

**Acceptance**

- **Given** an SSL check with warning threshold of N days  
- **When** the certificate’s remaining lifetime is below N days  
- **Then** the check shows a warning / degraded state (or critical if below the critical threshold)  
- **And** configured alert rules for SSL can fire

### US-08 — Local checker without remote agents

**As** an admin, **I want** main’s local checker to run checks **so that** I can monitor without deploying agents yet.

**Acceptance**

- **Given** no remote agents are enrolled  
- **When** I create a check assigned to the local agent  
- **Then** main executes the check and stores results  
- **And** the dashboard shows status the same way as for remote agents

### US-09 — Multi-agent assignment

**As** an admin, **I want** to assign one check to multiple agents **so that** I can see reachability from more than one location.

**Acceptance**

- **Given** agents A and B are online  
- **When** I assign the same check to both (create/edit form, check detail, agent detail, or list bulk actions)  
- **Then** both report results  
- **And** the UI can show per-agent outcome  
- **And** if A goes offline, B’s results still update overall state per product rules  
- **And** I can detach an agent without opening the full check edit form  
- **And** detaching the last assignee of a check is rejected

### US-10 — Offline agent yields unknown

**As** an admin, **I want** checks that only run on an offline agent to become unknown **so that** I do not confuse “agent dead” with “target down.”

**Acceptance**

- **Given** a check assigned only to agent A  
- **When** A misses heartbeats beyond the grace period  
- **Then** A is marked offline  
- **And** the check state becomes unknown (not DOWN solely due to silence)

## Dashboard and history

### US-11 — Overview and uptime

**As** an admin, **I want** uptime % and latency history **so that** I can see reliability over 24h / 7d / 30d / 90d / 1y.

**Acceptance**

- **Given** a check has been collecting results for at least the selected window (and retention covers that span)
- **When** I open the check detail or overview history
- **Then** I see current state, a latency sparkline or chart, and uptime % for the selected window among 24h, 7d, 30d, 90d, and 1y

### US-11b — Locale

**As** an operator, **I want** to switch the UI language **so that** I can use English or Persian.

**Acceptance**

- **Given** I open admin or the public status page
- **When** I choose فارسی (or English) from the language control
- **Then** primary chrome and status/overview strings update, Persian uses RTL, and the choice persists across reloads

### US-12 — Incident timeline

**As** an admin, **I want** an incident timeline **so that** I can review past outages.

**Acceptance**

- **Given** one or more incidents exist for a check  
- **When** I view the check or global incidents view  
- **Then** I see start, end (if resolved), duration, and which agents confirmed failure where applicable

## Alerts

### US-13 — Email and webhook on DOWN and recovery

**As** an admin, **I want** email and webhook alerts on DOWN and recovery **so that** the team is notified without watching the dashboard.

**Acceptance**

- **Given** SMTP and webhook channels are configured and linked to a rule  
- **When** a check enters DOWN after its threshold  
- **Then** email and webhook are attempted  
- **And** when the check recovers, recovery notifications are attempted  
- **And** cooldown/dedupe prevents duplicate storms for the same open incident

## Status pages

### US-14 — Main public status page

**As** a public visitor, **I want** to open the main status page at the site root **so that** I can see selected service health without logging in (GitHub Status–like).

**Acceptance**

- **Given** the admin configured the default status page and selected checks  
- **When** I open `/` (not `/admin`)  
- **Then** I see an overall summary, aggregated component strips, locations (agents) each listing their checks with status and a history strip, and past incidents  
- **And** a multi-assigned check is degraded when only some locations are down, and down when every online location is down  
- **And** I cannot access admin configuration from that page  

### US-14e — Multiple public status pages

**As** an admin, **I want** multiple public status pages with their own slugs, optional custom hosts, branding, and check sets **so that** I can publish separate surfaces (e.g. product vs infrastructure) without one shared page.

**Acceptance**

- **Given** I am on `/admin/status-page`  
- **When** I create additional pages with slug, title/blurb, checks, optional logo/favicon, and optional custom host  
- **Then** each non-default page is available at `/s/{slug}` and `GET /api/public/status/{slug}`  
- **And** the page marked default continues to serve `/` and `GET /api/public/status`  
- **And** a request whose `Host` / `X-Forwarded-Host` matches a page’s custom host resolves to that page at `/`  
- **And** I can edit or delete non-default pages; the sole default page cannot be deleted until another page is marked default  

### US-14d — Status page history controls and groups

**As** an admin, **I want** to choose refresh rate, which history intervals/windows visitors may use, and optional named filter groups **so that** the public page exposes the right detail without clutter.

**Acceptance**

- **Given** I am editing a status page under `/admin/status-page/:id`  
- **When** I set refresh interval, default/allowed intervals and windows, and groups  
- **Then** those settings persist and appear on that page’s public payload  
- **And** visitors may only select intervals/windows from the allowlist (disallowed query params fall back to defaults)  
- **And** choosing a fine interval clamps or filters windows that exceed that interval’s max span (interval is never coarsened)  
- **And** visitors can seek the active window earlier/later by one window length (including the default 90d page) within retention and reset to live  
- **And** history strips fit the row width without horizontal scrolling  
- **And** the public page is grouped by **location** (agent), with each published check shown under every assignee that runs it (including a single location)  
- **And** admin groups only filter which checks appear; they are not the primary public sections  

### US-14f — Check detail per-location history

**As** an operator, **I want** each assigned location’s uptime history on the check detail page **so that** I can see which vantage point is failing without leaving the check.

**Acceptance**

- **Given** a check assigned to one or more agents  
- **When** I open `/admin/checks/:id`  
- **Then** I see the aggregated uptime history chart  
- **And** I see a **Locations** section with a standalone history chart per assigned agent  
- **And** the checks list mini status strip remains aggregated across agents  

### US-14b — Per-check mute

**As** an admin, **I want** to mute a check until a chosen end time **so that** maintenance does not page alerts.

**Acceptance**

- **Given** I am on a check detail in `/admin`  
- **When** I set a mute with an end time  
- **Then** alert rules do not fire for that check until the mute ends or is cleared  
- **And** the public/admin UI can show a maintenance-style state for that check while muted

### US-14c — Maintenance windows calendar

**As** an admin, **I want** to schedule maintenance windows on a calendar **so that** recurring or multi-check maintenance mutes alerts without setting each check’s mute end time by hand.

**Acceptance**

- **Given** I am on `/admin/maintenance`  
- **When** I create a one-shot or recurring window (start/end, timezone, optional check selection)  
- **Then** affected checks enter maintenance while the window is active and leave when it ends  
- **And** alert rules do not fire for those checks during the window  
- **And** ad-hoc per-check mute still works alongside scheduled windows  
- **And** the public status page shows maintenance for affected components and lists scheduled windows

### US-14a — Optional agent-local status page

**As** an admin, **I want** an agent to optionally serve its own public status page from its local database **so that** a site can show local status even when main is down—and I want that off by default.

**Acceptance**

- **Given** an agent’s local status page setting is disabled (the default)  
- **When** someone tries to open a status URL on that agent  
- **Then** no status page is served (listener not running or not exposing status)  
- **Given** I enable the agent status page (from main config pushed to the agent) and select which of that agent’s checks to show  
- **When** a visitor opens the agent’s status URL  
- **Then** they see a read-only view based on the agent’s local database  
- **And** refresh / history interval / window settings from admin apply to that page  
- **And** they cannot change configuration or obtain enrollment secrets through that page

## Auth

### US-15 — First-run admin bootstrap

**As** an admin, **I want** to create the first admin account on first run **so that** the UI is not left open.

**Acceptance**

- **Given** a fresh install with no users  
- **When** I complete the bootstrap flow  
- **Then** an admin account exists  
- **And** concurrent bootstrap attempts create only one admin  
- **And** when `SETUP_TOKEN` is set, bootstrap requires that token  
- **And** subsequent access to the admin UI requires login

### US-16 — Multi-user roles

**As** an admin, **I want** to create viewer and admin accounts **so that** teammates can use the dashboard with least privilege.

**Acceptance**

- **Given** I am signed in as admin  
- **When** I create a viewer user  
- **Then** that user can sign in and view overview/checks/agents/incidents  
- **And** mutation APIs return forbidden for the viewer

### US-17 — SSO login

**As** an operator, **I want** OIDC or SAML sign-in **so that** credentials live in our IdP.

**Acceptance**

- **Given** SSO is configured under Settings  
- **When** I complete IdP login  
- **Then** a session is created and I land in `/admin`  
- **And** when local login is disabled, password login is rejected  
- **And** OIDC links an existing local account by email only when the IdP asserts `email_verified`  
- **And** under HA, OIDC start and callback may hit different replicas (shared DB state)

### US-17a — Local 2FA (TOTP and passkeys)

**As** a password user, **I want** optional authenticator-app and passkey second factors **so that** a stolen password alone cannot open admin.

**Acceptance**

- **Given** I have a local password account  
- **When** I enroll TOTP under Account and confirm a code  
- **Then** recovery codes are shown once  
- **And** the next password login requires a TOTP or recovery code before a session is issued  
- **And** I can register and use a WebAuthn passkey as an alternative second factor  
- **And** SSO-only accounts are not required to enroll local 2FA (IdP MFA remains the path)

### US-18 — Multi-replica main (HA)

**As** an operator, **I want** to run more than one main replica on shared Postgres **so that** the control plane stays available if one process dies.

**Acceptance**

- **Given** `HA_ENABLED=true` and a Postgres `DATABASE_URL`  
- **When** two server processes start  
- **Then** exactly one reports `leader: true` on `/healthz` and runs the local checker / sweepers  
- **And** admin sessions work on either replica  
- **And** OIDC login start and callback work across replicas (shared login state)  
- **And** config changes reach agents connected to either replica (WS push via fan-out or HTTP poll)  
- **And** `HA_ENABLED` with SQLite fails at startup

### US-19 — Multi-step HTTP chain

**As** an admin, **I want** ordered HTTP steps with extract-and-reuse **so that** I can monitor login → authenticated API flows without writing arbitrary code.

**Acceptance**

- **Given** I create an `http_chain` check with two or more steps  
- **When** step 1 extracts a token (JSON path or response header) and step 2 uses `{{token}}` in a header or URL  
- **Then** the local checker or assigned agent runs the full chain and reports overall success only if every step passes  
- **And** the check detail shows per-step outcomes (name, status, latency, message)  
- **And** chains are sandboxed (step count, response size, http/https only; no script execution)

## Later (deferred)

| ID | Story | Notes |
|----|--------|--------|
| US-L2 | Native Slack app | Webhooks suffice for now |

## Related docs

- [PRD](prd.md)
- [Feature list](features.md)
- [Architecture](architecture.md)
- [UI sitemap](ui-sitemap.md)
- [Build and deploy](deploy.md)
