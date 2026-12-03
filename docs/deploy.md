# Build and deploy — Status

Operations guide for Status **1.2.0** (control plane and agents).

**Pipeline:** GitHub Actions builds images → GHCR → server `docker compose pull && up -d` → host nginx terminates TLS.

## Goals

| Goal | Approach |
|------|----------|
| No compile-on-server for production | Pull pre-built images |
| Main Compose on the control-plane host | [`deploy/docker-compose.yml`](../deploy/docker-compose.yml) |
| Optional agent Compose on remote hosts | [`deploy/docker-compose.agent.yml`](../deploy/docker-compose.agent.yml) |
| Publish HTTP only on localhost | `127.0.0.1:${APP_PORT:-8080}` |
| TLS at host nginx | [`docs/nginx-reverse-proxy.conf.example`](nginx-reverse-proxy.conf.example) |
| Images on GHCR | `ghcr.io/omidfarhang/status-omid-dev/{server,agent}` |
| Deploy command | `git pull && docker compose pull && docker compose up -d` |

## Public hostname

Production origin: **`https://status.omid.dev`**. Override via `PUBLIC_URL` in `.env`.

## Main server (control plane)

### Compose

From the `deploy/` directory (or with `-f deploy/docker-compose.yml`):

| Service | Role |
|---------|------|
| `server` | API, WebSocket `/agent/ws`, admin UI, main status page |
| `postgres` | Optional (`--profile postgres`); shared store when `DATABASE_URL` points at it |

Default: **SQLite on the `status-data` named volume**. Publish **only** the app HTTP port to the host loopback:

```text
127.0.0.1:${APP_PORT:-8080} → container :8080
```

Do **not** put Caddy/Traefik TLS inside this app’s Compose. Host nginx terminates HTTPS for `status.omid.dev` and proxies to `APP_PORT`, including **WebSocket** upgrade headers for `/agent/ws`.

### CI → GHCR

Workflow: [`.github/workflows/ci.yml`](../.github/workflows/ci.yml)

- On push to `master`: build/push `beta` (+ short SHA)
- On tags `v*`: build/push `latest` + the version tag (e.g. `v1.2.0`) (+ short SHA)
- Pull requests run tests only (no push).
- Prefer **public** GHCR packages so the server can pull without a registry token. If private: `echo $TOKEN | docker login ghcr.io -u USER --password-stdin`.
- Production Compose defaults to `IMAGE_TAG=latest` (tagged releases). Set `IMAGE_TAG=beta` to track `master`.

Dockerfiles:

- [`deploy/Dockerfile.server`](../deploy/Dockerfile.server) — Node builds SPA → Go embeds `internal/ui/dist` → `status-server`
- [`deploy/Dockerfile.agent`](../deploy/Dockerfile.agent) — Go `status-agent` (optional status-page port 8090)

### Server deploy steps

**First time**

```bash
cd deploy
cp .env.example .env
# Set PUBLIC_URL, APP_PORT if 8080 is taken
docker compose pull
docker compose up -d
# Point host nginx at 127.0.0.1:$APP_PORT — see nginx-reverse-proxy.conf.example
```

**After a tagged release** (`IMAGE_TAG=latest`, default) or **to track `master`** (`IMAGE_TAG=beta` in `.env`) — wait for Actions to finish:

```bash
cd deploy
git pull && docker compose pull && docker compose up -d
```

### Env

See [`deploy/.env.example`](../deploy/.env.example):

| Variable | Purpose |
|----------|---------|
| `APP_PORT` | Host port published to loopback (default `8080`) |
| `IMAGE_TAG` | GHCR tag: `latest` (default, tagged releases), `beta` (`master`), or a version/`sha` |
| `PUBLIC_URL` | `https://status.omid.dev` |
| `COOKIE_SECURE` | Session cookie `Secure` flag. When `PUBLIC_URL` is `https`, Secure is forced on if unset; `COOKIE_SECURE=false` is rejected (fail-closed). Use `false` only with an `http` `PUBLIC_URL` (local HTTP). |
| `SETUP_TOKEN` | Optional; when set, required to create the first admin |
| `SECRETS_ENCRYPTION_KEY` | Optional but recommended in production: 32-byte KEK (`openssl rand -base64 32`) to envelope-encrypt TOTP secrets and agent `token_secret` at rest. All HA replicas must share the same key. Leave unset only for local/dev (plaintext). |
| `RETENTION_DAYS` | Raw results retention (default `30`) |
| `DATA_DIR` / `DATABASE_URL` | Default SQLite at `/data/status.db`; set `postgres://…` (or `postgresql://…`) for Postgres |
| `POSTGRES_PASSWORD` | Only when using the `postgres` Compose profile |
| `HA_ENABLED` | `true` for multi-replica main (Postgres required) |
| `INSTANCE_ID` | Optional replica identity (default: hostname) |

#### Choosing SQLite vs Postgres

| Use | When |
|-----|------|
| **SQLite (default)** | Single-node install, smallest footprint, no extra service |
| **Postgres** | Networked DB, or **required** for multi-replica HA (`HA_ENABLED`) |

Postgres via Compose:

```bash
cd deploy
# In .env: POSTGRES_PASSWORD=… and
# DATABASE_URL=postgres://status:…@postgres:5432/status?sslmode=disable
docker compose --profile postgres up -d
```

There is no automatic SQLite→Postgres data migration; pick the store before production data accumulates, or dump/restore yourself.

Admin bootstrap happens on first visit to `/admin/setup` (no pre-seeded password in Compose). Only one first admin can be created (atomic under concurrent requests). For internet-facing first boot, set `SETUP_TOKEN` in `.env` and enter the same value on the setup form; leave it unset for trusted local installs.

### High availability (multiple main replicas)

Requires **Postgres**. SQLite is rejected when `HA_ENABLED=true`.

| Concern | Behavior |
|---------|----------|
| Store | Shared Postgres (`DATABASE_URL`) |
| Singleton workers | Postgres advisory-lock leader election; only the leader runs local checker, offline sweeper, retention prune, session cleanup |
| Sessions | Already in the DB — any replica can authenticate the same cookie (sticky sessions optional) |
| OIDC login | State/nonce rows live in Postgres (`oidc_login_states`) so IdP callbacks need not stick to the replica that started login |
| Secrets key | Same `SECRETS_ENCRYPTION_KEY` on every replica (required if any replica encrypts at rest) |
| Agent WebSocket | Each replica has its own hub; config mutations `NOTIFY` peers so every hub can push snapshots |
| Health | `GET /healthz` (or `/api/health`) returns `instance_id`, `leader`, `ha_enabled` |

Compose example with two replicas:

```bash
cd deploy
# .env must set POSTGRES_PASSWORD, DATABASE_URL=postgres://status:…@postgres:5432/status?sslmode=disable
# HA_ENABLED is forced true in docker-compose.ha.yml
docker compose -f docker-compose.ha.yml up -d
```

Replicas publish `127.0.0.1:8081` and `:8082` by default (`APP_PORT_1` / `APP_PORT_2`). Point host nginx at both — see [`docs/nginx-ha.conf.example`](nginx-ha.conf.example) (`ip_hash` keeps long-lived `/agent/ws` on one backend).

Env extras: `HA_ENABLED`, optional `INSTANCE_ID` (defaults to hostname).

**Do not** enable HA with SQLite or run two processes against the same SQLite file.

Leader election needs a **session-stable** Postgres connection (direct or session pooling). Transaction-mode PgBouncer can silently break advisory locks — use a direct DSN for HA replicas.

### Nginx

Ship examples:

- Single node: [`docs/nginx-reverse-proxy.conf.example`](nginx-reverse-proxy.conf.example)
- HA: [`docs/nginx-ha.conf.example`](nginx-ha.conf.example)

- `upstream` → `127.0.0.1:8080` (or `APP_PORT`); HA uses multiple loopback ports
- `server_name status.omid.dev`
- Let’s Encrypt paths (commented placeholders)
- `proxy_http_version 1.1` + `Upgrade` / `Connection` for `/agent/ws`
- Long `proxy_read_timeout` for agent sockets
- Security headers on the HTTPS `server`: HSTS, CSP, `X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`, `Permissions-Policy` (the Go app also sets these for defense in depth; HSTS at nginx is authoritative at the edge)

## Agents (remote hosts)

Agents are **not** part of the main Compose stack on `status.omid.dev`. They run on other machines and dial out to main.

| Method | When |
|--------|------|
| **`docker run`** | Preferred when the host already runs Docker |
| **Docker Compose** | Optional; same image via [`docker-compose.agent.yml`](../deploy/docker-compose.agent.yml) |
| **Static binary + systemd** | Lightweight hosts; env depends on control direction (below) |

Control direction (set on the agent in admin UI):

| Mode | Agent env | Network |
|------|-----------|---------|
| **Main → agent** (default for new) | `STATUS_CONTROL_LISTEN` + `STATUS_TOKEN` | Control listener reachable from main; prefer TLS + `https://` `control_address` |
| **Agent → main** | `STATUS_URL` + `STATUS_TOKEN` | Outbound HTTPS/WSS to main (NAT-friendly) |

Set **exactly one** of `STATUS_CONTROL_LISTEN` or `STATUS_URL`.

Agent requirements:

- Persistent volume/dir for the **minimal local DB** (`DATA_DIR`, multi-hour replay)
- For agent→main: outbound HTTPS/WSS to main
- For main→agent: control listen port reachable from main (prefer loopback + TLS reverse proxy; set admin `control_address` to `https://…`)
- Optional published port **only if** the agent-local status page is enabled (off by default; configure under `/admin/agents/:id/status-page`)
- ICMP may need `CAP_NET_RAW` / `setcap` (see below)

### `docker run` agent (preferred)

Main → agent (matches UI default). Host publish defaults to **loopback** (SSH tunnel, same-host main, or a local TLS proxy). Inside the container the process still listens on `0.0.0.0` so Docker port mapping works. Prefer terminating TLS on the host and setting the agent’s `control_address` to `https://…`.

```bash
docker pull ghcr.io/omidfarhang/status-omid-dev/agent:latest
docker run -d --restart unless-stopped \
  --name status-agent \
  -e STATUS_CONTROL_LISTEN=0.0.0.0:8091 \
  -e STATUS_TOKEN=... \
  -e DATA_DIR=/data \
  -e STATUS_RETENTION=24h \
  -p 127.0.0.1:8091:8091 \
  -v status-agent-data:/data \
  --cap-add=NET_RAW \
  ghcr.io/omidfarhang/status-omid-dev/agent:latest
```

To expose the control port on a reachable interface (firewall to main only), change the publish to e.g. `-p 8091:8091`. Do not leave bare HTTP open on the public internet when you can put TLS in front instead.

Agent → main (NAT-friendly):

```bash
docker run -d --restart unless-stopped \
  --name status-agent \
  -e STATUS_URL=https://status.omid.dev \
  -e STATUS_TOKEN=... \
  -e DATA_DIR=/data \
  -e STATUS_RETENTION=24h \
  -v status-agent-data:/data \
  --cap-add=NET_RAW \
  ghcr.io/omidfarhang/status-omid-dev/agent:latest
```

If the agent status page is enabled and bound to e.g. `0.0.0.0:8090`, also publish the port:

```bash
  -p 8090:8090 \
```

Prefer binding the status page to loopback (`127.0.0.1:8090`) unless you intentionally expose it.

### Docker Compose agent (optional)

From the `deploy/` directory on the **agent host** (not the main Compose file):

```bash
cp .env.agent.example .env.agent
# set STATUS_TOKEN and either STATUS_URL or STATUS_CONTROL_LISTEN
docker compose -f docker-compose.agent.yml --env-file .env.agent pull
docker compose -f docker-compose.agent.yml --env-file .env.agent up -d
```

File: [`deploy/docker-compose.agent.yml`](../deploy/docker-compose.agent.yml). Caps include `NET_RAW` for ICMP. Uncomment ports for main→agent control and/or the optional status page.

### Binary + systemd

```bash
# After placing the binary:
sudo install -m 755 status-agent /usr/local/bin/status-agent
sudo setcap cap_net_raw+ep /usr/local/bin/status-agent   # optional, for ICMP
```

Environment: `STATUS_TOKEN`, plus either `STATUS_CONTROL_LISTEN` (main→agent; **prefer `127.0.0.1:8091`** behind a TLS reverse proxy, and set `control_address` to `https://…`) or `STATUS_URL` (agent→main); optional `DATA_DIR` (default `./agent-data`), optional `STATUS_RETENTION` (Go duration for local acked/unacked results, default/min `24h`, e.g. `48h`), optional `STATUS_LABELS` (JSON object reported on hello/heartbeat, e.g. `{"region":"eu"}`). Use `0.0.0.0:8091` only when intentionally exposing the control listener.

### ICMP / `setcap`

ICMP checks often need raw sockets. Without capability, the probe returns a clear error in the result message; **HTTP, TCP, DNS, and SSL checks keep working**.

| Install | How |
|---------|-----|
| Binary on Linux | `sudo setcap cap_net_raw+ep /usr/local/bin/status-agent` |
| Docker | `--cap-add=NET_RAW` (the agent image also attempts `setcap` at build time) |

Re-run `setcap` after replacing the binary.

## Agent-local status page

- Disabled by default; enable under **Admin → Agents → (agent) → Status page**.
- Config (listen address, title, visible checks) is pushed in the agent config snapshot.
- When enabled, the agent serves a **read-only** HTML page at `/` and JSON at `/api/status` from its local DB only — no enrollment tokens or control APIs.
- Not a substitute for the main public page at `/` on the control plane.

## Local development

```bash
make dev            # air (Go) + Vite HMR — use http://127.0.0.1:5173
make build          # SPA + server + agent (one-shot)
make run            # DATA_DIR=./data ./bin/status-server (no watch)
make test
```

Optional: build images locally with `docker build -f deploy/Dockerfile.server .` for iteration. Production path remains **pull from GHCR**.

## Explicit non-goals for deploy (1.2.0)

- Auto-SSH deploy from Actions (manual pull/up on the server)
- TLS certificates managed inside this app’s Compose
- Building production images on the application server
- Bundling remote agents into the main host’s Compose file
- Built-in SQLite→Postgres migration tooling

## Related docs

- [Architecture](architecture.md) — runtime components and agent protocol
- [PRD](prd.md) — product goals and constraints
- [Features](features.md) — 1.2.0 vs deferred capabilities
