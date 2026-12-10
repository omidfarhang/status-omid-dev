# Status — documentation

Product, design, and operations docs for **Status**, a self-hosted uptime monitor with a central server and remote agents.

## How to read this set

| Order | Doc | What it covers |
|-------|-----|----------------|
| 1 | [prd.md](prd.md) | Problem, goals, non-goals, users, success metrics, stack |
| 2 | [features.md](features.md) | 1.5.13 vs later feature list, check types, alerts, UI |
| 3 | [architecture.md](architecture.md) | Components, hybrid agent protocol, data model |
| 4 | [user-stories.md](user-stories.md) | User stories with Given / When / Then acceptance criteria |
| 5 | [ui-sitemap.md](ui-sitemap.md) | Admin + public UI routes and IA decisions |
| 6 | [deploy.md](deploy.md) | Build/deploy: GHCR + Compose + host nginx; go-live checklist, SQLite/Postgres backup/restore, rollback, external `/healthz` |
| — | [fail2ban/](fail2ban/README.md) | Optional host fail2ban for admin auth spraying (+ pointers to stock nginx bot jails) |

Repo community docs (root): [README](../README.md), [CONTRIBUTING](../CONTRIBUTING.md), [SECURITY](../SECURITY.md), [CODE_OF_CONDUCT](../CODE_OF_CONDUCT.md), [SUPPORT](../SUPPORT.md), [LICENSE](../LICENSE).

## Locked decisions

- **Stack:** Go main + Go agent, SQLite default (optional Postgres via `DATABASE_URL`), React SPA for UI, multi-user admin/viewer + optional SSO
- **Agent protocol:** Hybrid — WebSocket preferred, HTTP fallback; per-agent direction **main→agent** (default) or **agent→main**
- **Agent local DB:** Durable minimal store; multi-hour result retention and replay on reconnect (default ≥ 24h)
- **Checks:** Define on main; assign to one or more agents; includes agent-to-agent reachability
- **UI:** Public at `/`, admin at `/admin`; Overview charts; light/dark theme; per-check mute + maintenance windows calendar; GitHub Status–like public page grouped by location (agent)
- **Status pages:** Main public page (locations → checks); optional per-agent page from local DB (**disabled by default**)
- **Build/deploy:** CI → GHCR → main `docker compose pull && up -d`; host nginx for `status.omid.dev`; agents via `docker run` (optional Compose / binary) on remote hosts; main→agent TLS via [`nginx-agent-control.conf.example`](nginx-agent-control.conf.example)
- **Scope (1.5.13):** Control plane, agents (both control directions), probes (including HTTP chains), RBAC/SSO/local 2FA, multiple status pages, branding, i18n, maintenance calendar, and optional HA on Postgres; defer native chat apps, multi-tenant billing

## Version

These docs describe **Status 1.5.13**. Prefer the code and [deploy.md](deploy.md) if behavior has drifted.
