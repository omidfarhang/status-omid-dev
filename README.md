# Status

Self-hosted uptime and network monitoring. Run a **main** control plane on one host and lightweight **agents** on others; define checks on main, assign them to agents, and get live status, history, incidents, and alerts.

Production instance: [https://status.omid.dev](https://status.omid.dev)

## Features

- **Checks from multiple vantage points** — HTTP(S) (status, keyword, JSON path), HTTP chains (multi-step with extract/vars), TCP, ICMP, DNS, SSL expiry, and agent-to-agent reachability
- **Central config** — create and assign monitors on main; agents pull work over WebSocket (HTTP fallback)
- **Offline durability** — agents keep a local SQLite store and replay results after reconnect (≥ 24h retention by default)
- **Dashboard** — overview charts, uptime %, incidents, per-check mute, light/dark theme
- **Alerts** — SMTP email and generic webhooks (Slack/Discord-compatible)
- **Status pages** — public page at `/` on main, grouped by location (agent); optional per-agent local status page (off by default)
- **Single binary deploy** — Go server with embedded React SPA; agents via GHCR image or static binary
- **Optional HA** — multiple main replicas on shared Postgres (`HA_ENABLED`); see [`docs/deploy.md`](docs/deploy.md)

## Quick start (local)

Requirements: Go (see `go.mod`), Node.js 22+, Make.

Day-to-day development (Go live-reload via [air](https://github.com/air-verse/air) + Vite HMR):

```bash
make dev
# open http://localhost:5173/admin/setup  (Vite; proxies /api → :8080)
make seed   # optional: demo data into ./data (separate terminal)
```

One-shot production-like run (build once, no watch):

```bash
make build && make run
# open http://localhost:8080/admin/setup
```

Create HTTP/TCP (and other) checks and assign them to the built-in **Local** agent, or run `make seed` for sample checks, result history, incidents, and a published public status page at `/`. Wipe `./data` to fully reset.

```bash
make test
```

## Deploy (production)

CI publishes GHCR images: `master` → `beta`, `v*` tags → `latest` (+ version). On the server:

```bash
cd deploy
cp .env.example .env   # pin IMAGE_TAG; set SECRETS_ENCRYPTION_KEY, SETUP_TOKEN, PUBLIC_URL, …
./check-prod-ready.sh --strict
docker compose pull && docker compose up -d
```

Point host nginx (TLS) at `127.0.0.1:${APP_PORT:-8080}` — see [`docs/nginx-reverse-proxy.conf.example`](docs/nginx-reverse-proxy.conf.example). Go-live checklist (pin tag, KEK, setup token, loopback+TLS, scheduled backups, external `/healthz`), backup/restore, ICMP `setcap`, agents, retention: [`docs/deploy.md`](docs/deploy.md).
### Remote agent

Create an agent under **Admin → Agents**, copy the install token, then on the **agent host**:

```bash
docker run -d --restart unless-stopped \
  --name status-agent \
  -e STATUS_URL=https://status.omid.dev \
  -e STATUS_TOKEN=... \
  -e DATA_DIR=/data \
  -p 127.0.0.1:8090:8090 \
  -v status-agent-data:/data \
  --cap-add=NET_RAW \
  ghcr.io/omidfarhang/status-omid-dev/agent:latest
```

(Main→agent snippets also publish `127.0.0.1:8091:8091`. Status page listen in admin must be `0.0.0.0:8090` for Docker `-p` to work.)

Optional Compose: [`deploy/agent/docker-compose.yml`](deploy/agent/docker-compose.yml) + [`deploy/agent/.env.example`](deploy/agent/.env.example) — see [`docs/deploy.md`](docs/deploy.md).

Images: `ghcr.io/omidfarhang/status-omid-dev/{server,agent}`.

## Project layout

| Path | Role |
|------|------|
| `cmd/server`, `cmd/agent` | Entrypoints |
| `internal/` | API, auth, store, probes, scheduler, alerts, local agent |
| `agent/` | Remote agent client, runner, local store, optional status page |
| `web/` | Vite + React SPA (embedded into the server binary) |
| `deploy/` | Dockerfiles, main/agent Compose, `.env*.example` |
| `docs/` | PRD, architecture, features, deploy guide |

## Documentation

| Doc | Contents |
|-----|----------|
| [docs/README.md](docs/README.md) | Docs index and locked product decisions |
| [docs/prd.md](docs/prd.md) | Product requirements |
| [docs/features.md](docs/features.md) | 1.6.10 vs later features |
| [docs/architecture.md](docs/architecture.md) | Components and agent protocol |
| [docs/deploy.md](docs/deploy.md) | GHCR, Compose, nginx, agents |
| [CONTRIBUTING.md](CONTRIBUTING.md) | How to contribute |
| [SECURITY.md](SECURITY.md) | Vulnerability reporting |
| [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md) | Community standards |
| [SUPPORT.md](SUPPORT.md) | Where to ask for help |
| [CHANGELOG.md](CHANGELOG.md) | Release notes (1.0.0+) |
| [LICENSE](LICENSE) | MIT License |

## License

[MIT](LICENSE) © Omid Farhang
