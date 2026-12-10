# Product Requirements Document — Status

Self-hosted uptime and network status monitoring from a single control plane, with agents on remote hosts.

This document defines **Status 1.5.14**. Implementation lives in this repository; see [architecture.md](architecture.md) and [deploy.md](deploy.md) for how it runs.

## Problem

Operators need one place to see whether hosts and services across a private or public network are up. Checks must run from multiple vantage points (the main server and remote agents), with history and alerts—not only local checks from a single node.

Today that usually means stitching together tools (blackbox exporters, alert managers, status pages) or accepting a single-node monitor that cannot see the network the way remote sites can.

## Vision

Install **Status** on a main server, install lightweight **agents** on other servers, configure everything from the main UI, and let agents ping/curl (and related probes) and report back. The dashboard shows live status, latency, uptime percentage, and incidents; alerts notify on sustained failure and recovery.

## Goals

| ID | Goal |
|----|------|
| G1 | Install main on one server; install agents on others with minimal setup |
| G2 | Configure checks only on main; assign each check to one or more agents; agents receive work and report results |
| G3 | Support HTTP(S), ICMP, TCP, DNS, and SSL expiry from agents (and from main as a built-in local checker) |
| G3a | Support agent-to-agent monitoring: from main, define checks where agent A probes whether it can reach agent B |
| G4 | Dashboard: live status, latency, uptime %, incident timeline |
| G5 | Alerts via email (SMTP), generic webhook, Telegram, Slack, Discord, Microsoft Teams, PagerDuty, Opsgenie, Pushover, and ntfy |
| G6 | Public read-only status pages on main at `/` (default) and `/s/{slug}` (GitHub Status–like, grouped by location/agent), optional custom Host; admin under `/admin` |
| G6a | Optional per-agent public status page (disabled by default), served from the agent’s local database |
| G7 | Self-hosted; per-agent control direction — agent→main (NAT/firewall friendly) or main→agent |
| G8 | Agents keep a durable local store so hours of results survive main outages and replay on reconnect |

## Non-goals (1.5.14)

- Full APM, application metrics, or log aggregation (not a Datadog replacement)
- Synthetic browser scripts / full user-journey automation (HTTP request chains are supported; browser automation is not)
- Multi-tenant SaaS or billing
- Native mobile apps
- Auto-remediation (restarting services, failover orchestration)

## Users

| Persona | Needs |
|---------|--------|
| **Admin** | Configure agents, checks, alerts, and the status page; view full dashboard |
| **Viewer** | Read-only dashboard (role; no mutations) |
| **Public visitor** | Main status page and/or an agent’s optional local status page; no admin chrome or login |
| **Agent process** | Machine identity via enrollment token; pull/receive config; run checks; durable local store; push/replay results |

## Stack

| Piece | Choice | Notes |
|-------|--------|-------|
| Main server | Go (`cmd/server`, `internal/`) | Single binary; SPA embedded from `web/` |
| Agent | Go (`cmd/agent`, `agent/`) | Same probe library; ICMP via capabilities |
| UI | Vite + React SPA | Served by Go under `/` and `/admin` |
| Database | SQLite (default) or Postgres | `DATABASE_URL`; SQLite for single-node; Postgres required for `HA_ENABLED` multi-replica main |
| Auth | Multi-user (admin/viewer), optional teams, OIDC/SAML SSO + session cookies; agents use enrollment tokens | |

Comparable products for framing: Uptime Kuma (single-node UX), Prometheus blackbox + Alertmanager (ops-heavy), HetrixTools (agent model).

## Success metrics

| Metric | Target |
|--------|--------|
| Time to first useful check | Agent enrolls and runs its first check in under 5 minutes |
| Config propagation | Live (WebSocket) path &lt; 5s; HTTP poll fallback ≤ 60s |
| Failure visibility | Dashboard reflects failure within one check interval plus processing delay |
| Alerting | Alert fires on sustained failure after the configured failure threshold |
| Offline durability | Agent retains and replays at least several hours of results after reconnect (default retention ≥ 24h) |

## Constraints and assumptions

- **Build/deploy:** CI → GHCR → Compose pull/up; host nginx TLS (`status.omid.dev`). See [deploy.md](deploy.md)
- Main runs in Docker Compose on Linux; agents via GHCR image or binary/systemd on remote hosts
- TLS termination at **host nginx** (not inside app Compose); WebSocket-aware proxy to the published localhost port
- ICMP may require `CAP_NET_RAW` or elevated privileges; HTTP/TCP/DNS must remain usable without it
- Control direction is per-agent: **agent→main** (outbound, NAT-friendly) or **main→agent** (main dials `control_address`)
- Main is the source of truth for check definitions; agents cache assigned config and store results locally
- An agent may optionally listen for an inbound **status page** only; that listener is off by default and is not a control channel from main

## Related docs

- [Feature list](features.md) — 1.5.14 vs later
- [Architecture](architecture.md) — components and agent protocol
- [User stories](user-stories.md) — acceptance criteria
- [UI sitemap](ui-sitemap.md) — admin + public IA
- [Build and deploy](deploy.md) — GHCR, Compose, host nginx
