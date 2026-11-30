# Build and deploy — Status

**GitHub Actions builds images → GHCR → server `docker compose pull && up -d` → host nginx terminates TLS.**

This document is the requirements baseline. Exact Dockerfiles, workflow YAML, and nginx snippets land at implementation time.

## Goals

| Goal | Approach |
|------|----------|
| No compile-on-server for production | Pull pre-built images |
| One Compose file for the main stack | Yes |
| Publish HTTP only on localhost | `127.0.0.1:${APP_PORT:-8080}` |
| TLS at host nginx | Not inside Compose |
| Images on GHCR | `ghcr.io/omidfarhang/status-omid-dev/...` |
| Deploy command | `git pull && docker compose pull && docker compose up -d` |

## Public hostname

Intended production origin: **`https://status.omid.dev`**. Override via env if needed.

## Main server (control plane)

### Compose shape (conceptual)

| Service | Role |
|---------|------|
| `server` (or `api`+embedded UI) | Status main: API, WebSocket `/agent/ws`, admin UI, main status page |
| `postgres` (optional) | Only if not using default SQLite; localhost-only publish + named volume |

Default MVP path: **SQLite on a named volume or bind mount**. Optional Postgres service when scaling.

Publish **only** the app HTTP port to the host loopback:

```text
127.0.0.1:${APP_PORT:-8080} → container :8080 (or app listen port)
```

Do **not** put Caddy/Traefik TLS inside this app’s Compose. Host nginx terminates HTTPS for `status.omid.dev` and proxies to `APP_PORT`, including **WebSocket** upgrade headers for `/agent/ws` (and any UI live endpoints).

### CI → GHCR

- Workflow on push to `master` (and optionally tags `v*`).
- Build and push e.g.:
  - `ghcr.io/omidfarhang/status-omid-dev/server:${IMAGE_TAG:-latest}`
  - `ghcr.io/omidfarhang/status-omid-dev/agent:${IMAGE_TAG:-latest}`
- Prefer **public** GHCR packages so the server can pull without a registry token. If private, document `docker login ghcr.io`.
- Production Compose references those image names; **no `--build` on the server**.

### Server deploy steps

**First time**

```bash
cp .env.example .env
# Set secrets, APP_PORT if 8080 is taken, public URL
docker compose pull
docker compose up -d
# Point host nginx at 127.0.0.1:$APP_PORT — see nginx example (to be added at impl time)
```

**After each merge to `master`** (wait for Actions to finish)

```bash
git pull && docker compose pull && docker compose up -d
```

### Env (illustrative)

| Variable | Purpose |
|----------|---------|
| `APP_PORT` | Host port published to loopback (default `8080`) |
| `IMAGE_TAG` | GHCR tag (default `latest`) |
| `STATUS_PUBLIC_URL` / CORS origin | `https://status.omid.dev` |
| Session / admin bootstrap secrets | Required for first-run admin and cookie sessions |
| Data path / `DATABASE_URL` | SQLite file on volume, or Postgres DSN |

### Nginx

Ship `docs/nginx-reverse-proxy.conf.example` at implementation time:

- `upstream` → `127.0.0.1:8080` (or `APP_PORT`)
- `server_name status.omid.dev`
- Let’s Encrypt paths
- `proxy_http_version 1.1` + `Upgrade` / `Connection` for WebSocket
- Reasonable timeouts for long-lived agent sockets

## Agents (remote hosts)

Agents are **not** part of the main Compose stack on `status.omid.dev`. They run on other machines and dial out to main.

| Method | When |
|--------|------|
| **Docker image from GHCR** | Preferred when the host already runs Docker; same CI-built `.../agent` image |
| **Static binary + systemd** | Lightweight hosts; download release or copy binary; `STATUS_URL` + `STATUS_TOKEN` + data dir |

Agent container/binary requirements:

- Persistent volume/dir for the **minimal local DB** (multi-hour replay)
- Outbound HTTPS/WSS to `https://status.omid.dev` (or configured URL)
- Optional published port **only if** the agent-local status page is enabled (off by default)
- ICMP may need `CAP_NET_RAW` / `setcap` (document in agent install notes)

Example agent run (conceptual):

```bash
docker pull ghcr.io/omidfarhang/status-omid-dev/agent:latest
docker run -d --restart unless-stopped \
  -e STATUS_URL=https://status.omid.dev \
  -e STATUS_TOKEN=... \
  -v status-agent-data:/data \
  ghcr.io/omidfarhang/status-omid-dev/agent:latest
```

## Local development (not production deploy)

- Build server/agent locally (Go toolchain) or optional Compose override with `--build` for iterating images.
- Production path remains **pull from GHCR**, never “build on the VPS” as the default.

## Explicit non-goals for deploy (v1)

- Auto-SSH deploy from Actions (manual pull/up on the server)
- TLS certificates managed inside this app’s Compose
- Building production images on the application server
- Bundling remote agents into the main host’s Compose file

## Relation to other docs

- [Architecture](architecture.md) — runtime components and agent protocol
- [PRD](prd.md) — self-hosted constraints
