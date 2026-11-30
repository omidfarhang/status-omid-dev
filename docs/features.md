# Feature List — Status

Features are split into **MVP (v1)** and **Later**. MVP ships unless a item is explicitly marked as deferred to avoid blockers.

## MVP (v1)

### Core and agents

| Feature | Description |
|---------|-------------|
| Main control plane | HTTP API + web UI for configuration and monitoring |
| Define then assign | Create a monitor/check on main, then assign it to one or more agents (including local) |
| Agent binary | Enroll, heartbeat, run assigned checks, report results |
| Agent local database | Durable minimal store (e.g. SQLite) for assigned config cache + results; survives main outages for hours |
| Result replay | When disconnected, keep running checks; on reconnect, upload queued results in order |
| Hybrid protocol | WebSocket preferred; HTTP poll/push fallback |
| Local checker | Main runs checks locally as a built-in agent |
| Agent inventory | Online/offline, last seen, version, labels/tags; optional probe address for agent-to-agent checks |

### Check types

| Type | Capabilities |
|------|----------------|
| **HTTP/HTTPS** | Method, URL, expected status code, timeout, optional body keyword or JSON path, follow-redirects toggle |
| **ICMP ping** | Host, packet count, timeout (may need `setcap` / `CAP_NET_RAW` on Linux) |
| **TCP** | Host:port connect success/failure and latency |
| **DNS** | Resolve name; optional expected record value |
| **SSL expiry** | Days until certificate expiry; warning and critical thresholds |
| **Agent reachability** | Source agent(s) probe a **target agent** (ICMP, TCP, or HTTP to the target’s registered probe address); reports whether agent A can see agent B |

### Scheduling and evaluation

- Per-check interval, timeout, retries
- Fail threshold: N consecutive failures → DOWN
- Assign a check to one or more agents (multi-location)
- Agent-to-agent checks: pick source agent(s) and target agent on main; sources execute and report
- Regions/labels for grouping agents and checks

### Dashboard and history

- Admin under `/admin`; calm **Overview** with counts, top problems, recent incidents, and history charts (see [ui-sitemap.md](ui-sitemap.md))
- Per-check detail: current state, per-agent outcomes when multi-assigned, latency/uptime history, incident links
- Uptime % for 24h / 7d / 30d on check detail
- Incident list + dedicated incident detail routes
- Agent health view (connectivity and version)
- Per-check **mute** with end time (suppresses alert paging while muted)
- Light / dark theme preference in admin

### Alerts

| Channel | Notes |
|---------|--------|
| Email | SMTP settings on main |
| Webhook | JSON POST; covers Slack/Discord incoming webhooks |

Rules:

- Notify on DOWN
- Notify on recovery
- Optional SSL warning/critical
- Deduplication and cooldown so one outage does not flood channels

### Public status pages

**Main (control plane)** — served at site root `/` (admin is `/admin`)

- Custom title; admin selects which checks appear
- **GitHub Status–like:** overall summary, per-check component rows, ~90-day day-history strip, past incidents with updates
- No admin chrome; no login required

**Per-agent (optional)**

- Disabled by default; configured under agent settings in admin
- When enabled, agent serves a read-only status page from its local database (same general pattern, scaled down)
- Not a substitute for main’s global view; useful when main is unreachable or for site-local visibility
- Does not accept configuration or control from the network—status read-only only
- Bind address/port configurable; document exposing it only where intended

### Auth and security

- Single admin account, bootstrapped on first run
- Agent enrollment tokens (one-time or reusable, with rotation)
- TLS at **host nginx** (see [deploy.md](deploy.md))
- Secrets never written to application logs

### Build and deploy (MVP ops)

- GitHub Actions builds `server` and `agent` images to GHCR on `master`
- Main: Docker Compose pulls images; binds `127.0.0.1:${APP_PORT:-8080}`; no production `--build` on the VPS
- Host nginx terminates HTTPS for `status.omid.dev` (WebSocket-capable)
- Agents: GHCR image or binary on remote hosts with persistent local DB volume

## Later (deferred)

These are intentionally out of v1 to keep the first release shippable:

| Feature | Reason deferred |
|---------|-----------------|
| Multi-user, roles, teams, SSO | Auth/RBAC scope bloating MVP |
| First-class Slack/Discord apps | Webhooks cover v1 |
| Rich maintenance windows calendar | Simple per-check mute with end time is in MVP; full calendar UI later |
| Scripted / multi-step HTTP chains | Complexity and runner sandboxing |
| Distributed main HA / clustering | Single-node main is enough for v1 |
| Mobile push notifications | Extra mobile/infra surface |
| Billing / multi-tenant | Product is self-hosted single deployment |

## Known risks (document, do not block)

- **ICMP privileges:** Often needs `CAP_NET_RAW` or root. Install docs must cover `setcap`. HTTP, TCP, and DNS remain fully usable without elevated privileges.
- **WebSocket proxies:** Some reverse proxies need explicit WS support; HTTP fallback must keep agents functional.

## Priority guide for implementation

Suggested build order after docs:

1. Main API + DB + admin auth bootstrap  
2. Local checker (HTTP, TCP) + dashboard basics + assign to one/more agents  
3. Agent enrollment + local DB + hybrid protocol + result replay  
4. Remaining check types (ICMP, DNS, SSL) + agent-to-agent reachability  
5. Incidents, history rollups, alerts  
6. Main public status page (GitHub Status–like at `/`)  
7. Optional agent-local status page (off by default)  

## Related docs

- [PRD](prd.md)
- [Architecture](architecture.md)
- [User stories](user-stories.md)
- [UI sitemap](ui-sitemap.md)
- [Build and deploy](deploy.md)
