# Status — documentation

Requirements package for **Status**, a self-hosted uptime monitor with a central server and remote agents.

No application code is defined here; these docs are the product and design baseline for a later implementation plan.

## How to read this set

| Order | Doc | What it covers |
|-------|-----|----------------|
| 1 | [prd.md](prd.md) | Problem, goals, non-goals, users, success metrics, stack recommendation |
| 2 | [features.md](features.md) | MVP vs later feature list, check types, alerts, UI |
| 3 | [architecture.md](architecture.md) | Components, hybrid agent protocol, data model |
| 4 | [user-stories.md](user-stories.md) | User stories with Given / When / Then acceptance criteria |
| 5 | [ui-sitemap.md](ui-sitemap.md) | Admin + public UI routes and IA decisions |
| 6 | [deploy.md](deploy.md) | Build/deploy: GHCR + Compose + host nginx |

## Locked decisions

- **Stack (recommended):** Go main + Go agent, SQLite default (Postgres optional), React SPA for UI, single admin in v1
- **Agent protocol:** Hybrid — WebSocket preferred, HTTP poll/push fallback; agents outbound-only for **control**
- **Agent local DB:** Durable minimal store; multi-hour result retention and replay on reconnect (default ≥ 24h)
- **Checks:** Define on main; assign to one or more agents; includes agent-to-agent reachability
- **UI:** Public at `/`, admin at `/admin`; Overview charts; light/dark theme; per-check mute; GitHub Status–like public page
- **Status pages:** Main public page; optional per-agent page from local DB (**disabled by default**)
- **Build/deploy:** CI → GHCR → `docker compose pull && up -d`; host nginx for `status.omid.dev`; agents via GHCR image or binary on remote hosts
- **Scope:** Broad MVP (HTTP, ICMP, TCP, DNS, SSL, agent-to-agent, dashboard, history, email + webhook, status pages); defer multi-user/teams, HA, scripted journeys

## Next step

After these docs are accepted, produce an **implementation plan** (module layout, migrations, API/WS contracts, UI screens, milestones). Do not start coding until that plan is agreed.
