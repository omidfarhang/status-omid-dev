# PRODUCT.md — Status

Durable product intent for coding agents. Spec detail lives in [`docs/prd.md`](docs/prd.md), [`docs/features.md`](docs/features.md), and [`docs/ui-sitemap.md`](docs/ui-sitemap.md). Visual rules: [`DESIGN.md`](DESIGN.md).

## What it is

**Status** is a self-hosted uptime and network monitor. Operators run a **main** control plane on one host and lightweight **agents** on others, define checks on main, assign them to agents, and get live status, history, incidents, and alerts—including optional public status pages.

Production instance: [https://status.omid.dev](https://status.omid.dev). Current line: **1.5.14**.

## Who it is for

| Persona | Job |
|---------|-----|
| **Admin** | Configure agents, checks, alerts, status pages, users/SSO; full dashboard |
| **Viewer** | Read-only dashboard |
| **Public visitor** | Main (and optional agent-local) status page — no login, no admin chrome |
| **Agent process** | Enroll, pull config, run probes, durable local store, report/replay results |

Primary operator: someone who already runs infra (Compose, nginx, Linux) and wants multi-vantage monitoring without stitching blackbox + Alertmanager + a separate status page.

## Problem → promise

**Problem:** Seeing whether services are up across a private/public network usually means one-node monitors (blind to remote sites) or a heavy Prometheus-style stack.

**Promise:** Install main, enroll agents, configure once on main, and watch live status / latency / uptime / incidents from every vantage point—with alerts and a GitHub Status–like public page.

## Core workflows

1. Bootstrap first admin (`/admin/setup`) → create agents → copy install token → agents come online.
2. Create a check on main → assign to one or more agents (including Local) → see live state and history.
3. Agent-to-agent: source agent(s) probe a target agent’s registered address.
4. Sustained failure → incident + alert (SMTP / webhook); mute or maintenance windows suppress paging.
5. Publish a public status page at `/` or `/s/{slug}` grouped by location (agent).

## Product principles

- **Central config, distributed checks** — define on main; agents only execute and report.
- **NAT-friendly control** — per-agent direction: main→agent (default) or agent→main; WebSocket preferred, HTTP fallback.
- **Offline durability** — agents keep running and replay results after reconnect (default ≥ 24h retention).
- **Ops-dense, not marketing-dense** — admin should feel like a serious monitor (Kuma-like at-a-glance), not a SaaS landing page.
- **Public pages stay quiet** — summary, components, locations, incidents; no admin chrome.
- **Self-hosted first** — single deployment, SQLite by default; optional Postgres + HA. No multi-tenant billing.

## Personality

Calm, precise, infrastructure-native. Teal accent over cool neutrals; display serif for titles only. Live pulse and status color do the talking—avoid hype copy, emoji decoration, or dashboard clutter for its own sake.

## References / anti-references

| Lean toward | Avoid becoming |
|-------------|----------------|
| Uptime Kuma (dense useful overview) | Generic purple SaaS admin kits |
| GitHub Status (public page clarity) | Full APM / Datadog replacement |
| Prometheus blackbox (probe seriousness) without its ops tax | Browser-script synthetics, log aggregation, auto-remediation |

## In scope (1.5.14)

HTTP(S) (+ keyword/JSON path), HTTP chains, TCP, ICMP, DNS, SSL expiry, agent reachability; multi-agent assignment; incidents; SMTP + webhook alerts; mute + maintenance calendar; RBAC (admin/viewer), teams, OIDC/SAML, local 2FA; branding; en/fa i18n; optional agent-local status page; optional HA on Postgres.

## Out of scope (for now)

Full APM/metrics/logs; browser automation; multi-tenant SaaS/billing; native mobile apps; first-class Slack/Discord apps (webhooks suffice); auto-remediation.

## Success bar

Agent enrolls and runs a first check in under ~5 minutes; live WS config path feels immediate (HTTP poll fallback ≤ 60s); dashboard reflects failure within one check interval; alerts fire after the configured failure threshold; agents survive main outages with result replay.
