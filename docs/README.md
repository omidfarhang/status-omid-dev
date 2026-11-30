# Status — documentation

Product, design, and operations docs for **Status**, a self-hosted uptime monitor with a central server and remote agents.

## How to read this set

| Order | Doc | What it covers |
|-------|-----|----------------|
| 1 | [prd.md](prd.md) | Problem, goals, non-goals, users, success metrics, stack |
| 2 | [features.md](features.md) | MVP vs later feature list, check types, alerts, UI |
| 3 | [architecture.md](architecture.md) | Components, hybrid agent protocol, data model |
| 4 | [user-stories.md](user-stories.md) | User stories with Given / When / Then acceptance criteria |
| 5 | [ui-sitemap.md](ui-sitemap.md) | Admin + public UI routes and IA decisions |
| 6 | [deploy.md](deploy.md) | Build/deploy: GHCR + Compose + host nginx |

Repo community docs (root): [README](../README.md), [CONTRIBUTING](../CONTRIBUTING.md), [SECURITY](../SECURITY.md), [CODE_OF_CONDUCT](../CODE_OF_CONDUCT.md), [SUPPORT](../SUPPORT.md), [LICENSE](../LICENSE).

## Locked decisions

- **Stack:** Go main + Go agent, SQLite default (optional Postgres via `DATABASE_URL`), React SPA for UI, multi-user admin/viewer + optional SSO
- **Agent protocol:** Hybrid — WebSocket preferred, HTTP poll/push fallback; agents outbound-only for **control**
- **Agent local DB:** Durable minimal store; multi-hour result retention and replay on reconnect (default ≥ 24h)
- **Checks:** Define on main; assign to one or more agents; includes agent-to-agent reachability
- **UI:** Public at `/`, admin at `/admin`; Overview charts; light/dark theme; per-check mute + maintenance windows calendar; GitHub Status–like public page
- **Status pages:** Main public page; optional per-agent page from local DB (**disabled by default**)
- **Build/deploy:** CI → GHCR → `docker compose pull && up -d`; host nginx for `status.omid.dev`; agents via GHCR image or binary on remote hosts
- **Scope:** Broad MVP (HTTP, ICMP, TCP, DNS, SSL, agent-to-agent, dashboard, history, email + webhook, status pages); defer multi-user/teams, HA, scripted journeys

## Implementation status

The control plane, probes, agents, admin SPA, alerts, incidents, and deploy path described above are implemented in this repository. Treat these docs as the product baseline; prefer the code and [deploy.md](deploy.md) when behavior has drifted.
