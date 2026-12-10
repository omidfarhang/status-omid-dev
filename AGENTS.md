# AGENTS.md — Status

Self-hosted uptime and network monitoring: a **main** control plane plus lightweight **agents**. Production: [https://status.omid.dev](https://status.omid.dev). Current product line: **1.5.17**.

## Read first (by task)

| Task | Read |
|------|------|
| Product intent, scope, personality | [`PRODUCT.md`](PRODUCT.md) |
| UI tokens, components, visual rules | [`DESIGN.md`](DESIGN.md) |
| PRD / features / architecture / IA | [`docs/prd.md`](docs/prd.md), [`docs/features.md`](docs/features.md), [`docs/architecture.md`](docs/architecture.md), [`docs/ui-sitemap.md`](docs/ui-sitemap.md) |
| Deploy / ops | [`docs/deploy.md`](docs/deploy.md) |
| Contributing | [`CONTRIBUTING.md`](CONTRIBUTING.md) |

Before writing or changing UI: read **PRODUCT.md** and **DESIGN.md**. Reuse existing components and CSS variables. If the design system does not cover a need, ask before inventing a token, radius, component, or interaction pattern. When an approved pattern changes the source of truth, update **DESIGN.md**.

## Layout

| Path | Role |
|------|------|
| `cmd/server`, `cmd/agent` | Entrypoints |
| `internal/` | API, auth, store, probes, scheduler, alerts, local agent, HA |
| `agent/` | Remote agent client, runner, local store, optional status page |
| `web/` | Vite + React SPA (embedded into the server binary) |
| `deploy/` | Dockerfiles, Compose, env examples |
| `docs/` | Product and ops documentation |

## Commands

```bash
make dev          # air (Go) + Vite HMR — use http://localhost:5173
make build        # SPA → internal/ui/dist, then server + agent binaries
make run          # production-like local run on :8080
make seed         # demo data into ./data
make test         # go test ./...
make test-web     # Vitest in web/
```

Requirements: Go (see `go.mod`), Node.js 22+, Make. Do not commit `bin/`, `data/`, `web/node_modules/`, or local `.env` files.

## Hard constraints

- **Main is source of truth** for check definitions; agents cache assignments and durable results (replay on reconnect).
- Prefer **small, focused diffs**; match surrounding Go and TypeScript patterns.
- **Never log secrets** (enrollment tokens, session cookies, encryption keys, SMTP passwords).
- Probe / agent protocol changes need tests under `internal/` or `agent/`.
- Public status is unauthenticated read-only; admin mutations require admin role (+ CSRF for cookie sessions).
- i18n: English + Persian (`fa`, RTL). New user-facing copy needs both locales under `web/src/locales/`.
- Scope stays self-hosted and SQLite-first; Postgres + `HA_ENABLED` for multi-replica main. Defer multi-tenant billing, native chat apps, browser automation — see PRODUCT.md / docs.

## Conventions

- Admin under `/admin`; public status at `/` and `/s/{slug}`.
- Live admin lists poll ~5s; share `LiveBadge`, `PageHeader`, `Pagination` (50/page) where lists already do.
- CSS variables in `web/src/index.css` (`--accent`, `--ok`, `--warn`, `--danger`, …) — no one-off palette hex in components.
- Status semantics: up → `--ok`; partial multi-location failure → degraded/`--warn`; full failure → `--danger`.
- Changelog: Keep a Changelog in [`CHANGELOG.md`](CHANGELOG.md); do not invent version bumps unless asked.
